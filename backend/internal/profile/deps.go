package profile

import (
	"context"
	"database/sql"
	"time"
)

// Account is the part of a user the auth module owns that the user view shows.
type Account struct {
	ID              uint64
	Name            string
	Email           string
	Role            string
	EmailVerifiedAt *time.Time
	CreatedAt       *time.Time
}

// Accounts is what profile needs from the auth module: the account fields, a rename inside the
// profile transaction, and the password change (hashing, the policy and ending every session are
// auth's rules, J5).
type Accounts interface {
	Account(ctx context.Context, id uint64) (Account, error)
	Rename(ctx context.Context, tx *sql.Tx, id uint64, name string) error
	ChangePassword(ctx context.Context, userID uint64, current, next, confirmation string) error
}
