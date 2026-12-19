// Package queue is the job queue on the MySQL tables jobs and failed_jobs. A job is typed by a kind with a JSON payload, enqueued in the same transaction as the write
// that causes it (so a job exists if and only if that write committed), claimed with
// FOR UPDATE SKIP LOCKED and a lease, retried with backoff, and moved to failed_jobs when its
// attempts are used up. The worker stops claiming on shutdown and waits for running jobs.
package queue

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// DBTX is a *sql.DB or a *sql.Tx.
type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Defaults for a job.
const (
	DefaultMaxAttempts = 3
	DefaultTimeout     = 60 * time.Second
	leaseMargin        = 30 * time.Second
)

// Enqueue adds a job that runs as soon as a worker is free. Pass the transaction of the write that
// causes the job.
func Enqueue(ctx context.Context, db DBTX, kind string, payload any) error {
	return EnqueueWith(ctx, db, kind, payload, DefaultMaxAttempts)
}

// EnqueueWith is Enqueue with its own number of attempts. One attempt suits a job a crash should
// end (its OnFail hook then tells whoever waits for it) rather than repeat.
func EnqueueWith(ctx context.Context, db DBTX, kind string, payload any, maxAttempts int) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("queue: payload of %s: %w", kind, err)
	}
	_, err = db.ExecContext(ctx,
		"INSERT INTO jobs (kind, payload, attempts, max_attempts, run_at, created_at) VALUES (?, ?, 0, ?, NOW(3), NOW(3))",
		kind, raw, maxAttempts)
	return err
}

// Handler runs a job. A returned error (or a panic) retries it later; ctx ends when the job's
// timeout does, or when the worker gave up waiting at shutdown.
type Handler func(ctx context.Context, payload json.RawMessage) error

// Worker claims and runs jobs.
type Worker struct {
	DB          *sql.DB
	Handlers    map[string]Handler
	Timeouts    map[string]time.Duration // per kind; DefaultTimeout otherwise
	Concurrency int                      // jobs at once (default 4)
	Grace       time.Duration            // how long shutdown waits for running jobs (default 110 s)
	Logger      *slog.Logger
	ID          string // names the lease holder in locked_by
	// Backoff is the wait before attempt n+1 after attempt n failed (default 5 s doubling to 5 min).
	Backoff func(attempt int) time.Duration
	// Redact, per kind, strips what must not outlive the job from a payload that is moved to
	// failed_jobs (a secret that was only good while the job was waiting to be sent).
	Redact map[string]func(json.RawMessage) json.RawMessage
	// OnFail, per kind, runs in the transaction that moves a job to failed_jobs (its attempts are
	// used up, or its worker died during the last one), so that whoever waits for the job learns it
	// will not finish. An error rolls the move back and it is tried again.
	OnFail map[string]func(ctx context.Context, tx *sql.Tx, payload json.RawMessage, reason string) error

	beat atomic.Int64 // unix nanoseconds of the claim loop's last turn
}

// Healthy says whether the worker can be trusted to take jobs: its claim loop turned within
// maxAge (a wedged loop stops the heartbeat) and the database answers.
func (w *Worker) Healthy(ctx context.Context, maxAge time.Duration) error {
	if last := time.Unix(0, w.beat.Load()); w.beat.Load() == 0 || time.Since(last) > maxAge {
		return fmt.Errorf("queue: the claim loop has not turned for %s", time.Since(last).Round(time.Second))
	}
	c, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return w.DB.PingContext(c)
}

// failedPayload is the payload as failed_jobs keeps it.
func (w *Worker) failedPayload(kind string, payload json.RawMessage) []byte {
	if f, ok := w.Redact[kind]; ok {
		return f(payload)
	}
	return payload
}

func (w *Worker) defaults() {
	if w.Concurrency < 1 {
		w.Concurrency = 4
	}
	if w.Grace <= 0 {
		w.Grace = 110 * time.Second
	}
	if w.Logger == nil {
		w.Logger = slog.Default()
	}
	if w.ID == "" {
		host, _ := os.Hostname()
		w.ID = host + ":" + strconv.Itoa(os.Getpid())
	}
	if w.Backoff == nil {
		w.Backoff = func(attempt int) time.Duration {
			d := 5 * time.Second << max(attempt-1, 0)
			return min(d, 5*time.Minute)
		}
	}
}

func (w *Worker) timeout(kind string) time.Duration {
	if d, ok := w.Timeouts[kind]; ok {
		return d
	}
	return DefaultTimeout
}

type job struct {
	id       uint64
	kind     string
	payload  json.RawMessage
	attempts int
	max      int
}

