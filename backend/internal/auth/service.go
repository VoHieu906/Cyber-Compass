// Package auth is the account module: registration, login with its lockout, logout, session
// resolution, password changes and the account rules other modules reach through interfaces
// (go-migration-plan D.1). It owns users, sessions and password_reset_tokens.
package auth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"

	"cybercompass/internal/auth/store"
	pauth "cybercompass/internal/platform/auth"
	"cybercompass/internal/platform/config"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/httpx/middleware"
)

const (
	maxLoginFailures = 5
	// maxAccountFailures per hour, from any address, slows the account itself: a guesser rotating
	// networks is stopped here. It expires with its window (never a permanent lock, so it cannot
	// be used to lock a victim out for good), and a correct password or a reset clears it.
	maxAccountFailures = 30
	accountWindow      = time.Hour
	lockout            = time.Minute
	passwordMaxBytes   = 72 // bcrypt ignores what follows
	touchEvery         = time.Minute
)

// BcryptCost is the hashing cost (D.1). Tests lower it.
var BcryptCost = 12

// Service holds the auth use cases.
type Service struct {
	db          *sql.DB
	q           *store.Queries
	cfg         config.Session
	profiles    Profiles
	throttle    Throttle
	frontendURL string
	dummy       []byte // a hash compared against when the email is unknown, so timing does not tell
}

// New builds the service.
func New(db *sql.DB, cfg config.Session, profiles Profiles, throttle Throttle, reset ResetConfig) *Service {
	s := &Service{db: db, q: store.New(db), cfg: cfg, profiles: profiles, throttle: throttle, frontendURL: strings.TrimRight(reset.FrontendURL, "/")}
	s.dummy, _ = bcrypt.GenerateFromPassword([]byte("not a real password"), BcryptCost)
	return s
}

// Client is where a request came from; kept on the session for the account's device list later.
type Client struct{ IP, UserAgent string }

// Session is a started session. Token goes into the cookie once and is never stored.
type Session struct {
	UserID   uint64
	Token    string
	Remember bool
	Expires  time.Time // when a persistent cookie ends; unused unless Remember
}

// Account is the part of a user that the auth module owns.
type Account struct {
	ID              uint64
	Name            string
	Email           string
	Role            string
	EmailVerifiedAt *time.Time
	CreatedAt       *time.Time
	Suspended       bool
}

// Registration is the sign-up form.
type Registration struct {
	Name, Email, Password, Confirmation string
	Locale                              string
	Client                              Client
}

