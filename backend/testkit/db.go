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
	once   sync.Once
	pool   *sql.DB
	setErr error
)

// NewDB returns the package's own database, created fresh and migrated on first use in this test
// binary: cybercompass_test_<package path>. The database user needs rights on that prefix
// (infrastructure/docker/mysql/init/01-test-databases.sql).
func NewDB(t testing.TB) *sql.DB {
	t.Helper()
	once.Do(func() { pool, setErr = create(context.Background()) })
	if setErr != nil {
		t.Fatalf("testkit: %v", setErr)
	}
	return pool
}

func create(ctx context.Context) (*sql.DB, error) {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return nil, err
	}
	name, err := databaseName()
	if err != nil {
		return nil, err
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
