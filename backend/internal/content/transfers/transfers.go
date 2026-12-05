// Package transfers moves content packages in and out of the admin (ARCHITECTURE §6.10, D70): an
// admin uploads a `.ccpkg.json` or `.ccpkg.zip` in parts, the worker validates it into a preview and
// applies it into drafts, and builds zip exports with their images. A transfer belongs to the admin
// who started it. Files live on the transfers disk (storage.Blobs) between steps; each step copies
// its file into a folder of its own and removes the folder when it ends.
package transfers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"cybercompass/internal/content/authoring"
	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/packages"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/queue"
	"cybercompass/internal/platform/storage"
)

// The rules of a transfer (ARCHITECTURE §6.10).
const (
	PartBytes      = 8 << 20 // one upload part (S3 needs at least 5 MB for all but the last)
	TTL            = 7 * 24 * time.Hour
	MaxUploadBytes = packages.MaxBundleBytes
	JobTimeout     = 15 * time.Minute
	DownloadTTL    = 10 * time.Minute
	staleWork      = time.Hour // a step folder older than the longest step was left by a crash

	JobValidate = "transfer.validate"
	JobApply    = "transfer.apply"
	JobExport   = "transfer.export"
)

// The states of a transfer. An import runs uploading, validating, ready, applying, applied; a
// failure at any step is failed. An export runs exporting, ready (or failed).
const (
	Uploading  = "uploading"
	Validating = "validating"
	Ready      = "ready"
	Applying   = "applying"
	Applied    = "applied"
	Exporting  = "exporting"
	Failed     = "failed"
)

// Service runs the transfers.
type Service struct {
	db    *sql.DB
	blobs storage.Blobs
	pkgs  *packages.Service
	audit authoring.Auditor
	log   *slog.Logger
	now   func() time.Time

	// AfterApply, when set, runs after an apply committed and may return an error: tests use it to
	// prove a crash at that point changes nothing. Production leaves it nil.
	AfterApply func() error
	work       string
}

// New builds the service; blobs is the transfers disk.
func New(db *sql.DB, blobs storage.Blobs, pkgs *packages.Service, audit authoring.Auditor, log *slog.Logger) *Service {
	return &Service{db: db, blobs: blobs, pkgs: pkgs, audit: audit, log: log, now: time.Now, work: filepath.Join(os.TempDir(), "cybercompass-transfers")}
}

type row = store.TransferByIDRow

// subjectOf is the transfer's `subject` of an import: the lock versions the preview saw, and the
// options the person chose (no column of its own: the subject already is JSON that the steps rewrite).
type subjectOf struct {
	Locks   map[string]uint32 `json:"locks"`
	Options packages.Options  `json:"options"`
}

func optionsOf(raw json.RawMessage) packages.Options {
	var s subjectOf
	_ = json.Unmarshal(raw, &s)
	return s.Options
}

// View is a transfer as the admin sees it.
type View struct {
	ID        uint64          `json:"id"`
	Direction string          `json:"direction"`
	Status    string          `json:"status"`
	FileName  string          `json:"file_name"`
	SizeBytes *int64          `json:"size_bytes"`
	Report    json.RawMessage `json:"report"`
	Error     *string         `json:"error"`
	ExpiresAt time.Time       `json:"expires_at"`
}

// Started is a new transfer and how to send its parts.
type Started struct {
	View
	Upload Upload `json:"upload"`
}

// Upload tells the client how to send the parts: the presigned URLs of S3, or the API's own part route.
type Upload struct {
	Mode      string `json:"mode"` // s3 or chunked
	PartBytes int    `json:"part_bytes"`
	Parts     []Part `json:"parts"`
}

// Part is one part to send; URL is nil in chunked mode.
type Part struct {
	Number int     `json:"number"`
	URL    *string `json:"url"`
}

// ETag is what an S3 part PUT returned.
type ETag struct {
	Number int
	ETag   string
}

func view(r row) View {
	v := View{ID: r.ID, Direction: r.Direction, Status: r.Status, FileName: r.FileName, ExpiresAt: r.ExpiresAt.UTC(), Report: json.RawMessage("null")}
	if r.SizeBytes.Valid {
		v.SizeBytes = &r.SizeBytes.Int64
	}
	if r.Error.Valid {
		v.Error = &r.Error.String
	}
	if len(r.Report) > 0 {
		v.Report = r.Report
	}
	return v
}