// Run claims and runs jobs until ctx ends. It then stops claiming, waits for the running jobs up
// to Grace, and cancels their contexts (their leases expire and another worker retries them). A job
// that ignores the cancellation is abandoned after abandonAfter.
// Polling backs off from 200 ms to 3 s while the queue is empty.
func (w *Worker) Run(ctx context.Context) error {
	w.defaults()
	// Job contexts outlive ctx: cancelling the worker must not cancel work in progress.
	jobCtx, cancelJobs := context.WithCancel(context.Background())
	defer cancelJobs()

	slots := make(chan struct{}, w.Concurrency)
	var running sync.WaitGroup
	wait := 200 * time.Millisecond
	for ctx.Err() == nil {
		w.beat.Store(time.Now().UnixNano())
		free := w.Concurrency - len(slots)
		var claimed []job
		if free > 0 {
			var err error
			if claimed, err = w.claim(ctx, free); err != nil && ctx.Err() == nil {
				w.Logger.Error("queue: claiming jobs failed", "error", err)
			}
		}
		for _, j := range claimed {
			slots <- struct{}{}
			running.Add(1)
			go func() {
				defer running.Done()
				defer func() { <-slots }()
				w.run(jobCtx, j)
			}()
		}
		if len(claimed) > 0 {
			wait = 200 * time.Millisecond
			continue
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
		wait = min(wait*2, 3*time.Second)
	}

	done := make(chan struct{})
	go func() { running.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(w.Grace):
		w.Logger.Warn("queue: shutdown grace ended, cancelling running jobs", "grace", w.Grace)
		cancelJobs()
		select {
		case <-done:
		case <-time.After(abandonAfter):
			// The job's lease expires and another worker retries it; an old worker must not live on.
			w.Logger.Error("queue: a running job ignored cancellation, abandoning it", "after", abandonAfter)
		}
	}
	return nil
}

// abandonAfter is how long Run waits for cancelled jobs before it returns without them.
var abandonAfter = 5 * time.Second

// Drain claims and runs everything that is due now, once, and waits for it. Tests and one-off
// commands use it; Run is the long-lived loop.
func (w *Worker) Drain(ctx context.Context) (int, error) {
	w.defaults()
	total := 0
	for {
		jobs, err := w.claim(ctx, w.Concurrency)
		if err != nil {
			return total, err
		}
		if len(jobs) == 0 {
			return total, nil
		}
		var wg sync.WaitGroup
		for _, j := range jobs {
			wg.Add(1)
			go func() { defer wg.Done(); w.run(ctx, j) }()
		}
		wg.Wait()
		total += len(jobs)
	}
}

// claim leases up to n due jobs: attempts goes up and locked_until moves past the job's timeout.
func (w *Worker) claim(ctx context.Context, n int) ([]job, error) {
	tx, err := w.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	if err := w.failExhausted(ctx, tx); err != nil {
		return nil, err
	}
	jobs, err := dueJobs(ctx, tx, n)
	if err != nil {
		return nil, err
	}
	for i := range jobs {
		lease := w.timeout(jobs[i].kind) + leaseMargin
		if _, err := tx.ExecContext(ctx,
			"UPDATE jobs SET attempts = attempts + 1, locked_by = ?, locked_until = DATE_ADD(NOW(3), INTERVAL ? MICROSECOND) WHERE id = ?",
			w.ID, lease.Microseconds(), jobs[i].id); err != nil {
			return nil, err
		}
		jobs[i].attempts++
	}
	return jobs, tx.Commit()
}

// run executes one claimed job and records the outcome.
func (w *Worker) run(parent context.Context, j job) {
	err := w.call(parent, j)
	// The outcome is written even when the worker is shutting down.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 10*time.Second)
	defer cancel()
	switch {
	case err == nil:
		if _, err := w.DB.ExecContext(ctx, "DELETE FROM jobs WHERE id = ?", j.id); err != nil {
			w.Logger.Error("queue: finished job not removed", "job", j.id, "kind", j.kind, "error", err)
		}
	case j.attempts >= j.max:
		w.Logger.Error("queue: job failed for good", "job", j.id, "kind", j.kind, "attempts", j.attempts, "error", err)
		if ferr := w.fail(ctx, j, err); ferr != nil {
			w.Logger.Error("queue: could not move the job to failed_jobs", "job", j.id, "error", ferr)
		}
	default:
		w.Logger.Warn("queue: job failed, will retry", "job", j.id, "kind", j.kind, "attempt", j.attempts, "error", err)
		if _, uerr := w.DB.ExecContext(ctx,
			"UPDATE jobs SET run_at = DATE_ADD(NOW(3), INTERVAL ? MICROSECOND), locked_until = NULL, locked_by = NULL, last_error = ? WHERE id = ?",
			w.Backoff(j.attempts).Microseconds(), truncate(err.Error(), 2000), j.id); uerr != nil {
			w.Logger.Error("queue: could not schedule the retry", "job", j.id, "error", uerr)
		}
	}
}

func (w *Worker) call(parent context.Context, j job) (err error) {
	h, ok := w.Handlers[j.kind]
	if !ok {
		return fmt.Errorf("no handler for job kind %q", j.kind)
	}
	ctx, cancel := context.WithTimeout(parent, w.timeout(j.kind))
	defer cancel()
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("job panicked: %v", r)
		}
	}()
	return h(ctx, j.payload)
}

