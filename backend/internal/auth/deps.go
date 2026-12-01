package auth

import (
	"context"
	"database/sql"
	"time"

	"cybercompass/internal/platform/httpx/apicommon"
)

// Profiles is what auth needs from the profile module: a profile row made in the registration
// transaction, and the whole user view that register, login and GET /me answer with (one place
// builds it, the profile module, which owns the profile and the learning goal).
type Profiles interface {
	Create(ctx context.Context, tx *sql.Tx, userID uint64, locale string) error
	View(ctx context.Context, userID uint64) (apicommon.User, error)
	// Locale is the language the account saved (emails follow it).
	Locale(ctx context.Context, userID uint64) (string, error)
}

// Throttle is the stored fixed-window limiter (platform/ratelimit.Window) that guards logins: it
// must hold across instances (J4).
type Throttle interface {
	Hit(ctx context.Context, key string, max int, window time.Duration) (ok bool, retry time.Duration, err error)
	Count(ctx context.Context, key string) (hits int, retry time.Duration, err error)
	Clear(ctx context.Context, key string) error
}
