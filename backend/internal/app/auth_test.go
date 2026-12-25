package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"cybercompass/internal/auth"
	"cybercompass/internal/platform/config"
	"cybercompass/internal/platform/mail"
	"cybercompass/testkit"
)

func TestMain(m *testing.M) {
	auth.BcryptCost = bcrypt.MinCost // tests hash many passwords
	m.Run()
}

const password = "correct horse 9"

var ipCounter atomic.Uint32

// client is a browser-like caller: it keeps the session cookie and sends from its own address, so
// the per-address limits of one test never touch another's.
type client struct {
	t      *testing.T
	h      http.Handler
	ip     string
	cookie *http.Cookie
	lang   string
}

func newClient(t *testing.T, h http.Handler) *client {
	n := ipCounter.Add(1)
	return &client{t: t, h: h, ip: fmt.Sprintf("10.%d.%d.%d", n>>16&255, n>>8&255, n&255)}
}

func (c *client) do(method, path string, body any) *httptest.ResponseRecorder {
	c.t.Helper()
	var r io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		r = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, "http://localhost:8000"+path, r)
	req.RemoteAddr = c.ip + ":4000"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.lang != "" {
		req.Header.Set("Accept-Language", c.lang)
	}
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == "cc_session" {
			if ck.MaxAge < 0 || ck.Value == "" {
				c.cookie = nil
			} else {
				c.cookie = ck
			}
		}
	}
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("%v: %s", err, rec.Body.String())
	}
	return v
}

type problem struct {
	Code   string `json:"code"`
	Issues []struct {
		Path   string         `json:"path"`
		Code   string         `json:"code"`
		Params map[string]any `json:"params"`
	} `json:"issues"`
}

func issueCodes(t *testing.T, rec *httptest.ResponseRecorder) map[string]string {
	t.Helper()
	p := decode[problem](t, rec)
	out := map[string]string{}
	for _, i := range p.Issues {
		out[i.Path] = i.Code
	}
	return out
}

type userBody struct {
	Data struct {
		ID    int    `json:"id"`
		Name  string `json:"name"`
		Email string `json:"email"`
		Role  string `json:"role"`
		Prof  struct {
			Locale    string         `json:"locale"`
			Theme     string         `json:"theme"`
			Timezone  *string        `json:"timezone"`
			Compass   bool           `json:"compass_enabled"`
			SyncFolds bool           `json:"sync_outline_folding"`
			Shortcuts map[string]any `json:"shortcuts"`
			Phone     *string        `json:"phone"`
			Birth     *string        `json:"date_of_birth"`
			Edu       *string        `json:"education_level"`
		} `json:"profile"`
		Goal *struct {
			Career *struct{ Slug, Title string } `json:"career"`
			Level  *string                       `json:"self_level"`
			Minute *int                          `json:"weekly_minutes"`
			Domain []string                      `json:"domains"`
		} `json:"learning_goal"`
	} `json:"data"`
}

type world struct {
	t      *testing.T
	db     *sql.DB
	h      http.Handler
	svc    *Services
	app    *App
	mailer *mail.Memory
}

// drain runs the queue as the worker would and returns the mail it sent.
func (w *world) drain() []mail.Message {
	w.t.Helper()
	worker, err := w.app.Worker(w.mailer)
	if err != nil {
		w.t.Fatal(err)
	}
	if _, err := worker.Drain(context.Background()); err != nil {
		w.t.Fatal(err)
	}
	return w.mailer.Sent()
}

func newWorld(t *testing.T, env map[string]string) *world {
	t.Helper()
	return newWorldOn(t, env, testkit.NewDB(t))
}

// newWorldOn is a world over the given database (the content tests use one with the curriculum).
func newWorldOn(t *testing.T, env map[string]string, db *sql.DB) *world {
	t.Helper()
	vars := map[string]string{"APP_ENV": "testing", "CORS_ALLOWED_ORIGINS": "http://localhost:3000"}
	for k, v := range env {
		vars[k] = v
	}
	cfg, err := config.Load(func(k string) string { return vars[k] })
	if err != nil {
		t.Fatal(err)
	}
	a := &App{Config: cfg, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), DB: db}
	h, err := a.Router()
	if err != nil {
		t.Fatal(err)
	}
	svc, err := a.Services()
	if err != nil {
		t.Fatal(err)
	}
	return &world{t: t, db: a.DB, h: h, svc: svc, app: a, mailer: &mail.Memory{}}
}

var emailCounter atomic.Uint32

