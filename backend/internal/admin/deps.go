package admin

import (
	"context"
	"database/sql"
)

// Accounts is what admin needs from the auth module, which owns the accounts: each change takes
// the caller's transaction so the audit entry is written in the same one (ARCHITECTURE §6.6).
type Accounts interface {
	// ChangeRole sets a role; from is the role before and changed is false for the same role.
	ChangeRole(ctx context.Context, tx *sql.Tx, actor, id uint64, role string) (from string, changed bool, err error)
	Suspend(ctx context.Context, tx *sql.Tx, actor, id uint64, reason string) error
	// Reactivate returns the reason the suspension had been set for.
	Reactivate(ctx context.Context, tx *sql.Tx, id uint64) (previousReason string, err error)
	SendReset(ctx context.Context, tx *sql.Tx, id uint64) error
}
