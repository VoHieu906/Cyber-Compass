package config

import (
	"log/slog"
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestLoadDefaults(t *testing.T) {
	c, err := Load(env(nil))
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
	c, err := Load(env(map[string]string{"CORS_ALLOWED_ORIGINS": " https://app.example.com/ , http://localhost:3000"}))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(c.Origins, "|"); got != "https://app.example.com|http://localhost:3000" {
		t.Fatalf("got %q", got)
	}
}

func TestInvalidValuesAreReported(t *testing.T) {
	_, err := Load(env(map[string]string{
		"APP_ENV":              "staging",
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
	_, err := Load(env(map[string]string{"APP_ENV": "staging", "CORS_ALLOWED_ORIGINS": "app.example.com"}))
	if err == nil || !strings.Contains(err.Error(), "APP_ENV") || !strings.Contains(err.Error(), "not an origin") {
		t.Fatalf("got %v", err)
	}
}
