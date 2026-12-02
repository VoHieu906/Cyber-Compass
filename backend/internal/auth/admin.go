package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"

	"cybercompass/internal/auth/store"
	"cybercompass/internal/platform/httpx"
)

// The account changes an admin makes (ARCHITECTURE §6.6). Each takes the caller's transaction, so
// the admin module records the audit entry in the same one: a change is never recorded without
// happening or happen without being recorded.

// target reads the account being changed inside the transaction.
func (s *Service) target(ctx context.Context, q *store.Queries, id uint64) (store.UserByIDRow, error) {
	r, err := q.UserByIDForUpdate(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return store.UserByIDRow{}, httpx.ErrNotFound
	}
	return store.UserByIDRow(r), err
}

// canLoseAdminAccess refuses what would leave the platform without an administrator: an admin
// cannot remove their own access, and the last active admin cannot lose theirs. The active admins
// are locked, so two admins demoting each other at once cannot both succeed.
func (s *Service) canLoseAdminAccess(ctx context.Context, q *store.Queries, actor uint64, u store.UserByIDRow, field string) error {
	if actor == u.ID {
		return httpx.Validation(issue(field, "self_change", nil))
	}
	if u.Role != store.UsersRoleAdmin || u.SuspendedAt.Valid {
		return nil
	}
	active, err := q.ActiveAdminsForUpdate(ctx)
	if err != nil {
		return err
	}
	if len(active) <= 1 && slices.Contains(active, u.ID) {
		return httpx.Validation(issue(field, "last_admin", nil))
	}
	return nil
}

// ChangeRole sets a role and ends the user's sessions (a demoted admin loses access at once, a
// promoted learner signs in again into the new role). from is the role before; changed is false
// when it already was the role.
func (s *Service) ChangeRole(ctx context.Context, tx *sql.Tx, actor, id uint64, role string) (from string, changed bool, err error) {
	q := s.q.WithTx(tx)
	u, err := s.target(ctx, q, id)
	if err != nil {
		return "", false, err
	}
	if string(u.Role) == role {
		return role, false, nil
	}
	if role != string(store.UsersRoleAdmin) {
		if err := s.canLoseAdminAccess(ctx, q, actor, u, "role"); err != nil {
			return "", false, err
		}
	}
	if err := q.SetRole(ctx, store.SetRoleParams{Role: store.UsersRole(role), ID: id}); err != nil {
		return "", false, err
	}
	_, err = q.DeleteUserSessions(ctx, id)
	return string(u.Role), true, err
}

// AdminSuspend blocks an account and ends its sessions; learning data stays as it is.
func (s *Service) AdminSuspend(ctx context.Context, tx *sql.Tx, actor, id uint64, reason string) error {
	q := s.q.WithTx(tx)
	u, err := s.target(ctx, q, id)
	if err != nil {
		return err
	}
	if u.SuspendedAt.Valid {
		return httpx.Validation(issue("user", "already_suspended", nil))
	}
	if err := s.canLoseAdminAccess(ctx, q, actor, u, "user"); err != nil {
		return err
	}
	n, err := q.SuspendUser(ctx, store.SuspendUserParams{SuspensionReason: nullString(reason, 300), ID: id})
	if err != nil {
		return err
	}
	if n == 0 {
		return httpx.Validation(issue("user", "already_suspended", nil))
	}
	_, err = q.DeleteUserSessions(ctx, id)
	return err
}

// AdminReactivate lifts a suspension and says why it had been set.
func (s *Service) AdminReactivate(ctx context.Context, tx *sql.Tx, id uint64) (previousReason string, err error) {
	q := s.q.WithTx(tx)
	u, err := s.target(ctx, q, id)
	if err != nil {
		return "", err
	}
	if !u.SuspendedAt.Valid {
		return "", httpx.Validation(issue("user", "not_suspended", nil))
	}
	reason, err := q.SuspensionReason(ctx, id)
	if err != nil {
		return "", err
	}
	n, err := q.ReactivateUser(ctx, id)
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", httpx.Validation(issue("user", "not_suspended", nil))
	}
	return reason.String, nil
}

// AdminResetIn sends a reset link on an admin's behalf, inside the caller's transaction. A
// suspended account is refused (reactivate it first); a link issued in the last minute is 429.
func (s *Service) AdminResetIn(ctx context.Context, tx *sql.Tx, id uint64) error {
	q := s.q.WithTx(tx)
	u, err := s.target(ctx, q, id)
	if err != nil {
		return err
	}
	if u.SuspendedAt.Valid {
		return httpx.Validation(issue("user", "suspended", nil))
	}
	recent, err := q.ResetIssuedRecently(ctx, u.Email)
	if err != nil {
		return err
	}
	if recent > 0 {
		return httpx.NewProblem(http.StatusTooManyRequests, issue("user", "too_many_requests", nil))
	}
	return s.issueResetIn(ctx, tx, u.ID, u.Name, u.Email)
}

// AdminReset is AdminResetIn in a transaction of its own and writes no audit entry: tests only, the route uses AdminResetIn.
func (s *Service) AdminReset(ctx context.Context, userID uint64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	if err := s.AdminResetIn(ctx, tx, userID); err != nil {
		return err
	}
	return tx.Commit()
}
