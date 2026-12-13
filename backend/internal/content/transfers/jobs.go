package transfers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cybercompass/internal/content/packages"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
)

// The jobs of a transfer run on the queue worker, one try each: a retry would repeat the same
// failure, so a step records its failure on the transfer (the admin sees `error`) and returns nil.
// A job that never reports back (its worker died, or it panicked) is failed by `FailJob`, which the
// worker calls as it moves the job to failed_jobs, so a transfer is never left "running".
// Every step works in a folder of its own and removes it however it ends.

// Handlers are the job handlers, by kind, for app.Worker.
func (s *Service) Handlers() map[string]func(context.Context, json.RawMessage) error {
	return map[string]func(context.Context, json.RawMessage) error{
		JobValidate: s.step("validate", Validating, s.validate),
		JobApply:    s.step("apply", Applying, s.apply),
		JobExport:   s.step("export", Exporting, s.export),
	}
}

// FailJob is the worker's OnFail hook for the three kinds: it fails the transfer if it still is
// running, with a reason the admin screen shows.
func (s *Service) FailJob(ctx context.Context, tx *sql.Tx, raw json.RawMessage, _ string) error {
	var p payload
	if err := json.Unmarshal(raw, &p); err != nil {
		// A payload that cannot be read names no transfer to fail; the job's own failure is recorded.
		return nil //nolint:nilerr
	}
	_, err := s.dbq().WithTx(tx).FailRunningTransfer(ctx, store.FailRunningTransferParams{
		Error: sql.NullString{String: "Processing stopped before it finished (the server was restarted or the step crashed). Try again.", Valid: true}, ID: p.ID})
	return err
}

type stepFn func(ctx context.Context, q *store.Queries, r row, dir string) error

func (s *Service) step(name, from string, fn stepFn) func(context.Context, json.RawMessage) error {
	return func(ctx context.Context, raw json.RawMessage) error {
		var p payload
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil // a payload nobody can read is not worth a retry
		}
		q := s.dbq()
		r, err := q.TransferByID(ctx, p.ID)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && r.Status != from) {
			return nil // deleted meanwhile, or another run took it
		}
		if err != nil {
			return err
		}
		if err := os.MkdirAll(s.work, 0o700); err != nil {
			return err
		}
		dir, err := os.MkdirTemp(s.work, fmt.Sprintf("t%d-%s-", p.ID, name))
		if err != nil {
			return err
		}
		defer func() { _ = os.RemoveAll(dir) }()
		if err := fn(ctx, q, r, dir); err != nil {
			msg := fmt.Sprintf("Processing stopped on an unexpected error (logged on the server for transfer %d). Try again.", p.ID)
			switch {
			case errors.Is(ctx.Err(), context.Canceled): // the worker shut down (a deployment or a scale-in, D104), not a slow package
				msg = "Processing stopped because the server restarted. Nothing was changed. Try again."
			case errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil:
				msg = fmt.Sprintf("Processing took longer than %d minutes and was stopped. Split the package into smaller ones.", int(JobTimeout.Minutes()))
			}
			s.log.Error("transfer step failed", "transfer", p.ID, "step", name, "error", err)
			s.fail(r.ID, msg)
		}
		return nil
	}
}

// fail records a step's failure, but only on a transfer that still is running: an apply whose
// import committed has already recorded `applied` and stays so.
func (s *Service) fail(id uint64, msg string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, _ = s.dbq().FailRunningTransfer(ctx, store.FailRunningTransferParams{Error: sql.NullString{String: msg, Valid: true}, ID: id})
}

// fetch copies the stored file into the step's folder.
func (s *Service) fetch(ctx context.Context, r row, dir string) (string, error) {
	in, err := s.blobs.Open(ctx, r.Path.String)
	if err != nil {
		return "", err
	}
	defer func() { _ = in.Close() }()
	name := filepath.Join(dir, "package"+strings.ToLower(filepath.Ext(r.FileName)))
	out, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // inside the step's own folder
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return "", err
	}
	return name, out.Close()
}

// source opens the downloaded file as a package; a file that cannot be one is a report of one issue.
func (s *Service) source(file string) (packages.Source, *os.File, []httpx.Issue, error) {
	f, err := os.Open(file) //nolint:gosec // inside the step's own folder
	if err != nil {
		return packages.Source{}, nil, nil, err
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return packages.Source{}, nil, nil, err
	}
	if strings.HasSuffix(file, ".zip") {
		b, issues := packages.OpenBundle(f, st.Size())
		if len(issues) > 0 {
			_ = f.Close()
			return packages.Source{}, nil, issues, nil
		}
		return packages.Source{Bundle: b}, f, nil, nil
	}
	data, err := io.ReadAll(io.LimitReader(f, packages.MaxDocumentBytes+1))
	_ = f.Close()
	return packages.Source{Data: data}, nil, nil, err
}

