package blocks

import (
	"encoding/json"
	"io/fs"
	"strings"
	"testing"

	"cybercompass/contracts"
)

func fixtures(t *testing.T, name string) []any {
	t.Helper()
	data, err := fs.ReadFile(contracts.FS, "blocks/fixtures/"+name)
	if err != nil {
		t.Fatal(err)
	}
	var list []any
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatal(err)
	}
	return list
}

// The fixtures the frontend's zod mirror also checks: every valid payload passes, every invalid one fails.
func TestFixtures(t *testing.T) {
	r := New(true)
	for _, key := range r.Keys() {
		t.Run(key, func(t *testing.T) {
			for i, p := range fixtures(t, key+".valid.json") {
				_, issues, err := r.ValidateSections([]Section{{Type: key, Heading: "H", Payload: p}}, "s")
				if err != nil || len(issues) > 0 {
					t.Errorf("valid %d refused: %v %v", i, issues, err)
				}
			}
			for i, p := range fixtures(t, key+".invalid.json") {
				_, issues, err := r.ValidateSections([]Section{{Type: key, Payload: p}}, "s")
				if err != nil {
					t.Fatal(err)
				}
				if len(issues) == 0 {
					t.Errorf("invalid %d accepted: %v", i, p)
				}
			}
		})
	}
}

func TestNormalizationAndPaths(t *testing.T) {
	r := New(true)
	clean, issues, err := r.ValidateSections([]Section{
		{Type: "prose", Heading: "  Title \t", Payload: map[string]any{"text": "\n  Body  \n"}},
		{Type: "callout", Heading: "", Payload: map[string]any{"text": " note "}},
		{Type: "code", Heading: nil, Payload: map[string]any{"code": "  ls -la  \n\n"}},
	}, "lessons.x.sections")
	if err != nil || len(issues) > 0 {
		t.Fatal(issues, err)
	}
	if *clean[0].Heading != "Title" || clean[0].Payload.(map[string]any)["text"] != "Body" {
		t.Errorf("prose: %+v", clean[0])
	}
	if clean[1].Heading != nil || clean[1].Payload.(map[string]any)["tone"] != "info" {
		t.Errorf("callout: %+v", clean[1])
	}
	code := clean[2].Payload.(map[string]any)
	if code["code"] != "  ls -la" || code["language"] != "text" {
		t.Errorf("code keeps leading spaces and gets a language: %+v", code)
	}

	_, issues, _ = r.ValidateSections([]Section{
		{Type: "prose", Payload: map[string]any{"text": "ok"}},
		{Type: "flow", Payload: map[string]any{"nodes": []any{map[string]any{"id": "a", "label": "A"}, map[string]any{"id": "b", "label": "B"}},
			"edges": []any{map[string]any{"from": "a", "to": "zzz"}}}},
		{Type: "nope", Payload: map[string]any{}},
	}, "lessons.x.sections")
	paths := map[string]string{}
	for _, i := range issues {
		paths[i.Path] = i.Code
	}
	if paths["lessons.x.sections.1.payload.edges.0.to"] != "unknown_id" || paths["lessons.x.sections.2.type"] != "enum" {
		t.Fatalf("got %v", paths)
	}
}

func TestScriptedThreeDCanBeTurnedOff(t *testing.T) {
	p := fixtures(t, "script-3d.valid.json")[0]
	_, issues, _ := New(false).ValidateSections([]Section{{Type: "script-3d", Payload: p}}, "s")
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "turned off") {
		t.Fatalf("got %v", issues)
	}
}

// A section marked KeepBroken that fails its type or payload checks is kept exactly as sent, with
// its issues (paths relative to the section) instead of refusing the list; heading and sources
// problems still refuse, and a KeepBroken section that is valid is stored clean (D105).
func TestKeepBroken(t *testing.T) {
	r := New(true)
	bad := map[string]any{"text": "  x  ", "extra": 1}
	clean, issues, err := r.ValidateSections([]Section{
		{Type: "prose", Payload: map[string]any{"text": "ok"}},
		{Type: "callout", Payload: bad, KeepBroken: true},
		{Type: "zoom", Payload: map[string]any{"levels": []any{}}, KeepBroken: true},
		{Type: "prose", Payload: map[string]any{"text": " fine "}, KeepBroken: true},
	}, "sections")
	if err != nil || len(issues) > 0 {
		t.Fatal(issues, err)
	}
	if clean[0].Issues != nil || clean[3].Issues != nil || clean[3].Payload.(map[string]any)["text"] != "fine" {
		t.Errorf("valid sections: %+v %+v", clean[0], clean[3])
	}
	if p := clean[1].Payload.(map[string]any); p["text"] != "  x  " || p["tone"] != nil || len(clean[1].Issues) == 0 || !strings.HasPrefix(clean[1].Issues[0].Path, "payload") {
		t.Errorf("broken callout not kept as sent: %+v", clean[1])
	}
	if clean[2].Type != "zoom" || len(clean[2].Issues) != 1 || clean[2].Issues[0].Path != "type" {
		t.Errorf("unknown type: %+v", clean[2])
	}
	_, issues, _ = r.ValidateSections([]Section{{Type: "prose", Heading: strings.Repeat("h", 200), Payload: map[string]any{}, KeepBroken: true}}, "sections")
	if len(issues) != 1 || issues[0].Path != "sections.0.heading" {
		t.Errorf("a heading problem must still refuse: %v", issues)
	}
}
