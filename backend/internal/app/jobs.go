package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"cybercompass/internal/content/transfers"
	"cybercompass/internal/notifications"
	"cybercompass/internal/platform/i18n"
	"cybercompass/internal/platform/mail"
	"cybercompass/internal/platform/queue"
)

// Mailer builds the mailer the configuration names (SMTP, SES or the log).
func (a *App) Mailer(ctx context.Context) (mail.Mailer, error) {
	return mail.New(ctx, a.Config.Mail, a.Logger)
}

// Worker is the queue worker with every job kind registered: the place where kinds meet their
// handlers. Mail, notifications and the content transfers meet their handlers here.
func (a *App) Worker(m mail.Mailer) (*queue.Worker, error) {
	tr, err := i18n.NewTranslator()
	if err != nil {
		return nil, err
	}
	renderer, err := mail.NewRenderer(tr)
	if err != nil {
		return nil, err
	}
	svc, err := a.Services()
	if err != nil {
		return nil, err
	}
	handlers := map[string]queue.Handler{mail.JobKind: mail.Handler(renderer, m), notifications.RecommendJob: svc.Notifications.Recommend}
	timeouts := map[string]time.Duration{mail.JobKind: 60 * time.Second, notifications.RecommendJob: 5 * time.Minute}
	for kind, h := range svc.Transfers.Handlers() { // content package validation, import and zip exports (ARCHITECTURE §6.10)
		handlers[kind], timeouts[kind] = h, transfers.JobTimeout
	}
	onFail := map[string]func(context.Context, *sql.Tx, json.RawMessage, string) error{}
	for _, kind := range []string{transfers.JobValidate, transfers.JobApply, transfers.JobExport} {
		onFail[kind] = svc.Transfers.FailJob
	}
	return &queue.Worker{
		OnFail:   onFail,
		DB:       a.DB,
		Logger:   a.Logger,
		Handlers: handlers,
		Timeouts: timeouts,
		Redact:   map[string]func(json.RawMessage) json.RawMessage{mail.JobKind: mail.Redact},
	}, nil
}
