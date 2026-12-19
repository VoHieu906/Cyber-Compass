package app

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"

	"cybercompass/internal/platform/config"
)

// SECURITY_REVIEW S2: a production configuration is refused for each unsafe setting, and one that
// is safe passes. Nothing here touches a database.

// productionEnv is a safe GCP configuration (D104): mail through an external SMTP provider on 587, files in
// Cloud Storage through its S3-compatible API.
func productionEnv() map[string]string {
	return map[string]string{
		"APP_ENV": "production", "APP_URL": "https://api.example.com",
		"FRONTEND_URL": "https://app.example.com", "CORS_ALLOWED_ORIGINS": "https://app.example.com",
		"TRUSTED_PROXIES": "169.254.0.0/16,35.191.0.0/16,130.211.0.0/22,203.0.113.10/32",
		"LOG_FORMAT":      "json", "LOG_LEVEL": "info",
		"DB_HOST": "db.internal", "DB_PASSWORD": "a-real-secret",
		"UPLOADS_DISK": "s3", "AWS_BUCKET": "uploads", "AWS_URL": "https://media.example.com",
		"AWS_DEFAULT_REGION": "auto", "AWS_ENDPOINT": "https://storage.googleapis.com",
		"TRANSFERS_DISK": "s3", "AWS_TRANSFERS_BUCKET": "transfers",
		"SESSION_DOMAIN": "example.com", "SESSION_SECURE_COOKIE": "true",
		"INTERNAL_API_TOKEN": strings.Repeat("t", 40),
		"MAIL_MAILER":        "smtp", "MAIL_HOST": "smtp.provider.example", "MAIL_PORT": "587",
		"MAIL_USERNAME": "apikey", "MAIL_PASSWORD": "provider-secret", "MAIL_FROM_ADDRESS": "no-reply@example.com",
	}
}

func preflightOf(t *testing.T, env map[string]string) []Finding {
	t.Helper()
	cfg, err := config.Load(func(k string) string { return env[k] })
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	cfg.Version = "1.1.0" // the stamp a release build carries (a test binary is unstamped)
	return Preflight(cfg)
}

// A binary not stamped with a release version from VERSION is refused (deploy.sh passes it).
func TestThePreflightRefusesABuildWithoutAReleaseVersion(t *testing.T) {
	cfg, err := config.Load(func(k string) string { return productionEnv()[k] })
	if err != nil {
		t.Fatal(err)
	}
	for v, ok := range map[string]bool{
		"1.1.0": true, "2.0.0-rc.1": true, "10.20.30+abc1234": true,
		"dev": false, "": false, "unknown": false, "1.1.0-dev+abc1234": false, "1.1.0-dev+abc1234.dirty": false,
		"v1.1.0": false, "1.1": false, "01.1.0": false,
	} {
		cfg.Version = v
		refused := false
		for _, f := range Preflight(cfg) {
			refused = refused || f.Setting == "VERSION"
		}
		if refused == ok {
			t.Errorf("version %q: refused %v", v, refused)
		}
	}
}

func TestASafeProductionConfigurationPassesThePreflight(t *testing.T) {
	if f := preflightOf(t, productionEnv()); len(f) != 0 {
		t.Fatalf("findings: %v", f)
	}
	var out bytes.Buffer
	cfg, _ := config.Load(func(k string) string { return productionEnv()[k] })
	cfg.Version = "1.1.0"
	if err := RunPreflight(cfg, &out); err != nil || !strings.Contains(out.String(), "Preflight passed") {
		t.Errorf("%v %q", err, out.String())
	}
}

func TestEachUnsafeSettingIsFoundByTheNameOfItsVariable(t *testing.T) {
	cases := map[string]map[string]string{
		"APP_URL":               {"APP_URL": "http://api.example.com"},
		"FRONTEND_URL":          {"FRONTEND_URL": "http://app.example.com"},
		"CORS_ALLOWED_ORIGINS":  {"CORS_ALLOWED_ORIGINS": "http://app.example.com"},
		"SESSION_SECURE_COOKIE": {"SESSION_SECURE_COOKIE": "false"},
		"SESSION_DOMAIN":        {"SESSION_DOMAIN": ""},
		"INTERNAL_API_TOKEN":    {"INTERNAL_API_TOKEN": "short"},
		"TRUSTED_PROXIES":       {"TRUSTED_PROXIES": ""},
		"MAIL_MAILER":           {"MAIL_MAILER": "log"},
		"UPLOADS_DISK":          {"UPLOADS_DISK": "public"},
		"AWS_URL":               {"AWS_URL": "http://media.example.com"},
		"TRANSFERS_DISK":        {"TRANSFERS_DISK": "local"},
		"AWS_TRANSFERS_BUCKET":  {"AWS_TRANSFERS_BUCKET": "uploads"},
		"DB_HOST":               {"DB_PASSWORD": ""},
		"DEMO_USER_PASSWORD":    {"DEMO_USER_PASSWORD": "Demo12345678"},
		"LOG_FORMAT":            {"LOG_FORMAT": "text"},
		"LOG_LEVEL":             {"LOG_LEVEL": "debug"},
	}
	for setting, change := range cases {
		env := productionEnv()
		for k, v := range change {
			env[k] = v
		}
		found := false
		for _, f := range preflightOf(t, env) {
			found = found || f.Setting == setting
		}
		if !found {
			t.Errorf("%s: an unsafe value %v is not reported", setting, change)
		}
	}
}

