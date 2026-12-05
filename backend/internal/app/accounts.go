package app

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"time"

	"cybercompass/internal/admin"
	"cybercompass/internal/auth"
	"cybercompass/internal/platform/config"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/profile"
)

// The account commands: db:seed's demonstration users, cybercompass:make-admin and
// cybercompass:e2e-users (D45).

// E2EDomain and E2EPrefix name the throwaway accounts of the Playwright suite; the purge deletes
// only addresses of this shape.
const (
	E2EDomain = "example.test"
	E2EPrefix = "e2e-"
)

// SeedDemoUsers creates the demonstration learner and admin of local development. Passwords come
// from DEMO_USER_PASSWORD and DEMO_ADMIN_PASSWORD, never from the repository; an account whose
// variable is empty is skipped. The learner's finished lesson, assessment and roadmap arrive with
// the phases that own them (4 and 5).
func (a *App) SeedDemoUsers(ctx context.Context, w io.Writer) error {
	if a.Config.IsProduction() {
		return errors.New("the demo accounts are never created in production")
	}
	svc, err := a.Services()
	if err != nil {
		return err
	}
	for _, d := range []struct{ email, name, role, password, env string }{
		{"demo@cybercompass.test", "Demo Learner", "learner", a.Config.DemoUserPassword, "DEMO_USER_PASSWORD"},
		{"admin@cybercompass.test", "Demo Admin", "admin", a.Config.DemoAdminPassword, "DEMO_ADMIN_PASSWORD"},
	} {
		if d.password == "" {
			fmt.Fprintf(w, "%s is not set; skipping %s.\n", d.env, d.email)
			continue
		}
		id, err := svc.Auth.Seed(ctx, d.email, d.name, d.password, d.role)
		if err != nil {
			return fmt.Errorf("%s: %w", d.email, err)
		}
		if err := svc.Profile.UpdatePreferences(ctx, id, profile.PreferencesInput{Locale: ptr("en"), Theme: ptr("system")}); err != nil {
			return fmt.Errorf("%s: %w", d.email, err)
		}
		fmt.Fprintf(w, "Demo account %s (%s).\n", d.email, d.role)
	}
	return nil
}

// MakeAdmin promotes an existing account: the first admin of a fresh deployment, and recovery when
// every admin is lost. It never creates accounts or touches passwords. The audit entry
// (user.promoted_from_cli, no actor) is written in the transaction of the change.
func (a *App) MakeAdmin(ctx context.Context, email string, w io.Writer) error {
	svc, err := a.Services()
	if err != nil {
		return err
	}
	changed, err := a.promote(ctx, svc, email)
	var problem *httpx.Problem
	switch {
	case errors.As(err, &problem) && problem.Status == http.StatusNotFound:
		return errors.New("no account uses that email; register it first, then run this again")
	case err != nil:
		return err
	case !changed:
		fmt.Fprintf(w, "%s is already an active admin.\n", email)
	default:
		fmt.Fprintf(w, "%s is now an admin. They need to sign in again.\n", email)
	}
	return nil
}

// E2EUsers creates throwaway accounts, or with purge deletes every e2e-*@example.test account (the
// ones the suite registered through the UI too, and the stored rate limit windows). It prints one JSON line. It refuses to run outside
// local and testing environments.
// E2EClearLimits clears the address-wide stored windows (register, login per address, password) between
// specs of a run (local and testing only). The per-email lockout windows (`login:<hash>|<address>`,
// `login-account:<hash>`) stay: a spec that counts failures must not lose them to another worker's
// clear, and they belong to one throwaway email each. No limit is loosened.
func (a *App) E2EClearLimits(ctx context.Context, w io.Writer) error {
	if a.Config.Env != config.EnvLocal && a.Config.Env != config.EnvTesting {
		return errors.New("cybercompass:e2e-users runs only in local and testing environments")
	}
	res, err := a.DB.ExecContext(ctx, "DELETE FROM rate_limits WHERE `key` LIKE 'register:%' OR `key` LIKE 'password:%' OR (`key` LIKE 'login:%' AND `key` NOT LIKE '%|%')")
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	return json.NewEncoder(w).Encode(map[string]int64{"rate_limits_cleared": n})
}

