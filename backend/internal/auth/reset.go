package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"
	"time"

	"cybercompass/internal/auth/store"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/mail"
	"cybercompass/internal/platform/queue"
)

// ResetTTL is how long an emailed reset link works.
const ResetTTL = 60 * time.Minute

// ResetConfig tells the service where the reset page lives.
type ResetConfig struct {
	FrontendURL string // FRONTEND_URL: the link is FrontendURL/reset-password?token=…&email=…
}

// RequestReset emails a reset link to the account with this email, if there is one. It never says
// whether there is (the endpoint answers 202 either way), and sends at most one link a minute per
// account; a newer link replaces the older one. The email is queued in the transaction that stores
// the token, so there is a link if and only if there is a job to send it.
func (s *Service) RequestReset(ctx context.Context, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	u, err := s.q.UserByEmail(ctx, email)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	recent, err := s.q.ResetIssuedRecently(ctx, email)
	if err != nil || recent > 0 {
		return err
	}
	return s.issueReset(ctx, u.ID, u.Name, email)
}

// AdminReset sends a reset link on an admin's behalf (Phase 9 routes it). A suspended account
// is refused: reactivate it first. The one-link-a-minute rule does not apply.
func (s *Service) AdminReset(ctx context.Context, userID uint64) error {
	u, err := s.q.UserByID(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if u.SuspendedAt.Valid {
		return httpx.Validation(issue("user", "suspended", nil))
	}
	return s.issueReset(ctx, u.ID, u.Name, u.Email)
}

func (s *Service) issueReset(ctx context.Context, userID uint64, name, email string) error {
	locale, err := s.profiles.Locale(ctx, userID)
	if err != nil {
		return err
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	link := s.frontendURL + "/reset-password?token=" + url.QueryEscape(token) + "&email=" + url.QueryEscape(email)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	if err := s.q.WithTx(tx).UpsertResetToken(ctx, store.UpsertResetTokenParams{
		Email: email, Token: hashToken(token), DATEADD: int32(ResetTTL / time.Second),
	}); err != nil {
		return err
	}
	if err := queue.Enqueue(ctx, tx, mail.JobKind, mail.Job{
		To: email, Template: "password_reset", Locale: locale,
		Data: map[string]any{"name": name, "url": link, "minutes": int(ResetTTL / time.Minute)},
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// ResetPassword sets a new password with the token of an emailed link and ends every session of the
// account (J5). An unknown email, a wrong token and an expired link are the same answer.
func (s *Service) ResetPassword(ctx context.Context, token, email, password, confirmation string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if issues := checkNewPassword("password", password, confirmation); len(issues) > 0 {
		return httpx.Validation(issues...)
	}
	invalid := httpx.Validation(issue("email", "invalid_reset_token", nil))

	row, err := s.q.ResetTokenByEmail(ctx, email)
	if errors.Is(err, sql.ErrNoRows) {
		return invalid
	}
	if err != nil {
		return err
	}
	if !row.Live || subtle.ConstantTimeCompare([]byte(row.Token), []byte(hashToken(token))) != 1 {
		return invalid
	}
	u, err := s.q.UserByEmail(ctx, email)
	if errors.Is(err, sql.ErrNoRows) {
		return invalid
	}
	if err != nil {
		return err
	}
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	q := s.q.WithTx(tx)
	// The link works once: deleting the row is what makes a second use fail.
	n, err := q.ConsumeResetToken(ctx, store.ConsumeResetTokenParams{Email: email, Token: row.Token})
	if err != nil {
		return err
	}
	if n != 1 {
		return invalid
	}
	if err := q.SetPassword(ctx, store.SetPasswordParams{Password: hash, ID: u.ID}); err != nil {
		return err
	}
	if _, err := q.DeleteUserSessions(ctx, u.ID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	// Whoever owns the mailbox is let back in even if guessers used up the account's hour.
	sum := sha256.Sum256([]byte(email))
	return s.throttle.Clear(ctx, "login-account:"+hex.EncodeToString(sum[:]))
}

// PruneResets deletes reset tokens that have expired.
func (s *Service) PruneResets(ctx context.Context) (int64, error) {
	return s.q.DeleteExpiredResets(ctx)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
