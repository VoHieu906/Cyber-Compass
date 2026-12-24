package packages

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"cybercompass/internal/content/documents"
	"cybercompass/internal/platform/httpx"
)

var minimalEnvelope = map[string]any{
	"format": Format, "format_version": FormatVersion, "kind": "lesson-sections", "generator": "Your name, 2026-12-03",
	"target": map[string]any{"lesson": "a-lesson-slug"}, "base": map[string]any{"lesson_fingerprint": "0123456789abcdef"}, "operations": []any{},
}

// Read parses a package file and checks its envelope against the registered kinds. The issues are
// every problem of the envelope; the envelope is nil when it cannot be used (the planner is not run).
func (s *Service) Read(data []byte) (*Envelope, []httpx.Issue) {
	root, issues := parse(data)
	if len(issues) > 0 {
		return nil, issues
	}
	return s.readRoot(root.(map[string]any), false)
}

// readRoot checks the envelope of a parsed package; bundled says it came out of a zip, where
// `$file` references are already resolved (in a json file they are refused).
func (s *Service) readRoot(obj map[string]any, bundled bool) (*Envelope, []httpx.Issue) {
	var issues []httpx.Issue
	if !bundled {
		issues = append(issues, fileReferences(obj, "")...)
	}
	env := &Envelope{Raw: obj}
	fail := func(is ...httpx.Issue) { issues = append(issues, is...) }

	if v, ok := obj["format"]; !ok {
		fail(documents.Mismatch("format", "required", "This field is required.", `"format": "`+Format+`"`, "no format field", minimalEnvelope))
	} else if v != Format {
		fail(documents.Mismatch("format", "format", "This is not a CyberCompass content package.", `"`+Format+`"`, documents.Describe(v), nil))
	}
	switch v := obj["format_version"].(type) {
	case nil:
		fail(documents.Mismatch("format_version", "required", "This field is required.", fmt.Sprintf("the whole number %d", FormatVersion), "no format_version field", nil))
	case float64:
		switch {
		case v != float64(int(v)) || v < 1:
			fail(documents.Mismatch("format_version", "type", "", fmt.Sprintf("the whole number %d", FormatVersion), documents.Describe(v), nil))
		case int(v) > FormatVersion:
			fail(documents.Mismatch("format_version", "unsupported_version", fmt.Sprintf("This package uses format version %d, which this app does not read.", int(v)),
				fmt.Sprintf("format_version %d", FormatVersion), documents.Describe(v), nil))
		}
	default:
		fail(documents.Mismatch("format_version", "type", "", fmt.Sprintf("the whole number %d", FormatVersion), documents.Describe(v), nil))
	}
	if g, ok := obj["generator"]; ok && g != nil {
		if gs, isString := g.(string); !isString {
			fail(documents.Mismatch("generator", "type", "", "text", documents.Describe(g), nil))
		} else if utf8.RuneCountInString(gs) > MaxGenerator {
			fail(documents.Mismatch("generator", "max_length", "", fmt.Sprintf("at most %d characters", MaxGenerator), documents.Describe(gs), nil))
		} else {
			env.Generator = gs
		}
	}

	kind, known := s.kinds[stringOf(obj["kind"])]
	if !known {
		_, present := obj["kind"]
		code, lead := "enum", ""
		if !present {
			code, lead = "required", "This field is required."
		}
		fail(documents.Mismatch("kind", code, lead, "one of: "+strings.Join(s.KindNames(), ", "), kindFound(obj["kind"], present), minimalEnvelope))
		return nil, issues
	}
	env.Kind = kind.Name
	if kind.ZipOnly && !bundled {
		fail(documents.Mismatch("kind", "needs_zip", "A "+kind.Name+" package holds several documents and must be a .ccpkg.zip bundle.", "a .ccpkg.zip with manifest.json at its root", "a "+kind.Name+" package in a json file", nil))
	}

	for _, f := range []struct {
		name    string
		allowed []string
		dst     *map[string]any
	}{{"target", kind.Target, &env.Target}, {"base", kind.Base, &env.Base}} {
		v, present := obj[f.name]
		if !present || v == nil {
			continue
		}
		m, ok := v.(map[string]any)
		if !ok {
			fail(documents.Mismatch(f.name, "type", "", "an object", documents.Describe(v), nil))
			continue
		}
		fail(closed(m, f.name, f.allowed, "the "+f.name+" of a "+kind.Name+" package")...)
		for k, val := range m {
			expected := "text"
			switch val.(type) {
			case string, nil:
				continue
			case float64:
				if k == "chapter" {
					continue
				}
			}
			if k == "chapter" {
				expected = "text or a number"
			}
			fail(documents.Mismatch(f.name+"."+k, "type", "", expected, documents.Describe(val), nil))
		}
		*f.dst = m
	}
	if fp, ok := env.Base["lesson_fingerprint"]; ok {
		fail(checkFingerprint("base.lesson_fingerprint", fp)...)
	}
	if fp, ok := env.Base["post_fingerprint"]; ok {
		fail(checkFingerprint("base.post_fingerprint", fp)...)
	}
	if fp, ok := env.Base["lab_fingerprint"]; ok {
		fail(checkFingerprint("base.lab_fingerprint", fp)...)
	}

	// Body: exactly the field the kind uses; the other body fields are unknown here.
	allowed := append([]string{"format", "format_version", "kind", "generator", "target", "base", kind.Body}, kind.Extra...)
	for _, k := range sortedKeys(obj) {
		if !contains(allowed, k) {
			fail(documents.Mismatch(k, "unknown_field", fmt.Sprintf("Unknown field: %s.", k), "only these fields in a "+kind.Name+" package: "+strings.Join(allowed, ", "), "unknown field: "+k, nil))
		}
	}
	for _, k := range kind.Extra {
		if v, ok := obj[k]; ok && v != nil {
			if env.Extra == nil {
				env.Extra = map[string]any{}
			}
			env.Extra[k] = v
		}
	}
	switch v, present := obj[kind.Body]; kind.Body {
	case "documents":
		list, ok := v.([]any)
		item := map[string]any{"chapter": "Chapter title or number", "document": map[string]any{"slug": "a-lesson", "title": "A lesson", "sections": []any{}}}
		// A course skeleton (its details and chapters) needs no lessons yet.
		skeleton := env.Extra["course"] != nil || env.Extra["chapters"] != nil
		switch {
		case !present && skeleton, ok && len(list) == 0 && skeleton:
		case !present:
			fail(documents.Mismatch("documents", "required", "This field is required.", fmt.Sprintf("a list of 1 to %d lessons, each {chapter, document}, or none when the package carries `course` or `chapters`", MaxDocuments), "no documents field", []any{item}))
		case !ok:
			fail(documents.Mismatch("documents", "type", "", "a list of lessons, each {chapter, document}", documents.Describe(v), []any{item}))
		case len(list) == 0:
			fail(documents.Mismatch("documents", "min_items", "", fmt.Sprintf("1 to %d lessons, or none when the package carries `course` or `chapters`", MaxDocuments), "an empty list", []any{item}))
		case len(list) > MaxDocuments:
			fail(documents.Mismatch("documents", "max_items", "", fmt.Sprintf("at most %d lessons", MaxDocuments), documents.Describe(list), nil))
		default:
			env.Documents = list
		}
	case "document":
		if m, ok := v.(map[string]any); ok {
			env.Document = m
		} else if !present {
			fail(documents.Mismatch("document", "required", "This field is required.", "a document object", "no document field", nil))
		} else {
			fail(documents.Mismatch("document", "type", "", "an object", documents.Describe(v), nil))
		}
	case "operations":
		list, ok := v.([]any)
		switch {
		case !present:
			fail(documents.Mismatch("operations", "required", "This field is required.", fmt.Sprintf("a list of 1 to %d operations", MaxOperations), "no operations field", nil))
		case !ok:
			fail(documents.Mismatch("operations", "type", "", "a list of operations", documents.Describe(v), nil))
		case len(list) == 0:
			fail(documents.Mismatch("operations", "min_items", "", fmt.Sprintf("1 to %d operations", MaxOperations), "an empty list", map[string]any{"op": "append", "section": map[string]any{"type": "prose", "heading": "A heading", "payload": map[string]any{"text": "Some text."}}}))
		case len(list) > MaxOperations:
			fail(documents.Mismatch("operations", "max_items", "", fmt.Sprintf("at most %d operations", MaxOperations), documents.Describe(list), nil))
		default:
			env.Operations = list
		}
	}
	if len(issues) > 0 {
		return nil, issues
	}
	return env, nil
}