func (w *world) register(c *client, name string) (email string) {
	w.t.Helper()
	email = fmt.Sprintf("learner%d@example.test", emailCounter.Add(1))
	rec := c.do("POST", "/api/v1/auth/register", map[string]string{
		"name": name, "email": email, "password": password, "password_confirmation": password,
	})
	if rec.Code != http.StatusCreated {
		w.t.Fatalf("register: %d %s", rec.Code, rec.Body.String())
	}
	return email
}

func (w *world) count(query string, args ...any) int {
	w.t.Helper()
	var n int
	if err := w.db.QueryRow(query, args...).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

func TestRegisterSignsInAndStoresOnlyTheTokenHash(t *testing.T) {
	w := newWorld(t, nil)
	c := newClient(t, w.h)
	c.lang = "vi-VN,vi;q=0.9,en;q=0.8"
	rec := c.do("POST", "/api/v1/auth/register", map[string]string{
		"name": "  Linh Tran ", "email": " Linh@Example.TEST ", "password": password, "password_confirmation": password,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	u := decode[userBody](t, rec).Data
	if u.Name != "Linh Tran" || u.Email != "linh@example.test" || u.Role != "learner" || u.Prof.Locale != "vi" || u.Prof.Theme != "system" || !u.Prof.Compass {
		t.Fatalf("got %+v", u)
	}

	set := rec.Result().Header.Get("Set-Cookie")
	for _, want := range []string{"cc_session=", "HttpOnly", "SameSite=Lax", "Path=/"} {
		if !strings.Contains(set, want) {
			t.Errorf("cookie %q lacks %s", set, want)
		}
	}
	if strings.Contains(set, "Max-Age") || strings.Contains(set, "Expires") {
		t.Errorf("a session without remember ends with the browser: %q", set)
	}

	// The database holds the SHA-256 of the token, never the token.
	var id string
	if err := w.db.QueryRow("SELECT id FROM sessions WHERE user_id = ?", u.ID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if len(id) != 64 || id == c.cookie.Value {
		t.Fatalf("stored id %q must be a 64 character hash of the token", id)
	}

	if me := c.do("GET", "/api/v1/me", nil); me.Code != 200 || decode[userBody](t, me).Data.Email != "linh@example.test" {
		t.Fatalf("me: %d %s", me.Code, me.Body.String())
	}
	anonymous := newClient(t, w.h).do("GET", "/api/v1/me", nil)
	if anonymous.Code != 401 || problemCode(t, anonymous) != "unauthenticated" {
		t.Fatalf("anonymous /me: %d", anonymous.Code)
	}
}

func TestRegisterValidation(t *testing.T) {
	w := newWorld(t, nil)
	c := newClient(t, w.h)
	email := w.register(c, "First")

	for name, tc := range map[string]struct {
		body map[string]string
		want map[string]string
	}{
		"taken email (case folded)": {map[string]string{"name": "N", "email": strings.ToUpper(email), "password": password, "password_confirmation": password}, map[string]string{"email": "taken"}},
		"bad email":                 {map[string]string{"name": "N", "email": "not-an-email", "password": password, "password_confirmation": password}, map[string]string{"email": "format"}},
		"no number":                 {map[string]string{"name": "N", "email": "a1@example.test", "password": "onlyletters", "password_confirmation": "onlyletters"}, map[string]string{"password": "password_number"}},
		"no letter":                 {map[string]string{"name": "N", "email": "a2@example.test", "password": "12345678", "password_confirmation": "12345678"}, map[string]string{"password": "password_letter"}},
		"too short":                 {map[string]string{"name": "N", "email": "a3@example.test", "password": "a1", "password_confirmation": "a1"}, map[string]string{"password": "min_length"}},
		"mismatch":                  {map[string]string{"name": "N", "email": "a4@example.test", "password": password, "password_confirmation": password + "x"}, map[string]string{"password_confirmation": "confirmed"}},
		"blank name":                {map[string]string{"name": "   ", "email": "a5@example.test", "password": password, "password_confirmation": password}, map[string]string{"name": "min_length"}},
		"more than 72 bytes":        {map[string]string{"name": "N", "email": "a6@example.test", "password": strings.Repeat("a1", 40), "password_confirmation": strings.Repeat("a1", 40)}, map[string]string{"password": "max_bytes"}},
		"missing field":             {map[string]string{"name": "N", "email": "a7@example.test"}, map[string]string{"password": "required", "password_confirmation": "required"}},
	} {
		rec := newClient(t, w.h).do("POST", "/api/v1/auth/register", tc.body)
		if rec.Code != 422 {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
			continue
		}
		got := issueCodes(t, rec)
		for path, code := range tc.want {
			if got[path] != code {
				t.Errorf("%s: issue %s is %q, want %q (all: %v)", name, path, got[path], code, got)
			}
		}
	}
}

func TestLoginCredentialsLockoutAndSuspension(t *testing.T) {
	w := newWorld(t, nil)
	email := w.register(newClient(t, w.h), "Login")
	ip := newClient(t, w.h)

	bad := ip.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": "wrong password 1"})
	unknown := ip.do("POST", "/api/v1/auth/login", map[string]any{"email": "nobody@example.test", "password": "wrong password 1"})
	if bad.Code != 422 || unknown.Code != 422 || issueCodes(t, bad)["email"] != "invalid_credentials" || issueCodes(t, unknown)["email"] != "invalid_credentials" {
		t.Fatalf("wrong credentials must look the same for a known and an unknown email: %d %d", bad.Code, unknown.Code)
	}

	// Five failures for this email and address lock the pair, even for the right password.
	for range 4 {
		ip.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": "wrong password 1"})
	}
	locked := ip.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": password})
	if locked.Code != 429 || issueCodes(t, locked)["email"] != "throttled" || locked.Header().Get("Retry-After") == "" {
		t.Fatalf("lockout: %d %s", locked.Code, locked.Body.String())
	}
	// Another address, or another account, is not locked.
	if rec := newClient(t, w.h).do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": password}); rec.Code != 200 {
		t.Fatalf("another address: %d", rec.Code)
	}

	// Lockout is in MySQL (J4): a second server over the same database sees it.
	second := newWorld(t, nil)
	if rec := (&client{t: t, h: second.h, ip: ip.ip}).do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": password}); rec.Code != 429 {
		t.Fatalf("a second instance must honour the lockout: %d", rec.Code)
	}

	// A success clears the failures.
	fresh := newClient(t, w.h)
	fresh.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": "wrong password 1"})
	if rec := fresh.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": password}); rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	var key int
	if err := w.db.QueryRow("SELECT COUNT(*) FROM rate_limits WHERE `key` LIKE ?", "login:%|"+fresh.ip).Scan(&key); err != nil || key != 0 {
		t.Fatalf("a successful login clears its failures (%d, %v)", key, err)
	}

	// A suspended account is told so only with the right password.
	if _, err := w.db.Exec("UPDATE users SET suspended_at = NOW() WHERE email = ?", email); err != nil {
		t.Fatal(err)
	}
	other := newClient(t, w.h)
	if rec := other.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": "wrong password 1"}); issueCodes(t, rec)["email"] != "invalid_credentials" {
		t.Fatalf("a wrong password reveals nothing: %s", rec.Body.String())
	}
	rec := other.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": password})
	if rec.Code != 422 || issueCodes(t, rec)["email"] != "suspended" || other.cookie != nil {
		t.Fatalf("suspended: %d %s", rec.Code, rec.Body.String())
	}
}

func TestRememberMakesAPersistentCookie(t *testing.T) {
	w := newWorld(t, nil)
	email := w.register(newClient(t, w.h), "Remember")
	c := newClient(t, w.h)
	rec := c.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": password, "remember": true})
	if rec.Code != 200 || c.cookie.MaxAge < 29*24*3600 {
		t.Fatalf("remember: %d, max-age %d", rec.Code, c.cookie.MaxAge)
	}
	if n := w.count("SELECT COUNT(*) FROM sessions s JOIN users u ON u.id = s.user_id WHERE u.email = ? AND s.remember = 1", email); n != 1 {
		t.Fatalf("%d remembered sessions", n)
	}
}

func TestLogoutEndsOnlyThisSession(t *testing.T) {
	w := newWorld(t, nil)
	a := newClient(t, w.h)
	email := w.register(a, "Logout")
	b := newClient(t, w.h)
	b.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": password})

	if rec := a.do("POST", "/api/v1/auth/logout", nil); rec.Code != 204 {
		t.Fatalf("%d", rec.Code)
	}
	if a.cookie != nil {
		t.Error("the cookie is cleared")
	}
	if rec := b.do("GET", "/api/v1/me", nil); rec.Code != 200 {
		t.Fatalf("the other session continues: %d", rec.Code)
	}
	// The old token no longer works.
	if rec := (&client{t: t, h: w.h, ip: a.ip, cookie: &http.Cookie{Name: "cc_session", Value: "x"}}).do("GET", "/api/v1/me", nil); rec.Code != 401 {
		t.Fatalf("%d", rec.Code)
	}
}

func TestAnExpiredSessionIsRefusedAndItsCookieCleared(t *testing.T) {
	w := newWorld(t, nil)
	c := newClient(t, w.h)
	email := w.register(c, "Expiry")
	if _, err := w.db.Exec("UPDATE sessions SET expires_at = NOW() - INTERVAL 1 SECOND WHERE user_id = (SELECT id FROM users WHERE email = ?)", email); err != nil {
		t.Fatal(err)
	}
	rec := c.do("GET", "/api/v1/me", nil)
	if rec.Code != 401 || !strings.Contains(rec.Header().Get("Set-Cookie"), "Max-Age=0") {
		t.Fatalf("%d %q", rec.Code, rec.Header().Get("Set-Cookie"))
	}
}

func TestASessionIsPushedForwardAtMostOncePerMinute(t *testing.T) {
	w := newWorld(t, nil)
	c := newClient(t, w.h)
	email := w.register(c, "Sliding")
	own := " user_id = (SELECT id FROM users WHERE email = ?)"
	var first time.Time
	if err := w.db.QueryRow("SELECT expires_at FROM sessions WHERE"+own, email).Scan(&first); err != nil {
		t.Fatal(err)
	}
	c.do("GET", "/api/v1/me", nil) // within the minute: nothing is written
	var again time.Time
	_ = w.db.QueryRow("SELECT expires_at FROM sessions WHERE"+own, email).Scan(&again)
	if !again.Equal(first) {
		t.Errorf("expiry moved within a minute: %v -> %v", first, again)
	}
	if _, err := w.db.Exec("UPDATE sessions SET last_seen_at = NOW() - INTERVAL 2 MINUTE, expires_at = NOW() + INTERVAL 5 MINUTE WHERE"+own, email); err != nil {
		t.Fatal(err)
	}
	c.do("GET", "/api/v1/me", nil)
	if n := w.count("SELECT COUNT(*) FROM sessions WHERE expires_at > NOW() + INTERVAL 100 MINUTE AND"+own, email); n != 1 {
		t.Errorf("a session older than a minute is pushed to a full lifetime (%d)", n)
	}
}

// Owner decision J5: each of these ends every session of the user, with a test for each.
func TestChangingThePasswordEndsEverySession(t *testing.T) {
	w := newWorld(t, nil)
	a := newClient(t, w.h)
	email := w.register(a, "Password")
	b := newClient(t, w.h)
	b.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": password})

	change := func(body map[string]string) *httptest.ResponseRecorder {
		return a.do("PUT", "/api/v1/me/password", body)
	}
	wrong := change(map[string]string{"current_password": "nope nope 1", "password": "new password 1", "password_confirmation": "new password 1"})
	if wrong.Code != 422 || issueCodes(t, wrong)["current_password"] != "current_password" {
		t.Fatalf("%d %s", wrong.Code, wrong.Body.String())
	}
	same := change(map[string]string{"current_password": password, "password": password, "password_confirmation": password})
	if same.Code != 422 || issueCodes(t, same)["password"] != "different" {
		t.Fatalf("%d %s", same.Code, same.Body.String())
	}
	if w.count("SELECT COUNT(*) FROM sessions WHERE user_id = (SELECT id FROM users WHERE email = ?)", email) != 2 {
		t.Fatal("a refused change must end nothing")
	}

	rec := change(map[string]string{"current_password": password, "password": "new password 1", "password_confirmation": "new password 1"})
	if rec.Code != 204 || a.cookie != nil {
		t.Fatalf("%d, cookie cleared: %v", rec.Code, a.cookie == nil)
	}
	if n := w.count("SELECT COUNT(*) FROM sessions WHERE user_id = (SELECT id FROM users WHERE email = ?)", email); n != 0 {
		t.Fatalf("%d sessions left", n)
	}
	if rec := b.do("GET", "/api/v1/me", nil); rec.Code != 401 {
		t.Fatalf("the other device is signed out: %d", rec.Code)
	}
	fresh := newClient(t, w.h)
	if rec := fresh.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": password}); rec.Code != 422 {
		t.Fatal("the old password no longer works")
	}
	if rec := fresh.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": "new password 1"}); rec.Code != 200 {
		t.Fatalf("the new one does: %d", rec.Code)
	}
}

