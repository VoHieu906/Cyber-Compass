package queue

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cybercompass/testkit"
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func clean(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, q := range []string{"DELETE FROM jobs", "DELETE FROM failed_jobs"} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}

func count(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func worker(db *sql.DB, handlers map[string]Handler) *Worker {
	return &Worker{DB: db, Handlers: handlers, Logger: quiet(), Backoff: func(int) time.Duration { return 0 }}
}

func TestAJobExistsOnlyIfItsTransactionCommitted(t *testing.T) {
	db := testkit.NewDB(t)
	clean(t, db)
	ctx := context.Background()

	tx, _ := db.Begin()
	if err := Enqueue(ctx, tx, "a", map[string]int{"n": 1}); err != nil {
		t.Fatal(err)
	}
	_ = tx.Rollback()
	if n := count(t, db, "jobs"); n != 0 {
		t.Fatalf("a rolled back write leaves no job: %d", n)
	}

	tx, _ = db.Begin()
	_ = Enqueue(ctx, tx, "a", map[string]int{"n": 2})
	_ = tx.Commit()
	var got struct{ N int }
	w := worker(db, map[string]Handler{"a": func(_ context.Context, p json.RawMessage) error { return json.Unmarshal(p, &got) }})
	if n, err := w.Drain(ctx); err != nil || n != 1 || got.N != 2 {
		t.Fatalf("%d %v %+v", n, err, got)
	}
	if count(t, db, "jobs") != 0 {
		t.Fatal("a finished job is removed")
	}
}

func TestFailuresRetryThenLandInFailedJobs(t *testing.T) {
	db := testkit.NewDB(t)
	clean(t, db)
	ctx := context.Background()
	_ = Enqueue(ctx, db, "boom", nil)
	var calls atomic.Int32
	w := worker(db, map[string]Handler{"boom": func(context.Context, json.RawMessage) error {
		calls.Add(1)
		return errors.New("nope")
	}})
	for range 5 {
		if _, err := w.Drain(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != DefaultMaxAttempts {
		t.Fatalf("%d calls, want %d", calls.Load(), DefaultMaxAttempts)
	}
	var kind, msg string
	var attempts int
	if err := db.QueryRow("SELECT kind, error, attempts FROM failed_jobs").Scan(&kind, &msg, &attempts); err != nil || kind != "boom" || msg != "nope" || attempts != 3 {
		t.Fatal(err, kind, msg, attempts)
	}
	if count(t, db, "jobs") != 0 {
		t.Fatal("a failed job leaves the queue")
	}
}

func TestARetryWaitsForItsBackoff(t *testing.T) {
	db := testkit.NewDB(t)
	clean(t, db)
	ctx := context.Background()
	_ = Enqueue(ctx, db, "boom", nil)
	w := worker(db, map[string]Handler{"boom": func(context.Context, json.RawMessage) error { return errors.New("x") }})
	w.Backoff = func(int) time.Duration { return time.Hour }
	if n, _ := w.Drain(ctx); n != 1 {
		t.Fatal(n)
	}
	if n, _ := w.Drain(ctx); n != 0 {
		t.Fatalf("the retry is an hour away: %d", n)
	}
	var lastError string
	_ = db.QueryRow("SELECT last_error FROM jobs").Scan(&lastError)
	if lastError != "x" {
		t.Fatalf("last_error %q", lastError)
	}
}

func TestEveryJobRunsOnceAcrossWorkers(t *testing.T) {
	db := testkit.NewDB(t)
	clean(t, db)
	ctx := context.Background()
	const jobs = 60
	for i := range jobs {
		_ = Enqueue(ctx, db, "count", map[string]int{"i": i})
	}
	var mu sync.Mutex
	seen := map[int]int{}
	h := map[string]Handler{"count": func(_ context.Context, p json.RawMessage) error {
		var v struct{ I int }
		_ = json.Unmarshal(p, &v)
		mu.Lock()
		seen[v.I]++
		mu.Unlock()
		time.Sleep(5 * time.Millisecond)
		return nil
	}}
	var wg sync.WaitGroup
	for range 3 {
		w := worker(db, h)
		w.Concurrency = 4
		wg.Add(1)
		go func() { defer wg.Done(); _, _ = w.Drain(ctx) }()
	}
	wg.Wait()
	if len(seen) != jobs {
		t.Fatalf("%d of %d jobs ran", len(seen), jobs)
	}
	for i, n := range seen {
		if n != 1 {
			t.Errorf("job %d ran %d times", i, n)
		}
	}
}

func TestALeaseHoldsUntilItExpires(t *testing.T) {
	db := testkit.NewDB(t)
	clean(t, db)
	ctx := context.Background()
	_ = Enqueue(ctx, db, "slow", nil)
	var ran atomic.Int32
	w := worker(db, map[string]Handler{"slow": func(context.Context, json.RawMessage) error { ran.Add(1); return nil }})

	// A job leased by a crashed worker is not taken while its lease holds, and is after.
	if _, err := db.Exec("UPDATE jobs SET locked_until = NOW(3) + INTERVAL 1 HOUR, locked_by = 'crashed'"); err != nil {
		t.Fatal(err)
	}
	if n, _ := w.Drain(ctx); n != 0 {
		t.Fatalf("a live lease is respected: %d", n)
	}
	if _, err := db.Exec("UPDATE jobs SET locked_until = NOW(3) - INTERVAL 1 SECOND"); err != nil {
		t.Fatal(err)
	}
	if n, _ := w.Drain(ctx); n != 1 || ran.Load() != 1 {
		t.Fatalf("an expired lease is retried: %d %d", n, ran.Load())
	}
}

func TestUnknownKindsPanicsAndTimeoutsFailTheJob(t *testing.T) {
	db := testkit.NewDB(t)
	clean(t, db)
	ctx := context.Background()
	_ = Enqueue(ctx, db, "nobody", nil)
	_ = Enqueue(ctx, db, "panic", nil)
	_ = Enqueue(ctx, db, "hang", nil)
	w := worker(db, map[string]Handler{
		"panic": func(context.Context, json.RawMessage) error { panic("kaboom") },
		"hang":  func(ctx context.Context, _ json.RawMessage) error { <-ctx.Done(); return ctx.Err() },
	})
	w.Timeouts = map[string]time.Duration{"hang": 50 * time.Millisecond}
	if _, err := db.Exec("UPDATE jobs SET max_attempts = 1"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query("SELECT kind, error FROM failed_jobs ORDER BY kind")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]string{}
	for rows.Next() {
		var k, e string
		_ = rows.Scan(&k, &e)
		got[k] = e
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got["hang"] != "context deadline exceeded" || got["nobody"] == "" || got["panic"] != "job panicked: kaboom" {
		t.Fatalf("%v", got)
	}
}

func TestShutdownWaitsForRunningJobsThenCancelsThem(t *testing.T) {
	db := testkit.NewDB(t)
	clean(t, db)
	_ = Enqueue(context.Background(), db, "work", nil)

	started, release := make(chan struct{}), make(chan struct{})
	var finished atomic.Bool
	w := worker(db, map[string]Handler{"work": func(context.Context, json.RawMessage) error {
		close(started)
		<-release
		finished.Store(true)
		return nil
	}})
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = w.Run(ctx); close(done) }()
	<-started
	stop() // SIGTERM
	select {
	case <-done:
		t.Fatal("Run returned while a job was still running")
	case <-time.After(300 * time.Millisecond):
	}
	close(release)
	<-done
	if !finished.Load() || count(t, db, "jobs") != 0 {
		t.Fatal("the running job finished and was removed before the worker returned")
	}

	// Past the grace the job is cancelled and the worker returns.
	_ = Enqueue(context.Background(), db, "stuck", nil)
	w2 := worker(db, map[string]Handler{"stuck": func(ctx context.Context, _ json.RawMessage) error { <-ctx.Done(); return ctx.Err() }})
	w2.Grace = 100 * time.Millisecond
	ctx2, stop2 := context.WithCancel(context.Background())
	done2 := make(chan struct{})
	go func() { _ = w2.Run(ctx2); close(done2) }()
	time.Sleep(600 * time.Millisecond)
	stop2()
	select {
	case <-done2:
	case <-time.After(5 * time.Second):
		t.Fatal("the worker did not give up after the grace")
	}
}

// A job that ignores its context must not keep an old worker alive after a rebuild or a deploy:
// past the grace and the abandon wait the worker returns, and the job's lease expires for a retry.
func TestShutdownAbandonsAJobThatIgnoresCancellation(t *testing.T) {
	db := testkit.NewDB(t)
	clean(t, db)
	defer func(d time.Duration) { abandonAfter = d }(abandonAfter)
	abandonAfter = 100 * time.Millisecond
	_ = Enqueue(context.Background(), db, "deaf", nil)

	started, never := make(chan struct{}), make(chan struct{})
	defer close(never)
	w := worker(db, map[string]Handler{"deaf": func(context.Context, json.RawMessage) error {
		close(started)
		<-never
		return nil
	}})
	w.Grace = 100 * time.Millisecond
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = w.Run(ctx); close(done) }()
	<-started
	stop()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the worker waited for ever on a job that ignores cancellation")
	}
}

func TestMetrics(t *testing.T) {
	db := testkit.NewDB(t)
	clean(t, db)
	ctx := context.Background()
	_ = Enqueue(ctx, db, "a", nil)
	_ = Enqueue(ctx, db, "b", nil)
	_, _ = db.Exec("UPDATE jobs SET locked_until = NOW(3) + INTERVAL 1 HOUR WHERE kind = 'b'")
	_, _ = db.Exec("INSERT INTO failed_jobs (kind, payload, attempts, error, failed_at) VALUES ('x', '{}', 3, 'e', NOW(3))")
	s, err := Metrics(ctx, db)
	if err != nil || s.Pending != 1 || s.Reserved != 1 || s.Failed != 1 {
		t.Fatalf("%v %+v", err, s)
	}
}

func TestAJobWhoseWorkerDiedIsFailedNotRetriedForEver(t *testing.T) {
	db := testkit.NewDB(t)
	clean(t, db)
	ctx := context.Background()
	_ = Enqueue(ctx, db, "killer", nil)
	var ran atomic.Int32
	w := worker(db, map[string]Handler{"killer": func(context.Context, json.RawMessage) error { ran.Add(1); return nil }})
	// Three attempts were claimed and the worker died each time: the lease has expired.
	if _, err := db.Exec("UPDATE jobs SET attempts = max_attempts, locked_until = NOW(3) - INTERVAL 1 SECOND"); err != nil {
		t.Fatal(err)
	}
	if n, _ := w.Drain(ctx); n != 0 || ran.Load() != 0 {
		t.Fatalf("an exhausted job is not run again: %d %d", n, ran.Load())
	}
	if count(t, db, "jobs") != 0 || count(t, db, "failed_jobs") != 1 {
		t.Fatalf("jobs %d failed %d", count(t, db, "jobs"), count(t, db, "failed_jobs"))
	}
}

func TestTruncateKeepsCharactersWhole(t *testing.T) {
	s := "aé" // 3 bytes: a, then two for é
	if got := truncate(s, 2); got != "a" {
		t.Fatalf("%q", got)
	}
	if got := truncate(s, 3); got != s {
		t.Fatalf("%q", got)
	}
	if got := truncate("ascii", 3); got != "asc" {
		t.Fatalf("%q", got)
	}
}

func TestHealthFollowsTheClaimLoopAndTheDatabase(t *testing.T) {
	db := testkit.NewDB(t)
	w := &Worker{DB: db, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Handlers: map[string]Handler{}}
	ctx := context.Background()
	if err := w.Healthy(ctx, time.Second); err == nil {
		t.Fatal("a worker whose loop never turned is not healthy")
	}
	runCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { _ = w.Run(runCtx); close(done) }()
	time.Sleep(500 * time.Millisecond)
	if err := w.Healthy(ctx, 5*time.Second); err != nil {
		t.Fatalf("a running worker: %v", err)
	}
	// The loop stops turning (here: the worker is stopped): the heartbeat goes stale.
	stop()
	<-done
	time.Sleep(150 * time.Millisecond)
	if err := w.Healthy(ctx, 100*time.Millisecond); err == nil {
		t.Fatal("a stale heartbeat must fail")
	}
	// The loop is fresh but the database is gone.
	w.beat.Store(time.Now().UnixNano())
	other, err := sql.Open("mysql", "root:nope@tcp(127.0.0.1:1)/none")
	if err != nil {
		t.Fatal(err)
	}
	w.DB = other
	if err := w.Healthy(ctx, time.Minute); err == nil {
		t.Fatal("an unreachable database must fail")
	}
}