func kindFound(v any, present bool) string {
	if !present {
		return "no kind field"
	}
	return documents.Describe(v)
}

func stringOf(v any) string { s, _ := v.(string); return s }

func checkFingerprint(path string, v any) []httpx.Issue {
	s, ok := v.(string)
	if !ok || len(s) != 16 || strings.Trim(s, "0123456789abcdef") != "" {
		return []httpx.Issue{documents.Mismatch(path, "format", "A fingerprint is copied from an export or the course overview.", "16 lowercase hexadecimal digits, such as 0123456789abcdef", documents.Describe(v), nil)}
	}
	return nil
}

// closed reports the fields of m that are not allowed (the objects of a package are closed).
func closed(m map[string]any, path string, allowed []string, what string) []httpx.Issue {
	var out []httpx.Issue
	for _, k := range sortedKeys(m) {
		if contains(allowed, k) {
			continue
		}
		want := "no fields here"
		if len(allowed) > 0 {
			want = "only these fields: " + strings.Join(allowed, ", ")
		}
		is := documents.Mismatch(join(path, k), "unknown_field", "Unknown field: "+k+".", want+" in "+what, "unknown field: "+k, nil)
		is.Params["allowed"] = allowed
		out = append(out, is)
	}
	return out
}

func join(a, b string) string {
	if a == "" {
		return b
	}
	return a + "." + b
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// parse decodes the file: size, encoding, JSON syntax (with the line and column of a mistake),
// one object, nesting depth.
func parse(data []byte) (any, []httpx.Issue) {
	if len(data) > MaxDocumentBytes {
		return nil, []httpx.Issue{documents.Mismatch("package", "max_size", "The package is too large.", fmt.Sprintf("at most %d MB", MaxDocumentBytes>>20), fmt.Sprintf("%.1f MB", float64(len(data))/(1<<20)), nil)}
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(data) {
		return nil, []httpx.Issue{documents.Mismatch("package", "encoding", "", "UTF-8 text", "bytes that are not valid UTF-8", nil)}
	}
	var root any
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&root); err != nil {
		return nil, []httpx.Issue{syntaxIssue(data, err)}
	}
	if dec.More() {
		off := int(dec.InputOffset())
		return nil, []httpx.Issue{documents.Mismatch("package", "invalid_json", "A package is one JSON document, with nothing after it.", "the end of the document after the closing brace", "more text at "+position(data, off), nil)}
	}
	if _, ok := root.(map[string]any); !ok {
		return nil, []httpx.Issue{documents.Mismatch("package", "type", "", "one JSON object starting with {", documents.Describe(root), minimalEnvelope)}
	}
	if d := depth(root); d > MaxDepth {
		return nil, []httpx.Issue{documents.Mismatch("package", "max_depth", "", fmt.Sprintf("at most %d levels of nesting", MaxDepth), fmt.Sprintf("%d levels", d), nil)}
	}
	return root, nil
}

func syntaxIssue(data []byte, err error) httpx.Issue {
	off := len(data)
	var se *json.SyntaxError
	var te *json.UnmarshalTypeError
	switch {
	case errors.As(err, &se):
		off = int(se.Offset)
	case errors.As(err, &te):
		off = int(te.Offset)
	}
	found := "a syntax error at " + position(data, off) + ": " + err.Error()
	if strings.Contains(err.Error(), "unexpected EOF") || strings.Contains(err.Error(), "end of JSON input") {
		found = "the document ends too early (a missing closing bracket, brace or quote), at " + position(data, len(data))
	}
	return documents.Mismatch("package", "invalid_json", "This is not valid JSON. Check quotes, commas, trailing commas and line breaks inside strings (write them as \\n).", "a valid JSON document", found, nil)
}

// position says where byte offset off is: line, column and the text around it.
func position(data []byte, off int) string {
	off = min(max(off, 0), len(data))
	line := 1 + bytes.Count(data[:off], []byte("\n"))
	col := off - (bytes.LastIndexByte(data[:off], '\n') + 1)
	from, to := max(off-30, 0), min(off+10, len(data))
	snippet := strings.NewReplacer("\n", " ", "\r", " ", "\t", " ").Replace(string(bytes.ToValidUTF8(data[from:to], nil)))
	return fmt.Sprintf("line %d, column %d, near %q", line, col+1, snippet)
}

func depth(v any) int {
	d := 0
	switch x := v.(type) {
	case map[string]any:
		for _, c := range x {
			d = max(d, depth(c))
		}
		return d + 1
	case []any:
		for _, c := range x {
			d = max(d, depth(c))
		}
		return d + 1
	}
	return 0
}

// fileReferences refuses {"$file": ...}: it works only inside a zip bundle (Phase 11c).
func fileReferences(v any, path string) []httpx.Issue {
	var out []httpx.Issue
	switch x := v.(type) {
	case map[string]any:
		if _, ok := x["$file"]; ok {
			return []httpx.Issue{documents.Mismatch(orPackage(path), "file_reference", `"$file" references work only inside a .ccpkg.zip bundle.`, "the text or value itself, written inline in this JSON file", `{"$file": ...}`, nil)}
		}
		for _, k := range sortedKeys(x) {
			out = append(out, fileReferences(x[k], join(path, k))...)
		}
	case []any:
		for i, c := range x {
			out = append(out, fileReferences(c, join(path, fmt.Sprint(i)))...)
		}
	}
	return out
}

func orPackage(path string) string {
	if path == "" {
		return "package"
	}
	return path
}
