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
	t := a.Config.Scheduler
	return &schedule.Scheduler{Logger: a.Logger, Locker: schedule.MySQLLock{DB: a.DB}, Tasks: []schedule.Task{
		{Name: "notifications:send-reminders", Every: time.Hour, Timeout: t.Reminders, Run: func(ctx context.Context) error {
			n, err := svc.Notifications.SendReminders(ctx)
			a.Logger.Info("reminders sent", "count", n)
			return err
		}},
		{Name: "prune", Every: time.Hour, Timeout: t.Prune, Run: func(ctx context.Context) error {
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
		{Name: "content:prune-transfers", Every: time.Hour, Timeout: t.Prune, Run: func(ctx context.Context) error {
			removed, folders, err := a.PruneTransfers(ctx)
			a.Logger.Info("transfers pruned", "transfers", removed, "folders", folders)
			return err
		}},
		{Name: "queue-metrics", Every: time.Minute, Timeout: t.Metrics, Run: func(ctx context.Context) error {
			m, err := queue.Metrics(ctx, a.DB)
			if err == nil {
				a.Logger.Info("queue", "pending", m.Pending, "reserved", m.Reserved, "failed", m.Failed, "oldest_pending_seconds", m.OldestPendingSeconds)
			}
			return err
		}},
	}}, nil
}

// PruneTransfers removes expired content transfers (files and rows) and step folders a crash left
// behind (content:prune-transfers; the scheduler runs it hourly).
func (a *App) PruneTransfers(ctx context.Context) (transfers, folders int, err error) {
	svc, err := a.Services()
	if err != nil {
		return 0, 0, err
	}
	if transfers, folders, err = svc.Transfers.Prune(ctx); err != nil {
		return transfers, folders, err
	}
	folders, err = svc.Transfers.PruneFolders()
	return transfers, folders, err
}
