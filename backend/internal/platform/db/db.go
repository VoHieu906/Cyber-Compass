// Package db opens the MySQL connection pool and runs the embedded migrations.
package db

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"net"
	"strconv"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/pressly/goose/v3"

	"cybercompass/internal/platform/config"
)

// DSN builds the driver configuration: UTC on both sides, utf8mb4, and times scanned as time.Time.
func DSN(c config.DB) string {
	cfg := mysql.NewConfig()
	cfg.User = c.User
	cfg.Passwd = c.Password
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	cfg.DBName = c.Name
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	cfg.Collation = "utf8mb4_unicode_ci"
	cfg.Params = map[string]string{"time_zone": "'+00:00'"}
	return cfg.FormatDSN()
}

// Open returns a pool that has answered a ping, or an error.
func Open(ctx context.Context, c config.DB) (*sql.DB, error) {
	pool, err := sql.Open("mysql", DSN(c))
	if err != nil {
		return nil, err
	}
	pool.SetMaxOpenConns(25)
	pool.SetMaxIdleConns(25)
	pool.SetConnMaxLifetime(5 * time.Minute)
	if err := pool.PingContext(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("database %s at %s: %w", c.Name, c.Host, err)
	}
	return pool, nil
}

// Migrate applies every pending migration from fsys and reports what it applied.
func Migrate(ctx context.Context, pool *sql.DB, fsys fs.FS) ([]*goose.MigrationResult, error) {
	provider, err := goose.NewProvider(goose.DialectMySQL, pool, fsys)
	if err != nil {
		return nil, err
	}
	return provider.Up(ctx)
}