func TestSuspendingEndsEverySession(t *testing.T) {
	w := newWorld(t, nil)
	a := newClient(t, w.h)
	email := w.register(a, "Suspend")
	b := newClient(t, w.h)
	b.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": password})
	var id uint64
	_ = w.db.QueryRow("SELECT id FROM users WHERE email = ?", email).Scan(&id)

	ok, err := w.svc.Auth.Suspend(context.Background(), id, "testing")
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if again, _ := w.svc.Auth.Suspend(context.Background(), id, "testing"); again {
		t.Error("suspending twice is a no-op the caller can see")
	}
	if n := w.count("SELECT COUNT(*) FROM sessions WHERE user_id = ?", id); n != 0 {
		t.Fatalf("%d sessions left", n)
	}
	if a.do("GET", "/api/v1/me", nil).Code != 401 || b.do("GET", "/api/v1/me", nil).Code != 401 {
		t.Fatal("both devices are signed out")
	}
	if rec := newClient(t, w.h).do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": password}); issueCodes(t, rec)["email"] != "suspended" {
		t.Fatalf("%s", rec.Body.String())
	}

	// A session that outlives a suspension made some other way is refused and deleted.
	if ok, err := w.svc.Auth.Reactivate(context.Background(), id); err != nil || !ok {
		t.Fatal(ok, err)
	}
	c := newClient(t, w.h)
	c.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": password})
	if _, err := w.db.Exec("UPDATE users SET suspended_at = NOW() WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	if rec := c.do("GET", "/api/v1/me", nil); rec.Code != 401 {
		t.Fatalf("%d", rec.Code)
	}
	if n := w.count("SELECT COUNT(*) FROM sessions WHERE user_id = ?", id); n != 0 {
		t.Fatal("the session of a suspended user is deleted when it is seen")
	}
}

