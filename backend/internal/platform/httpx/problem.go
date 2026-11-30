// Package httpx holds the HTTP conventions every module shares: problem details for errors
// (RFC 9457, go-migration-plan D.4), request validation against the OpenAPI contract, and the
// middleware in httpx/middleware. The shapes here are described once, in api/common.yaml.
package httpx

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"
)

const ProblemContentType = "application/problem+json"

// Issue is one problem with one input: a dotted path, a stable code the frontend words, its
// parameters and an English message for logs, the CLI and chatbot-facing reports.
type Issue struct {
	Path    string         `json:"path"`
	Code    string         `json:"code"`
	Params  map[string]any `json:"params,omitempty"`
	Message string         `json:"message"`
}

// Problem is the error body of every non-2xx response. It is also a Go error, so services can
// return one and the handler layer writes it unchanged.
type Problem struct {
	Type   string  `json:"type"`
	Status int     `json:"status"`
	Code   string  `json:"code"`
	Title  string  `json:"title"`
	Issues []Issue `json:"issues,omitempty"`

	// RetryAfter, when set, is sent as the Retry-After header (429 answers).
	RetryAfter time.Duration `json:"-"`
}

func (p *Problem) Error() string { return p.Code + ": " + p.Title }

// Status codes and their stable codes and default titles (api/common.yaml lists the same codes).
var statusCodes = map[int]struct{ code, title string }{
	http.StatusBadRequest:            {"bad_request", "The request could not be read."},
	http.StatusUnauthorized:          {"unauthenticated", "Sign in to continue."},
	http.StatusForbidden:             {"forbidden", "You are not allowed to do this."},
	http.StatusNotFound:              {"not_found", "Resource not found."},
	http.StatusMethodNotAllowed:      {"method_not_allowed", "Method not allowed."},
	http.StatusConflict:              {"conflict", "The resource changed or is in a state that does not allow this."},
	http.StatusGone:                  {"gone", "The resource is no longer available."},
	http.StatusRequestEntityTooLarge: {"payload_too_large", "The request is too large."},
	http.StatusUnprocessableEntity:   {"validation_failed", "The request is not valid."},
	http.StatusTooManyRequests:       {"too_many_requests", "Too many requests. Try again shortly."},
	http.StatusInternalServerError:   {"server_error", "Something went wrong on our side."},
	http.StatusServiceUnavailable:    {"service_unavailable", "The service is unavailable. Try again shortly."},
}

// NewProblem builds a problem with the status's code and default title.
func NewProblem(status int, issues ...Issue) *Problem {
	sc, ok := statusCodes[status]
	if !ok {
		sc = statusCodes[http.StatusInternalServerError]
		if status < 500 {
			sc = struct{ code, title string }{"error", http.StatusText(status)}
		}
	}
	return &Problem{Type: "about:blank", Status: status, Code: sc.code, Title: sc.title, Issues: issues}
}

// WithCode returns a copy with another code and title, for statuses with more than one meaning
// (403 cross_origin). A copy, so the shared ErrNotFound and friends never change.
func (p *Problem) WithCode(code, title string) *Problem {
	c := *p
	c.Code, c.Title = code, title
	return &c
}

// Common errors modules return; the handler layer turns them into responses.
var (
	ErrNotFound     = NewProblem(http.StatusNotFound)
	ErrForbidden    = NewProblem(http.StatusForbidden)
	ErrUnauthorized = NewProblem(http.StatusUnauthorized)
)

// Validation is a 422 with the given issues.
func Validation(issues ...Issue) *Problem {
	return NewProblem(http.StatusUnprocessableEntity, issues...)
}

// WriteProblem writes p as application/problem+json.
func WriteProblem(w http.ResponseWriter, p *Problem) {
	w.Header().Set("Content-Type", ProblemContentType)
	w.Header().Set("Cache-Control", "no-store")
	if p.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int((p.RetryAfter+time.Second-1)/time.Second)))
	}
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}

// WriteError writes err: a *Problem as itself, a too-large body as 413, anything else as a logged
// 500 whose body never carries internals.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var p *Problem
	if errors.As(err, &p) {
		WriteProblem(w, p)
		return
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		WriteProblem(w, NewProblem(http.StatusRequestEntityTooLarge))
		return
	}
	slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	WriteProblem(w, NewProblem(http.StatusInternalServerError))
}

// WriteBadRequest is the generated code's handler for a request it could not bind or decode.
// ValidateRequests has already checked the request against the contract, so this is rare: a body
// past the size limit (413 through WriteError) or a body that broke while it was read.
func WriteBadRequest(w http.ResponseWriter, r *http.Request, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		WriteError(w, r, err)
		return
	}
	slog.DebugContext(r.Context(), "bad request", "path", r.URL.Path, "error", err)
	WriteProblem(w, NewProblem(http.StatusBadRequest))
}
