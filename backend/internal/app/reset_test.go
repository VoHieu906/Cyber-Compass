package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"cybercompass/internal/platform/mail"
)

var linkInText = regexp.MustCompile(`https?://\S+/reset-password\?\S+`)

// resetLink finds the link of the last email and returns its token and email.
func resetLink(t *testing.T, text string) (token, email string) {
	t.Helper()
	raw := linkInText.FindString(text)
	if raw == "" {
		t.Fatalf("no reset link in:\n%s", text)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query().Get("token"), u.Query().Get("email")
}

func forgot(c *client, email string) int {
	return c.do("POST", "/api/v1/auth/forgot-password", map[string]string{"email": email}).Code
}

func reset(c *client, token, email, pass string) (int, map[string]string) {
	rec := c.do("POST", "/api/v1/auth/reset-password", map[string]string{"token": token, "email": email, "password": pass, "password_confirmation": pass})
	if rec.Code == 422 {
		return rec.Code, issueCodes(c.t, rec)
	}
	return rec.Code, nil
}

func TestForgotPasswordAnswersTheSameForEveryEmailAndQueuesTheMail(t *testing.T) {
	w := newWorld(t, nil)
	email := w.register(newClient(t, w.h), "Forgot")
	c := newClient(t, w.h)

	known := c.do("POST", "/api/v1/auth/forgot-password", map[string]string{"email": " " + strings.ToUpper(email) + " "})
	unknown := c.do("POST", "/api/v1/auth/forgot-password", map[string]string{"email": "nobody@example.test"})
	if known.Code != 202 || unknown.Code != 202 || known.Body.String() != unknown.Body.String() {
		t.Fatalf("known %d %s, unknown %d %s", known.Code, known.Body.String(), unknown.Code, unknown.Body.String())
	}
	if n := len(w.mailer.Sent()); n != 0 {
		t.Fatalf("the request sends nothing itself: %d", n)
	}
	if n := w.count("SELECT COUNT(*) FROM jobs WHERE kind = 'mail.send'"); n != 1 {
		t.Fatalf("one job for the account that exists: %d", n)
	}

	sent := w.drain()
	if len(sent) != 1 || sent[0].To != email || sent[0].Subject != "Reset your password" {
		t.Fatalf("%+v", sent)
	}
	token, linked := resetLink(t, sent[0].Text)
	if linked != email || len(token) != 43 {
		t.Fatalf("link carries %q for %q", token, linked)
	}
	if !strings.HasPrefix(linkInText.FindString(sent[0].Text), "http://localhost:3000/reset-password?") {
		t.Errorf("the link points at the frontend: %s", linkInText.FindString(sent[0].Text))
	}
	// Only the SHA-256 of the token is stored.
	var stored string
	if err := w.db.QueryRow("SELECT token FROM password_reset_tokens WHERE email = ?", email).Scan(&stored); err != nil || len(stored) != 64 || stored == token {
		t.Fatalf("stored %q (%v)", stored, err)
	}
}

func TestTheEmailFollowsTheAccountsLanguage(t *testing.T) {
	w := newWorld(t, nil)
	c := newClient(t, w.h)
	c.lang = "vi"
	email := w.register(c, "Vietnamese")
	forgot(newClient(t, w.h), email)
	sent := w.drain()
	if len(sent) != 1 || sent[0].Subject != "Đặt lại mật khẩu CyberCompass" || !strings.Contains(sent[0].Text, "hết hạn sau 60 phút") {
		t.Fatalf("%+v", sent)
	}
}

func TestOneLinkAMinuteAndANewLinkReplacesTheOld(t *testing.T) {
	w := newWorld(t, nil)
	email := w.register(newClient(t, w.h), "Throttle")
	forgot(newClient(t, w.h), email)
	forgot(newClient(t, w.h), email) // within the minute: silently nothing
	first := w.drain()
	if len(first) != 1 {
		t.Fatalf("a second request within a minute sends nothing: %d", len(first))
	}
	oldToken, _ := resetLink(t, first[0].Text)

	if _, err := w.db.Exec("UPDATE password_reset_tokens SET created_at = NOW() - INTERVAL 2 MINUTE WHERE email = ?", email); err != nil {
		t.Fatal(err)
	}
	forgot(newClient(t, w.h), email)
	all := w.drain()
	if len(all) != 2 {
		t.Fatalf("after a minute a new link is sent: %d", len(all))
	}
	newToken, _ := resetLink(t, all[1].Text)
	if code, issues := reset(newClient(t, w.h), oldToken, email, "brand new pass 1"); code != 422 || issues["email"] != "invalid_reset_token" {
		t.Fatalf("the older link is replaced: %d %v", code, issues)
	}
	if code, _ := reset(newClient(t, w.h), newToken, email, "brand new pass 1"); code != 200 {
		t.Fatalf("the newest link works: %d", code)
	}
}

func TestResetEndsEverySessionAndTheLinkWorksOnce(t *testing.T) {
	w := newWorld(t, nil)
	a := newClient(t, w.h)
	email := w.register(a, "Reset")
	b := newClient(t, w.h)
	b.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": password})
	forgot(newClient(t, w.h), email)
	token, _ := resetLink(t, w.drain()[0].Text)
	c := newClient(t, w.h)

	// Refusals that leave the link usable: a weak password, a mismatch.
	if code, _ := reset(c, token, email, "onlyletters"); code != 422 {
		t.Fatalf("weak: %d", code)
	}
	rec := c.do("POST", "/api/v1/auth/reset-password", map[string]string{"token": token, "email": email, "password": "brand new pass 1", "password_confirmation": "different 1"})
	if rec.Code != 422 || issueCodes(t, rec)["password_confirmation"] != "confirmed" {
		t.Fatalf("mismatch: %d %s", rec.Code, rec.Body.String())
	}
	if a.do("GET", "/api/v1/me", nil).Code != 200 {
		t.Fatal("a refused reset ends nothing")
	}

	if code, _ := reset(c, token, email, "brand new pass 1"); code != 200 {
		t.Fatalf("%d", code)
	}
	// J5: every device is signed out, the reset does not sign anyone in.
	if a.do("GET", "/api/v1/me", nil).Code != 401 || b.do("GET", "/api/v1/me", nil).Code != 401 || c.cookie != nil {
		t.Fatal("every session of the account ended")
	}
	if n := w.count("SELECT COUNT(*) FROM sessions WHERE user_id = (SELECT id FROM users WHERE email = ?)", email); n != 0 {
		t.Fatalf("%d sessions left", n)
	}
	if rec := newClient(t, w.h).do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": password}); rec.Code != 422 {
		t.Fatal("the old password no longer works")
	}
	if rec := newClient(t, w.h).do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": "brand new pass 1"}); rec.Code != 200 {
		t.Fatalf("the new one does: %d", rec.Code)
	}
	// Once only.
	if code, issues := reset(newClient(t, w.h), token, email, "another pass 22"); code != 422 || issues["email"] != "invalid_reset_token" {
		t.Fatalf("a used link: %d %v", code, issues)
	}
}

