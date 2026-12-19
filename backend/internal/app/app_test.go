package app

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"cybercompass/api"
	"cybercompass/internal/platform/apispec"
	"cybercompass/internal/platform/buildinfo"
	"cybercompass/internal/platform/config"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/ratelimit"
	"cybercompass/testkit"
)

func router(t *testing.T, env string) http.Handler {
	t.Helper()
	cfg, err := config.Load(func(k string) string {
		return map[string]string{"APP_ENV": env, "CORS_ALLOWED_ORIGINS": "http://localhost:3000"}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	a := &App{Config: cfg, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), DB: testkit.NewDB(t)}
	h, err := a.Router()
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func do(h http.Handler, method, path string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://localhost:8000"+path, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func problemCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != httpx.ProblemContentType {
		t.Fatalf("content type %q for %d", ct, rec.Code)
	}
	var p httpx.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	return p.Code
}

// The health report carries what the build stamped into the binary (-ldflags -X).
func TestUpAndHealth(t *testing.T) {
	v, c, b := buildinfo.Version, buildinfo.Commit, buildinfo.BuildTime
	t.Cleanup(func() { buildinfo.Version, buildinfo.Commit, buildinfo.BuildTime = v, c, b })
	buildinfo.Version, buildinfo.Commit, buildinfo.BuildTime = "1.1.0", "abc1234", "2026-12-20T09:30:00Z"
	h := router(t, config.EnvTesting)
	if rec := do(h, "GET", "/up", nil); rec.Code != http.StatusOK {
		t.Fatalf("/up: %d", rec.Code)
	}
	rec := do(h, "GET", "/api/v1/health", nil)
	var body struct{ Data map[string]string }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if body.Data["status"] != "ok" || body.Data["database"] != "ok" || body.Data["version"] != "1.1.0" ||
		body.Data["sha"] != "abc1234" || body.Data["built_at"] != "2026-12-20T09:30:00Z" {
		t.Fatalf("got %v", body.Data)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("security headers missing on a module route")
	}
}

func TestUnknownRoutesAndMethodsAnswerProblems(t *testing.T) {
	h := router(t, config.EnvTesting)
	if rec := do(h, "GET", "/api/v1/nope", nil); rec.Code != 404 || problemCode(t, rec) != "not_found" {
		t.Fatalf("404: %d", rec.Code)
	}
	if rec := do(h, "DELETE", "/api/v1/health", nil); rec.Code != 405 || problemCode(t, rec) != "method_not_allowed" {
		t.Fatalf("405: %d", rec.Code)
	}
}

// The cross-origin check runs before routing, so it guards every route, existing or not.
func TestCrossOriginProtectionInTheRouter(t *testing.T) {
	h := router(t, config.EnvTesting)
	evil := do(h, "POST", "/api/v1/health", map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"})
	if evil.Code != http.StatusForbidden || problemCode(t, evil) != "cross_origin" {
		t.Fatalf("unknown origin: %d", evil.Code)
	}
	frontend := do(h, "POST", "/api/v1/health", map[string]string{"Origin": "http://localhost:3000", "Sec-Fetch-Site": "same-site"})
	if frontend.Code != http.StatusMethodNotAllowed {
		t.Fatalf("frontend origin should pass the check and reach routing (405), got %d", frontend.Code)
	}
	server := do(h, "POST", "/api/v1/health", nil)
	if server.Code != http.StatusMethodNotAllowed {
		t.Fatalf("server-to-server request should pass the check, got %d", server.Code)
	}
}

func TestDocsOnlyOutsideProduction(t *testing.T) {
	if rec := do(router(t, config.EnvTesting), "GET", "/docs/api.json", nil); rec.Code != 200 {
		t.Fatalf("docs in testing: %d", rec.Code)
	}
	if rec := do(router(t, config.EnvProduction), "GET", "/docs/api", nil); rec.Code != 404 {
		t.Fatalf("docs in production: %d", rec.Code)
	}
}

// Route inventory: every routed operation is in the contract and every operation in the contract
// is routed, so the spec, the generated types and the server never drift apart.
func TestRouteInventoryMatchesTheContract(t *testing.T) {
	doc, err := apispec.Load(api.OpenAPI)
	if err != nil {
		t.Fatal(err)
	}
	var inSpec []string
	for path, item := range doc.Paths.Map() {
		for method := range item.Operations() {
			inSpec = append(inSpec, method+" "+path)
		}
	}
	var routed []string
	mux := router(t, config.EnvProduction).(chi.Routes)
	_ = chi.Walk(mux, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		routed = append(routed, method+" "+route)
		return nil
	})
	slices.Sort(inSpec)
	slices.Sort(routed)
	if !slices.Equal(inSpec, routed) {
		t.Fatalf("routes and contract differ\n routed: %s\n in spec: %s", strings.Join(routed, ", "), strings.Join(inSpec, ", "))
	}
}

// The committed bundle must be what the module specs produce (CI also regenerates and diffs).
func TestBundleIsCurrent(t *testing.T) {
	out, _, err := apispec.BundleDir("../..")
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != string(api.OpenAPI) {
		t.Fatal("api/openapi.json is out of date: run go generate ./... in backend/")
	}
}

// A route is public only on purpose: every operation either declares `security` or is listed here
// (SECURITY_REVIEW: a new public route goes on this list in the commit that adds it). Rate limit
// names and security schemes it uses must exist.
func TestOperationsDeclareAccessOnPurpose(t *testing.T) {
	doc, err := apispec.Load(api.OpenAPI)
	if err != nil {
		t.Fatal(err)
	}
	public := map[string]bool{
		"GET /up": true, "GET /api/v1/health": true,
		"POST /api/v1/auth/register": true, "POST /api/v1/auth/login": true,
		"POST /api/v1/auth/forgot-password": true, "POST /api/v1/auth/reset-password": true,
		"GET /api/v1/domains": true, "GET /api/v1/courses": true, "GET /api/v1/courses/{slug}": true,
		"GET /api/v1/careers": true, "GET /api/v1/careers/{slug}": true,
		"GET /api/v1/posts": true, "GET /api/v1/posts/{slug}": true, "GET /api/v1/search": true,
	}
	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			id := method + " " + path
			secured := op.Security != nil && len(*op.Security) > 0
			if !secured && !public[id] {
				t.Errorf("%s declares no security and is not on the public list", id)
			}
			if secured && public[id] {
				t.Errorf("%s is on the public list but declares security", id)
			}
			if secured {
				for _, req := range *op.Security {
					for name := range req {
						if doc.Components.SecuritySchemes[name] == nil {
							t.Errorf("%s uses the undeclared security scheme %s", id, name)
						}
					}
				}
			}
			if name, ok := op.Extensions[ratelimit.Extension]; ok {
				if s, _ := name.(string); !ratelimit.Known(s) {
					t.Errorf("%s names the unknown rate limit %v", id, name)
				}
			}
		}
	}
}

