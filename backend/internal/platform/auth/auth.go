// Package auth is the HTTP side of opaque sessions (go-migration-plan D.1): the cookie, the token
// and its stored id, the middleware that turns a cookie into a Principal, and the Gate that
// enforces the `security` the OpenAPI contract declares for an operation. It holds no SQL: the auth
// module resolves a session id to a user and implements Resolver; the composition root connects the two.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"time"

	"github.com/getkin/kin-openapi/openapi3"

	"cybercompass/internal/platform/config"
	"cybercompass/internal/platform/httpx"
)

// Roles and the two security schemes api/common.yaml declares.
const (
	RoleAdmin = "admin"

	SchemeUser  = "sessionCookie" // any signed-in user
	SchemeAdmin = "adminSession"  // a signed-in admin
)

// Principal is who a request acts for.
type Principal struct {
	UserID    uint64
	Role      string
	SessionID string // the stored id (SHA-256 of the token), not the token
}

// Resolver turns a stored session id into its principal. It returns nil, nil when there is no live
// session (unknown, expired, or the user is suspended).
type Resolver interface {
	Resolve(ctx context.Context, sessionID string) (*Principal, error)
}

type principalKey struct{}

// WithPrincipal returns ctx carrying p.
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// From is the signed-in principal of a request, if any.
func From(ctx context.Context) (*Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(*Principal)
	return p, ok && p != nil
}

// NewToken makes a session token (32 random bytes, base64url, for the cookie) and its stored id.
func NewToken() (token, id string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, ID(token), nil
}

// ID is the stored id of a token: its SHA-256 in hex, so a database leak gives no usable session.
func ID(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Authenticate puts the session's principal in the request context when the cookie names a live
// session. It never refuses a request: refusing is the Gate's job, per operation.
func Authenticate(cfg config.Session, res Resolver) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(cfg.Cookie)
			if err != nil || c.Value == "" || len(c.Value) > 128 {
				next.ServeHTTP(w, r)
				return
			}
			p, err := res.Resolve(r.Context(), ID(c.Value))
			if err != nil {
				httpx.WriteError(w, r, err)
				return
			}
			if p == nil {
				// A dead cookie is cleared, so the browser stops sending it.
				ClearCookie(w, cfg)
				next.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
		})
	}
}

// Gate enforces the contract's `security`: an operation (or, without its own, the document) that
// names SchemeUser needs a signed-in user (401), SchemeAdmin an admin (403 for a learner, decided
// before any id lookup so nothing leaks about which records exist). No requirement, or an empty
// list, means public.
func Gate(doc *openapi3.T) httpx.Gate {
	return func(r *http.Request, op *openapi3.Operation) *httpx.Problem {
		reqs := op.Security
		if reqs == nil {
			reqs = &doc.Security
		}
		need := ""
		for _, req := range *reqs {
			for name := range req {
				switch {
				case name == SchemeAdmin:
					need = SchemeAdmin
				case name == SchemeUser && need == "":
					need = SchemeUser
				}
			}
		}
		if need == "" {
			return nil
		}
		p, ok := From(r.Context())
		if !ok {
			return httpx.ErrUnauthorized
		}
		if need == SchemeAdmin && p.Role != RoleAdmin {
			return httpx.ErrForbidden
		}
		return nil
	}
}

// CookieHeader is the Set-Cookie value that starts the session; remember and expires as in SetCookie.
// Handlers generated from the contract return it as a response header.
func CookieHeader(cfg config.Session, token string, remember bool, expires time.Time) string {
	c := cookie(cfg, token) //nolint:gosec // G124: flags are set in cookie(), from configuration
	if remember {
		c.Expires, c.MaxAge = expires, int(time.Until(expires).Seconds())
	}
	return c.String()
}

// ClearCookieHeader is the Set-Cookie value that drops the session cookie.
func ClearCookieHeader(cfg config.Session) string {
	c := cookie(cfg, "") //nolint:gosec // G124: flags are set in cookie(), from configuration
	c.MaxAge = -1
	return c.String()
}

// SetCookie sends the session cookie. A "remember me" session is persistent until expires; any
// other lives as long as the browser session.
func SetCookie(w http.ResponseWriter, cfg config.Session, token string, remember bool, expires time.Time) {
	w.Header().Add("Set-Cookie", CookieHeader(cfg, token, remember, expires))
}

// ClearCookie tells the browser to drop the session cookie.
func ClearCookie(w http.ResponseWriter, cfg config.Session) {
	w.Header().Add("Set-Cookie", ClearCookieHeader(cfg))
}

func cookie(cfg config.Session, value string) *http.Cookie {
	// Secure follows SESSION_SECURE_COOKIE (true in production, false for plain http locally).
	return &http.Cookie{ //nolint:gosec // G124 sees a configured Secure flag as a possibly missing one
		Name: cfg.Cookie, Value: value, Path: "/", Domain: cfg.Domain,
		HttpOnly: true, Secure: cfg.Secure, SameSite: http.SameSiteLaxMode,
	}
}
