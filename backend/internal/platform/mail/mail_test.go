package mail

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/mail"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/sesv2"

	"cybercompass/internal/platform/i18n"
)

func renderer(t *testing.T) *Renderer {
	t.Helper()
	tr, err := i18n.NewTranslator()
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewRenderer(tr)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

const link = "https://app.example.test/reset-password?token=abc_-123&email=a%2Bb%40example.test"

func TestPasswordResetRendersInBothLanguages(t *testing.T) {
	r := renderer(t)
	data := map[string]any{"url": link, "minutes": 60}

	en, err := r.Render("password_reset", "en", "a+b@example.test", data)
	if err != nil {
		t.Fatal(err)
	}
	if en.Subject != "Reset your password" || en.To != "a+b@example.test" {
		t.Fatalf("%+v", en)
	}
	for _, want := range []string{link, "expire in 60 minutes", "Reset password"} {
		if !strings.Contains(en.Text, want) {
			t.Errorf("text lacks %q:\n%s", want, en.Text)
		}
	}
	// In HTML the link is an attribute: the ampersand is escaped, the token is intact.
	if !strings.Contains(en.HTML, `href="https://app.example.test/reset-password?token=abc_-123&amp;email=a%2Bb%40example.test"`) {
		t.Errorf("html link:\n%s", en.HTML)
	}

	vi, err := r.Render("password_reset", "vi", "a@example.test", data)
	if err != nil {
		t.Fatal(err)
	}
	if vi.Subject != "Đặt lại mật khẩu CyberCompass" || !strings.Contains(vi.Text, "hết hạn sau 60 phút") || !strings.Contains(vi.HTML, `lang="vi"`) {
		t.Fatalf("%+v", vi)
	}
	if _, err := r.Render("no_such_email", "en", "a@example.test", nil); err == nil {
		t.Error("an unknown template is an error")
	}
}

func TestDataIsEscapedInHTML(t *testing.T) {
	r := renderer(t)
	msg, err := r.Render("password_reset", "en", "a@example.test", map[string]any{"url": `"><script>alert(1)</script>`, "minutes": 60})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(msg.HTML, "<script>") {
		t.Fatalf("a value reached the HTML unescaped:\n%s", msg.HTML)
	}
}

func TestMessageValidation(t *testing.T) {
	for name, m := range map[string]Message{
		"bad recipient":     {To: "not an address", Subject: "s", Text: "t"},
		"subject injection": {To: "a@example.test", Subject: "hi\r\nBcc: x@example.test", Text: "t"},
		"no body":           {To: "a@example.test", Subject: "s"},
	} {
		if err := m.Validate(); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if err := (Message{To: "a@example.test", Subject: "s", Text: "t"}).Validate(); err != nil {
		t.Error(err)
	}
}

func TestHandlerRendersAndSends(t *testing.T) {
	var sent Memory
	h := Handler(renderer(t), &sent)
	payload, _ := json.Marshal(Job{To: "a@example.test", Template: "password_reset", Locale: "fr", Data: map[string]any{"url": link, "minutes": 60}})
	if err := h(context.Background(), payload); err != nil {
		t.Fatal(err)
	}
	got := sent.Sent()
	if len(got) != 1 || got[0].Subject != "Reset your password" {
		t.Fatalf("an unsupported locale sends English: %+v", got)
	}
	if err := h(context.Background(), json.RawMessage(`{`)); err == nil {
		t.Error("a bad payload fails the job")
	}
}

// fakeSMTP accepts one message and returns what the client sent as DATA.
func fakeSMTP(t *testing.T) (addr string, data <-chan string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	out := make(chan string, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = c.Close() }()
		rd, wr := bufio.NewReader(c), func(s string) { _, _ = io.WriteString(c, s+"\r\n") }
		wr("220 fake ESMTP")
		var body strings.Builder
		inData := false
		for {
			line, err := rd.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if inData {
				if line == "." {
					inData = false
					out <- body.String()
					wr("250 queued")
					continue
				}
				body.WriteString(line + "\n")
				continue
			}
			switch cmd := strings.ToUpper(strings.SplitN(line, " ", 2)[0]); cmd {
			case "EHLO", "HELO":
				wr("250 fake")
			case "MAIL", "RCPT", "RSET", "NOOP":
				wr("250 ok")
			case "DATA":
				inData = true
				wr("354 go")
			case "QUIT":
				wr("221 bye")
				return
			default:
				wr("502 no")
			}
		}
	}()
	return ln.Addr().String(), out
}

func TestSMTPSendsAMultipartUTF8Message(t *testing.T) {
	addr, data := fakeSMTP(t)
	s := &SMTP{Addr: addr, From: mail.Address{Name: "CyberCompass", Address: "no-reply@cybercompass.test"}}
	err := s.Send(context.Background(), Message{To: "linh@example.test", Subject: "Đặt lại mật khẩu", Text: "xin chào Việt Nam", HTML: "<p>xin chào</p>"})
	if err != nil {
		t.Fatal(err)
	}
	raw := <-data
	for _, want := range []string{"From: \"CyberCompass\" <no-reply@cybercompass.test>", "To: linh@example.test", "Subject: =?utf-8?q?", "multipart/alternative", "text/plain; charset=utf-8", "text/html; charset=utf-8", "Message-ID: <"} {
		if !strings.Contains(raw, want) {
			t.Errorf("missing %q in:\n%s", want, raw)
		}
	}
	// The plain part decodes to the text we sent.
	var text string
	parts := strings.Split(raw, "Content-Type: text/plain; charset=utf-8\n\n")
	if len(parts) < 2 {
		t.Fatalf("no base64 part:\n%s", raw)
	}
	enc := strings.Fields(strings.SplitN(parts[1], "--", 2)[0])
	b, err := base64.StdEncoding.DecodeString(strings.Join(enc, ""))
	if err != nil {
		t.Fatal(err)
	}
	text = string(b)
	if text != "xin chào Việt Nam" {
		t.Fatalf("decoded %q", text)
	}
}

// Production SMTP (an external provider on 587, D104) always has a username and password (the
// preflight requires them), and the password is never sent over a connection that did not upgrade
// to TLS: a server that does not offer STARTTLS (or a man in the middle that strips it) gets no AUTH.
func TestSMTPNeverSendsThePasswordWithoutTLS(t *testing.T) {
	// 127.0.0.2 is not "localhost" to net/smtp, which exempts only localhost from the TLS rule.
	ln, err := net.Listen("tcp", "127.0.0.2:0")
	if err != nil {
		t.Skipf("no second loopback address here: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	sawAuth := make(chan bool, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = c.Close() }()
		rd, wr := bufio.NewReader(c), func(s string) { _, _ = io.WriteString(c, s+"\r\n") }
		wr("220 fake ESMTP")
		auth := false
		defer func() { sawAuth <- auth }()
		for {
			line, err := rd.ReadString('\n')
			if err != nil {
				return
			}
			switch strings.ToUpper(strings.SplitN(strings.TrimSpace(line), " ", 2)[0]) {
			case "EHLO", "HELO":
				wr("250-fake")
				wr("250 AUTH PLAIN LOGIN") // AUTH offered, STARTTLS not
			case "AUTH":
				auth = true
				wr("235 ok")
			case "QUIT":
				wr("221 bye")
				return
			default:
				wr("250 ok")
			}
		}
	}()
	s := &SMTP{Addr: ln.Addr().String(), Username: "apikey", Password: "provider-secret", From: mail.Address{Address: "no-reply@example.com"}}
	err = s.Send(context.Background(), Message{To: "a@example.test", Subject: "s", Text: "t"})
	if err == nil || !strings.Contains(err.Error(), "unencrypted") {
		t.Fatalf("the send must stop before AUTH on a plain connection: %v", err)
	}
	_ = ln.Close()
	if <-sawAuth {
		t.Error("the server must never see AUTH (the password) without TLS")
	}
}

func TestSMTPRefusesAnInjectedSubjectBeforeConnecting(t *testing.T) {
	s := &SMTP{Addr: "127.0.0.1:1", From: mail.Address{Address: "a@example.test"}}
	if err := s.Send(context.Background(), Message{To: "a@example.test", Subject: "x\nBcc: y@example.test", Text: "t"}); err == nil || strings.Contains(err.Error(), "connect") {
		t.Fatalf("got %v", err)
	}
}

type fakeSES struct{ in *sesv2.SendEmailInput }

func (f *fakeSES) SendEmail(_ context.Context, in *sesv2.SendEmailInput, _ ...func(*sesv2.Options)) (*sesv2.SendEmailOutput, error) {
	f.in = in
	return &sesv2.SendEmailOutput{}, nil
}

func TestSESRequestShape(t *testing.T) {
	f := &fakeSES{}
	s := &SES{client: f, from: mail.Address{Name: "CyberCompass", Address: "no-reply@example.test"}}
	if err := s.Send(context.Background(), Message{To: "linh@example.test", Subject: "Đặt lại", Text: "t", HTML: "<p>h</p>"}); err != nil {
		t.Fatal(err)
	}
	in := f.in
	if *in.FromEmailAddress != `"CyberCompass" <no-reply@example.test>` || in.Destination.ToAddresses[0] != "linh@example.test" ||
		*in.Content.Simple.Subject.Data != "Đặt lại" || *in.Content.Simple.Subject.Charset != "UTF-8" ||
		*in.Content.Simple.Body.Text.Data != "t" || *in.Content.Simple.Body.Html.Data != "<p>h</p>" {
		t.Fatalf("%+v", in)
	}
	if err := s.Send(context.Background(), Message{To: "bad", Subject: "s", Text: "t"}); err == nil {
		t.Error("SES refuses what SMTP refuses")
	}
}

func TestLogMailerSendsNothing(t *testing.T) {
	l := &Log{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if err := l.Send(context.Background(), Message{To: "a@example.test", Subject: "s", Text: "t"}); err != nil {
		t.Fatal(err)
	}
}

// Every learner notification has an email in both languages: no placeholder is left and no string
// falls back to its key.
func TestEveryNotificationEmailRendersInBothLanguages(t *testing.T) {
	r := renderer(t)
	data := map[string]any{"name": "Linh", "url": "https://app.example.test/dashboard", "lesson": "OSI model", "context": "Networking", "score": "62", "title": "SOC Analyst", "percent": "50", "days": "7"}
	for _, name := range []string{"recommendation", "lesson_completed", "assessment_result", "reminder", "milestone_course", "milestone_roadmap", "milestone_streak"} {
		for _, locale := range []string{"en", "vi"} {
			m, err := r.Render("notification."+name, locale, "a@example.test", data)
			if err != nil {
				t.Fatalf("%s %s: %v", name, locale, err)
			}
			for _, s := range []string{m.Subject, m.Text, m.HTML} {
				if strings.Contains(s, "mail.notification") || strings.Contains(s, "{") {
					t.Errorf("%s %s: %q", name, locale, s)
				}
			}
			if !strings.Contains(m.Text, "Linh") || !strings.Contains(m.Text, "https://app.example.test/dashboard") {
				t.Errorf("%s %s: %s", name, locale, m.Text)
			}
		}
	}
}