func (s *Service) validate(ctx context.Context, q *store.Queries, r row, dir string) error {
	if err := s.fileThere(ctx, r); err != nil {
		return s.finishMissing(ctx, q, r)
	}
	file, err := s.fetch(ctx, r, dir)
	if err != nil {
		return err
	}
	src, closer, issues, err := s.source(file)
	if err != nil {
		return err
	}
	if closer != nil {
		defer func() { _ = closer.Close() }()
	}
	var rep *packages.Report
	src.Options = optionsOf(r.Subject) // what the person chose when they asked to validate (kept in the subject)
	if len(issues) > 0 {
		rep = packages.UnreadableReport(issues)
	} else if rep, err = s.pkgs.CheckSource(ctx, src); err != nil {
		return err
	}
	raw, err := json.Marshal(rep)
	if err != nil {
		return err
	}
	locks := map[string]uint32{}
	for _, d := range rep.Documents {
		locks[d.Type+":"+d.Slug] = d.LockVersion
	}
	subject, _ := json.Marshal(subjectOf{Locks: locks, Options: src.Options})
	return q.FinishTransfer(ctx, store.FinishTransferParams{Status: Ready, Report: raw, Subject: subject, ID: r.ID})
}

func (s *Service) finishMissing(ctx context.Context, q *store.Queries, r row) error {
	return q.SetTransferStatus(ctx, store.SetTransferStatusParams{Status: Failed, ID: r.ID,
		Error: sql.NullString{String: "The uploaded file is no longer there (it expired). Upload the package again.", Valid: true}})
}

func (s *Service) apply(ctx context.Context, q *store.Queries, r row, dir string) error {
	if err := s.fileThere(ctx, r); err != nil {
		return s.finishMissing(ctx, q, r)
	}
	file, err := s.fetch(ctx, r, dir)
	if err != nil {
		return err
	}
	src, closer, issues, err := s.source(file)
	if err != nil {
		return err
	}
	if closer != nil {
		defer func() { _ = closer.Close() }()
	}
	if len(issues) > 0 {
		return s.failApply(ctx, q, r, "The package is no longer valid: "+issues[0].Message)
	}
	var subject subjectOf
	_ = json.Unmarshal(r.Subject, &subject)
	src.Options = subject.Options
	// The status moves to applied in the transaction of the import: a crash on either side of the
	// commit leaves the content and the status agreeing, and a retried job finds the transfer applied.
	_, err = s.pkgs.ImportSource(ctx, r.UserID, src, subject.Locks, func(ctx context.Context, tx *sql.Tx, rep *packages.Report) error {
		raw, err := json.Marshal(rep)
		if err != nil {
			return err
		}
		n, err := s.dbq().WithTx(tx).FinishApplied(ctx, store.FinishAppliedParams{Report: raw, ID: r.ID})
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotApplying // deleted or finished by another run: this import must not happen
		}
		return nil
	})
	var p *httpx.Problem
	switch {
	case errors.As(err, &p) && p.Status == 409:
		return s.failApply(ctx, q, r, p.Title)
	case errors.As(err, &p) && len(p.Issues) > 0:
		return s.failApply(ctx, q, r, "The package is no longer valid against the current content: "+truncate(p.Issues[0].Message, 300)+" Validate it again to see every problem.")
	case errors.Is(err, errNotApplying):
		return nil
	case err != nil:
		return err
	}
	if s.AfterApply != nil { // tests: a crash after the commit point
		return s.AfterApply()
	}
	return nil
}

var errNotApplying = errors.New("transfers: the transfer is no longer applying")

func (s *Service) failApply(ctx context.Context, q *store.Queries, r row, msg string) error {
	return q.SetTransferStatus(ctx, store.SetTransferStatusParams{Status: Failed, ID: r.ID, Error: sql.NullString{String: msg, Valid: true}})
}

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "..."
	}
	return s
}

func (s *Service) export(ctx context.Context, q *store.Queries, r row, dir string) error {
	var subject struct {
		Type     string   `json:"type"`
		ID       uint64   `json:"id"`
		Sections []string `json:"sections"`
	}
	if err := json.Unmarshal(r.Subject, &subject); err != nil {
		return err
	}
	file := filepath.Join(dir, "export.zip")
	out, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // inside the step's own folder
	if err != nil {
		return err
	}
	sum, _, err := s.pkgs.ExportZip(ctx, out, subject.Type, subject.ID, subject.Sections)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if err := s.blobs.PutFile(ctx, r.Path.String, file); err != nil {
		return err
	}
	st, err := os.Stat(file)
	if err != nil {
		return err
	}
	raw, _ := json.Marshal(sum)
	return q.FinishExport(ctx, store.FinishExportParams{Status: Ready, SizeBytes: sql.NullInt64{Int64: st.Size(), Valid: true}, Report: raw, ID: r.ID})
}

// Prune removes expired transfers (files and rows) and step folders a crash left behind. It is the
// body of `content:prune-transfers` and of the hourly scheduler task.
func (s *Service) Prune(ctx context.Context) (transfers, folders int, err error) {
	q := s.dbq()
	for {
		expired, err := q.ExpiredTransfers(ctx)
		if err != nil || len(expired) == 0 {
			return transfers, folders, err
		}
		for _, e := range expired {
			if e.Path.Valid {
				if err := s.blobs.Remove(ctx, e.Path.String, e.UploadID.String); err != nil {
					return transfers, folders, err
				}
			}
			if err := q.DeleteTransfer(ctx, e.ID); err != nil {
				return transfers, folders, err
			}
			transfers++
		}
	}
}

// PruneFolders removes step folders older than the longest step.
func (s *Service) PruneFolders() (int, error) {
	entries, err := os.ReadDir(s.work)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range entries {
		info, err := e.Info()
		if err == nil && s.now().Sub(info.ModTime()) > staleWork {
			if os.RemoveAll(filepath.Join(s.work, e.Name())) == nil {
				n++
			}
		}
	}
	return n, nil
}
