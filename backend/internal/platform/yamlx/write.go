package yamlx

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/printer"
	"github.com/goccy/go-yaml/token"
)

// Marshal writes v as YAML the way content files are written: two-space indentation, indented
// list items, multi-line text as literal blocks (|) so Markdown and code stay readable. Ordered
// maps (yaml.MapSlice) keep their key order.
func Marshal(v any) ([]byte, error) {
	node, err := yaml.ValueToNode(v, yaml.UseLiteralStyleIfMultiline(true), yaml.Indent(2), yaml.IndentSequence(true))
	if err != nil {
		return nil, err
	}
	ast.Walk(questionQuoter{}, node)
	var p printer.Printer
	return p.PrintNode(node), nil
}

// questionQuoter quotes a text that begins with "? ": the library (1.19.2) writes it plain, and YAML
// reads that as the start of a complex key.
type questionQuoter struct{}

func (q questionQuoter) Visit(node ast.Node) ast.Visitor {
	if text, ok := node.(*ast.StringNode); ok && strings.HasPrefix(text.Value, "? ") && !strings.Contains(text.Value, "\n") {
		text.Token.Type = token.DoubleQuoteType
	}
	return q
}

// FromJSON decodes JSON keeping object key order (yaml.MapSlice) and whole numbers as int64,
// ready for Marshal.
func FromJSON(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	return decodeJSON(dec)
}

func decodeJSON(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			m := yaml.MapSlice{}
			for dec.More() {
				k, err := dec.Token()
				if err != nil {
					return nil, err
				}
				v, err := decodeJSON(dec)
				if err != nil {
					return nil, err
				}
				m = append(m, yaml.MapItem{Key: k, Value: v})
			}
			_, err := dec.Token()
			return m, err
		case '[':
			list := []any{}
			for dec.More() {
				v, err := decodeJSON(dec)
				if err != nil {
					return nil, err
				}
				list = append(list, v)
			}
			_, err := dec.Token()
			return list, err
		}
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return i, nil
		}
		return t.Float64()
	}
	return tok, nil
}
