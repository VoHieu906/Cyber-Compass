package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/go-chi/chi/v5"
	"github.com/google/go-cmp/cmp"
)

// The Problem and Issue Go types must produce what api/common.yaml promises the frontend.
func TestProblemMatchesTheCommonSchema(t *testing.T) {
	data, err := os.ReadFile("../../../api/common.yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := openapi3.NewLoader().LoadFromData(data)
	if err != nil {
		t.Fatal(err)
	}
	schema := doc.Components.Schemas["Problem"].Value

	for _, p := range []*Problem{
		NewProblem(http.StatusNotFound),
		Validation(issue("email", "required", nil), issue("password", "min_length", map[string]any{"min": 8})),
		NewProblem(http.StatusForbidden).WithCode("cross_origin", "Requests from this origin are not allowed."),
	} {
		rec := httptest.NewRecorder()
		WriteProblem(rec, p)
		if ct := rec.Header().Get("Content-Type"); ct != ProblemContentType {
			t.Errorf("content type %q", ct)
		}
		var body any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if err := schema.VisitJSON(body); err != nil {
			t.Errorf("%s does not match common.yaml Problem: %v", rec.Body.String(), err)
		}
	}
}

func TestWithCodeLeavesSharedErrorsAlone(t *testing.T) {
	_ = ErrForbidden.WithCode("cross_origin", "x")
	if ErrForbidden.Code != "forbidden" {
		t.Fatal("WithCode changed the shared ErrForbidden")
	}
}

func TestWriteError(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{ErrNotFound, 404, "not_found"},
		{fmt.Errorf("wrapped: %w", Validation(issue("x", "required", nil))), 422, "validation_failed"},
		{&http.MaxBytesError{Limit: 1}, 413, "payload_too_large"},
		{errors.New("database exploded at 10.0.0.5"), 500, "server_error"},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		WriteError(rec, httptest.NewRequest("GET", "/x", nil), c.err)
		var p Problem
		if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		if rec.Code != c.status || p.Code != c.code {
			t.Errorf("%v: got %d %s", c.err, rec.Code, p.Code)
		}
		if strings.Contains(rec.Body.String(), "10.0.0.5") {
			t.Error("a 500 leaked the error text")
		}
	}
}

const testSpec = `
openapi: 3.0.3
info: {title: t, version: "1"}
paths:
  /things/{id}:
    post:
      operationId: createThing
      parameters:
        - {name: id, in: path, required: true, schema: {type: integer, minimum: 1}}
        - {name: per_page, in: query, schema: {type: integer, maximum: 50}}
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              additionalProperties: false
              required: [email, kind]
              properties:
                email: {type: string, format: email, maxLength: 20}
                kind: {type: string, enum: [a, b]}
                tags: {type: array, maxItems: 2, items: {type: string, minLength: 2}}
                age: {type: integer, minimum: 18}
      responses:
        "201": {description: created}
  /search:
    get:
      operationId: search
      parameters:
        - {name: q, in: query, required: true, schema: {type: string, minLength: 2}}
      responses:
        "200": {description: ok}
`