// Register creates the account and its profile in one transaction, then signs it in.
func (s *Service) Register(ctx context.Context, in Registration) (Session, error) {
	name, email := strings.TrimSpace(in.Name), strings.ToLower(strings.TrimSpace(in.Email))
	var issues []httpx.Issue
	if name == "" {
		issues = append(issues, issue("name", "min_length", map[string]any{"min": 1}))
	}
	if !validEmail(email) {
		issues = append(issues, issue("email", "format", map[string]any{"format": "email"}))
	}
	issues = append(issues, checkNewPassword("password", in.Password, in.Confirmation)...)
	if len(issues) > 0 {
		return Session{}, httpx.Validation(issues...)
	}
	hash, err := hashPassword(in.Password)
	if err != nil {
		return Session{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Session{}, err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	res, err := s.q.WithTx(tx).CreateUser(ctx, store.CreateUserParams{Name: name, Email: email, Password: hash})
	if err != nil {
		var me *mysql.MySQLError
		if errors.As(err, &me) && me.Number == 1062 {
			return Session{}, httpx.Validation(issue("email", "taken", nil))
		}
		return Session{}, err
	}
	last, err := res.LastInsertId()
	if err != nil {
		return Session{}, err
	}
	id := uint64(last) //nolint:gosec // an auto-increment id is positive
	if err := s.profiles.Create(ctx, tx, id, in.Locale); err != nil {
		return Session{}, err
	}
	sess, err := s.startSession(ctx, s.q.WithTx(tx), id, false, in.Client)
	if err != nil {
		return Session{}, err
	}
	if err := tx.Commit(); err != nil {
		return Session{}, err
	}
	return sess, nil
}

// Login checks the credentials and starts a session. Five failures per email and address lock that
// pair for a minute; failures never say whether the email exists; a suspended account is told so
// only after the correct password.
func (s *Service) Login(ctx context.Context, email, password string, remember bool, c Client) (Session, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	// The attempt is counted before the password is compared, so parallel guesses cannot all slip
	// under the limit; a success clears it. The email is hashed: the key column is 191 characters.
	sum := sha256.Sum256([]byte(email))
	accountKey := "login-account:" + hex.EncodeToString(sum[:])
	key := "login:" + hex.EncodeToString(sum[:]) + "|" + middleware.NetKey(c.IP)
	// The account's own limit has its own code: the learner is told a password reset unlocks it.
	for _, l := range []struct {
		key    string
		max    int
		window time.Duration
		code   string
	}{{key, maxLoginFailures, lockout, "throttled"}, {accountKey, maxAccountFailures, accountWindow, "account_throttled"}} {
		within, retry, err := s.throttle.Hit(ctx, l.key, l.max, l.window)
		if err != nil {
			return Session{}, err
		}
		if !within {
			p := httpx.NewProblem(http.StatusTooManyRequests, issue("email", l.code, map[string]any{"seconds": int(retry.Round(time.Second) / time.Second)}))
			p.RetryAfter = retry
			return Session{}, p
		}
	}

	u, err := s.q.UserByEmail(ctx, email)
	known := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Session{}, err
	}
	hash := []byte(u.Password)
	if !known {
		hash = s.dummy
	}
	matches := bcrypt.CompareHashAndPassword(hash, []byte(password)) == nil
	if !known || !matches {
		return Session{}, httpx.Validation(issue("email", "invalid_credentials", nil))
	}
	for _, k := range []string{key, accountKey} {
		if err := s.throttle.Clear(ctx, k); err != nil {
			return Session{}, err
		}
	}
	if u.SuspendedAt.Valid {
		return Session{}, httpx.Validation(issue("email", "suspended", nil))
	}
	sess, err := s.startSession(ctx, s.q, u.ID, remember, c)
	if err != nil {
		return Session{}, err
	}
	if err := s.q.TouchLogin(ctx, u.ID); err != nil {
		return Session{}, err
	}
	return sess, nil
}

func (s *Service) startSession(ctx context.Context, q *store.Queries, userID uint64, remember bool, c Client) (Session, error) {
	token, id, err := pauth.NewToken()
	if err != nil {
		return Session{}, err
	}
	ttl := s.lifetime(remember)
	err = q.InsertSession(ctx, store.InsertSessionParams{
		ID: id, UserID: userID, Remember: remember,
		IpAddress: nullString(c.IP, 45), UserAgent: nullString(c.UserAgent, 512),
		DATEADD: int32(ttl / time.Second), //nolint:gosec // bounded by configuration
	})
	if err != nil {
		return Session{}, err
	}
	return Session{UserID: userID, Token: token, Remember: remember, Expires: time.Now().Add(ttl)}, nil
}

func (s *Service) lifetime(remember bool) time.Duration {
	if remember {
		return time.Duration(s.cfg.RememberDays) * 24 * time.Hour
	}
	return s.cfg.Lifetime
}

// Logout ends one session.
func (s *Service) Logout(ctx context.Context, sessionID string) error {
	return s.q.DeleteSession(ctx, sessionID)
}

// RevokeSessions ends every session of a user. Password changes and resets, suspensions and role
// changes all call it (owner decision J5).
func (s *Service) RevokeSessions(ctx context.Context, userID uint64) error {
	_, err := s.q.DeleteUserSessions(ctx, userID)
	return err
}

// Resolve implements platform/auth.Resolver. A session of a suspended user is deleted and does not
// resolve; a live one is pushed forward at most once a minute.
func (s *Service) Resolve(ctx context.Context, sessionID string) (*pauth.Principal, error) {
	row, err := s.q.SessionByID(ctx, sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if row.SuspendedAt.Valid {
		return nil, s.q.DeleteSession(ctx, sessionID)
	}
	if err := s.q.TouchSession(ctx, store.TouchSessionParams{
		DATEADD: int32(s.lifetime(row.Remember) / time.Second), ID: sessionID, //nolint:gosec // bounded by configuration
	}); err != nil {
		return nil, err
	}
	return &pauth.Principal{UserID: row.UserID, Role: string(row.Role), SessionID: sessionID}, nil
}

// ChangePassword sets a new password after checking the current one, and ends every session of the
// user, the current one included (J5, E21).
func (s *Service) ChangePassword(ctx context.Context, userID uint64, current, next, confirmation string) error {
	var issues []httpx.Issue
	stored, err := s.q.UserPasswordHash(ctx, userID)
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(stored), []byte(current)) != nil {
		issues = append(issues, issue("current_password", "current_password", nil))
	}
	issues = append(issues, checkNewPassword("password", next, confirmation)...)
	if next == current {
		issues = append(issues, issue("password", "different", nil))
	}
	if len(issues) > 0 {
		return httpx.Validation(issues...)
	}
	hash, err := hashPassword(next)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	q := s.q.WithTx(tx)
	if err := q.SetPassword(ctx, store.SetPasswordParams{Password: hash, ID: userID}); err != nil {
		return err
	}
	if _, err := q.DeleteUserSessions(ctx, userID); err != nil {
		return err
	}
	return tx.Commit()
}

// Account reads a user's account fields (the profile module builds the whole user view on them).
func (s *Service) Account(ctx context.Context, id uint64) (Account, error) {
	u, err := s.q.UserByID(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, httpx.ErrNotFound
	}
	if err != nil {
		return Account{}, err
	}
	return Account{
		ID: u.ID, Name: u.Name, Email: u.Email, Role: string(u.Role),
		EmailVerifiedAt: timePtr(u.EmailVerifiedAt), CreatedAt: timePtr(u.CreatedAt), Suspended: u.SuspendedAt.Valid,
	}, nil
}

// Rename changes the display name inside the caller's transaction.
func (s *Service) Rename(ctx context.Context, tx *sql.Tx, id uint64, name string) error {
	return s.q.WithTx(tx).Rename(ctx, store.RenameParams{Name: name, ID: id})
}

// Suspend blocks an account and ends its sessions. ok is false when it was already suspended.
func (s *Service) Suspend(ctx context.Context, id uint64, reason string) (ok bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	q := s.q.WithTx(tx)
	n, err := q.SuspendUser(ctx, store.SuspendUserParams{SuspensionReason: nullString(reason, 300), ID: id})
	if err != nil || n == 0 {
		return false, err
	}
	if _, err := q.DeleteUserSessions(ctx, id); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// Reactivate lifts a suspension. ok is false when the account was not suspended.
func (s *Service) Reactivate(ctx context.Context, id uint64) (ok bool, err error) {
	n, err := s.q.ReactivateUser(ctx, id)
	return n > 0, err
}

// Promotion is what PromoteIn did to an account.
type Promotion struct {
	ID               uint64
	From             string // the role before
	LiftedSuspension bool
}

// PromoteIn makes an existing account an admin, lifts a suspension and ends its sessions (the person
// signs in again), inside the caller's transaction: the command line writes its audit entry in it,
// and there is no other way to promote (no route, no unaudited method). changed is false when it
// already was an active admin.
func (s *Service) PromoteIn(ctx context.Context, tx *sql.Tx, email string) (p Promotion, changed bool, err error) {
	q := s.q.WithTx(tx)
	u, err := q.UserByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if errors.Is(err, sql.ErrNoRows) {
		return p, false, httpx.ErrNotFound
	}
	if err != nil {
		return p, false, err
	}
	p = Promotion{ID: u.ID, From: string(u.Role), LiftedSuspension: u.SuspendedAt.Valid}
	if u.Role == store.UsersRoleAdmin && !u.SuspendedAt.Valid {
		return p, false, nil
	}
	if err := q.PromoteUser(ctx, u.ID); err != nil {
		return p, false, err
	}
	_, err = q.DeleteUserSessions(ctx, u.ID)
	return p, true, err
}

// Seed creates or resets a demonstration account (db:seed) with a known password and role, and
// returns its id. Never exposed over HTTP.
func (s *Service) Seed(ctx context.Context, email, name, password, role string) (uint64, error) {
	hash, err := hashPassword(password)
	if err != nil {
		return 0, err
	}
	if err := s.q.UpsertSeedUser(ctx, store.UpsertSeedUserParams{Name: name, Email: email, Password: hash, Role: store.UsersRole(role)}); err != nil {
		return 0, err
	}
	u, err := s.q.UserByEmail(ctx, email)
	if err != nil {
		return 0, err
	}
	// A reset password or role ends the account's sessions (J5).
	return u.ID, s.RevokeSessions(ctx, u.ID)
}

// Throwaway lists the ids of accounts whose email matches a LIKE pattern, and DeleteUsers removes
// them (the e2e command only; related rows go with them by foreign key).
func (s *Service) Throwaway(ctx context.Context, like string) ([]uint64, error) {
	return s.q.ListE2EUsers(ctx, like)
}

// DeleteUser removes an account and, by foreign key, its sessions, profile and goal.
func (s *Service) DeleteUser(ctx context.Context, id uint64) error { return s.q.DeleteUser(ctx, id) }

// Prune deletes sessions that have expired.
func (s *Service) Prune(ctx context.Context) (int64, error) { return s.q.DeleteExpiredSessions(ctx) }

func hashPassword(p string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(p), BcryptCost)
	return string(h), err
}

// checkNewPassword is the one password policy (D.1): 8 to 128 characters (the contract checks the
// length), a letter and a number, at most 72 bytes, and the confirmation matches.
func checkNewPassword(path, password, confirmation string) []httpx.Issue {
	var issues []httpx.Issue
	if len(password) > passwordMaxBytes {
		issues = append(issues, issue(path, "max_bytes", map[string]any{"max": passwordMaxBytes}))
	}
	var letter, digit bool
	for _, r := range password {
		letter = letter || unicode.IsLetter(r)
		digit = digit || unicode.IsDigit(r)
	}
	if !letter {
		issues = append(issues, issue(path, "password_letter", nil))
	}
	if !digit {
		issues = append(issues, issue(path, "password_number", nil))
	}
	if password != confirmation {
		issues = append(issues, issue(path+"_confirmation", "confirmed", nil))
	}
	return issues
}

func validEmail(s string) bool {
	if s == "" || len(s) > 255 {
		return false
	}
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s {
		return false
	}
	at := strings.LastIndex(s, "@")
	return at > 0 && strings.Contains(s[at+1:], ".") && !strings.HasSuffix(s, ".")
}

func issue(path, code string, params map[string]any) httpx.Issue {
	return httpx.Issue{Path: path, Code: code, Params: params, Message: message(code, params)}
}

// message is the English wording of the codes this module adds to the shared ones; the app words
// them itself (errors.issues.*).
func message(code string, params map[string]any) string {
	switch code {
	case "taken":
		return "This email is already registered."
	case "confirmed":
		return "The confirmation does not match."
	case "password_letter":
		return "The password needs at least one letter."
	case "password_number":
		return "The password needs at least one number."
	case "max_bytes":
		return fmt.Sprintf("Use at most %v bytes.", params["max"])
	case "invalid_credentials":
		return "These credentials do not match our records."
	case "throttled":
		return fmt.Sprintf("Too many login attempts. Try again in %v seconds.", params["seconds"])
	case "account_throttled":
		return fmt.Sprintf("Too many failed sign-ins on this account. Reset the password to unlock it now, or try again in %v seconds.", params["seconds"])
	case "suspended":
		return "This account is suspended."
	case "self_change":
		return "You cannot remove your own admin access. Ask another admin."
	case "last_admin":
		return "This is the last active admin. Promote another admin first."
	case "already_suspended":
		return "This account is already suspended."
	case "not_suspended":
		return "This account is not suspended."
	case "too_many_requests":
		return "A reset link was sent to this account a moment ago. Try again in a minute."
	case "invalid_reset_token":
		return "This password reset link is not valid or has expired."
	case "current_password":
		return "The current password is not correct."
	case "different":
		return "The new password must differ from the current one."
	}
	return httpx.IssueMessage(code, params)
}

func nullString(s string, max int) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}
	if len(s) > max {
		s = s[:max]
	}
	return sql.NullString{String: s, Valid: true}
}

func timePtr(t sql.NullTime) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

// ActiveAdminID finds the active admin with this email: the actor of a command-line action. Anyone
// else (unknown, learner, suspended) is a 403, so the command never acts as a user who could not.
func (s *Service) ActiveAdminID(ctx context.Context, email string) (uint64, error) {
	u, err := s.q.UserByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if errors.Is(err, sql.ErrNoRows) || err == nil && (u.Role != "admin" || u.SuspendedAt.Valid) {
		return 0, httpx.ErrForbidden
	}
	return u.ID, err
}
