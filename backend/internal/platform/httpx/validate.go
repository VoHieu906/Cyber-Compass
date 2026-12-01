package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/go-chi/chi/v5"
)

// Gate decides before validation whether an operation may run for this request: sign-in and role
// (platform/auth), rate limits (platform/ratelimit). A gate reads what the contract declares for
// the operation (`security`, `x-rate-limit`), so access rules are written once, in the spec. The
// first problem a gate returns is the answer.
type Gate func(r *http.Request, op *openapi3.Operation) *Problem

// ValidateRequests checks every request against its operation in doc before routing, so the
// shape rules of the API live only in the OpenAPI contract (go-migration-plan D.3) and a bad
// parameter is a 422 with issues before the generated code tries to bind it. routes is the router
// the operations are mounted on: its Find gives the route pattern, which is the spec's path, and
// the path parameters. Gates run first, in order. Requests whose pattern or method is not in doc pass through untouched (chi
// answers 404 and 405; the route inventory test keeps every mounted route in the contract).
func ValidateRequests(doc *openapi3.T, routes chi.Routes, gates ...Gate) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rctx := chi.NewRouteContext()
			pattern := routes.Find(rctx, r.Method, r.URL.Path)
			item := doc.Paths.Value(pattern)
			if pattern == "" || item == nil || item.GetOperation(r.Method) == nil {
				next.ServeHTTP(w, r)
				return
			}
			for _, gate := range gates {
				if p := gate(r, item.GetOperation(r.Method)); p != nil {
					WriteProblem(w, p)
					return
				}
			}
			if err := trimBody(r, item.GetOperation(r.Method)); err != nil {
				WriteProblem(w, requestProblem(err))
				return
			}
			params := make(map[string]string, len(rctx.URLParams.Keys))
			for i, k := range rctx.URLParams.Keys {
				params[k] = rctx.URLParams.Values[i]
			}
			input := &openapi3filter.RequestValidationInput{
				Request:    r,
				PathParams: params,
				Route: &routers.Route{
					Spec: doc, Path: pattern, PathItem: item, Method: r.Method, Operation: item.GetOperation(r.Method),
				},
				Options: &openapi3filter.Options{
					MultiError:         true,
					AuthenticationFunc: openapi3filter.NoopAuthenticationFunc,
				},
			}
			if err := openapi3filter.ValidateRequest(r.Context(), input); err != nil {
				WriteProblem(w, requestProblem(err))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// requestProblem turns validation errors into one problem: 422 with an issue per failed rule, or
// 400 when the body could not be read at all (malformed JSON, wrong content type).
func requestProblem(err error) *Problem {
	// A body past the size limit (middleware.LimitBody) fails while kin reads it: 413, not 400.
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return NewProblem(http.StatusRequestEntityTooLarge)
	}
	var issues []Issue
	unreadable := false
	var walk func(error)
	walk = func(err error) {
		// Type checks, not errors.As: a *RequestError unwraps to its own MultiError, and errors.As
		// would skip past it and lose which parameter or body the issues belong to.
		if multi, ok := err.(openapi3.MultiError); ok { //nolint:errorlint // see above
			for _, e := range multi {
				walk(e)
			}
			return
		}
		reqErr, ok := err.(*openapi3filter.RequestError) //nolint:errorlint // see above
		if !ok {
			unreadable = true
			return
		}
		base := ""
		if reqErr.Parameter != nil {
			base = reqErr.Parameter.Name
		}
		inner := reqErr.Err
		if multi, ok := inner.(openapi3.MultiError); ok { //nolint:errorlint // see above
			for _, e := range multi {
				issues = append(issues, issueFrom(base, e, reqErr)...)
			}
			return
		}
		if reqErr.RequestBody != nil && !isSchemaError(inner) && !errors.Is(inner, openapi3filter.ErrInvalidRequired) {
			unreadable = true
			return
		}
		issues = append(issues, issueFrom(base, inner, reqErr)...)
	}
	walk(err)
	if unreadable && len(issues) == 0 {
		return NewProblem(http.StatusBadRequest)
	}
	return Validation(issues...)
}

func isSchemaError(err error) bool {
	var se *openapi3.SchemaError
	return errors.As(err, &se)
}

func issueFrom(base string, err error, reqErr *openapi3filter.RequestError) []Issue {
	var se *openapi3.SchemaError
	if errors.As(err, &se) {
		return []Issue{schemaIssue(base, se)}
	}
	path := base
	if path == "" && reqErr.RequestBody != nil {
		path = "body"
	}
	if errors.Is(err, openapi3filter.ErrInvalidRequired) {
		return []Issue{issue(path, "required", nil)}
	}
	var pe *openapi3filter.ParseError
	if errors.As(err, &pe) {
		return []Issue{issue(path, "type", nil)}
	}
	return []Issue{issue(path, "invalid", nil)}
}

