// Package ratelimit holds the two kinds of limit (go-migration-plan D.6, J4):
//
//   - Memory: a token bucket per key inside one process, for throughput protection. It costs no
//     database write per request, and with N instances a client gets at most N times the limit.
//   - Window: a fixed window per key in MySQL (table rate_limits), for the limits that guard
//     accounts (login, register, password). It holds across instances and restarts.
//
// Limiters.Gate attaches them to operations by the `x-rate-limit` name the contract gives them.
package ratelimit

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// Memory is a set of token buckets, one per key.
type Memory struct {
	mu      sync.Mutex
	entries map[string]*entry
	swept   time.Time
	now     func() time.Time
}

type entry struct {
	limiter *rate.Limiter
	seen    time.Time
}

// NewMemory returns an empty set.
func NewMemory() *Memory { return &Memory{entries: map[string]*entry{}, now: time.Now} }

// Allow takes one token from key's bucket, which refills perMinute tokens a minute and holds at
// most perMinute. When it is empty, ok is false and retry says when a token will be there.
func (m *Memory) Allow(key string, perMinute int) (ok bool, retry time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	m.sweep(now)
	e := m.entries[key]
	if e == nil {
		e = &entry{limiter: rate.NewLimiter(rate.Limit(float64(perMinute)/60), perMinute)}
		m.entries[key] = e
	}
	e.seen = now
	res := e.limiter.ReserveN(now, 1)
	if delay := res.DelayFrom(now); delay > 0 {
		res.CancelAt(now)
		return false, delay
	}
	return true, 0
}

// sweep forgets keys idle for over ten minutes, at most once a minute (they have refilled by then).
func (m *Memory) sweep(now time.Time) {
	if now.Sub(m.swept) < time.Minute {
		return
	}
	m.swept = now
	for k, e := range m.entries {
		if now.Sub(e.seen) > 10*time.Minute {
			delete(m.entries, k)
		}
	}
}

// Window is the MySQL-backed fixed-window counter.
type Window struct{ DB *sql.DB }

// Hit counts one hit on key in a window of the given length (the window starts at the first hit
// and resets once resets_at has passed) and reports whether it stays within max. When it does
// not, retry is the time until the window resets. The database clock is the only clock used, so
// instances agree.
func (w Window) Hit(ctx context.Context, key string, max int, window time.Duration) (ok bool, retry time.Duration, err error) {
	tx, err := w.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, 0, err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	micros := window.Microseconds()
	// hits is assigned before resets_at: MySQL evaluates the assignments left to right, so hits
	// still sees the old resets_at.
	if _, err := tx.ExecContext(ctx, "INSERT INTO rate_limits (`key`, hits, resets_at) VALUES (?, 1, DATE_ADD(NOW(3), INTERVAL ? MICROSECOND)) "+
		"ON DUPLICATE KEY UPDATE "+
		"hits = IF(resets_at <= NOW(3), 1, hits + 1), "+
		"resets_at = IF(resets_at <= NOW(3), DATE_ADD(NOW(3), INTERVAL ? MICROSECOND), resets_at)",
		key, micros, micros); err != nil {
		return false, 0, err
	}
	hits, retry, err := count(ctx, tx, key)
	if err != nil {
		return false, 0, err
	}
	if err := tx.Commit(); err != nil {
		return false, 0, err
	}
	return hits <= max, retry, nil
}

// Count is the hits in key's current window (0 when it has none or it has ended) and the time
// until it resets.
func (w Window) Count(ctx context.Context, key string) (hits int, retry time.Duration, err error) {
	return count(ctx, w.DB, key)
}

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func count(ctx context.Context, q queryer, key string) (int, time.Duration, error) {
	var hits int
	var retryMs int64
	err := q.QueryRowContext(ctx,
		"SELECT hits, TIMESTAMPDIFF(MICROSECOND, NOW(3), resets_at) DIV 1000 FROM rate_limits WHERE `key` = ? AND resets_at > NOW(3)",
		key).Scan(&hits, &retryMs)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, nil
	}
	return hits, time.Duration(retryMs) * time.Millisecond, err
}

// Clear forgets key (a successful login clears its failures).
func (w Window) Clear(ctx context.Context, key string) error {
	_, err := w.DB.ExecContext(ctx, "DELETE FROM rate_limits WHERE `key` = ?", key)
	return err
}

// Prune deletes windows that have ended.
func (w Window) Prune(ctx context.Context) (int64, error) {
	res, err := w.DB.ExecContext(ctx, "DELETE FROM rate_limits WHERE resets_at <= NOW(3)")
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
