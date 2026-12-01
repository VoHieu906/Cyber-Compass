// Package mail sends email (go-migration-plan B.1, F8 Phase 2b). A Mailer sends one Message: SMTP
// for Mailpit locally, SES v2 in production, a log line for a deployment without mail. Mail is
// always sent from a queued job (the mail.send kind, Handler), never inside a request, so a request
// never waits on a mail server. Renderer builds the messages from embedded templates and the
// embedded en and vi strings.
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"sync"
	"time"

	"cybercompass/internal/platform/config"
)

// Message is one email with a plain text and an HTML body.
type Message struct {
	To, Subject, Text, HTML string
}

// Mailer sends a message.
type Mailer interface {
	Send(ctx context.Context, m Message) error
}

// New builds the Mailer the configuration names.
func New(ctx context.Context, cfg config.Mail, logger *slog.Logger) (Mailer, error) {
	from := mail.Address{Name: cfg.FromName, Address: cfg.FromAddress}
	switch cfg.Mailer {
	case "smtp":
		return &SMTP{Addr: net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)), Username: cfg.Username, Password: cfg.Password, From: from}, nil
	case "ses":
		return NewSES(ctx, cfg.Region, from)
	case "log":
		return &Log{Logger: logger}, nil
	}
	return nil, fmt.Errorf("mail: unknown mailer %q", cfg.Mailer)
}

// Validate refuses a message that could be turned into a header injection or has nothing to send.
func (m Message) Validate() error {
	if a, err := mail.ParseAddress(m.To); err != nil || a.Address != m.To {
		return fmt.Errorf("mail: bad recipient %q (one plain address)", m.To)
	}
	if strings.ContainsAny(m.Subject, "\r\n") {
		return errors.New("mail: the subject has a line break")
	}
	if m.Text == "" && m.HTML == "" {
		return errors.New("mail: no body")
	}
	return nil
}

// SMTP sends through an SMTP server (net/smtp: STARTTLS when the server offers it, PLAIN auth when
// a username is set).
type SMTP struct {
	Addr     string
	Username string
	Password string
	From     mail.Address
}

// Send implements Mailer.
func (s *SMTP) Send(ctx context.Context, m Message) error {
	if err := m.Validate(); err != nil {
		return err
	}
	body, err := build(s.From, m)
	if err != nil {
		return err
	}
	return s.deliver(ctx, body, m.To)
}

// deliver talks SMTP over a connection whose deadline is the job's, so a hung server ends the send
// instead of leaving it running after the job was given up (and retried).
func (s *SMTP) deliver(ctx context.Context, body []byte, to string) error {
	host, _, _ := net.SplitHostPort(s.Addr)
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", s.Addr)
	if err != nil {
		return err
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(60 * time.Second)
	}
	_ = conn.SetDeadline(deadline)
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer func() { _ = c.Close() }()
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	}
	if s.Username != "" {
		if err := c.Auth(smtp.PlainAuth("", s.Username, s.Password, host)); err != nil {
			return err
		}
	}
	if err := c.Mail(s.From.Address); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(body); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// build writes the message: multipart/alternative with UTF-8 quoted-printable-safe base64 bodies.
func build(from mail.Address, m Message) ([]byte, error) {
	var id [12]byte
	_, _ = rand.Read(id[:])
	domain := "cybercompass.local"
	if at := strings.LastIndex(from.Address, "@"); at >= 0 {
		domain = from.Address[at+1:]
	}
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	var out bytes.Buffer
	fmt.Fprintf(&out, "From: %s\r\n", from.String())
	fmt.Fprintf(&out, "To: %s\r\n", m.To)
	fmt.Fprintf(&out, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", m.Subject))
	fmt.Fprintf(&out, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	fmt.Fprintf(&out, "Message-ID: <%s@%s>\r\n", hex.EncodeToString(id[:]), domain)
	fmt.Fprint(&out, "MIME-Version: 1.0\r\n")
	fmt.Fprintf(&out, "Content-Type: multipart/alternative; boundary=%s\r\n\r\n", w.Boundary())
	for _, part := range []struct{ typ, body string }{{"text/plain", m.Text}, {"text/html", m.HTML}} {
		if part.body == "" {
			continue
		}
		p, err := w.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {part.typ + "; charset=utf-8"},
			"Content-Transfer-Encoding": {"base64"},
		})
		if err != nil {
			return nil, err
		}
		if _, err := p.Write(wrap64([]byte(part.body))); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	out.Write(b.Bytes())
	return out.Bytes(), nil
}

// Log writes the message to the log instead of sending it (a deployment without mail).
type Log struct{ Logger *slog.Logger }

// Send implements Mailer.
func (l *Log) Send(_ context.Context, m Message) error {
	if err := m.Validate(); err != nil {
		return err
	}
	l.Logger.Info("mail (not sent: MAIL_MAILER=log)", "to", m.To, "subject", m.Subject)
	return nil
}

// Memory keeps what it was asked to send, for tests.
type Memory struct {
	mu   sync.Mutex
	sent []Message
}

// Send implements Mailer.
func (m *Memory) Send(_ context.Context, msg Message) error {
	if err := msg.Validate(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, msg)
	return nil
}

// Sent is a copy of the messages sent so far.
func (m *Memory) Sent() []Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Message(nil), m.sent...)
}

// wrap64 is base64 in lines of 76 characters, as MIME wants.
func wrap64(data []byte) []byte {
	enc := base64.StdEncoding.EncodeToString(data)
	var b bytes.Buffer
	for len(enc) > 76 {
		b.WriteString(enc[:76] + "\r\n")
		enc = enc[76:]
	}
	b.WriteString(enc + "\r\n")
	return b.Bytes()
}