func schemaIssue(base string, se *openapi3.SchemaError) Issue {
	segments := se.JSONPointer()
	if base != "" {
		segments = append([]string{base}, segments...)
	}
	s := se.Schema
	switch se.SchemaField {
	case "required":
		return issue(join(segments), "required", nil)
	case "properties":
		// kin reports an extra property on the object, with the key only in its reason.
		var key string
		if _, err := fmt.Sscanf(se.Reason, "property %q is unsupported", &key); err == nil {
			return issue(join(append(segments, key)), "unknown_field", nil)
		}
	case "type":
		if s != nil && s.Type != nil {
			return issue(join(segments), "type", map[string]any{"expected": strings.Join(s.Type.Slice(), " or ")})
		}
	case "minLength":
		return issue(join(segments), "min_length", map[string]any{"min": s.MinLength})
	case "maxLength":
		if s.MaxLength != nil {
			return issue(join(segments), "max_length", map[string]any{"max": *s.MaxLength})
		}
	case "minItems":
		return issue(join(segments), "min_items", map[string]any{"min": s.MinItems})
	case "maxItems":
		if s.MaxItems != nil {
			return issue(join(segments), "max_items", map[string]any{"max": *s.MaxItems})
		}
	case "minimum":
		if s.Min != nil {
			return issue(join(segments), "minimum", map[string]any{"min": *s.Min})
		}
	case "maximum":
		if s.Max != nil {
			return issue(join(segments), "maximum", map[string]any{"max": *s.Max})
		}
	case "enum":
		return issue(join(segments), "enum", map[string]any{"values": s.Enum})
	case "pattern":
		return issue(join(segments), "pattern", nil)
	case "format":
		return issue(join(segments), "format", map[string]any{"format": s.Format})
	case "uniqueItems":
		return issue(join(segments), "unique_items", nil)
	}
	return issue(join(segments), "invalid", nil)
}

func join(segments []string) string { return strings.Join(segments, ".") }

func issue(path, code string, params map[string]any) Issue {
	return Issue{Path: path, Code: code, Params: params, Message: IssueMessage(code, params)}
}

// IssueMessage is the English wording of an issue code: for logs, the CLI and chatbot-facing
// reports. The app shows its own en/vi wording of the same codes (frontend errors.issues.*).
func IssueMessage(code string, p map[string]any) string {
	switch code {
	case "required":
		return "This field is required."
	case "type":
		return fmt.Sprintf("Expected %v.", p["expected"])
	case "min_length":
		if fmt.Sprint(p["min"]) == "1" {
			return "This can not be empty."
		}
		return fmt.Sprintf("Use at least %v characters.", p["min"])
	case "max_length":
		return fmt.Sprintf("Use at most %v characters.", p["max"])
	case "min_items":
		return fmt.Sprintf("Add at least %v items.", p["min"])
	case "max_items":
		return fmt.Sprintf("Use at most %v items.", p["max"])
	case "minimum":
		return fmt.Sprintf("Use %v or more.", p["min"])
	case "maximum":
		return fmt.Sprintf("Use %v or less.", p["max"])
	case "enum":
		return fmt.Sprintf("Choose one of: %v.", joinValues(p["values"]))
	case "pattern":
		return "This is not in the expected format."
	case "format":
		return fmt.Sprintf("This is not a valid %v.", p["format"])
	case "unknown_field":
		return "This field is not allowed here."
	case "unique_items":
		return "Each item may appear only once."
	}
	return "This value is not valid."
}

func joinValues(v any) string {
	values, ok := v.([]any)
	if !ok {
		return fmt.Sprint(v)
	}
	parts := make([]string, len(values))
	for i, x := range values {
		parts[i] = fmt.Sprint(x)
	}
	return strings.Join(parts, ", ")
}

// TrimExtension marks a string property of a JSON request body that is trimmed of surrounding
// whitespace before anything else is checked: `x-trim: true`. Length and format rules then judge
// the text that will be stored, so padding at the limit is not refused (owner fix, Phase 2b).
const TrimExtension = "x-trim"

// trimBody trims the flagged top-level string properties of a JSON body in place.
func trimBody(r *http.Request, op *openapi3.Operation) error {
	if op.RequestBody == nil || op.RequestBody.Value == nil || r.Body == nil || r.Body == http.NoBody {
		return nil
	}
	media := op.RequestBody.Value.Content.Get("application/json")
	if media == nil || media.Schema == nil || media.Schema.Value == nil {
		return nil
	}
	var flagged []string
	for name, prop := range media.Schema.Value.Properties {
		if prop.Value == nil {
			continue
		}
		if v, ok := prop.Value.Extensions[TrimExtension].(bool); ok && v {
			flagged = append(flagged, name)
		}
	}
	if len(flagged) == 0 {
		return nil
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	restore := func(b []byte) {
		r.Body = io.NopCloser(bytes.NewReader(b))
		r.ContentLength = int64(len(b))
	}
	restore(raw)
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var body map[string]any
	if err := dec.Decode(&body); err != nil || body == nil {
		return nil //nolint:nilerr // not an object: the validator answers
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil // anything after the object makes the body invalid JSON: leave it for the validator
	}
	changed := false
	for _, name := range flagged {
		if s, ok := body[name].(string); ok {
			if t := strings.TrimSpace(s); t != s {
				body[name], changed = t, true
			}
		}
	}
	if !changed {
		return nil
	}
	out, err := json.Marshal(body)
	if err != nil {
		return nil //nolint:nilerr // the body was just decoded; the original stays and the validator answers
	}
	restore(out)
	return nil
}