func problem(status int, code, message string) *httpx.Problem {
	return httpx.NewProblem(status).WithCode(code, message)
}

func gone() *httpx.Problem {
	return problem(http.StatusGone, "gone", "This file expired and was removed. Upload or export the package again.")
}

// load finds an admin's own transfer; another admin's is a 404.
func (s *Service) load(ctx context.Context, q *store.Queries, actor, id uint64, lock bool) (row, error) {
	var r row
	var err error
	if lock {
		var l store.LockTransferRow
		l, err = q.LockTransfer(ctx, id)
		r = row(l)
	} else {
		r, err = q.TransferByID(ctx, id)
	}
	if errors.Is(err, sql.ErrNoRows) || (err == nil && r.UserID != actor) {
		return r, httpx.ErrNotFound
	}
	return r, err
}

func (s *Service) tx(ctx context.Context, fn func(q *store.Queries, tx *sql.Tx) error) error {
	return authoring.InTx(ctx, s.db, fn)
}

func (s *Service) expired(r row) bool { return !r.ExpiresAt.After(s.now()) }

// fileThere is the 410 rule: an expired transfer or one whose file is gone cannot be processed.
func (s *Service) fileThere(ctx context.Context, r row) error {
	if s.expired(r) || !r.Path.Valid {
		return gone()
	}
	if _, err := s.blobs.Size(ctx, r.Path.String); errors.Is(err, storage.ErrNotFound) {
		return gone()
	} else if err != nil {
		return err
	}
	return nil
}

// Start begins an upload of one file (`.json` or `.zip`).
func (s *Service) Start(ctx context.Context, actor uint64, fileName string, size int64) (Started, error) {
	name := strings.TrimSpace(path.Base(strings.ReplaceAll(fileName, "\\", "/")))
	var issues []httpx.Issue
	ext := strings.ToLower(path.Ext(name))
	switch {
	case name == "" || name == "." || len([]rune(name)) > 200:
		issues = append(issues, documents.Mismatch("file_name", "file_name", "", "a file name of 1 to 200 characters", documents.Describe(fileName), "lesson.ccpkg.json"))
	case ext != ".json" && ext != ".zip":
		issues = append(issues, documents.Mismatch("file_name", "file_type", "A package is a .ccpkg.json or a .ccpkg.zip file.", "a name ending in .json or .zip", fmt.Sprintf("%q", name), "lesson.ccpkg.json"))
	}
	limit := int64(MaxUploadBytes)
	if ext == ".json" {
		limit = packages.MaxDocumentBytes
	}
	switch {
	case size < 1:
		issues = append(issues, documents.Mismatch("size", "min", "", "the size of the file in bytes, at least 1", fmt.Sprint(size), nil))
	case size > limit:
		issues = append(issues, documents.Mismatch("size", "max_size", "The file is too large.", fmt.Sprintf("at most %d MB for a %s file", limit>>20, strings.TrimPrefix(ext, ".")), fmt.Sprintf("%.1f MB", float64(size)/(1<<20)), nil))
	}
	if len(issues) > 0 {
		return Started{}, httpx.Validation(issues...)
	}
	var out Started
	var key, uploadID string
	err := s.tx(ctx, func(q *store.Queries, _ *sql.Tx) error {
		id, err := q.InsertTransfer(ctx, store.InsertTransferParams{UserID: actor, Direction: "import", Status: Uploading, FileName: name,
			SizeBytes: sql.NullInt64{Int64: size, Valid: true}, Subject: json.RawMessage("null"), ExpiresAt: s.now().Add(TTL)})
		if err != nil {
			return err
		}
		key = fmt.Sprintf("imports/%d/package", id)
		if err := q.SetTransferPath(ctx, store.SetTransferPathParams{Path: sql.NullString{String: key, Valid: true}, ID: uint64(id)}); err != nil { //nolint:gosec // an auto-increment id
			return err
		}
		count := int((size + PartBytes - 1) / PartBytes)
		var urls []string
		if uploadID, urls, err = s.blobs.Start(ctx, key, count); err != nil {
			return err
		}
		if err := q.SetTransferUpload(ctx, store.SetTransferUploadParams{UploadID: sql.NullString{String: uploadID, Valid: uploadID != ""}, Parts: sql.NullInt16{Int16: int16(count), Valid: true}, ID: uint64(id)}); err != nil { //nolint:gosec // at most a few dozen parts
			return err
		}
		r, err := q.TransferByID(ctx, uint64(id)) //nolint:gosec // an auto-increment id
		if err != nil {
			return err
		}
		out = Started{View: view(r), Upload: Upload{Mode: s.blobs.Mode(), PartBytes: PartBytes, Parts: make([]Part, count)}}
		for i := range out.Upload.Parts {
			out.Upload.Parts[i].Number = i + 1
			if urls != nil {
				out.Upload.Parts[i].URL = &urls[i]
			}
		}
		return nil
	})
	if err != nil && key != "" {
		_ = s.blobs.Remove(context.WithoutCancel(ctx), key, uploadID) // an upload nobody can finish
	}
	return out, err
}

