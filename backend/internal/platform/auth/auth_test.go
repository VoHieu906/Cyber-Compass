package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"

	"cybercompass/internal/platform/config"
	"cybercompass/internal/platform/httpx"
)

var cfg = config.Session{Cookie: "cc_session", Secure: true, Domain: "example.test"}

func TestTokensAreRandomAndOnlyTheirHashIsStored(t *testing.T) {
	a, ida, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	b, _, _ := NewToken()
	if a == b || len(a) != 43 || ida != ID(a) || len(ida) != 64 || strings.Contains(ida, a) {
		t.Fatalf("%q %q", a, ida)
	}
}

type resolver map[string]*Principal

func (r resolver) Resolve(_ context.Context, id string) (*Principal, error) { return r[id], nil }

func TestAuthenticateSetsThePrincipalAndClearsADeadCookie(t *testing.T) {
	token, id, _ := NewToken()
	h := Authenticate(cfg, resolver{id: {UserID: 7, Role: "learner", SessionID: id}})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p, ok := From(r.Context()); ok {
			w.Header().Set("X-User", string(rune('0'+p.UserID)))
		}
	}))
	call := func(value string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/", nil)
		if value != "" {
			req.AddCookie(&http.Cookie{Name: "cc_session", Value: value})
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	if rec := call(token); rec.Header().Get("X-User") != "7" {
		t.Error("a live session resolves")
	}
	dead := call("not-a-session")
	if dead.Header().Get("X-User") != "" || !strings.Contains(dead.Header().Get("Set-Cookie"), "Max-Age=0") {
		t.Errorf("a dead cookie is cleared: %q", dead.Header().Get("Set-Cookie"))
	}
	if rec := call(""); rec.Header().Get("Set-Cookie") != "" || rec.Header().Get("X-User") != "" {
		t.Error("no cookie, no change")
	}
}

func TestGateEnforcesTheContractsSecurity(t *testing.T) {
	doc := &openapi3.T{}
	user := openapi3.SecurityRequirements{{SchemeUser: {}}}
	admin := openapi3.SecurityRequirements{{SchemeAdmin: {}}}
	public := openapi3.SecurityRequirements{}
	gate := Gate(doc)
	req := func(p *Principal) *http.Request {
		r := httptest.NewRequest("GET", "/", nil)
		if p != nil {
			r = r.WithContext(WithPrincipal(r.Context(), p))
		}
		return r
	}
	learner, admins := &Principal{UserID: 1, Role: "learner"}, &Principal{UserID: 2, Role: RoleAdmin}

	for name, tc := range map[string]struct {
		sec  *openapi3.SecurityRequirements
		who  *Principal
		want *httpx.Problem
	}{
		"no requirement is public":    {nil, nil, nil},
		"empty requirement is public": {&public, nil, nil},
		"user needs a session":        {&user, nil, httpx.ErrUnauthorized},
		"user with a session":         {&user, learner, nil},
		"admin needs a session first": {&admin, nil, httpx.ErrUnauthorized},
		"admin refuses a learner":     {&admin, learner, httpx.ErrForbidden},
		"admin accepts an admin":      {&admin, admins, nil},
		"user route accepts an admin": {&user, admins, nil},
	} {
		got := gate(req(tc.who), &openapi3.Operation{Security: tc.sec})
		if got != tc.want {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}

	// An operation without its own security inherits the document's.
	doc.Security = user
	if gate(req(nil), &openapi3.Operation{}) != httpx.ErrUnauthorized {
		t.Error("the document default applies")
	}
}

func TestCookieAttributes(t *testing.T) {
	set := CookieHeader(cfg, "tok", true, time.Now().Add(48*time.Hour))
	for _, want := range []string{"cc_session=tok", "HttpOnly", "Secure", "SameSite=Lax", "Path=/", "Domain=example.test", "Max-Age=172"} {
		if !strings.Contains(set, want) {
			t.Errorf("%q lacks %s", set, want)
		}
	}
	if strings.Contains(CookieHeader(cfg, "tok", false, time.Time{}), "Max-Age") {
		t.Error("a session cookie has no lifetime")
	}
	if !strings.Contains(ClearCookieHeader(cfg), "Max-Age=0") {
		t.Error("clearing sets Max-Age=0")
	}
}
