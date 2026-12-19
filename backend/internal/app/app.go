// Package app is the composition root: it builds the platform services and the modules, connects
// modules through the interfaces they declare (deps.go in each module) and assembles the HTTP
// router. It is the only package that imports more than one module.
package app

import (
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"cybercompass/api"
	"cybercompass/internal/admin"
	"cybercompass/internal/assessment"
	"cybercompass/internal/auth"
	"cybercompass/internal/blog"
	"cybercompass/internal/careers"
	"cybercompass/internal/catalog"
	"cybercompass/internal/content"
	"cybercompass/internal/labs"
	"cybercompass/internal/learning"
	"cybercompass/internal/notifications"
	"cybercompass/internal/platform/apispec"
	pauth "cybercompass/internal/platform/auth"
	"cybercompass/internal/platform/buildinfo"
	"cybercompass/internal/platform/config"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/httpx/middleware"
	"cybercompass/internal/profile"
	"cybercompass/internal/progress"
	"cybercompass/internal/roadmap"
	"cybercompass/internal/search"
	"cybercompass/internal/system"
)

// App holds what the subcommands need.
type App struct {
	Config config.Config
	Logger *slog.Logger
	DB     *sql.DB

	services *Services // built once, so the router and a caller share one event bus
}

// Router builds the HTTP handler: global middleware, then every module under its full paths.
func (a *App) Router() (http.Handler, error) {
	doc, err := apispec.Load(api.OpenAPI)
	if err != nil {
		return nil, fmt.Errorf("api/openapi.json: %w (run go generate ./...)", err)
	}
	crossOrigin, err := middleware.CrossOrigin(a.Config.Origins)
	if err != nil {
		return nil, fmt.Errorf("trusted origins: %w", err)
	}

	svc, err := a.Services()
	if err != nil {
		return nil, err
	}
	r := chi.NewRouter()
	r.Use(
		middleware.TrustProxy(a.Config.TrustedProxies),
		middleware.AccessLog(a.Logger), // outside Recover, so a request that panicked is logged as a 500
		middleware.Recover,
		middleware.SecurityHeaders(a.Config.IsProduction()),
		middleware.CORS(a.Config.Origins),
		crossOrigin,
		middleware.LimitBody,
		httpx.WithRequest,
		pauth.Authenticate(a.Config.Session, svc.Auth),
		// Before routing: access (security) and rate limits, then parameters and bodies, are all
		// decided from the contract before generated code binds anything.
		httpx.ValidateRequests(doc, r, svc.Limits.Gate(), pauth.Gate(doc)),
	)
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteProblem(w, httpx.NewProblem(http.StatusNotFound))
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteProblem(w, httpx.NewProblem(http.StatusMethodNotAllowed))
	})

	system.Mount(r, system.NewService(a.DB, system.Build{Version: a.Config.Version, Commit: buildinfo.Commit, BuiltAt: buildinfo.BuildTime}))
	auth.Mount(r, svc.Auth, a.Config.Session)
	profile.Mount(r, svc.Profile, a.Config.Session)
	catalog.Mount(r, svc.Catalog)
	careers.Mount(r, svc.Careers)
	blog.Mount(r, svc.Blog)
	search.Mount(r, svc.Search)
	learning.Mount(r, svc.Learning)
	assessment.Mount(r, svc.Assessment)
	roadmap.Mount(r, svc.Roadmap)
	progress.Mount(r, svc.Progress)
	notifications.Mount(r, svc.Notifications)
	labs.Mount(r, svc.Labs, svc.LabAdmin)
	admin.Mount(r, svc.Admin)
	content.Mount(r, svc.Authoring, svc.Packages, svc.Transfers)

	if !a.Config.IsProduction() {
		if a.Config.UploadsDisk == "public" {
			r.Get("/storage/*", localFiles(a.Config.UploadsRoot).ServeHTTP)
		}
		mountDocs(r)
	}
	return r, nil
}