// The admin-triggered reset ends sessions through RevokeSessions; the reset endpoints themselves
// arrive in Phase 2b, which adds the test through the reset link.
func TestRevokeSessionsEndsEverySession(t *testing.T) {
	w := newWorld(t, nil)
	a := newClient(t, w.h)
	email := w.register(a, "Revoke")
	newClient(t, w.h).do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": password})
	var id uint64
	_ = w.db.QueryRow("SELECT id FROM users WHERE email = ?", email).Scan(&id)
	if err := w.svc.Auth.RevokeSessions(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if n := w.count("SELECT COUNT(*) FROM sessions WHERE user_id = ?", id); n != 0 || a.do("GET", "/api/v1/me", nil).Code != 401 {
		t.Fatalf("%d sessions left", n)
	}
}

func TestMakeAdminLiftsASuspensionAndEndsSessions(t *testing.T) {
	w := newWorld(t, nil)
	a := newClient(t, w.h)
	email := w.register(a, "Promote")
	if _, err := w.db.Exec("UPDATE users SET suspended_at = NOW(), suspension_reason = 'x' WHERE email = ?", email); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := w.app.MakeAdmin(context.Background(), strings.ToUpper(email), &out); err != nil {
		t.Fatal(err)
	}
	var role string
	var suspended bool
	var id uint64
	if err := w.db.QueryRow("SELECT id, role, suspended_at IS NOT NULL FROM users WHERE email = ?", email).Scan(&id, &role, &suspended); err != nil || role != "admin" || suspended {
		t.Fatal(role, suspended, err)
	}
	if a.do("GET", "/api/v1/me", nil).Code != 401 {
		t.Error("the person signs in again as an admin")
	}
	// The entry says what changed: the previous role and that a suspension was lifted.
	rows := auditRows(t, w, "user.promoted_from_cli", id)
	if len(rows) != 1 || rows[0]["changes"] != `{"role": ["learner", "admin"], "suspension_lifted": true}` {
		t.Fatalf("%v", rows)
	}
	if err := w.app.MakeAdmin(context.Background(), email, &out); err != nil || len(auditRows(t, w, "user.promoted_from_cli", id)) != 1 {
		t.Fatal("promoting an active admin changes nothing and records nothing")
	}
	if err := w.app.MakeAdmin(context.Background(), "nobody@example.test", &out); err == nil {
		t.Fatal("an unknown email is an error")
	}
}

func TestCrossOriginLoginIsRefusedAndTheFrontendOriginIsNot(t *testing.T) {
	w := newWorld(t, nil)
	email := w.register(newClient(t, w.h), "Origin")
	login := func(headers map[string]string) int {
		raw, _ := json.Marshal(map[string]any{"email": email, "password": password})
		req := httptest.NewRequest("POST", "http://localhost:8000/api/v1/auth/login", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = newClient(t, w.h).ip + ":4000"
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		w.h.ServeHTTP(rec, req)
		return rec.Code
	}
	if got := login(map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"}); got != 403 {
		t.Errorf("unknown origin: %d", got)
	}
	if got := login(map[string]string{"Origin": "http://localhost:3000", "Sec-Fetch-Site": "same-site"}); got != 200 {
		t.Errorf("frontend origin: %d", got)
	}
	if got := login(nil); got != 200 {
		t.Errorf("server to server: %d", got)
	}
}

func TestThePasswordRouteHasItsOwnStoredLimit(t *testing.T) {
	w := newWorld(t, nil)
	c := newClient(t, w.h)
	w.register(c, "Limits")
	body := map[string]string{"current_password": "nope nope 1", "password": "new password 1", "password_confirmation": "new password 1"}
	for i := range 5 {
		if rec := c.do("PUT", "/api/v1/me/password", body); rec.Code != 422 {
			t.Fatalf("attempt %d: %d", i+1, rec.Code)
		}
	}
	rec := c.do("PUT", "/api/v1/me/password", body)
	if rec.Code != 429 || rec.Header().Get("Retry-After") == "" || problemCode(t, rec) != "too_many_requests" {
		t.Fatalf("%d %q", rec.Code, rec.Header().Get("Retry-After"))
	}
}

func TestRegistrationIsLimitedPerAddress(t *testing.T) {
	w := newWorld(t, nil)
	c := newClient(t, w.h)
	for i := range 10 {
		rec := c.do("POST", "/api/v1/auth/register", map[string]string{"name": "N", "email": fmt.Sprintf("limit%d@example.test", i), "password": password, "password_confirmation": password})
		if rec.Code != 201 {
			t.Fatalf("registration %d: %d %s", i+1, rec.Code, rec.Body.String())
		}
	}
	if rec := c.do("POST", "/api/v1/auth/register", map[string]string{"name": "N", "email": "limit10@example.test", "password": password, "password_confirmation": password}); rec.Code != 429 {
		t.Fatalf("the 11th registration in an hour: %d", rec.Code)
	}
}

func TestTheGeneralLimitAndTheInternalTokenExemption(t *testing.T) {
	w := newWorld(t, map[string]string{"INTERNAL_API_TOKEN": "s3cret-internal"})
	guest := newClient(t, w.h)
	for i := range 120 {
		if rec := guest.do("GET", "/api/v1/health", nil); rec.Code != 200 {
			t.Fatalf("request %d: %d", i+1, rec.Code)
		}
	}
	rec := guest.do("GET", "/api/v1/health", nil)
	if rec.Code != 429 || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("the 121st request in a minute: %d", rec.Code)
	}

	// The Next.js server's public reads carry the internal token and are not limited.
	server := newClient(t, w.h)
	for i := range 130 {
		req := httptest.NewRequest("GET", "http://localhost:8000/api/v1/health", nil)
		req.RemoteAddr = server.ip + ":4000"
		req.Header.Set("X-Internal-Token", "s3cret-internal")
		rec := httptest.NewRecorder()
		w.h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("token request %d: %d", i+1, rec.Code)
		}
	}
	wrong := newClient(t, w.h)
	for range 120 {
		wrong.do("GET", "/api/v1/health", nil)
	}
	req := httptest.NewRequest("GET", "http://localhost:8000/api/v1/health", nil)
	req.RemoteAddr = wrong.ip + ":4000"
	req.Header.Set("X-Internal-Token", "guess")
	out := httptest.NewRecorder()
	w.h.ServeHTTP(out, req)
	if out.Code != 429 {
		t.Fatalf("a wrong token earns no exemption: %d", out.Code)
	}
}

