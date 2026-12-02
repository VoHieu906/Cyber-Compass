package schedule

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"cybercompass/testkit"
)

func TestATaskRunsOncePerPeriodAndAFailureDoesNotStopTheOthers(t *testing.T) {
	var mu sync.Mutex
	clock := time.Date(2026, 12, 1, 10, 59, 50, 0, time.UTC)
	now := func() time.Time { mu.Lock(); defer mu.Unlock(); return clock }
	set := func(c time.Time) { mu.Lock(); clock = c; mu.Unlock() }
	var hourly, minutely int
	ctx, cancel := context.WithCancel(context.Background())
	s := &Scheduler{Tick: time.Millisecond, Now: now, Tasks: []Task{
		{Name: "bad", Every: time.Hour, Run: func(context.Context) error { hourly++; return errors.New("boom") }},
		{Name: "panics", Every: time.Hour, Run: func(context.Context) error { panic("x") }},
		{Name: "minute", Every: time.Minute, Run: func(context.Context) error { minutely++; return nil }},
	}}
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	wait := func() { time.Sleep(40 * time.Millisecond) }
	wait()
	mu.Lock()
	if hourly != 1 || minutely != 1 {
		t.Fatalf("every task runs once at start: %d %d", hourly, minutely)
	}
	mu.Unlock()
	set(time.Date(2026, 12, 1, 11, 0, 5, 0, time.UTC)) // a new hour and a new minute
	wait()
	set(time.Date(2026, 12, 1, 11, 0, 30, 0, time.UTC)) // the same hour and minute
	wait()
	set(time.Date(2026, 12, 1, 11, 1, 1, 0, time.UTC)) // a new minute only
	wait()
	cancel()
	<-done
	mu.Lock()
	defer mu.Unlock()
	if hourly != 2 || minutely != 3 {
		t.Fatalf("hourly %d, minutely %d", hourly, minutely)
	}
}

// A task that hangs is cancelled at its deadline, its lock is released, the timeout is logged and
// the next run goes ahead.
func TestAHangingTaskIsCancelledItsLockReleasedAndTheNextRunProceeds(t *testing.T) {
	db := testkit.NewDB(t)
	var logs bytes.Buffer
	var mu sync.Mutex
	clock := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	set := func(c time.Time) { mu.Lock(); clock = c; mu.Unlock() }
	runs, finished := 0, 0
	task := Task{Name: "hang-" + fmt.Sprint(time.Now().UnixNano()), Every: time.Hour, Timeout: 50 * time.Millisecond, Run: func(ctx context.Context) error {
		mu.Lock()
		runs++
		first := runs == 1
		mu.Unlock()
		if first {
			<-ctx.Done() // hangs until the deadline
			return ctx.Err()
		}
		mu.Lock()
		finished++
		mu.Unlock()
		return nil
	}}
	locker := MySQLLock{DB: db}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Scheduler{Tick: time.Millisecond, Locker: locker, Tasks: []Task{task},
		Logger: slog.New(slog.NewTextHandler(&syncWriter{mu: &mu, w: &logs}, nil)),
		Now:    func() time.Time { mu.Lock(); defer mu.Unlock(); return clock }}
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	time.Sleep(300 * time.Millisecond) // the first run starts and times out
	// The lock is free again: someone else can take it at once.
	release, ok, err := locker.Acquire(context.Background(), task.Name)
	if err != nil || !ok {
		t.Fatalf("the lock was not released: %v %v", ok, err)
	}
	release()
	set(time.Date(2026, 12, 1, 11, 0, 1, 0, time.UTC))
	time.Sleep(300 * time.Millisecond)
	cancel()
	<-done
	mu.Lock()
	defer mu.Unlock()
	if runs != 2 || finished != 1 {
		t.Fatalf("runs %d, finished %d", runs, finished)
	}
	if !strings.Contains(logs.String(), "timed out") {
		t.Fatalf("no timeout logged: %s", logs.String())
	}
}

// While one instance holds a task's lock another skips the run.
func TestAHeldLockMakesAnotherInstanceSkip(t *testing.T) {
	db := testkit.NewDB(t)
	l := MySQLLock{DB: db}
	release, ok, err := l.Acquire(context.Background(), "x-held")
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if _, ok, _ := l.Acquire(context.Background(), "x-held"); ok {
		t.Fatal("a second holder")
	}
	release()
	if release2, ok, _ := l.Acquire(context.Background(), "x-held"); !ok {
		t.Fatal("not free after release")
	} else {
		release2()
	}
}

type syncWriter struct {
	mu *sync.Mutex
	w  *bytes.Buffer
}

func (s *syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}
