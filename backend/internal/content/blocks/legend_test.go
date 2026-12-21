package blocks

import (
	"encoding/json"
	"io/fs"
	"testing"

	"cybercompass/contracts"
)

func sectionIssues(t *testing.T, typ string, p map[string]any) map[string]string {
	t.Helper()
	_, issues, err := New(true).ValidateSections([]Section{{Type: typ, Payload: p}}, "s")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, i := range issues {
		out[i.Path] = i.Code
	}
	return out
}

// D112: the legend rule cases the zod mirror also checks (diagram-colors.cases.json): each payload is refused with
// the named code at the named path, and with nothing else.
func TestDiagramColourRules(t *testing.T) {
	data, err := fs.ReadFile(contracts.FS, "blocks/fixtures/diagram-colors.cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name, Type, Path, Code string
		Payload                map[string]any
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			got := sectionIssues(t, c.Type, c.Payload)
			if got["s.0.payload."+c.Path] != c.Code || len(got) != 1 {
				t.Errorf("want only %s at %s, got %v", c.Code, c.Path, got)
			}
		})
	}
}

// Colours are palette slots, never free values; without a legend they are allowed.
func TestDiagramColourSlots(t *testing.T) {
	flow := func(colour any) map[string]any {
		node := map[string]any{"id": "a", "label": "A"}
		if colour != nil {
			node["color"] = colour
		}
		return map[string]any{
			"nodes": []any{node, map[string]any{"id": "b", "label": "B"}},
			"edges": []any{map[string]any{"from": "a", "to": "b", "color": "k2"}},
		}
	}
	if got := sectionIssues(t, "flow", flow("k1")); len(got) != 0 {
		t.Errorf("colours without a legend were refused: %v", got)
	}
	for _, bad := range []any{"k7", "#ff0000", "blue"} {
		if got := sectionIssues(t, "flow", flow(bad)); got["s.0.payload.nodes.0.color"] == "" {
			t.Errorf("colour %v was accepted: %v", bad, got)
		}
	}
}
