// Package middleware holds the global HTTP middleware. Each one does one job; the composition root
// (internal/app) decides the order.
package middleware

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"cybercompass/internal/platform/httpx"
)

// MaxBodyBytes is the largest request body: an 8 MB content-package part or a 5 MB image fits
// with room for multipart framing (the same limit nginx and PHP had, Dockerfile F6).
const MaxBodyBytes = 16 << 20

// Recover turns a panic into a logged 500 problem, so one bad request never kills the process.
func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if err, ok := v.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(v)
				}
				slog.ErrorContext(r.Context(), "panic", "method", r.Method, "path", r.URL.Path, "panic", v, "stack", string(debug.Stack()))
				httpx.WriteProblem(w, httpx.NewProblem(http.StatusInternalServerError))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	return s.ResponseWriter.Write(b)
}

func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// AccessLog writes one line per request. Query strings are left out: they can hold reset tokens.
func AccessLog(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w}
			next.ServeHTTP(rec, r)
			if r.URL.Path == "/up" {
				return // load balancer health checks every few seconds
			}
			logger.LogAttrs(r.Context(), slog.LevelInfo, "http",
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", rec.status),
				slog.Duration("duration", time.Since(start)),
				slog.String("ip", ClientIP(r)),
			)
		})
	}
}

type clientIPKey struct{}

// TrustProxy records the client address. X-Forwarded-For is read only when the direct peer is one
// of the trusted proxies (the ALB's CIDRs, TRUSTED_PROXIES). Then the client is the rightmost
// entry that is not itself a trusted proxy: the one the nearest untrusted hop appended. Entries to
// its left are whatever the client sent and are never used. From any other peer the header is
// ignored and the client is the connection's address (SECURITY_REVIEW S9). An entry that is not an
// address ends the walk and the peer is used.
func TrustProxy(trusted []netip.Prefix) func(http.Handler) http.Handler {
	isTrusted := func(a netip.Addr) bool {
		for _, p := range trusted {
			if p.Contains(a.Unmap()) {
				return true
			}
		}
		return false
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := peerIP(r.RemoteAddr)
			if peer, err := netip.ParseAddr(ip); err == nil && isTrusted(peer) {
				var entries []string
				for _, line := range r.Header.Values("X-Forwarded-For") {
					entries = append(entries, strings.Split(line, ",")...)
				}
				for i := len(entries) - 1; i >= 0; i-- {
					a, err := netip.ParseAddr(strings.TrimSpace(entries[i]))
					if err != nil {
						break
					}
					if !isTrusted(a) {
						ip = a.Unmap().String()
						break
					}
				}
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), clientIPKey{}, ip)))
		})
	}
}

// ClientIP is the address TrustProxy recorded, or the peer when it did not run.
func ClientIP(r *http.Request) string {
	if ip, ok := r.Context().Value(clientIPKey{}).(string); ok {
		return ip
	}
	return peerIP(r.RemoteAddr)
}

// NetKey is the address as a limit counts it: an IPv4 address as it is, an IPv6 address as its /64
// network (one subscriber is usually handed a whole /64, so per-address limits would cost an
// attacker nothing). Anything that is not an address is returned unchanged.
func NetKey(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	if a = a.Unmap(); a.Is4() {
		return a.String()
	}
	p, err := a.Prefix(64)
	if err != nil {
		return ip
	}
	return p.String()
}

// ClientKey is NetKey of the client address: what every IP-based limit keys on.
func ClientKey(r *http.Request) string { return NetKey(ClientIP(r)) }

func peerIP(remoteAddr string) string {
	if host, _, err := net.SplitHostPort(remoteAddr); err == nil {
		return host
	}
	return remoteAddr
}

// CORS lets the frontend origins call the API with cookies. Only listed origins get the headers;
// preflights for them are answered here and never reach a handler.
func CORS(origins []string) func(http.Handler) http.Handler {
	const (
		methods = "GET, POST, PUT, PATCH, DELETE, OPTIONS"
		headers = "Accept, Accept-Language, Content-Type, X-Requested-With"
	)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			w.Header().Add("Vary", "Origin")
			if origin == "" || !slices.Contains(origins, origin) {
				next.ServeHTTP(w, r)
				return
			}
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Credentials", "true")
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				h.Set("Access-Control-Allow-Methods", methods)
				h.Set("Access-Control-Allow-Headers", headers)
				h.Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}
			h.Set("Access-Control-Expose-Headers", "Retry-After")
			next.ServeHTTP(w, r)
		})
	}
}

// CrossOrigin is the CSRF defence (go-migration-plan D.1, D84): the standard library refuses a
// state-changing request whose Sec-Fetch-Site or Origin says it came from another origin, unless
// that origin is one of the frontend origins. Requests carrying neither header (the Next.js server,
// curl) are not browser requests and pass. Refusals are 403 problems with code cross_origin.
func CrossOrigin(trusted []string) (func(http.Handler) http.Handler, error) {
	p := http.NewCrossOriginProtection()
	for _, o := range trusted {
		if err := p.AddTrustedOrigin(o); err != nil {
			return nil, err
		}
	}
	p.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteProblem(w, httpx.NewProblem(http.StatusForbidden).
			WithCode("cross_origin", "Requests from this origin are not allowed."))
	}))
	return p.Handler, nil
}

// SecurityHeaders sets the headers nginx and Laravel used to add (D42): the API returns only JSON,
// so its policy lets nothing load in it or frame it. HSTS only where TLS is guaranteed.
func SecurityHeaders(hsts bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			if !strings.HasPrefix(r.URL.Path, "/docs/") { // the local API viewer is an HTML page
				h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'")
			}
			h.Set("Cross-Origin-Resource-Policy", "same-site")
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("X-Frame-Options", "DENY")
			h.Set("Referrer-Policy", "no-referrer")
			if hsts {
				h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
			}
			next.ServeHTTP(w, r)
		})
	}
}

// LimitBody caps request bodies; reading past the cap fails, and httpx.WriteError answers 413.
func LimitBody(next http.Handler) http.Handler {
	return http.MaxBytesHandler(next, MaxBodyBytes)
}
