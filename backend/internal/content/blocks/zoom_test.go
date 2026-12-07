package blocks

import (
	"encoding/json"
	"testing"
)

func zoomLevel(title string, ids []string, focus string, extra map[string]any) map[string]any {
	items := make([]any, len(ids))
	for i, id := range ids {
		items[i] = map[string]any{"id": id, "label": id}
	}
	l := map[string]any{"title": title, "items": items}
	if focus != "" {
		l["focus"] = focus
	}
	for k, v := range extra {
		l[k] = v
	}
	return l
}

func zoomIssues(t *testing.T, levels ...any) map[string]string {
	t.Helper()
	_, issues, err := New(true).ValidateSections([]Section{{Type: "zoom", Payload: map[string]any{"levels": levels}}}, "s")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, i := range issues {
		out[i.Path] = i.Code
	}
	return out
}

func TestZoomChecks(t *testing.T) {
	ok := zoomIssues(t, zoomLevel("A", []string{"a", "b"}, "a", nil), zoomLevel("B", []string{"c", "d"}, "", map[string]any{"same_as_above": "The same."}))
	if len(ok) != 0 {
		t.Fatalf("a valid zoom was refused: %v", ok)
	}

	cases := []struct {
		name   string
		levels []any
		path   string
		code   string
	}{
		{"focus names no item", []any{zoomLevel("A", []string{"a", "b"}, "zzz", nil), zoomLevel("B", []string{"c", "d"}, "", nil)}, "s.0.payload.levels.0.focus", "unknown_id"},
		{"focus missing before the last level", []any{zoomLevel("A", []string{"a", "b"}, "", nil), zoomLevel("B", []string{"c", "d"}, "", nil)}, "s.0.payload.levels.0.focus", "focus_required"},
		{"focus on the last level", []any{zoomLevel("A", []string{"a", "b"}, "a", nil), zoomLevel("B", []string{"c", "d"}, "c", nil)}, "s.0.payload.levels.1.focus", "focus_on_last"},
		{"duplicate ids in a level", []any{zoomLevel("A", []string{"a", "a"}, "a", nil), zoomLevel("B", []string{"c", "d"}, "", nil)}, "s.0.payload.levels.0.items.1.id", "duplicate_id"},
		{"same_as_above on level 1", []any{zoomLevel("A", []string{"a", "b"}, "a", map[string]any{"same_as_above": "x"}), zoomLevel("B", []string{"c", "d"}, "", nil)}, "s.0.payload.levels.0.same_as_above", "same_as_above_first"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := zoomIssues(t, c.levels...)[c.path]; got != c.code {
				t.Errorf("%s: want %s, got %q", c.path, c.code, got)
			}
		})
	}

	// The same id on two different levels is fine: ids are unique per level.
	if got := zoomIssues(t, zoomLevel("A", []string{"a", "b"}, "a", nil), zoomLevel("B", []string{"a", "b"}, "", nil)); len(got) != 0 {
		t.Errorf("ids repeat across levels: %v", got)
	}
}

// Chatbots copy the guide's examples, so a type that ships figures ships them with their sources, and the
// complete example section (payload and sources) passes the same validation a saved section does.
func TestSourcedExamplesAreComplete(t *testing.T) {
	r := New(true)
	infos, err := r.Infos()
	if err != nil {
		t.Fatal(err)
	}
	needs := map[string]bool{"spectrum": true, "tension": true, "cluster": true}
	for _, in := range infos {
		if len(in.ExampleSources) == 0 {
			if needs[in.Key] {
				t.Errorf("%s: its example states figures but has no example-sources fixture", in.Key)
			}
			continue
		}
		var example, sources any
		if err := json.Unmarshal(in.Example, &example); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(in.ExampleSources, &sources); err != nil {
			t.Fatalf("%s example sources: %v", in.Key, err)
		}
		_, issues, err := r.ValidateSections([]Section{{Type: in.Key, Heading: "H", Payload: example, Sources: sources}}, "s")
		if err != nil || len(issues) > 0 {
			t.Errorf("%s: the example section with its sources is refused: %v %v", in.Key, issues, err)
		}
		for i, more := range in.MoreExamples {
			var payload, src any
			if err := json.Unmarshal(more.Payload, &payload); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(more.Sources, &src); err != nil || src == nil {
				t.Fatalf("%s example %d has no sources: %v", in.Key, i+2, err)
			}
			_, issues, err := r.ValidateSections([]Section{{Type: in.Key, Heading: "H", Payload: payload, Sources: src}}, "s")
			if err != nil || len(issues) > 0 {
				t.Errorf("%s example %d is refused: %v %v", in.Key, i+2, issues, err)
			}
		}
		if in.Key == "tension" && len(in.MoreExamples) == 0 {
			t.Errorf("tension ships a second example (the memory page sizes)")
		}
	}
}