func (a *App) E2EUsers(ctx context.Context, learners, admins int, purge bool, w io.Writer) error {
	if a.Config.Env != config.EnvLocal && a.Config.Env != config.EnvTesting {
		return errors.New("cybercompass:e2e-users runs only in local and testing environments")
	}
	svc, err := a.Services()
	if err != nil {
		return err
	}
	if purge {
		ids, err := svc.Auth.Throwaway(ctx, E2EPrefix+"%@"+E2EDomain)
		if err != nil {
			return err
		}
		// What the suite's admins authored goes with them (posts, course maps, e2e-* lessons and labs, the
		// uploads they made): none of it would otherwise leave when the account does.
		if len(ids) > 0 {
			marks, args := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ","), make([]any, len(ids))
			for i, id := range ids {
				args[i] = id
			}
			for _, q := range []string{
				"DELETE FROM posts WHERE created_by IN (" + marks + ")",
				"DELETE FROM course_graphs WHERE updated_by IN (" + marks + ")",
				"DELETE FROM lesson_media WHERE uploaded_by IN (" + marks + ")",
			} {
				if _, err := a.DB.ExecContext(ctx, q, args...); err != nil {
					return err
				}
			}
		}
		for _, q := range []string{
			"DELETE FROM posts WHERE slug LIKE '" + E2EPrefix + "%'",
			"DELETE FROM lessons WHERE slug LIKE '" + E2EPrefix + "%'",
			"DELETE FROM courses WHERE slug LIKE '" + E2EPrefix + "%'",
			"DELETE FROM labs WHERE slug LIKE '" + E2EPrefix + "%'",
		} {
			if _, err := a.DB.ExecContext(ctx, q); err != nil {
				return err
			}
		}
		for _, id := range ids {
			if err := svc.Auth.DeleteUser(ctx, id); err != nil {
				return err
			}
		}
		// Repeated runs register more accounts than the register limit allows; clearing the stored
		// windows is allowed here only because this command refuses every other environment.
		res, err := a.DB.ExecContext(ctx, "DELETE FROM rate_limits")
		if err != nil {
			return err
		}
		cleared, _ := res.RowsAffected()
		return json.NewEncoder(w).Encode(map[string]int64{"deleted": int64(len(ids)), "rate_limits_cleared": cleared})
	}
	if learners < 0 || learners > 20 || admins < 0 || admins > 20 {
		return errors.New("--learners and --admins must be whole numbers from 0 to 20")
	}
	password, err := randomPassword(20)
	if err != nil {
		return err
	}
	run := time.Now().UTC().Format("20060102150405") + "-" + randomLower(4)
	out := struct {
		Password string   `json:"password"`
		Learners []string `json:"learners"`
		Admins   []string `json:"admins"`
	}{Password: password, Learners: []string{}, Admins: []string{}}
	create := func(kind string, i int) (string, error) {
		email := fmt.Sprintf("%s%s-%s-%d@%s", E2EPrefix, kind, run, i, E2EDomain)
		_, err := svc.Auth.Register(ctx, auth.Registration{
			Name:  fmt.Sprintf("E2E %s %d", map[string]string{"learner": "Learner", "admin": "Admin"}[kind], i+1),
			Email: email, Password: password, Confirmation: password, Locale: "en",
		})
		return email, err
	}
	for i := range learners {
		email, err := create("learner", i)
		if err != nil {
			return err
		}
		out.Learners = append(out.Learners, email)
	}
	for i := range admins {
		email, err := create("admin", i)
		if err != nil {
			return err
		}
		if _, err := a.promote(ctx, svc, email); err != nil {
			return err
		}
		out.Admins = append(out.Admins, email)
	}
	// The password of a throwaway account is the point of this output: the suite reads it.
	return json.NewEncoder(w).Encode(out) //nolint:gosec // G117, see above
}

const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// randomPassword is n random letters and digits that always include both a letter and a digit.
func randomPassword(n int) (string, error) {
	b := make([]byte, n)
	for i := range b {
		c, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return "", err
		}
		b[i] = alphabet[c.Int64()]
	}
	b[0], b[1] = 'a'+b[0]%26, '0'+b[1]%10
	return string(b), nil
}

func randomLower(n int) string {
	b := make([]byte, n)
	for i := range b {
		c, _ := rand.Int(rand.Reader, big.NewInt(26))
		b[i] = 'a' + byte(c.Int64()) //nolint:gosec // 0 to 25
	}
	return string(b)
}

func ptr[T any](v T) *T { return &v }

// promote makes the account an admin and records `user.promoted_from_cli` in the same transaction.
func (a *App) promote(ctx context.Context, svc *Services, email string) (changed bool, err error) {
	tx, err := a.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	p, changed, err := svc.Auth.PromoteIn(ctx, tx, email)
	if err != nil || !changed {
		return false, err
	}
	if err := svc.Admin.Record(ctx, tx, admin.Entry{Action: "user.promoted_from_cli", SubjectType: "user", SubjectID: &p.ID,
		Changes: map[string]any{"role": []string{p.From, "admin"}, "suspension_lifted": p.LiftedSuspension}}); err != nil {
		return false, err
	}
	return true, tx.Commit()
}
