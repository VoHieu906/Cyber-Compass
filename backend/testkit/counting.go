package testkit

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"os"
	"sync/atomic"
	"testing"

	"github.com/go-sql-driver/mysql"

	"cybercompass/internal/platform/config"
	"cybercompass/internal/platform/db"
)

// Counter counts the statements a pool runs (each execution of a query or an exec, prepared or not;
// BEGIN, COMMIT and pings are not counted). The query budgets (docs/PERFORMANCE.md) read it.
type Counter struct{ n atomic.Int64 }

// Reset sets the count to zero.
func (c *Counter) Reset() { c.n.Store(0) }

// Count is the number of statements run since the last Reset.
func (c *Counter) Count() int { return int(c.n.Load()) }

// NewCountingExtraDB is a pool on the same database as NewExtraDB(t, suffix) whose statements are
// counted. Data written through either pool is seen by both.
func NewCountingExtraDB(t testing.TB, suffix string) (*sql.DB, *Counter) {
	t.Helper()
	named(t, "_"+suffix) // creates and migrates it once
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	name, err := databaseName()
	if err != nil {
		t.Fatal(err)
	}
	cfg.DB.Name = name + "_" + suffix
	dsn, err := mysql.ParseDSN(db.DSN(cfg.DB))
	if err != nil {
		t.Fatal(err)
	}
	inner, err := mysql.NewConnector(dsn)
	if err != nil {
		t.Fatal(err)
	}
	c := &Counter{}
	pool := sql.OpenDB(countingConnector{inner: inner, c: c})
	pool.SetMaxOpenConns(25)
	t.Cleanup(func() { _ = pool.Close() })
	return pool, c
}

type countingConnector struct {
	inner driver.Connector
	c     *Counter
}

func (k countingConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := k.inner.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &countingConn{Conn: conn, c: k.c}, nil
}

func (k countingConnector) Driver() driver.Driver { return k.inner.Driver() }

// countingConn forwards every optional interface the MySQL driver has, counting the executions.
type countingConn struct {
	driver.Conn
	c *Counter
}

func (k *countingConn) PrepareContext(ctx context.Context, q string) (driver.Stmt, error) {
	st, err := k.Conn.(driver.ConnPrepareContext).PrepareContext(ctx, q)
	if err != nil {
		return nil, err
	}
	return &countingStmt{Stmt: st, c: k.c}, nil
}

func (k *countingConn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	rows, err := k.Conn.(driver.QueryerContext).QueryContext(ctx, q, args)
	if !errors.Is(err, driver.ErrSkip) {
		k.c.n.Add(1)
	}
	return rows, err
}

func (k *countingConn) ExecContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	res, err := k.Conn.(driver.ExecerContext).ExecContext(ctx, q, args)
	if !errors.Is(err, driver.ErrSkip) {
		k.c.n.Add(1)
	}
	return res, err
}

func (k *countingConn) BeginTx(ctx context.Context, o driver.TxOptions) (driver.Tx, error) {
	return k.Conn.(driver.ConnBeginTx).BeginTx(ctx, o)
}

func (k *countingConn) Ping(ctx context.Context) error { return k.Conn.(driver.Pinger).Ping(ctx) }

func (k *countingConn) ResetSession(ctx context.Context) error {
	return k.Conn.(driver.SessionResetter).ResetSession(ctx)
}

func (k *countingConn) IsValid() bool { return k.Conn.(driver.Validator).IsValid() }

func (k *countingConn) CheckNamedValue(v *driver.NamedValue) error {
	return k.Conn.(driver.NamedValueChecker).CheckNamedValue(v)
}

type countingStmt struct {
	driver.Stmt
	c *Counter
}

func (s *countingStmt) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	s.c.n.Add(1)
	return s.Stmt.(driver.StmtQueryContext).QueryContext(ctx, args)
}

func (s *countingStmt) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	s.c.n.Add(1)
	return s.Stmt.(driver.StmtExecContext).ExecContext(ctx, args)
}

func (s *countingStmt) CheckNamedValue(v *driver.NamedValue) error {
	return s.Stmt.(driver.NamedValueChecker).CheckNamedValue(v)
}
