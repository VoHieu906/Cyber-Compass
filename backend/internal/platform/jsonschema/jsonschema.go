// Package jsonschema validates data against the JSON Schemas (draft 2020-12) in an embedded tree:
// block payloads, course maps, lab scenarios and content files. Failures come back as httpx.Issue
// values with dotted paths, the issue codes the API uses and plain English messages (the wording
// of the Laravel JsonSchemaBlock, so authors and chatbots read the same sentences).
package jsonschema

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"slices"
	"sort"
	"strings"
	"sync"

	sj "github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"

	"cybercompass/internal/platform/httpx"
)

// Base is the URL prefix schema files are known by; a schema at blocks/schemas/prose.json in the
// tree is Base+"blocks/schemas/prose.json", so relative $refs between files resolve.
const Base = "https://cybercompass.dev/contracts/"

// Set compiles schemas from one file tree on first use and keeps them.
type Set struct {
	fsys fs.FS
	mu   sync.Mutex
	done map[string]*sj.Schema
}

func NewSet(fsys fs.FS) *Set { return &Set{fsys: fsys, done: map[string]*sj.Schema{}} }

type loader struct{ fsys fs.FS }

func (l loader) Load(url string) (any, error) {
	path, ok := strings.CutPrefix(url, Base)
	if !ok {
		return nil, fmt.Errorf("schema %s is outside %s", url, Base)
	}
	data, err := fs.ReadFile(l.fsys, path)
	if err != nil {
		return nil, err
	}
	return sj.UnmarshalJSON(strings.NewReader(string(data)))
}

// Schema returns the compiled schema at path (relative to the tree, e.g. "blocks/schemas/prose.json").
func (s *Set) Schema(path string) (*sj.Schema, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sch, ok := s.done[path]; ok {
		return sch, nil
	}
	c := sj.NewCompiler()
	c.UseLoader(loader{s.fsys})
	c.AssertFormat()
	sch, err := c.Compile(Base + path)
	if err != nil {
		return nil, fmt.Errorf("compiling %s: %w", path, err)
	}
	s.done[path] = sch
	return sch, nil
}

// Validate checks value against the schema at path. value is decoded JSON or YAML (maps, slices,
// strings, numbers, booleans, nil). Issue paths are dotted and relative to value.
func (s *Set) Validate(path string, value any) ([]httpx.Issue, error) {
	sch, err := s.Schema(path)
	if err != nil {
		return nil, err
	}
	err = sch.Validate(normalize(value))
	if err == nil {
		return nil, nil
	}
	var verr *sj.ValidationError
	if !errors.As(err, &verr) {
		return nil, err
	}
	var issues []httpx.Issue
	s.collect(verr, &issues)
	return dedupe(issues), nil
}

// collect keeps the leaves: the failures that name a concrete problem. A failed oneOf with no
// deeper cause is a leaf too ("matches none of the allowed forms").
func (s *Set) collect(e *sj.ValidationError, out *[]httpx.Issue) {
	if len(e.Causes) == 0 {
		*out = append(*out, s.toIssues(e)...)
		return
	}
	for _, c := range e.Causes {
		s.collect(c, out)
	}
}