// PutPart stores one part of a chunked upload: exactly PartBytes, the last part the rest.
func (s *Service) PutPart(ctx context.Context, actor, id uint64, n int, body io.Reader) error {
	r, err := s.load(ctx, s.dbq(), actor, id, false)
	if err != nil {
		return err
	}
	if s.blobs.Mode() != "chunked" {
		return httpx.ErrNotFound
	}
	if r.Status != Uploading || !r.Parts.Valid || n < 1 || n > int(r.Parts.Int16) {
		return problem(http.StatusConflict, "conflict", "This upload does not take that part.")
	}
	want := int64(PartBytes)
	if n == int(r.Parts.Int16) {
		want = r.SizeBytes.Int64 - int64(n-1)*PartBytes
	}
	data, err := io.ReadAll(io.LimitReader(body, want+1))
	if err != nil {
		return err
	}
	if int64(len(data)) != want {
		return httpx.Validation(documents.Mismatch("part", "part_size", fmt.Sprintf("Part %d has the wrong length.", n), fmt.Sprintf("exactly %d bytes", want), fmt.Sprintf("%d bytes", len(data)), nil))
	}
	return s.blobs.PutPart(ctx, r.Path.String, n, data)
}

func (s *Service) dbq() *store.Queries { return store.New(s.db) }

// Complete joins the parts, checks the size and queues the validation.
func (s *Service) Complete(ctx context.Context, actor, id uint64, etags []ETag) (View, error) {
	var out View
	var bad *httpx.Problem
	err := s.tx(ctx, func(q *store.Queries, tx *sql.Tx) error {
		r, err := s.load(ctx, q, actor, id, true)
		if err != nil {
			return err
		}
		if r.Status != Uploading {
			return problem(http.StatusConflict, "conflict", "This upload is already complete.")
		}
		if s.expired(r) {
			return gone()
		}
		parts := int(r.Parts.Int16)
		list, issue := orderETags(s.blobs.Mode(), parts, etags)
		if issue != nil {
			return httpx.Validation(*issue)
		}
		if err := s.blobs.Complete(ctx, r.Path.String, r.UploadID.String, parts, list); err != nil {
			if errors.Is(err, storage.ErrNotFound) {
				return httpx.Validation(documents.Mismatch("parts", "parts", "A part was not uploaded.", fmt.Sprintf("all %d parts uploaded", parts), err.Error(), nil))
			}
			if errors.Is(err, storage.ErrBadParts) {
				return httpx.Validation(documents.Mismatch("parts", "parts", "The parts could not be put together.",
					"every part uploaded, with the ETag its upload returned; all parts but the last at least 5 MB on S3", err.Error(), nil))
			}
			return err
		}
		got, err := s.blobs.Size(ctx, r.Path.String)
		if err != nil {
			return err
		}
		if got != r.SizeBytes.Int64 {
			_ = s.blobs.Remove(context.WithoutCancel(ctx), r.Path.String, "")
			msg := "The uploaded file does not have the size announced. Upload it again."
			if err := q.SetTransferStatus(ctx, store.SetTransferStatusParams{Status: Failed, Error: sql.NullString{String: msg, Valid: true}, ID: id}); err != nil {
				return err
			}
			bad = httpx.Validation(documents.Mismatch("parts", "size", "The uploaded file does not have the size announced.", fmt.Sprintf("%d bytes", r.SizeBytes.Int64), fmt.Sprintf("%d bytes", got), nil))
			return nil
		}
		if err := q.BeginUploadComplete(ctx, store.BeginUploadCompleteParams{Status: Validating, ID: id}); err != nil {
			return err
		}
		if err := queue.EnqueueWith(ctx, tx, JobValidate, payload{ID: id}, 1); err != nil {
			return err
		}
		r.Status = Validating
		r.Error = sql.NullString{}
		out = view(r)
		return nil
	})
	if err == nil && bad != nil {
		return View{}, bad
	}
	return out, err
}

