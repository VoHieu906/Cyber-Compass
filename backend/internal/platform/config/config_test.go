package config

import (
	"log/slog"
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestLoadDefaults(t *testing.T) {
	c, err := Load(env(map[string]string{"APP_ENV": "local"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Env != EnvLocal || c.HTTPAddr != ":8080" || c.DB.Port != 3306 || c.LogLevel != slog.LevelInfo {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	if len(c.Origins) != 1 || c.Origins[0] != "http://localhost:3000" {
		t.Fatalf("origins default to FRONTEND_URL, got %v", c.Origins)
	}
}

func TestOriginsAreTrimmed(t *testing.T) {
	c, err := Load(env(map[string]string{"APP_ENV": "local", "CORS_ALLOWED_ORIGINS": " https://app.example.com/ , http://localhost:3000"}))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(c.Origins, "|"); got != "https://app.example.com|http://localhost:3000" {
		t.Fatalf("got %q", got)
	}
}

func TestInvalidValuesAreReported(t *testing.T) {
	_, err := Load(env(map[string]string{
		"APP_ENV":              "dev",
		"DB_PORT":              "three",
		"LOG_LEVEL":            "loud",
		"CORS_ALLOWED_ORIGINS": "app.example.com/path",
	}))
	if err == nil {
		t.Fatal("expected errors")
	}
	for _, want := range []string{"DB_PORT", "LOG_LEVEL"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %s", err, want)
		}
	}
}

func TestValidationErrors(t *testing.T) {
	_, err := Load(env(map[string]string{"APP_ENV": "qa", "CORS_ALLOWED_ORIGINS": "app.example.com"}))
	if err == nil || !strings.Contains(err.Error(), "APP_ENV") || !strings.Contains(err.Error(), "not an origin") {
		t.Fatalf("got %v", err)
	}
}

// An s3 disk names its S3-compatible endpoint: there is no default store behind an empty one. The mailer is
// smtp or log; ses was removed with AWS (D108).
func TestS3DisksNeedAnEndpointAndSESIsGone(t *testing.T) {
	base := map[string]string{"APP_ENV": "local", "UPLOADS_DISK": "s3", "AWS_BUCKET": "u", "TRANSFERS_DISK": "s3", "AWS_TRANSFERS_BUCKET": "t"}
	_, err := Load(env(base))
	if err == nil || !strings.Contains(err.Error(), "UPLOADS_DISK=s3 needs AWS_ENDPOINT") || !strings.Contains(err.Error(), "TRANSFERS_DISK=s3 needs AWS_ENDPOINT") {
		t.Fatalf("got %v", err)
	}
	base["AWS_ENDPOINT"] = "https://storage.googleapis.com"
	if _, err := Load(env(base)); err != nil {
		t.Fatal(err)
	}
	base["MAIL_MAILER"] = "ses"
	if _, err := Load(env(base)); err == nil || !strings.Contains(err.Error(), "MAIL_MAILER must be smtp or log") {
		t.Fatalf("got %v", err)
	}
}

func TestSessionSettings(t *testing.T) {
	c, err := Load(func(k string) string {
		return map[string]string{"APP_ENV": "production", "SESSION_REMEMBER_DAYS": "7", "SESSION_DOMAIN": "example.org"}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.Session.Cookie != "cc_session" || c.Session.Lifetime.Minutes() != 120 || c.Session.RememberDays != 7 || c.Session.Domain != "example.org" || !c.Session.Secure {
		t.Fatalf("got %+v (production defaults to a Secure cookie)", c.Session)
	}
	local, _ := Load(func(string) string { return "" })
	if local.Session.Secure {
		t.Error("a local cookie is not Secure by default (plain http)")
	}
	if _, err := Load(func(k string) string { return map[string]string{"SESSION_LIFETIME": "0"}[k] }); err == nil {
		t.Error("a zero lifetime is refused")
	}
}

func TestTrustedProxies(t *testing.T) {
	c, err := Load(func(k string) string {
		return map[string]string{"APP_ENV": "local", "TRUSTED_PROXIES": "10.0.1.7/16, 192.0.2.5 ,fd00::/8"}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range c.TrustedProxies {
		got = append(got, p.String())
	}
	if want := "10.0.0.0/16 192.0.2.5/32 fd00::/8"; strings.Join(got, " ") != want {
		t.Fatalf("got %v, want %s (masked, a bare address is one host)", got, want)
	}
	if _, err := Load(func(k string) string { return map[string]string{"TRUSTED_PROXIES": "10.0.0.0/33"}[k] }); err == nil {
		t.Error("a bad CIDR is refused")
	}
	if none, _ := Load(func(string) string { return "" }); len(none.TrustedProxies) != 0 {
		t.Error("nothing is trusted by default")
	}
}

// Owner decision (plan J.6): APP_ENV fails safe. No default; an unknown value stops the binary.
func TestAppEnvHasNoDefaultAndOnlyFourValues(t *testing.T) {
	for _, bad := range []string{"", "dev", "Production", "prod", " local"} {
		if _, err := Load(env(map[string]string{"APP_ENV": bad})); err == nil || !strings.Contains(err.Error(), "APP_ENV") {
			t.Errorf("APP_ENV=%q: %v", bad, err)
		}
		if CheckEnv(bad) == nil {
			t.Errorf("CheckEnv(%q) accepted it", bad)
		}
	}
	if _, err := Load(env(nil)); err == nil || !strings.Contains(err.Error(), "APP_ENV is not set") {
		t.Errorf("unset: %v", err)
	}
	for _, good := range []string{"local", "testing", "staging", "production"} {
		if err := CheckEnv(good); err != nil {
			t.Errorf("%s: %v", good, err)
		}
	}
	c, err := Load(env(map[string]string{"APP_ENV": "staging", "SESSION_DOMAIN": "example.org"}))
	if err == nil && !c.IsProduction() {
		t.Error("staging runs with the production rules")
	}
}
