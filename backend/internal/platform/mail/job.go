package mail

import (
	"context"
	"encoding/json"
	"fmt"

	"cybercompass/internal/platform/i18n"
)

// JobKind is the queue kind that sends one email.
const JobKind = "mail.send"

// Job is the payload of a mail.send job: the template and the data it needs, never the rendered
// text (so a retried job renders again). A reset link in the data stays in jobs.payload until the
// mail is sent; if it never is, Redact strips the data as the job moves to failed_jobs.
type Job struct {
	To       string         `json:"to"`
	Template string         `json:"template"`
	Locale   string         `json:"locale"`
	Data     map[string]any `json:"data"`
}

// Redact is the payload as failed_jobs keeps it: who and what, never the data (a reset link in it
// would be a usable token for as long as an operator leaves the row).
func Redact(payload json.RawMessage) json.RawMessage {
	var j Job
	if json.Unmarshal(payload, &j) != nil {
		return json.RawMessage(`{"redacted":true}`)
	}
	j.Data = map[string]any{"redacted": true}
	out, err := json.Marshal(j)
	if err != nil {
		return json.RawMessage(`{"redacted":true}`)
	}
	return out
}

// Handler renders and sends a mail.send job (register it under JobKind in the worker).
func Handler(r *Renderer, m Mailer) func(ctx context.Context, payload json.RawMessage) error {
	return func(ctx context.Context, payload json.RawMessage) error {
		var j Job
		if err := json.Unmarshal(payload, &j); err != nil {
			return fmt.Errorf("mail.send: payload: %w", err)
		}
		if !i18n.Valid(j.Locale) {
			j.Locale = i18n.Supported[0]
		}
		msg, err := r.Render(j.Template, j.Locale, j.To, j.Data)
		if err != nil {
			return err
		}
		return m.Send(ctx, msg)
	}
}