// orderETags checks an S3 upload's ETags (one per part, numbers 1..parts) and orders them; a chunked upload has none.
func orderETags(mode string, parts int, etags []ETag) ([]string, *httpx.Issue) {
	if mode != "s3" {
		return nil, nil
	}
	list := make([]string, parts)
	for _, e := range etags {
		if e.Number < 1 || e.Number > parts || e.ETag == "" || len(e.ETag) > 200 || list[e.Number-1] != "" {
			is := documents.Mismatch("parts", "parts", "", fmt.Sprintf("each of the %d parts once, as {number, etag} with the ETag header its upload returned", parts), fmt.Sprintf("part number %d with %d characters of ETag (or a part named twice)", e.Number, len(e.ETag)), []any{map[string]any{"number": 1, "etag": "\"9b2cf535f27731c974343645a3985328\""}})
			return nil, &is
		}
		list[e.Number-1] = e.ETag
	}
	for i, e := range list {
		if e == "" {
			is := documents.Mismatch("parts", "parts", "", fmt.Sprintf("an ETag for each of the %d parts", parts), fmt.Sprintf("none for part %d", i+1), nil)
			return nil, &is
		}
	}
	return list, nil
}

// Get is one transfer, for polling.
func (s *Service) Get(ctx context.Context, actor, id uint64) (View, error) {
	r, err := s.load(ctx, s.dbq(), actor, id, false)
	return view(r), err
}

type payload struct {
	ID uint64 `json:"id"`
}

// Validate queues the validation again (after content changed, or a failed apply).
func (s *Service) Validate(ctx context.Context, actor, id uint64, opts *packages.Options) (View, error) {
	var out View
	err := s.tx(ctx, func(q *store.Queries, tx *sql.Tx) error {
		r, err := s.load(ctx, q, actor, id, true)
		if err != nil {
			return err
		}
		if r.Direction != "import" || (r.Status != Ready && r.Status != Failed) {
			return problem(http.StatusConflict, "conflict", "This package cannot be validated now.")
		}
		if err := s.fileThere(ctx, r); err != nil {
			return err
		}
		if opts != nil {
			var sub subjectOf
			_ = json.Unmarshal(r.Subject, &sub)
			sub.Options = *opts
			raw, _ := json.Marshal(sub)
			if err := q.SetTransferSubject(ctx, store.SetTransferSubjectParams{Subject: raw, ID: id}); err != nil {
				return err
			}
		}
		if err := q.SetTransferStatus(ctx, store.SetTransferStatusParams{Status: Validating, ID: id}); err != nil {
			return err
		}
		r.Status, r.Error = Validating, sql.NullString{}
		out = view(r)
		return queue.EnqueueWith(ctx, tx, JobValidate, payload{ID: id}, 1)
	})
	return out, err
}

// Apply queues the import of a previewed package into drafts. Idempotent: while `applying` or once
// `applied` it starts nothing.
func (s *Service) Apply(ctx context.Context, actor, id uint64) (View, error) {
	var out View
	err := s.tx(ctx, func(q *store.Queries, tx *sql.Tx) error {
		r, err := s.load(ctx, q, actor, id, true)
		if err != nil {
			return err
		}
		out = view(r)
		if r.Status == Applying || r.Status == Applied {
			return nil
		}
		if r.Direction != "import" || r.Status != Ready {
			return problem(http.StatusConflict, "conflict", "This package is not ready to apply.")
		}
		var rep struct {
			Valid  bool `json:"valid"`
			Issues []any
		}
		_ = json.Unmarshal(r.Report, &rep)
		if !rep.Valid {
			return httpx.Validation(documents.Mismatch("package", "invalid_package", "The package has problems, so nothing can be applied.", "a package whose check found no issue", fmt.Sprintf("%d issues in the report", len(rep.Issues)), nil))
		}
		if err := s.fileThere(ctx, r); err != nil {
			return err
		}
		if err := q.SetTransferStatus(ctx, store.SetTransferStatusParams{Status: Applying, ID: id}); err != nil {
			return err
		}
		out.Status = Applying
		return queue.EnqueueWith(ctx, tx, JobApply, payload{ID: id}, 1)
	})
	return out, err
}