func validatingRouter(t *testing.T) http.Handler {
	t.Helper()
	loader := openapi3.NewLoader()
	doc, err := loader.LoadFromData([]byte(testSpec))
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(loader.Context); err != nil {
		t.Fatal(err)
	}
	// Attached exactly as internal/app attaches it: before routing, finding the operation through
	// the router's own Find, so generated code never binds an unchecked parameter.
	r := chi.NewRouter()
	r.Use(ValidateRequests(doc, r))
	r.Post("/things/{id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusCreated) })
	r.Get("/search", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.Post("/unlisted", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	return r
}

func post(t *testing.T, h http.Handler, path, body string) (*httptest.ResponseRecorder, Problem) {
	t.Helper()
	req := httptest.NewRequest("POST", path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var p Problem
	if rec.Code >= 400 {
		if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
			t.Fatalf("problem body: %v (%s)", err, rec.Body.String())
		}
	}
	return rec, p
}

func codes(p Problem) map[string]string {
	out := map[string]string{}
	for _, i := range p.Issues {
		out[i.Path] = i.Code
		if i.Message == "" {
			out[i.Path] += " (no message)"
		}
	}
	return out
}

func TestValidRequestReachesTheHandler(t *testing.T) {
	rec, _ := post(t, validatingRouter(t), "/things/3?per_page=10", `{"email":"a@b.co","kind":"a","tags":["xx"]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}

func TestValidationIssuesNameEveryProblem(t *testing.T) {
	rec, p := post(t, validatingRouter(t), "/things/3",
		`{"email":"not-an-email-and-far-too-long","kind":"c","tags":["x","yy","zz"],"age":12,"extra":1}`)
	if rec.Code != http.StatusUnprocessableEntity || p.Code != "validation_failed" {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
	got := codes(p)
	want := map[string]string{
		"kind":   "enum",
		"tags":   "max_items",
		"tags.0": "min_length",
		"age":    "minimum",
		"extra":  "unknown_field",
	}
	for path, code := range want {
		if got[path] != code {
			t.Errorf("%s: want %s, got %q (all: %v)", path, code, got[path], got)
		}
	}
	if got["email"] != "max_length" && got["email"] != "format" {
		t.Errorf("email: want max_length or format, got %q", got["email"])
	}
}

func TestMissingFieldsAreReportedAtTheField(t *testing.T) {
	_, p := post(t, validatingRouter(t), "/things/3", `{}`)
	if diff := cmp.Diff(map[string]string{"email": "required", "kind": "required"}, codes(p)); diff != "" {
		t.Fatal(diff)
	}
}

func TestParametersAreValidated(t *testing.T) {
	_, p := post(t, validatingRouter(t), "/things/0?per_page=99", `{"email":"a@b.co","kind":"a"}`)
	got := codes(p)
	if got["id"] != "minimum" || got["per_page"] != "maximum" {
		t.Fatalf("got %v", got)
	}
	_, p = post(t, validatingRouter(t), "/things/abc", `{"email":"a@b.co","kind":"a"}`)
	if codes(p)["id"] != "type" {
		t.Fatalf("got %v", codes(p))
	}
}

func TestUnreadableBodyIsABadRequest(t *testing.T) {
	rec, p := post(t, validatingRouter(t), "/things/3", `{"email":`)
	if rec.Code != http.StatusBadRequest || p.Code != "bad_request" {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}

func TestRoutesOutsideTheContractPassThrough(t *testing.T) {
	rec, _ := post(t, validatingRouter(t), "/unlisted", `not json`)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestRequiredQueryParameterIsAnIssue(t *testing.T) {
	h := validatingRouter(t)
	for path, want := range map[string]string{"/search": "required", "/search?q=x": "min_length"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		var p Problem
		_ = json.Unmarshal(rec.Body.Bytes(), &p)
		if rec.Code != http.StatusUnprocessableEntity || codes(p)["q"] != want {
			t.Errorf("%s: want 422 q=%s, got %d %s", path, want, rec.Code, rec.Body.String())
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/search?q=dns", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("valid query refused: %d", rec.Code)
	}
}

// A body past the limit fails while the validator reads it, and must still be a 413.
func TestOversizedBodyOnAValidatedRouteIs413(t *testing.T) {
	h := http.MaxBytesHandler(validatingRouter(t), 64)
	body := `{"email":"a@b.co","kind":"a","tags":["` + strings.Repeat("x", 100) + `"]}`
	rec, p := post(t, h, "/things/3", body)
	if rec.Code != http.StatusRequestEntityTooLarge || p.Code != "payload_too_large" {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}

func TestWriteBadRequestKeeps413(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteBadRequest(rec, httptest.NewRequest("POST", "/", nil), fmt.Errorf("decoding: %w", &http.MaxBytesError{Limit: 1}))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	WriteBadRequest(rec, httptest.NewRequest("POST", "/", nil), errors.New("bad"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d", rec.Code)
	}
}
