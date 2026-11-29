package testkit

import (
	"context"
	"testing"
)

// The baseline migration creates the D.7 schema: 57 tables, the reshaped ones without Laravel's
// columns, and goose's own version table.
func TestNewDBMigratesTheSchema(t *testing.T) {
	pool := NewDB(t)
	ctx := context.Background()

	var tables int
	if err := pool.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name <> 'goose_db_version'",
	).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if tables != 57 {
		t.Fatalf("want 57 application tables, got %d", tables)
	}

	for _, gone := range []struct{ table, column string }{
		{"users", "remember_token"},
		{"sessions", "payload"},
		{"notifications", "notifiable_type"},
		{"jobs", "queue"},
	} {
		var n int
		if err := pool.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?",
			gone.table, gone.column,
		).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("%s.%s should not exist", gone.table, gone.column)
		}
	}
	for _, dropped := range []string{"cache", "cache_locks", "job_batches", "migrations"} {
		var n int
		if err := pool.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = ?", dropped,
		).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("table %s should not exist", dropped)
		}
	}
}

func TestDatabaseNameIsPerPackageAndShort(t *testing.T) {
	name, err := databaseName()
	if err != nil {
		t.Fatal(err)
	}
	if name != "cybercompass_test_testkit" {
		t.Fatalf("got %q", name)
	}
}
