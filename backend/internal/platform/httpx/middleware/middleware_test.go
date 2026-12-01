package middleware

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"cybercompass/internal/platform/httpx"
)

const frontend = "http://localhost:3000"

var ok = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

func crossOrigin(t *testing.T) http.Handler {
	t.Helper()
	mw, err := CrossOrigin([]string{frontend, "https://app.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	return mw(ok)
}

// Owner requirement (go-migration-plan J): the three cases below, plus safe methods.
func TestCrossOriginAllowsTheFrontendOrigin(t *testing.T) {
	req := httptest.NewRequest("POST", "http://localhost:8000/api/v1/auth/login", nil)
	req.Header.Set("Origin", frontend)
	req.Header.Set("Sec-Fetch-Site", "same-site") // localhost:3000 -> localhost:8000
	rec := httptest.NewRecorder()
	crossOrigin(t).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("frontend origin refused: %d %s", rec.Code, rec.Body.String())
	}
}

func TestCrossOriginRefusesAnUnknownOrigin(t *testing.T) {
	for _, headers := range []map[string]string{
		{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"},
		{"Origin": "https://evil.example"}, // an older browser without Sec-Fetch-Site
		{"Sec-Fetch-Site": "cross-site"},
	} {
		req := httptest.NewRequest("POST", "http://localhost:8000/api/v1/me/password", nil)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		crossOrigin(t).ServeHTTP(rec, req)
		var p httpx.Problem
		_ = json.Unmarshal(rec.Body.Bytes(), &p)
		if rec.Code != http.StatusForbidden || p.Code != "cross_origin" {
			t.Errorf("%v: want 403 cross_origin, got %d %s", headers, rec.Code, rec.Body.String())
		}
	}
}

func TestCrossOriginAllowsServerToServerRequests(t *testing.T) {
	// The Next.js server: no Origin, no Sec-Fetch-Site (not a browser, so no ambient cookies to ride).
	req := httptest.NewRequest("POST", "http://api:8080/api/v1/search", nil)
	req.Header.Set("X-Internal-Token", "secret")
	rec := httptest.NewRecorder()
	crossOrigin(t).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("server-to-server request refused: %d", rec.Code)
	}
}

func TestCrossOriginLetsSafeMethodsThrough(t *testing.T) {
	req := httptest.NewRequest("GET", "http://localhost:8000/api/v1/courses", nil)
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	crossOrigin(t).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET refused: %d", rec.Code)
	}
}

func TestCrossOriginRejectsAMalformedTrustedOrigin(t *testing.T) {
	if _, err := CrossOrigin([]string{"localhost:3000/path"}); err == nil {
		t.Fatal("want an error for a value that is not an origin")
	}
}

func TestCORS(t *testing.T) {
	h := CORS([]string{frontend})(ok)

	req := httptest.NewRequest("GET", "/api/v1/courses", nil)
	req.Header.Set("Origin", frontend)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("Access-Control-Allow-Origin") != frontend || rec.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Errorf("listed origin: %v", rec.Header())
	}
	if rec.Header().Get("Access-Control-Expose-Headers") != "Retry-After" {
		t.Error("Retry-After not exposed")
	}

	pre := httptest.NewRequest("OPTIONS", "/api/v1/auth/login", nil)
	pre.Header.Set("Origin", frontend)
	pre.Header.Set("Access-Control-Request-Method", "POST")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, pre)
	if rec.Code != http.StatusNoContent || !strings.Contains(rec.Header().Get("Access-Control-Allow-Methods"), "POST") ||
		rec.Header().Get("Access-Control-Max-Age") != "600" {
		t.Errorf("preflight: %d %v", rec.Code, rec.Header())
	}

	other := httptest.NewRequest("GET", "/api/v1/courses", nil)
	other.Header.Set("Origin", "https://evil.example")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, other)
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("an unlisted origin got CORS headers")
	}
	if !strings.Contains(rec.Header().Get("Vary"), "Origin") {
		t.Error("Vary: Origin missing")
	}
}

