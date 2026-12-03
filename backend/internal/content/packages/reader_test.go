package packages_test

import (
	"strings"
	"testing"

	"cybercompass/internal/content/blocks"
	"cybercompass/internal/content/packages"
)

func TestTheReaderRefusesABrokenEnvelopePrecisely(t *testing.T) {
	s := packages.New(nil, blocks.New(true), nil, nil, nil)
	cases := []struct{ name, in, path, code string }{
		{"empty", ``, "package", "invalid_json"},
		{"array", `[]`, "package", "type"},
		{"version", `{"format":"cybercompass.content","format_version":2,"kind":"post","document":{}}`, "format_version", "unsupported_version"},
		{"kind", `{"format":"cybercompass.content","format_version":1,"kind":"x"}`, "kind", "enum"},
		{"extra", `{"format":"cybercompass.content","format_version":1,"kind":"post","document":{},"nope":1}`, "nope", "unknown_field"},
		{"file", `{"format":"cybercompass.content","format_version":1,"kind":"post","document":{"title":{"$file":"a.md"}}}`, "document.title", "file_reference"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, issues := s.Read([]byte(c.in))
			for _, is := range issues {
				if is.Path == c.path && is.Code == c.code {
					if !strings.Contains(is.Message, "Expected ") && c.code != "invalid_json" && c.code != "file_reference" {
						t.Errorf("message: %q", is.Message)
					}
					return
				}
			}
			t.Errorf("want %s %s, got %+v", c.path, c.code, issues)
		})
	}
	var deep strings.Builder
	deep.WriteString(strings.Repeat(`{"a":`, packages.MaxDepth+1))
	deep.WriteString("1" + strings.Repeat("}", packages.MaxDepth+1))
	if _, issues := s.Read([]byte(deep.String())); len(issues) == 0 {
		t.Error("nesting beyond the limit is refused")
	}
}