func TestEachUnsafeSMTPOrEndpointSettingIsFound(t *testing.T) {
	cases := []struct {
		setting string
		change  map[string]string
	}{
		{"MAIL_HOST", map[string]string{"MAIL_HOST": ""}},
		{"MAIL_HOST", map[string]string{"MAIL_HOST": "localhost"}},
		{"MAIL_HOST", map[string]string{"MAIL_HOST": "127.0.0.1"}},
		{"MAIL_HOST", map[string]string{"MAIL_HOST": "mailpit"}},
		{"MAIL_HOST", map[string]string{"MAIL_HOST": "localhost."}},
		{"MAIL_HOST", map[string]string{"MAIL_HOST": "mailpit.local"}},
		{"MAIL_HOST", map[string]string{"MAIL_HOST": "smtp.internal"}},
		{"MAIL_PORT", map[string]string{"MAIL_PORT": "1025"}},
		{"MAIL_PORT", map[string]string{"MAIL_PORT": "25"}},
		{"MAIL_PORT", map[string]string{"MAIL_PORT": "465"}},
		{"MAIL_USERNAME", map[string]string{"MAIL_USERNAME": ""}},
		{"MAIL_USERNAME", map[string]string{"MAIL_PASSWORD": ""}},
		{"MAIL_MAILER", map[string]string{"MAIL_MAILER": "log"}},
		{"AWS_ENDPOINT", map[string]string{"AWS_ENDPOINT": "http://storage.googleapis.com"}},
		{"AWS_PUBLIC_ENDPOINT", map[string]string{"AWS_PUBLIC_ENDPOINT": "http://storage.googleapis.com"}},
	}
	for _, c := range cases {
		env := productionEnv()
		for k, v := range c.change {
			env[k] = v
		}
		found := false
		for _, f := range preflightOf(t, env) {
			found = found || f.Setting == c.setting
		}
		if !found {
			t.Errorf("%s: an unsafe value %v is not reported", c.setting, c.change)
		}
	}
}

func TestThePreflightChecksNothingOutsideProduction(t *testing.T) {
	env := map[string]string{"APP_ENV": "local", "APP_URL": "http://localhost:8000", "FRONTEND_URL": "http://localhost:3000"}
	if f := preflightOf(t, env); len(f) != 0 {
		t.Errorf("findings outside production: %v", f)
	}
}

// A variable the configuration reads is either in the production example (set or commented out) or listed
// as not used there.
func TestEveryConfigVariableIsInTheProductionExample(t *testing.T) {
	always := map[string]bool{
		"DEMO_ADMIN_PASSWORD": true, "DEMO_USER_PASSWORD": true, // demo accounts: never in production
		"UPLOADS_ROOT": true, "TRANSFERS_ROOT": true, // the local disk
		"SESSION_SECURE_COOKIE": true,                                      // true by default in production
		"AWS_PUBLIC_ENDPOINT":   true, "AWS_USE_PATH_STYLE_ENDPOINT": true, // a local S3 seen at another address (SeaweedFS)
	}
	unused := map[string]map[string]bool{
		".env.production.gcp.example": {}, // Cloud Storage through AWS_ENDPOINT, mail through SMTP (D104)
	}
	src, err := os.ReadFile("../platform/config/config.go")
	if err != nil {
		t.Fatal(err)
	}
	for file, skip := range unused {
		example, err := os.ReadFile("../../" + file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`"([A-Z][A-Z0-9_]{3,})"`).FindAllStringSubmatch(string(src), -1) {
			name := m[1]
			if always[name] || skip[name] {
				continue
			}
			if !regexp.MustCompile(`(?m)^#?\s*` + name + `=`).Match(example) {
				t.Errorf("%s is read by the configuration but missing from backend/%s", name, file)
			}
		}
	}
}