func TestTrustProxy(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/24"), netip.MustParsePrefix("fd00::/8")}
	var got string
	h := TrustProxy(trusted)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = ClientIP(r) }))
	cases := []struct{ name, remote, xff, want string }{
		{"no header", "10.0.0.2:5000", "", "10.0.0.2"},
		{"the ALB appended the client", "10.0.0.2:5000", "203.0.113.7", "203.0.113.7"},
		{"the client forged an entry on the left", "10.0.0.2:5000", "1.2.3.4, 203.0.113.7", "203.0.113.7"},
		{"a second trusted proxy is skipped", "10.0.0.2:5000", "203.0.113.7, 10.0.0.9", "203.0.113.7"},
		{"the client forged a trusted address on the left", "10.0.0.2:5000", "10.0.0.50, 203.0.113.7", "203.0.113.7"},
		{"several header lines are one list", "10.0.0.2:5000", "", "198.51.100.4"},
		{"garbage ends the walk", "10.0.0.2:5000", "garbage", "10.0.0.2"},
		{"garbage left of a good entry is not read", "10.0.0.2:5000", "garbage, 203.0.113.7", "203.0.113.7"},
		{"every entry trusted", "10.0.0.2:5000", "10.0.0.7, 10.0.0.9", "10.0.0.2"},
		{"an untrusted peer cannot spoof", "198.51.100.9:5000", "203.0.113.7", "198.51.100.9"},
		{"an untrusted peer cannot rotate values", "198.51.100.9:5000", "1.1.1.1, 2.2.2.2", "198.51.100.9"},
		{"a trusted IPv6 peer", "[fd00::1]:5000", "2001:db8::7", "2001:db8::7"},
		{"an IPv4-mapped address in the header", "10.0.0.2:5000", "::ffff:203.0.113.7", "203.0.113.7"},
	}
	for _, c := range cases {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = c.remote
		if c.xff != "" {
			req.Header.Set("X-Forwarded-For", c.xff)
		}
		if c.name == "several header lines are one list" {
			req.Header.Add("X-Forwarded-For", "9.9.9.9")
			req.Header.Add("X-Forwarded-For", "198.51.100.4")
		}
		h.ServeHTTP(httptest.NewRecorder(), req)
		if got != c.want {
			t.Errorf("%s: remote %s xff %q: got %s, want %s", c.name, c.remote, c.xff, got, c.want)
		}
	}
}

func TestWithNoTrustedProxiesTheHeaderIsNeverRead(t *testing.T) {
	var got string
	h := TrustProxy(nil)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = ClientIP(r) }))
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.0.0.2:5000"
	req.Header.Set("X-Forwarded-For", "203.0.113.7")
	h.ServeHTTP(httptest.NewRecorder(), req)
	if got != "10.0.0.2" {
		t.Fatalf("got %s", got)
	}
}

func TestSecurityHeaders(t *testing.T) {
	rec := httptest.NewRecorder()
	SecurityHeaders(true)(ok).ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/health", nil))
	for name, want := range map[string]string{
		"Content-Security-Policy":      "default-src 'none'; frame-ancestors 'none'; base-uri 'none'",
		"Cross-Origin-Resource-Policy": "same-site",
		"X-Content-Type-Options":       "nosniff",
		"X-Frame-Options":              "DENY",
		"Strict-Transport-Security":    "max-age=31536000; includeSubDomains",
	} {
		if got := rec.Header().Get(name); got != want {
			t.Errorf("%s: got %q", name, got)
		}
	}
	rec = httptest.NewRecorder()
	SecurityHeaders(false)(ok).ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/health", nil))
	if rec.Header().Get("Strict-Transport-Security") != "" {
		t.Error("HSTS outside production")
	}
}

func TestRecoverAnswersAProblem(t *testing.T) {
	rec := httptest.NewRecorder()
	Recover(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") })).
		ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "server_error") ||
		strings.Contains(rec.Body.String(), "boom") {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}

func TestLimitBodyAnswers413(t *testing.T) {
	h := LimitBody(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.ReadAll(r.Body); err != nil {
			httpx.WriteError(w, r, err)
		}
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/", strings.NewReader(strings.Repeat("x", MaxBodyBytes+1))))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestNetKeyGroupsIPv6ByPrefix(t *testing.T) {
	for in, want := range map[string]string{
		"203.0.113.7":                    "203.0.113.7",
		"2001:db8:1:2::1":                "2001:db8:1:2::/64",
		"2001:db8:1:2:ffff:ffff:ffff:ff": "2001:db8:1:2::/64",
		"2001:db8:1:3::1":                "2001:db8:1:3::/64",
		"::ffff:203.0.113.7":             "203.0.113.7",
		"not an address":                 "not an address",
	} {
		if got := NetKey(in); got != want {
			t.Errorf("NetKey(%q) = %q, want %q", in, got, want)
		}
	}
}