func (w *Worker) fail(ctx context.Context, j job, cause error) error {
	tx, err := w.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO failed_jobs (kind, payload, attempts, error, failed_at) VALUES (?, ?, ?, ?, NOW(3))",
		j.kind, w.failedPayload(j.kind, j.payload), j.attempts, truncate(cause.Error(), 10000)); err != nil {
		return err
	}
	if err := w.onFail(ctx, tx, j, truncate(cause.Error(), 2000)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM jobs WHERE id = ?", j.id); err != nil {
		return err
	}
	return tx.Commit()
}

func (w *Worker) onFail(ctx context.Context, tx *sql.Tx, j job, reason string) error {
	if h, ok := w.OnFail[j.kind]; ok {
		return h(ctx, tx, j.payload, reason)
	}
	return nil
}

// truncate cuts s to at most n bytes on a character boundary (a cut character would be refused by
// MySQL and the job would never be recorded).
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// Stats is what the metrics line reports (Phase 6 prints it).
type Stats struct {
	Pending, Reserved, Failed int
	OldestPendingSeconds      int
}

// Metrics counts the queue.
func Metrics(ctx context.Context, db *sql.DB) (Stats, error) {
	var s Stats
	var oldest sql.NullInt64
	err := db.QueryRowContext(ctx, "SELECT "+
		"COALESCE(SUM(locked_until IS NULL OR locked_until < NOW(3)), 0), "+
		"COALESCE(SUM(locked_until >= NOW(3)), 0), "+
		"MAX(CASE WHEN locked_until IS NULL OR locked_until < NOW(3) THEN TIMESTAMPDIFF(SECOND, run_at, NOW(3)) END) "+
		"FROM jobs WHERE run_at <= NOW(3)").Scan(&s.Pending, &s.Reserved, &oldest)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return s, err
	}
	s.OldestPendingSeconds = int(oldest.Int64)
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM failed_jobs").Scan(&s.Failed); err != nil {
		return s, err
	}
	return s, nil
}

// failExhausted moves to failed_jobs the jobs whose last attempt never reported back: a worker that
// crashed or was killed while running it. Without this a job that kills its worker would be claimed
// again for ever.
func (w *Worker) failExhausted(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx,
		"SELECT id, kind, payload, attempts FROM jobs "+
			"WHERE attempts >= max_attempts AND locked_until IS NOT NULL AND locked_until < NOW(3) "+
			"ORDER BY id LIMIT 50 FOR UPDATE SKIP LOCKED")
	if err != nil {
		return err
	}
	defer rows.Close()
	var stuck []job
	for rows.Next() {
		var j job
		if err := rows.Scan(&j.id, &j.kind, &j.payload, &j.attempts); err != nil {
			return err
		}
		stuck = append(stuck, j)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, j := range stuck {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO failed_jobs (kind, payload, attempts, error, failed_at) VALUES (?, ?, ?, ?, NOW(3))",
			j.kind, w.failedPayload(j.kind, j.payload), j.attempts, "the worker stopped before the last attempt finished"); err != nil {
			return err
		}
		if err := w.onFail(ctx, tx, j, "the worker stopped before the last attempt finished"); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM jobs WHERE id = ?", j.id); err != nil {
			return err
		}
	}
	return nil
}

// dueJobs selects and locks up to n jobs that are due and not leased.
func dueJobs(ctx context.Context, tx *sql.Tx, n int) ([]job, error) {
	rows, err := tx.QueryContext(ctx,
		"SELECT id, kind, payload, attempts, max_attempts FROM jobs "+
			"WHERE run_at <= NOW(3) AND (locked_until IS NULL OR locked_until < NOW(3)) "+
			"ORDER BY id LIMIT ? FOR UPDATE SKIP LOCKED", n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var jobs []job
	for rows.Next() {
		var j job
		if err := rows.Scan(&j.id, &j.kind, &j.payload, &j.attempts, &j.max); err != nil {
			return nil, err
		}
		jobs = append(jobs, j)
	}
	return jobs, rows.Err()
}
