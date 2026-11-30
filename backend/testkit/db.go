// Package testkit is shared test support: a migrated database per test package, so packages run in
// parallel without sharing rows, and tests never touch the development database.
package testkit

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"cybercompass/internal/platform/config"
	"cybercompass/internal/platform/db"
	"cybercompass/migrations"
)

var (
	mu    sync.Mutex
	pools = map[string]*sql.DB{}
)

// NewDB returns the package's own database, created fresh and migrated on first use in this test
// binary: cybercompass_test_<package path>. The database user needs rights on that prefix
// (infrastructure/docker/mysql/init/01-test-databases.sql).
func NewDB(t testing.TB) *sql.DB {
	t.Helper()
	return named(t, "")
}

// NewExtraDB is a second fresh, migrated database for the package, for a test that must compare
// two independent imports (cybercompass_test_<package>_<suffix>).
func NewExtraDB(t testing.TB, suffix string) *sql.DB {
	t.Helper()
	return named(t, "_"+suffix)
}

func named(t testing.TB, suffix string) *sql.DB {
	t.Helper()
	mu.Lock()
	defer mu.Unlock()
	if p, ok := pools[suffix]; ok {
		return p
	}
	p, err := create(context.Background(), suffix)
	if err != nil {
		t.Fatalf("testkit: %v", err)
	}
	pools[suffix] = p
	return p
}

func create(ctx context.Context, suffix string) (*sql.DB, error) {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return nil, err
	}
	name, err := databaseName()
	if err != nil {
		return nil, err
	}
	if name += suffix; len(name) > 64 {
		return nil, fmt.Errorf("database name %s is longer than 64 characters", name)
	}

	server := cfg.DB
	server.Name = ""
	admin, err := db.Open(ctx, server)
	if err != nil {
		return nil, err
	}
	defer admin.Close()
	for _, stmt := range []string{
		"DROP DATABASE IF EXISTS `" + name + "`",
		"CREATE DATABASE `" + name + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci",
	} {
		if _, err := admin.ExecContext(ctx, stmt); err != nil {
			return nil, fmt.Errorf("%s: %w", stmt, err)
		}
	}

	cfg.DB.Name = name
	p, err := db.Open(ctx, cfg.DB)
	if err != nil {
		return nil, err
	}
	if _, err := db.Migrate(ctx, p, migrations.FS); err != nil {
		p.Close()
		return nil, fmt.Errorf("migrating %s: %w", name, err)
	}
	return p, nil
}

var unsafe = regexp.MustCompile(`[^a-z0-9]+`)

// databaseName derives the name from the package directory relative to the module root, the
// working directory of `go test`. MySQL names stop at 64 characters; long paths keep a hash.
func databaseName() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	root := wd
	for {
		if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
			break
		}
		parent := filepath.Dir(root)
		if parent == root {
			return "", fmt.Errorf("no go.mod above %s", wd)
		}
		root = parent
	}
	rel, err := filepath.Rel(root, wd)
	if err != nil {
		return "", err
	}
	name := "cybercompass_test_" + strings.Trim(unsafe.ReplaceAllString(strings.ToLower(filepath.ToSlash(rel)), "_"), "_")
	if len(name) > 64 {
		sum := sha256.Sum256([]byte(name))
		name = name[:55] + "_" + hex.EncodeToString(sum[:4])
	}
	return name, nil
}