func TestSecurityDeclaredInTheContractIsEnforced(t *testing.T) {
	w := newWorld(t, nil)
	c := newClient(t, w.h)
	for _, route := range [][2]string{
		{"GET", "/api/v1/me"}, {"POST", "/api/v1/auth/logout"}, {"PATCH", "/api/v1/me/profile"},
		{"PATCH", "/api/v1/me/preferences"}, {"PUT", "/api/v1/me/learning-goal"}, {"PUT", "/api/v1/me/password"},
	} {
		// An empty body is invalid too, but access is decided first: 401, never 422.
		if rec := c.do(route[0], route[1], nil); rec.Code != 401 {
			t.Errorf("%s %s without a session: %d", route[0], route[1], rec.Code)
		}
	}
	// Public routes need no session.
	if rec := c.do("POST", "/api/v1/auth/login", map[string]any{"email": "x@example.test", "password": "y"}); rec.Code != 422 {
		t.Errorf("login is public: %d", rec.Code)
	}
}

func TestALongEmailStillFailsAsInvalidCredentialsAndIsLocked(t *testing.T) {
	w := newWorld(t, nil)
	c := newClient(t, w.h)
	long := strings.Repeat("a", 200) + "@example.test"
	for i := range 5 {
		rec := c.do("POST", "/api/v1/auth/login", map[string]any{"email": long, "password": "wrong password 1"})
		if rec.Code != 422 {
			t.Fatalf("attempt %d: %d %s", i+1, rec.Code, rec.Body.String())
		}
	}
	if rec := c.do("POST", "/api/v1/auth/login", map[string]any{"email": long, "password": "wrong password 1"}); rec.Code != 429 {
		t.Fatalf("locked: %d", rec.Code)
	}
}