// The route inventory's second half (SECURITY_REVIEW S1, D84): a route that is expensive, writes
// as an admin, takes a file or guards an account has the limiter that belongs to it.
func TestExpensiveRoutesHaveTheirLimiters(t *testing.T) {
	doc, err := apispec.Load(api.OpenAPI)
	if err != nil {
		t.Fatal(err)
	}
	must := map[string]string{
		"POST /api/v1/auth/login": "login", "POST /api/v1/auth/register": "register", "GET /api/v1/search": "search",
		"PUT /api/v1/me/password": "password",
	}
	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			id := method + " " + path
			got, _ := op.Extensions[ratelimit.Extension].(string)
			if want, ok := must[id]; ok && got != want {
				t.Errorf("%s has the limit %q, want %q", id, got, want)
			}
			if strings.HasPrefix(path, "/api/v1/admin/") {
				admin := false
				for _, req := range *op.Security {
					_, admin = req["adminSession"]
				}
				if op.Security == nil || !admin {
					t.Errorf("%s is under /admin/ but does not require adminSession", id)
				}
				if got != "admin" && got != "uploads" && got != "lab-actions" {
					t.Errorf("%s is an admin route with the limit %q (want admin; uploads for a file, lab-actions for a preview step)", id, got)
				}
			}
			if op.RequestBody != nil && op.RequestBody.Value != nil && op.RequestBody.Value.Content.Get("multipart/form-data") != nil && got != "uploads" {
				t.Errorf("%s takes a file but has the limit %q (want uploads)", id, got)
			}
		}
	}
}