// Delete removes the file and the row; not while a step runs.
func (s *Service) Delete(ctx context.Context, actor, id uint64) error {
	return s.tx(ctx, func(q *store.Queries, _ *sql.Tx) error {
		r, err := s.load(ctx, q, actor, id, true)
		if err != nil {
			return err
		}
		if r.Status == Validating || r.Status == Applying || r.Status == Exporting {
			return problem(http.StatusConflict, "conflict", "Wait until the package has been processed.")
		}
		if r.Path.Valid {
			up := ""
			if r.Status == Uploading {
				up = r.UploadID.String
			}
			if err := s.blobs.Remove(ctx, r.Path.String, up); err != nil {
				return err
			}
		}
		return q.DeleteTransfer(ctx, id)
	})
}

// StartExport queues a `.ccpkg.zip` of a lesson, post (optionally only some sections) or course.
func (s *Service) StartExport(ctx context.Context, actor uint64, typ string, id uint64, sections []string) (View, error) {
	name, err := s.pkgs.PreflightExport(ctx, typ, id, sections)
	if err != nil {
		return View{}, err
	}
	var out View
	err = s.tx(ctx, func(q *store.Queries, tx *sql.Tx) error {
		subject, _ := json.Marshal(map[string]any{"type": typ, "id": id, "sections": sections})
		tid, err := q.InsertTransfer(ctx, store.InsertTransferParams{UserID: actor, Direction: "export", Status: Exporting, FileName: name, Subject: subject, ExpiresAt: s.now().Add(TTL)})
		if err != nil {
			return err
		}
		key := fmt.Sprintf("exports/%d/%s", tid, name)
		if err := q.SetTransferPath(ctx, store.SetTransferPathParams{Path: sql.NullString{String: key, Valid: true}, ID: uint64(tid)}); err != nil { //nolint:gosec // an auto-increment id
			return err
		}
		var count any = "all"
		if sections != nil {
			count = len(sections)
		}
		if err := s.audit.Record(ctx, tx, authoring.Entry{Actor: actor, Action: typ + ".package_exported", SubjectType: typ, SubjectID: id, Changes: map[string]any{"format": "zip", "sections": count}}); err != nil {
			return err
		}
		if err := queue.EnqueueWith(ctx, tx, JobExport, payload{ID: uint64(tid)}, 1); err != nil { //nolint:gosec // an auto-increment id
			return err
		}
		r, err := q.TransferByID(ctx, uint64(tid)) //nolint:gosec // an auto-increment id
		out = view(r)
		return err
	})
	return out, err
}

func (s *Service) readyExport(ctx context.Context, actor, id uint64) (row, error) {
	r, err := s.load(ctx, s.dbq(), actor, id, false)
	if err != nil {
		return r, err
	}
	if r.Direction != "export" || r.Status != Ready {
		return r, problem(http.StatusConflict, "conflict", "This export is not ready.")
	}
	return r, s.fileThere(ctx, r)
}

// LocalDownloadPath is the API's own route to an export on a local transfers disk.
func LocalDownloadPath(id uint64) string {
	return fmt.Sprintf("/api/v1/admin/content/transfers/%d/file", id)
}

// DownloadURL is where an admin fetches a finished export: a presigned S3 link valid for ten
// minutes, or the API's own file route.
func (s *Service) DownloadURL(ctx context.Context, actor, id uint64) (string, error) {
	r, err := s.readyExport(ctx, actor, id)
	if err != nil {
		return "", err
	}
	url, ok, err := s.blobs.DownloadURL(ctx, r.Path.String, r.FileName, DownloadTTL)
	if err != nil {
		return "", err
	}
	if !ok {
		return LocalDownloadPath(id), nil
	}
	return url, nil
}

// File opens an export on a local transfers disk (S3 serves presigned links instead).
func (s *Service) File(ctx context.Context, actor, id uint64) (io.ReadCloser, string, int64, error) {
	r, err := s.readyExport(ctx, actor, id)
	if err != nil {
		return nil, "", 0, err
	}
	if s.blobs.Mode() != "chunked" {
		return nil, "", 0, httpx.ErrNotFound
	}
	f, err := s.blobs.Open(ctx, r.Path.String)
	return f, r.FileName, r.SizeBytes.Int64, err
}
