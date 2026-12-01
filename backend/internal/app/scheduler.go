package app

import (
	"context"
	"time"

	"cybercompass/internal/platform/queue"
	"cybercompass/internal/platform/schedule"
)

// Scheduler is the recurring tasks (ARCHITECTURE §6.5): the reminders and the pruning of expired
// rows every hour, the queue metrics line every minute. Run one instance.
func (a *App) Scheduler() (*schedule.Scheduler, error) {
	svc, err := a.Services()
	if err != nil {
		return nil, err
	}
	return &schedule.Scheduler{Logger: a.Logger, Tasks: []schedule.Task{
		{Name: "notifications:send-reminders", Every: time.Hour, Run: func(ctx context.Context) error {
			n, err := svc.Notifications.SendReminders(ctx)
			a.Logger.Info("reminders sent", "count", n)
			return err
		}},
		{Name: "prune", Every: time.Hour, Run: func(ctx context.Context) error {
			sessions, err := svc.Auth.Prune(ctx)
			if err != nil {
				return err
			}
			resets, err := svc.Auth.PruneResets(ctx)
			if err != nil {
				return err
			}
			windows, err := svc.Limits.Window.Prune(ctx)
			a.Logger.Info("pruned", "sessions", sessions, "reset_tokens", resets, "rate_limit_windows", windows)
			return err
		}},
		{Name: "queue-metrics", Every: time.Minute, Run: func(ctx context.Context) error {
			m, err := queue.Metrics(ctx, a.DB)
			if err == nil {
				a.Logger.Info("queue", "pending", m.Pending, "reserved", m.Reserved, "failed", m.Failed, "oldest_pending_seconds", m.OldestPendingSeconds)
			}
			return err
		}},
	}}, nil
}