func TestParallelGuessesCannotSlipUnderTheLockout(t *testing.T) {
	w := newWorld(t, nil)
	email := w.register(newClient(t, w.h), "Parallel")
	c := newClient(t, w.h)
	codes := make(chan int, 20)
	for range 20 {
		go func() {
			codes <- c.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": "wrong password 1"}).Code
		}()
	}
	var invalid int
	for range 20 {
		if <-codes == 422 {
			invalid++
		}
	}
	if invalid != 5 {
		t.Fatalf("%d guesses were compared; the limit is 5", invalid)
	}
}

func TestSeedingResetsSessionsAndSuspensionAndRefusesProduction(t *testing.T) {
	a := accountsApp(t, config.EnvTesting, map[string]string{"DEMO_USER_PASSWORD": "demo password 1"})
	ctx := context.Background()
	if err := a.SeedDemoUsers(ctx, io.Discard); err != nil {
		t.Fatal(err)
	}
	var id uint64
	_ = a.DB.QueryRow("SELECT id FROM users WHERE email = 'demo@cybercompass.test'").Scan(&id)
	if _, err := a.DB.Exec("UPDATE users SET suspended_at = NOW() WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec("INSERT INTO sessions (id, user_id, remember, created_at, last_seen_at, expires_at) VALUES (REPEAT('b', 64), ?, 0, NOW(), NOW(), NOW() + INTERVAL 1 HOUR)", id); err != nil {
		t.Fatal(err)
	}
	if err := a.SeedDemoUsers(ctx, io.Discard); err != nil {
		t.Fatal(err)
	}
	var sessions, suspended int
	_ = a.DB.QueryRow("SELECT COUNT(*) FROM sessions WHERE user_id = ?", id).Scan(&sessions)
	_ = a.DB.QueryRow("SELECT suspended_at IS NOT NULL FROM users WHERE id = ?", id).Scan(&suspended)
	if sessions != 0 || suspended != 0 {
		t.Fatalf("sessions %d, suspended %d", sessions, suspended)
	}
	if err := accountsApp(t, config.EnvProduction, map[string]string{"DEMO_ADMIN_PASSWORD": "x1234567"}).SeedDemoUsers(ctx, io.Discard); err == nil {
		t.Fatal("production must refuse")
	}
}