func TestBadAndExpiredLinksAreAllTheSameAnswer(t *testing.T) {
	w := newWorld(t, nil)
	email := w.register(newClient(t, w.h), "Expired")
	forgot(newClient(t, w.h), email)
	token, _ := resetLink(t, w.drain()[0].Text)
	c := newClient(t, w.h)
	for name, tc := range map[string][2]string{
		"wrong token":   {"not-the-token", email},
		"unknown email": {token, "nobody@example.test"},
		"other account": {token, w.register(newClient(t, w.h), "Other")},
	} {
		if code, issues := reset(c, tc[0], tc[1], "brand new pass 1"); code != 422 || issues["email"] != "invalid_reset_token" {
			t.Errorf("%s: %d %v", name, code, issues)
		}
	}
	if _, err := w.db.Exec("UPDATE password_reset_tokens SET expires_at = NOW() - INTERVAL 1 SECOND WHERE email = ?", email); err != nil {
		t.Fatal(err)
	}
	if code, issues := reset(c, token, email, "brand new pass 1"); code != 422 || issues["email"] != "invalid_reset_token" {
		t.Errorf("expired: %d %v", code, issues)
	}
	if n, err := w.svc.Auth.PruneResets(context.Background()); err != nil || n < 1 {
		t.Errorf("an expired token is pruned: %d %v", n, err)
	}
}

