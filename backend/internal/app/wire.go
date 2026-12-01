package app

import (
	"context"
	"database/sql"

	"cybercompass/internal/auth"
	"cybercompass/internal/blog"
	"cybercompass/internal/careers"
	"cybercompass/internal/catalog"
	"cybercompass/internal/content"
	"cybercompass/internal/platform/ratelimit"
	"cybercompass/internal/platform/storage"
	"cybercompass/internal/profile"
	"cybercompass/internal/search"
)

// Services are the modules and platform services every entry point (the server, the commands, the
// tests) builds the same way. This file is where modules meet: each module declares what it needs
// in its deps.go, and the adapters below implement it over the module that provides it.
type Services struct {
	Auth    *auth.Service
	Profile *profile.Service
	Limits  *ratelimit.Limiters
	Content *content.Service
	Catalog *catalog.Service
	Careers *careers.Service
	Blog    *blog.Service
	Search  *search.Service
}

// Services wires the modules over the app's database.
func (a *App) Services() (*Services, error) {
	disk, err := a.Disk(context.Background())
	if err != nil {
		return nil, err
	}
	window := ratelimit.Window{DB: a.DB}
	accounts := &accountsForProfile{}
	prof := profile.New(a.DB, accounts, disk)
	au := auth.New(a.DB, a.Config.Session, prof, window, auth.ResetConfig{FrontendURL: a.Config.FrontendURL})
	accounts.svc = au
	cont, err := a.Content(context.Background())
	if err != nil {
		return nil, err
	}
	cat := catalog.New(a.DB, cont)
	return &Services{
		Content: cont,
		Catalog: cat,
		Careers: careers.New(a.DB, &coursesForCareers{cat}),
		Blog:    blog.New(a.DB, cont, disk),
		Search:  search.New(a.DB),
		Auth:    au,
		Profile: prof,
		Limits:  &ratelimit.Limiters{Memory: ratelimit.NewMemory(), Window: window, InternalToken: a.Config.InternalAPIToken},
	}, nil
}

// Disk is the uploads disk: a local directory served under /storage in development, or the S3
// bucket (UPLOADS_DISK=s3). Content images and avatars are stored through it.
func (a *App) Disk(ctx context.Context) (storage.Disk, error) {
	if a.Config.UploadsDisk == "s3" {
		return storage.NewS3(ctx, a.Config.S3)
	}
	return storage.Local{Root: a.Config.UploadsRoot, BaseURL: a.Config.URL + "/storage"}, nil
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

// coursesForCareers implements careers.Courses over the catalog: the course card has one builder.
type coursesForCareers struct{ cat *catalog.Service }

func (c *coursesForCareers) InDomains(ctx context.Context, ids []uint64) ([]careers.SuggestedCourse, error) {
	found, err := c.cat.InDomains(ctx, ids)
	out := make([]careers.SuggestedCourse, len(found))
	for i, f := range found {
		out[i] = careers.SuggestedCourse{Course: f.Course, DomainID: f.DomainID, Difficulty: f.Difficulty}
	}
	return out, err
}
