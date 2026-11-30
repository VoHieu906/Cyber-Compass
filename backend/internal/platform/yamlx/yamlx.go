// Package yamlx reads YAML files written by people and chatbots: strict typed decoding (unknown
// fields and repeated keys are errors), generic decoding for JSON Schema checks, and the line and
// column of a dotted path, so every problem names the place to fix (D87).
package yamlx

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/parser"
)

// Strict decodes data into v, refusing fields v does not declare and keys given twice. The error
// names the line and column.
func Strict(data []byte, v any) error {
	return yaml.UnmarshalWithOptions(data, v, yaml.Strict())
}

// Generic decodes data into maps, slices and scalars, the shape JSON Schema validation reads.
func Generic(data []byte) (any, error) {
	var v any
	if err := yaml.UnmarshalWithOptions(bytes.Clone(data), &v); err != nil {
		return nil, err
	}
	return v, nil
}

// Locate gives the line and column of the value at a dotted path ("chapters.0.lessons.2.title")
// within data, whose generic decoding is value (it tells a list index from a key named "0").
// It returns the closest existing ancestor when the path itself does not exist (a missing field).
func Locate(data []byte, value any, path string) (line, col int, ok bool) {
	file, err := parser.ParseBytes(data, 0)
	if err != nil {
		return 0, 0, false
	}
	b := (&yaml.PathBuilder{}).Root()
	current := value
	locate := func(b *yaml.PathBuilder) (int, int, bool) {
		node, err := b.Build().FilterFile(file)
		if err != nil || node == nil || node.GetToken() == nil {
			return 0, 0, false
		}
		pos := node.GetToken().Position
		return pos.Line, pos.Column, true
	}
	line, col, ok = locate(b)
	if path == "" {
		return line, col, ok
	}
	for _, seg := range strings.Split(path, ".") {
		switch c := current.(type) {
		case []any:
			n, err := strconv.Atoi(seg)
			if err != nil || n < 0 || n >= len(c) {
				return line, col, ok
			}
			b = b.Index(uint(n)) //nolint:gosec // n checked above
			current = c[n]
		case map[string]any:
			next, found := c[seg]
			if !found {
				return line, col, ok
			}
			b = b.Child(seg)
			current = next
		default:
			return line, col, ok
		}
		if l, cl, found := locate(b); found {
			line, col, ok = l, cl, true
		}
	}
	return line, col, ok
}

// Where formats a place in a file for messages: "courses/x.yaml:12:5".
func Where(file string, line, col int) string {
	if line == 0 {
		return file
	}
	return fmt.Sprintf("%s:%d:%d", file, line, col)
}
