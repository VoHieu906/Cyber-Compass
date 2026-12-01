// Package schedule runs recurring tasks (ARCHITECTURE §6.5, "The scheduler"). A task runs when the
// wall clock enters a new period of its Every (so an hourly task runs at the top of each hour); a
// failure is logged and the task is tried again in its next period. Run exactly one scheduler:
// every task is safe to repeat, but running them twice is wasted work.
package schedule

import (
	"context"
	"log/slog"
	"time"
)

// Task is one recurring job.
type Task struct {
	Name  string
	Every time.Duration
	Run   func(ctx context.Context) error
}

// Scheduler runs tasks until its context ends.
type Scheduler struct {
	Tasks  []Task
	Logger *slog.Logger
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
	if err := t.Run(ctx); err != nil && s.Logger != nil {
		s.Logger.Error("scheduled task failed", "task", t.Name, "error", err)
	}
}
