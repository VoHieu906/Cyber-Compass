package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"

	"cybercompass/internal/platform/config"
	"cybercompass/testkit"
)

func accountsApp(t *testing.T, env string, vars map[string]string) *App {
	t.Helper()
	cfg, err := config.Load(func(k string) string {
		if k == "APP_ENV" {
			return env
		}
		return vars[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	return &App{Config: cfg, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), DB: testkit.NewDB(t)}
}

func TestE2EUsersCreatesAndPurgesOnlyItsOwnAccounts(t *testing.T) {
	a := accountsApp(t, config.EnvTesting, nil)
	ctx := context.Background()
	var out bytes.Buffer
	if err := a.E2EUsers(ctx, 2, 1, false, &out); err != nil {
		t.Fatal(err)
	}
	var made struct {
		Password string
		Learners []string
		Admins   []string
	}
	if err := json.Unmarshal(out.Bytes(), &made); err != nil || len(made.Learners) != 2 || len(made.Admins) != 1 || len(made.Password) != 20 {
		t.Fatalf("%v %s", err, out.String())
	}
	var role string
	if err := a.DB.QueryRow("SELECT role FROM users WHERE email = ?", made.Admins[0]).Scan(&role); err != nil || role != "admin" {
		t.Fatalf("the admin is an admin: %v %q", err, role)
	}
	// They sign in like any learner, with the printed password.
	w := newWorld(t, nil)
	rec := newClient(t, w.h).do("POST", "/api/v1/auth/login", map[string]any{"email": made.Learners[0], "password": made.Password})
	if rec.Code != 200 {
		t.Fatalf("login: %d %s", rec.Code, rec.Body.String())
	}

	// A real account is never purged.
	if _, err := a.DB.Exec(`INSERT INTO users (name, email, password, role, created_at, updated_at) VALUES ('R', 'real@example.test', 'x', 'learner', NOW(), NOW())`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec("INSERT INTO rate_limits (`key`, hits, resets_at) VALUES ('login:x', 5, NOW() + INTERVAL 1 HOUR)"); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := a.E2EUsers(ctx, 0, 0, true, &out); err != nil || !strings.Contains(out.String(), `"deleted":3`) || !strings.Contains(out.String(), `"rate_limits_cleared"`) {
		t.Fatalf("%v %s", err, out.String())
	}
	var windows int
	_ = a.DB.QueryRow("SELECT COUNT(*) FROM rate_limits").Scan(&windows)
	if windows != 0 {
		t.Fatalf("the purge clears the stored windows: %d", windows)
	}
	var left int
	_ = a.DB.QueryRow("SELECT COUNT(*) FROM users WHERE email = 'real@example.test'").Scan(&left)
	if left != 1 {
		t.Fatal("a real account survived the purge")
	}

	if err := a.E2EUsers(ctx, 21, 0, false, &out); err == nil {
		t.Error("more than 20 accounts is refused")
	}
	if err := accountsApp(t, config.EnvProduction, nil).E2EUsers(ctx, 1, 0, false, &out); err == nil {
		t.Error("e2e users never run in production")
	}
	// The purge, which clears rate limits, is refused too (and clears nothing).
	prod := accountsApp(t, config.EnvProduction, nil)
	if _, err := prod.DB.Exec("INSERT INTO rate_limits (`key`, hits, resets_at) VALUES ('login:y', 5, NOW() + INTERVAL 1 HOUR)"); err != nil {
		t.Fatal(err)
	}
	if err := prod.E2EUsers(ctx, 0, 0, true, &out); err == nil {
		t.Error("the purge is refused in production")
	}
	var kept int
	_ = prod.DB.QueryRow("SELECT COUNT(*) FROM rate_limits").Scan(&kept)
	if kept != 1 {
		t.Errorf("production rate limits are untouched: %d", kept)
	}
}

func TestMakeAdminAndDemoUsers(t *testing.T) {
	a := accountsApp(t, config.EnvTesting, map[string]string{"DEMO_USER_PASSWORD": "demo password 1"})
	ctx := context.Background()
	var out bytes.Buffer
	if err := a.SeedDemoUsers(ctx, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "DEMO_ADMIN_PASSWORD is not set") {
		t.Errorf("an account without a password is skipped: %s", out.String())
	}
	if err := a.SeedDemoUsers(ctx, io.Discard); err != nil {
		t.Fatal("seeding twice is safe:", err)
	}
	var verified bool
	if err := a.DB.QueryRow("SELECT email_verified_at IS NOT NULL FROM users WHERE email = 'demo@cybercompass.test'").Scan(&verified); err != nil || !verified {
		t.Fatal(err, verified)
	}
	var n int
	_ = a.DB.QueryRow("SELECT COUNT(*) FROM users WHERE email = 'admin@cybercompass.test'").Scan(&n)
	if n != 0 {
		t.Fatal("the admin account was skipped")
	}

	out.Reset()
	if err := a.MakeAdmin(ctx, "demo@cybercompass.test", &out); err != nil || !strings.Contains(out.String(), "now an admin") {
		t.Fatalf("%v %s", err, out.String())
	}
	out.Reset()
	if err := a.MakeAdmin(ctx, "demo@cybercompass.test", &out); err != nil || !strings.Contains(out.String(), "already an active admin") {
		t.Fatalf("%v %s", err, out.String())
	}
	if err := a.MakeAdmin(ctx, "nobody@example.test", &out); err == nil || !strings.Contains(err.Error(), "register it first") {
		t.Fatalf("got %v", err)
	}
}

// The per-spec clear leaves the per-email lockout windows alone, so a spec counting failures does not
// lose them to another worker's clear.
func TestClearLimitsKeepsTheEmailLockouts(t *testing.T) {
	a := accountsApp(t, config.EnvTesting, nil)
	for _, k := range []string{"login:203.0.113.5", "register:203.0.113.5", "password:guest|203.0.113.5", "login:abc123|203.0.113.5", "login-account:abc123"} {
		if _, err := a.DB.Exec("INSERT INTO rate_limits (`key`, hits, resets_at) VALUES (?, 5, NOW() + INTERVAL 1 HOUR) ON DUPLICATE KEY UPDATE hits = 5", k); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := a.E2EClearLimits(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	var kept []string
	rows, err := a.DB.Query("SELECT `key` FROM rate_limits ORDER BY `key`")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		_ = rows.Scan(&k)
		kept = append(kept, k)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if strings.Join(kept, ",") != "login-account:abc123,login:abc123|203.0.113.5" {
		t.Fatalf("kept %v", kept)
	}
	_, _ = a.DB.Exec("DELETE FROM rate_limits")
}