func loginRec(w *world, remote, email, pass string) *httptest.ResponseRecorder {
	raw, _ := json.Marshal(map[string]any{"email": email, "password": pass})
	req := httptest.NewRequest("POST", "http://localhost:8000/api/v1/auth/login", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = net.JoinHostPort(remote, "4000")
	rec := httptest.NewRecorder()
	w.h.ServeHTTP(rec, req)
	return rec
}

func loginFrom(w *world, remote, xff, email, pass string) int {
	raw, _ := json.Marshal(map[string]any{"email": email, "password": pass})
	req := httptest.NewRequest("POST", "http://localhost:8000/api/v1/auth/login", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = net.JoinHostPort(remote, "4000")
	if xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	}
	rec := httptest.NewRecorder()
	w.h.ServeHTTP(rec, req)
	return rec.Code
}

// Owner fix after the Phase 2a review: the client address decides the login, register and password
// limits, so a header the client controls must never choose it.
func TestRotatingForwardedForCannotBypassTheLockout(t *testing.T) {
	w := newWorld(t, nil) // no trusted proxy: the header is ignored
	email := w.register(newClient(t, w.h), "Rotate")
	peer := newClient(t, w.h).ip
	for i := range 5 {
		if code := loginFrom(w, peer, fmt.Sprintf("198.51.100.%d", i+1), email, "wrong password 1"); code != 422 {
			t.Fatalf("attempt %d: %d", i+1, code)
		}
	}
	if code := loginFrom(w, peer, "198.51.100.99", email, password); code != 429 {
		t.Fatalf("a new forged address must not escape the lockout: %d", code)
	}
}

func TestBehindATrustedProxyTheRightmostUntrustedEntryIsTheClient(t *testing.T) {
	w := newWorld(t, map[string]string{"TRUSTED_PROXIES": "10.200.0.0/16"})
	email := w.register(newClient(t, w.h), "Behind")
	alb := "10.200.0.5"
	// The forged left entry changes every time; the load balancer appended the same real client.
	for i := range 5 {
		if code := loginFrom(w, alb, fmt.Sprintf("1.1.1.%d, 203.0.113.50", i+1), email, "wrong password 1"); code != 422 {
			t.Fatalf("attempt %d: %d", i+1, code)
		}
	}
	if code := loginFrom(w, alb, "9.9.9.9, 203.0.113.50", email, password); code != 429 {
		t.Fatalf("the real client is locked whatever the forged entries: %d", code)
	}
	// Another real client behind the same load balancer is not locked.
	if code := loginFrom(w, alb, "9.9.9.9, 203.0.113.51", email, password); code != 200 {
		t.Fatalf("another client: %d", code)
	}
	// A peer outside the trusted list cannot pick its own address.
	outside := newClient(t, w.h).ip
	for i := range 5 {
		loginFrom(w, outside, fmt.Sprintf("203.0.113.%d", 100+i), email, "wrong password 1")
	}
	if code := loginFrom(w, outside, "203.0.113.200", email, password); code != 429 {
		t.Fatalf("an untrusted peer is judged by its own address: %d", code)
	}
}

// Owner fix after the Phase 2b review: an IPv6 subscriber holds a whole /64, so the lockout keys on it.
func TestRotatingAddressesWithinOneIPv6PrefixCannotEscapeTheLockout(t *testing.T) {
	w := newWorld(t, nil)
	email := w.register(newClient(t, w.h), "Prefix")
	for i := range 5 {
		if code := loginFrom(w, fmt.Sprintf("2001:db8:1:2::%x", i+1), "", email, "wrong password 1"); code != 422 {
			t.Fatalf("attempt %d: %d", i+1, code)
		}
	}
	if code := loginFrom(w, "2001:db8:1:2:aaaa:bbbb:cccc:dddd", "", email, password); code != 429 {
		t.Fatalf("another address in the same /64 is locked too: %d", code)
	}
	if code := loginFrom(w, "2001:db8:1:3::1", "", email, password); code != 200 {
		t.Fatalf("a different /64 is not: %d", code)
	}
}

// The account's own limit holds across addresses and expires with its window.
func TestPerAccountLoginLimitHoldsAcrossAddressesAndExpires(t *testing.T) {
	w := newWorld(t, nil)
	email := w.register(newClient(t, w.h), "Account")
	for i := range maxAccountFailuresForTest {
		if code := loginFrom(w, fmt.Sprintf("10.%d.%d.1", i/200, i%200), "", email, "wrong password 1"); code != 422 {
			t.Fatalf("attempt %d: %d", i+1, code)
		}
	}
	rec := loginRec(w, "10.99.0.1", email, password)
	if rec.Code != 429 {
		t.Fatalf("the account is slowed whatever the address, even for the right password: %d", rec.Code)
	}
	p := decode[problem](t, rec)
	if len(p.Issues) != 1 || p.Issues[0].Code != "account_throttled" || p.Issues[0].Path != "email" || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("its own code, so the app can offer the reset: %+v", p)
	}
	// Another account is not affected.
	other := w.register(newClient(t, w.h), "Bystander")
	if code := loginFrom(w, "10.99.0.2", "", other, password); code != 200 {
		t.Fatalf("another account: %d", code)
	}
	// It is a slowdown, not a lock: it ends with its window.
	if _, err := w.db.Exec("UPDATE rate_limits SET resets_at = NOW() - INTERVAL 1 SECOND WHERE `key` LIKE 'login-account:%'"); err != nil {
		t.Fatal(err)
	}
	if code := loginFrom(w, "10.99.0.3", "", email, password); code != 200 {
		t.Fatalf("after the window: %d", code)
	}
}

const maxAccountFailuresForTest = 30