// Owner acceptance for Phase 2b (J5): an admin-triggered password reset revokes all of the user's
// sessions. The test goes through the admin route, which audits (ARCHITECTURE §6.6).
func TestAnAdminTriggeredResetRevokesAllSessions(t *testing.T) {
	w := newWorld(t, nil)
	admin, _ := adminOf(t, w)
	a := newClient(t, w.h)
	email := w.register(a, "AdminReset")
	b := newClient(t, w.h)
	b.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": password})
	var id uint64
	_ = w.db.QueryRow("SELECT id FROM users WHERE email = ?", email).Scan(&id)

	if rec := admin.do("POST", fmt.Sprintf("/api/v1/admin/users/%d/password-reset", id), nil); rec.Code != 202 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	sent := w.drain()
	if len(sent) != 1 {
		t.Fatalf("%d mails", len(sent))
	}
	// Sending the link ends nothing yet; using it ends everything.
	if a.do("GET", "/api/v1/me", nil).Code != 200 {
		t.Fatal("the link alone changes nothing")
	}
	token, _ := resetLink(t, sent[0].Text)
	if code, _ := reset(newClient(t, w.h), token, email, "brand new pass 1"); code != 200 {
		t.Fatalf("%d", code)
	}
	if a.do("GET", "/api/v1/me", nil).Code != 401 || b.do("GET", "/api/v1/me", nil).Code != 401 {
		t.Fatal("every session ended")
	}
	if n := w.count("SELECT COUNT(*) FROM sessions WHERE user_id = ?", id); n != 0 {
		t.Fatalf("%d sessions left", n)
	}

	// A suspended account must be reactivated first.
	if _, err := w.svc.Auth.Suspend(context.Background(), id, "x"); err != nil {
		t.Fatal(err)
	}
	if rec := admin.do("POST", fmt.Sprintf("/api/v1/admin/users/%d/password-reset", id), nil); rec.Code != 422 {
		t.Fatalf("a suspended account gets no link from an admin: %d", rec.Code)
	}
}

func TestForgotAndResetShareThePasswordLimit(t *testing.T) {
	w := newWorld(t, nil)
	c := newClient(t, w.h)
	for i := range 5 {
		if code := forgot(c, "someone@example.test"); code != 202 {
			t.Fatalf("request %d: %d", i+1, code)
		}
	}
	if code := forgot(c, "someone@example.test"); code != 429 {
		t.Fatalf("the sixth: %d", code)
	}
	if code, _ := reset(c, "x", "someone@example.test", "brand new pass 1"); code != 429 {
		t.Fatalf("reset shares the limit: %d", code)
	}
}

type brokenMailer struct{}

func (brokenMailer) Send(context.Context, mail.Message) error { return errors.New("smtp down") }

// A reset email that could not be sent must not leave a usable link in failed_jobs.
func TestAFailedResetMailLeavesNoLinkInFailedJobs(t *testing.T) {
	w := newWorld(t, nil)
	email := w.register(newClient(t, w.h), "Broken")
	if rec := newClient(t, w.h).do("POST", "/api/v1/auth/forgot-password", map[string]string{"email": email}); rec.Code != 202 {
		t.Fatal(rec.Code)
	}
	var queued string
	if err := w.db.QueryRow("SELECT CAST(payload AS CHAR) FROM jobs WHERE kind = 'mail.send'").Scan(&queued); err != nil || !strings.Contains(queued, "reset-password?token=") {
		t.Fatalf("the waiting job carries the link: %v %s", err, queued)
	}
	worker, err := w.app.Worker(brokenMailer{})
	if err != nil {
		t.Fatal(err)
	}
	worker.Backoff = func(int) time.Duration { return 0 }
	for range 5 {
		if _, err := worker.Drain(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	var kept string
	if err := w.db.QueryRow("SELECT CAST(payload AS CHAR) FROM failed_jobs WHERE kind = 'mail.send'").Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(kept, "token=") || strings.Contains(kept, "reset-password") {
		t.Fatalf("failed_jobs keeps the link: %s", kept)
	}
	if !strings.Contains(kept, email) {
		t.Fatalf("an operator still sees who it was for: %s", kept)
	}
	if n := w.count("SELECT COUNT(*) FROM jobs WHERE kind = 'mail.send'"); n != 0 {
		t.Fatalf("the job left the queue: %d", n)
	}
}
