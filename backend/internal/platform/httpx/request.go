package httpx

import (
	"context"
	"net/http"
)

type requestKey struct{}

// WithRequest makes the request reachable from its context. The generated strict handlers pass
// handlers a context only; handlers that need the client address, the user agent or
// Accept-Language read them through RequestFrom.
func WithRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestKey{}, r)))
	})
}

// RequestFrom is the request a handler is serving (nil outside a request, in tests).
func RequestFrom(ctx context.Context) *http.Request {
	r, _ := ctx.Value(requestKey{}).(*http.Request)
	return r
}
