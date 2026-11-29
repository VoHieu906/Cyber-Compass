// Package app is the composition root: it builds the platform services and the modules, connects
// modules through the interfaces they declare (deps.go in each module) and assembles the HTTP
// router. It is the only package that imports more than one module (go-migration-plan D.2).
package app

import (
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"cybercompass/api"
	"cybercompass/internal/platform/apispec"
	"cybercompass/internal/platform/config"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/httpx/middleware"
	"cybercompass/internal/system"
)

// App holds what the subcommands need.
type App struct {
	Config config.Config
	Logger *slog.Logger
	DB     *sql.DB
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

	r := chi.NewRouter()
	r.Use(
		middleware.TrustProxy,
		middleware.AccessLog(a.Logger), // outside Recover, so a request that panicked is logged as a 500
		middleware.Recover,
		middleware.SecurityHeaders(a.Config.IsProduction()),
		middleware.CORS(a.Config.Origins),
		crossOrigin,
		middleware.LimitBody,
		httpx.ValidateRequests(doc, r), // before routing: parameters are checked before generated code binds them
	)
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteProblem(w, httpx.NewProblem(http.StatusNotFound))
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteProblem(w, httpx.NewProblem(http.StatusMethodNotAllowed))
	})

	system.Mount(r, system.NewService(a.DB, a.Config.Version))

	if !a.Config.IsProduction() {
		mountDocs(r)
	}
	return r, nil
}
