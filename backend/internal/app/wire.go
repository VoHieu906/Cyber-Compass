package app

import (
	"context"
	"database/sql"

	"cybercompass/internal/auth"
	"cybercompass/internal/platform/ratelimit"
	"cybercompass/internal/profile"
)

// Services are the modules and platform services every entry point (the server, the commands, the
// tests) builds the same way. This file is where modules meet: each module declares what it needs
// in its deps.go, and the adapters below implement it over the module that provides it.
type Services struct {
	Auth    *auth.Service
	Profile *profile.Service
	Limits  *ratelimit.Limiters
}

// Services wires the modules over the app's database.
func (a *App) Services() *Services {
	window := ratelimit.Window{DB: a.DB}
	accounts := &accountsForProfile{}
	prof := profile.New(a.DB, accounts)
	au := auth.New(a.DB, a.Config.Session, prof, window)
	accounts.svc = au
	return &Services{
		Auth:    au,
		Profile: prof,
		Limits:  &ratelimit.Limiters{Memory: ratelimit.NewMemory(), Window: window, InternalToken: a.Config.InternalAPIToken},
	}
}

// accountsForProfile implements profile.Accounts over the auth module.
type accountsForProfile struct{ svc *auth.Service }

func (a *accountsForProfile) Account(ctx context.Context, id uint64) (profile.Account, error) {
	acc, err := a.svc.Account(ctx, id)
	return profile.Account{
		ID: acc.ID, Name: acc.Name, Email: acc.Email, Role: acc.Role,
		EmailVerifiedAt: acc.EmailVerifiedAt, CreatedAt: acc.CreatedAt,
	}, err
}

func (a *accountsForProfile) Rename(ctx context.Context, tx *sql.Tx, id uint64, name string) error {
	return a.svc.Rename(ctx, tx, id, name)
}

func (a *accountsForProfile) ChangePassword(ctx context.Context, userID uint64, current, next, confirmation string) error {
	return a.svc.ChangePassword(ctx, userID, current, next, confirmation)
}
