// Package schedule runs recurring tasks (ARCHITECTURE §6.5, "The scheduler"). A task runs when the
// wall clock enters a new period of its Every (so an hourly task runs at the top of each hour) and
// once at the start; it runs under a deadline and, when a Locker is set, under a named lock so two
// scheduler instances never run the same task at once. A failure or a timeout is logged and the
// task is tried again in its next period.
package schedule

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"
)

// DefaultTimeout is the deadline of a task that sets none.
const DefaultTimeout = 5 * time.Minute

// Task is one recurring job.
type Task struct {
	Name    string
	Every   time.Duration
	Timeout time.Duration // the deadline of one run (DefaultTimeout when zero)
	Run     func(ctx context.Context) error
}

// Locker hands out a named lock without waiting: ok is false when someone else holds it. release
// must be called when the task is over, however it ended.
type Locker interface {
	Acquire(ctx context.Context, name string) (release func(), ok bool, err error)
}

// MySQLLock is a Locker over MySQL's GET_LOCK, held on a connection of its own: it is freed when
// the task releases it, and by MySQL if this process dies.
type MySQLLock struct{ DB *sql.DB }

// Acquire implements Locker.
func (m MySQLLock) Acquire(ctx context.Context, name string) (func(), bool, error) {
	conn, err := m.DB.Conn(ctx)
	if err != nil {
		return nil, false, err
	}
	var got sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?, 0)", "cybercompass:task:"+name).Scan(&got); err != nil || got.Int64 != 1 {
		_ = conn.Close()
		return nil, false, err
	}
	return func() {
		// ctx may be over (a timeout): release with a context of its own, then give the connection back.
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = conn.ExecContext(c, "SELECT RELEASE_LOCK(?)", "cybercompass:task:"+name)
		_ = conn.Close()
	}, true, nil
}

// Scheduler runs tasks until its context ends.
type Scheduler struct {
	Tasks  []Task
	Logger *slog.Logger
	Locker Locker           // optional
	Tick   time.Duration    // how often the clock is looked at (default 15 s)
	Now    func() time.Time // the clock (default time.Now)
}

// Run blocks until ctx ends. Every task runs once at the start, then once per period: a restart in
// the middle of an hour must not skip that hour's reminders (every task is safe to repeat).
func (s *Scheduler) Run(ctx context.Context) {
	tick, now := s.Tick, s.Now
	if tick == 0 {
		tick = 15 * time.Second
	}
	if now == nil {
		now = time.Now
	}
	last := make([]time.Time, len(s.Tasks))
	for i, t := range s.Tasks {
		last[i] = now().Truncate(t.Every).Add(-t.Every)
	}
	timer := time.NewTicker(tick)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		for i, t := range s.Tasks {
			if period := now().Truncate(t.Every); period.After(last[i]) {
				last[i] = period
				s.run(ctx, t)
			}
		}
	}
}

func (s *Scheduler) run(ctx context.Context, t Task) {
	defer func() {
		if r := recover(); r != nil && s.Logger != nil {
			s.Logger.Error("scheduled task panicked", "task", t.Name, "panic", r)
		}
	}()
	if s.Locker != nil {
		release, ok, err := s.Locker.Acquire(ctx, t.Name)
		if err != nil || !ok {
			if err != nil && s.Logger != nil {
				s.Logger.Error("scheduled task lock failed", "task", t.Name, "error", err)
			}
			return // another instance has it, or the database is away: the next period tries again
		}
		defer release()
	}
	timeout := t.Timeout
	if timeout == 0 {
		timeout = DefaultTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	err := t.Run(runCtx)
	if err == nil && errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		err = runCtx.Err()
	}
	if err == nil || s.Logger == nil {
		return
	}
	if errors.Is(err, context.DeadlineExceeded) {
		s.Logger.Error("scheduled task timed out", "task", t.Name, "timeout", timeout.String())
		return
	}
	s.Logger.Error("scheduled task failed", "task", t.Name, "error", err)
}
