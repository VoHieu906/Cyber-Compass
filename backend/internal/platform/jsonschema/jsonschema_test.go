package jsonschema

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/google/go-cmp/cmp"

	"cybercompass/contracts"
)

const thing = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "type": "object",
  "additionalProperties": false,
  "required": ["name", "kind"],
  "properties": {
    "name": {"type": "string", "minLength": 1, "maxLength": 5},
    "kind": {"enum": ["a", "b"]},
    "id": {"type": "string", "format": "uuid"},
    "parts": {"type": "array", "maxItems": 1, "items": {"$ref": "part.json"}},
    "size": {"type": "integer", "minimum": 2}
  }
}`

const part = `{"type": "object", "required": ["label"], "properties": {"label": {"type": "string"}}}`

func set() *Set {
	return NewSet(fstest.MapFS{
		"x/thing.json": {Data: []byte(thing)},
		"x/part.json":  {Data: []byte(part)},
	})
}

func TestIssuesNamePathCodeAndMessage(t *testing.T) {
	issues, err := set().Validate("x/thing.json", map[string]any{
		"name":  "",
		"id":    "not-a-uuid",
		"parts": []any{map[string]any{}, map[string]any{"label": 3}},
		"size":  uint64(1),
		"extra": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, i := range issues {
		got[i.Path] = i.Code + ": " + i.Message
	}
	want := map[string]string{
		"kind":          "required: This field is required.",
		"name":          "min_length: This can not be empty.",
		"id":            "format: This is not a valid uuid.",
		"parts":         "max_items: Use at most 1 items.",
		"parts.0.label": "required: This field is required.",
		"parts.1.label": "type: Expected text.",
		"size":          "minimum: Use 2 or more.",
		"":              "unknown_field: Unknown field: extra.",
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatal(diff)
	}
}

func TestValidDataHasNoIssues(t *testing.T) {
	issues, err := set().Validate("x/thing.json", map[string]any{"name": "ok", "kind": "a", "size": 2.0})
	if err != nil || len(issues) != 0 {
		t.Fatalf("%v %v", issues, err)
	}
}

func TestEveryContractSchemaCompiles(t *testing.T) {
	s := NewSet(contracts.FS)
	n := 0
	err := fs.WalkDir(contracts.FS, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".json") || strings.Contains(path, "fixtures") {
			return err
		}
		n++
		_, err = s.Schema(path)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 40 {
		t.Fatalf("only %d schemas found", n)
	}
}
