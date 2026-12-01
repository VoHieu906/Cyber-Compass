package ratelimit

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strconv"
	"time"

	"github.com/getkin/kin-openapi/openapi3"

	"cybercompass/internal/platform/auth"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/httpx/middleware"
)

// Extension is the operation field that names a limit: `x-rate-limit: login`.
const Extension = "x-rate-limit"

// Limiters decide the named limits. Every operation also passes through "api".
type Limiters struct {
	Memory *Memory
	Window Window
	// InternalToken, when set, lets a guest that sends it as X-Internal-Token skip the "api"
	// limit: the Next.js server's public reads all come from one address (SECURITY_REVIEW S8).
	InternalToken string
}

type policy struct {
	max    int
	window time.Duration
	stored bool // true: MySQL window; false: in memory per instance
	key    func(r *http.Request, p *auth.Principal) string
}

func who(r *http.Request, p *auth.Principal) string {
	if p != nil {
		return strconv.FormatUint(p.UserID, 10)
	}
	return middleware.ClientKey(r)
}

func by(prefix string) func(r *http.Request, p *auth.Principal) string {
	return func(r *http.Request, p *auth.Principal) string { return prefix + who(r, p) }
}

// policies are the limits of A.3 and D.6. Security limits are stored (J4); throughput ones are not.
var policies = map[string]policy{
	"api":               {120, time.Minute, false, by("api:")},
	"admin":             {120, time.Minute, false, by("admin:")},
	"uploads":           {10, time.Minute, false, by("uploads:")},
	"lab-actions":       {60, time.Minute, false, by("lab:")},
	"search":            {60, time.Minute, false, by("search:")},
	"exercise-attempts": {20, time.Minute, false, by("exercise:")},

	"login":    {20, time.Minute, true, func(r *http.Request, _ *auth.Principal) string { return "login:" + middleware.ClientKey(r) }},
	"register": {10, time.Hour, true, func(r *http.Request, _ *auth.Principal) string { return "register:" + middleware.ClientKey(r) }},
	"password": {5, time.Minute, true, func(r *http.Request, p *auth.Principal) string {
		id := "guest"
		if p != nil {
			id = strconv.FormatUint(p.UserID, 10)
		}
		return "password:" + id + "|" + middleware.ClientKey(r)
	}},
}

// Known reports whether name is a limit the gate can apply (a test checks every `x-rate-limit`
// in the contract against it).
func Known(name string) bool { _, ok := policies[name]; return ok }

// Gate applies the "api" limit and the operation's named limit.
func (l *Limiters) Gate() httpx.Gate {
	return func(r *http.Request, op *openapi3.Operation) *httpx.Problem {
		p, _ := auth.From(r.Context())
		names := []string{"api"}
		if v, ok := op.Extensions[Extension]; ok {
			if name, ok := v.(string); ok {
				names = append(names, name)
			}
		}
		for _, name := range names {
			if name == "api" && p == nil && l.InternalToken != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Internal-Token")), []byte(l.InternalToken)) == 1 {
				continue
			}
			pol, ok := policies[name]
			if !ok {
				return httpx.NewProblem(http.StatusInternalServerError)
			}
			if problem := l.check(r.Context(), pol, pol.key(r, p)); problem != nil {
				return problem
			}
		}
		return nil
	}
}

func (l *Limiters) check(ctx context.Context, pol policy, key string) *httpx.Problem {
	var (
		ok    bool
		retry time.Duration
	)
	if pol.stored {
		var err error
		if ok, retry, err = l.Window.Hit(ctx, key, pol.max, pol.window); err != nil {
			return httpx.NewProblem(http.StatusServiceUnavailable)
		}
	} else {
		ok, retry = l.Memory.Allow(key, pol.max)
	}
	if ok {
		return nil
	}
	p := httpx.NewProblem(http.StatusTooManyRequests)
	p.RetryAfter = retry
	return p
}
