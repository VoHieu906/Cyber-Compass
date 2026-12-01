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
// mail is sent, and in failed_jobs.payload if it never is; a link is only good for an hour, and
// failed_jobs is for an operator to read and clear.
type Job struct {
	To       string         `json:"to"`
	Template string         `json:"template"`
	Locale   string         `json:"locale"`
	Data     map[string]any `json:"data"`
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