// allowedProperties names the properties the schema that raised e declares, so an unknown field is
// reported with the fields that were allowed. Nil when the schema cannot be read that simply.
func (s *Set) allowedProperties(e *sj.ValidationError) []string {
	file, pointer, _ := strings.Cut(strings.TrimPrefix(e.SchemaURL, Base), "#")
	data, err := fs.ReadFile(s.fsys, file)
	if err != nil {
		return nil
	}
	var node any
	if json.Unmarshal(data, &node) != nil {
		return nil
	}
	for _, part := range strings.Split(strings.TrimPrefix(pointer, "/"), "/") {
		if part == "" {
			continue
		}
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		switch n := node.(type) {
		case map[string]any:
			node = n[part]
		case []any:
			i := 0
			if _, err := fmt.Sscan(part, &i); err != nil || i < 0 || i >= len(n) {
				return nil
			}
			node = n[i]
		default:
			return nil
		}
	}
	props, _ := node.(map[string]any)
	declared, _ := props["properties"].(map[string]any)
	if len(declared) == 0 {
		return nil
	}
	names := make([]string, 0, len(declared))
	for name := range declared {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (s *Set) toIssues(e *sj.ValidationError) []httpx.Issue {
	path := slices.Clone(e.InstanceLocation)
	var code string
	var params map[string]any
	var message string
	switch k := e.ErrorKind.(type) {
	case *kind.Group, *kind.AllOf, *kind.Reference:
		return nil
	case *kind.Required:
		// One issue per missing property, reported at the property, so an editor shows it on the field.
		missing := slices.Clone(k.Missing)
		sort.Strings(missing)
		out := make([]httpx.Issue, len(missing))
		for i, m := range missing {
			out[i] = httpx.Issue{Path: strings.Join(append(slices.Clone(path), m), "."), Code: "required", Message: "This field is required."}
		}
		return out
	case *kind.Type:
		names := make([]string, len(k.Want))
		for i, w := range k.Want {
			names[i] = TypeName(w)
		}
		code, params, message = "type", map[string]any{"expected": strings.Join(k.Want, " or ")}, "Expected "+strings.Join(names, " or ")+"."
	case *kind.MinLength:
		code, params = "min_length", map[string]any{"min": k.Want}
		message = fmt.Sprintf("Use at least %d characters.", k.Want)
		if k.Want <= 1 {
			message = "This can not be empty."
		}
	case *kind.MaxLength:
		code, params, message = "max_length", map[string]any{"max": k.Want}, fmt.Sprintf("Use at most %d characters.", k.Want)
	case *kind.MinItems:
		code, params, message = "min_items", map[string]any{"min": k.Want}, fmt.Sprintf("Add at least %d items.", k.Want)
	case *kind.MaxItems:
		code, params, message = "max_items", map[string]any{"max": k.Want}, fmt.Sprintf("Use at most %d items.", k.Want)
	case *kind.Enum:
		values := make([]string, len(k.Want))
		for i, w := range k.Want {
			values[i] = fmt.Sprint(w)
		}
		code, params, message = "enum", map[string]any{"values": k.Want}, "Choose one of: "+strings.Join(values, ", ")+"."
	case *kind.Const:
		code, params, message = "enum", map[string]any{"values": []any{k.Want}}, fmt.Sprintf("Choose one of: %v.", k.Want)
	case *kind.Pattern:
		code, params, message = "pattern", map[string]any{"pattern": k.Want}, "This is not in the expected format."
	case *kind.Format:
		code, params, message = "format", map[string]any{"format": k.Want}, fmt.Sprintf("This is not a valid %s.", k.Want)
	case *kind.AdditionalProperties:
		props := slices.Clone(k.Properties)
		sort.Strings(props)
		params = map[string]any{"fields": props}
		if allowed := s.allowedProperties(e); allowed != nil {
			params["allowed"] = allowed
		}
		code, message = "unknown_field", "Unknown field: "+strings.Join(props, ", ")+"."
	case *kind.Minimum:
		code, params, message = "minimum", map[string]any{"min": ratValue(k.Want)}, fmt.Sprintf("Use %s or more.", ratString(k.Want))
	case *kind.Maximum:
		code, params, message = "maximum", map[string]any{"max": ratValue(k.Want)}, fmt.Sprintf("Use %s or less.", ratString(k.Want))
	case *kind.UniqueItems:
		code, message = "unique_items", "Each item may appear only once."
	case *kind.MinProperties:
		code, params, message = "min_items", map[string]any{"min": k.Want}, fmt.Sprintf("Add at least %d entries.", k.Want)
	case *kind.MaxProperties:
		code, params, message = "max_items", map[string]any{"max": k.Want}, fmt.Sprintf("Use at most %d entries.", k.Want)
	case *kind.OneOf:
		code, message = "invalid", "This value matches none of the allowed forms."
		if len(k.Subschemas) > 1 {
			message = "This value matches more than one allowed form."
		}
	default:
		code, message = "invalid", "This value is not valid."
	}
	return []httpx.Issue{{Path: strings.Join(path, "."), Code: code, Params: params, Message: message}}
}

// TypeName is a JSON Schema type as a phrase ("string" is "text").
func TypeName(t string) string {
	switch t {
	case "string":
		return "text"
	case "array":
		return "a list"
	case "object":
		return "an object"
	case "integer":
		return "a whole number"
	case "number":
		return "a number"
	case "boolean":
		return "true or false"
	case "null":
		return "nothing"
	}
	return t
}

func ratString(r *big.Rat) string {
	if r == nil {
		return ""
	}
	if r.IsInt() {
		return r.Num().String()
	}
	return r.FloatString(6)
}

func ratValue(r *big.Rat) any {
	if r != nil && r.IsInt() {
		return r.Num().Int64()
	}
	f, _ := r.Float64()
	return f
}

func dedupe(issues []httpx.Issue) []httpx.Issue {
	seen := map[string]bool{}
	out := issues[:0]
	for _, i := range issues {
		k := i.Path + "\x00" + i.Code + "\x00" + i.Message
		if !seen[k] {
			seen[k] = true
			out = append(out, i)
		}
	}
	return out
}

// normalize converts YAML and Go values to the JSON data model the validator expects: maps with
// string keys, slices of any, and numbers as json.Number (any integer or float type).
func normalize(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = normalize(val)
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[fmt.Sprint(k)] = normalize(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = normalize(val)
		}
		return out
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return json.Number(fmt.Sprint(x))
	case float32:
		return json.Number(fmt.Sprint(x))
	case float64:
		b, _ := json.Marshal(x)
		return json.Number(b)
	}
	return v
}
