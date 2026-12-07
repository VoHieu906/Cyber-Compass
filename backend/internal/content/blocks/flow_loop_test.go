package blocks

import (
	"encoding/json"
	"strings"
	"testing"
)

func fnode(id string) map[string]any { return map[string]any{"id": id, "label": id} }

func fedge(a, b string, extra ...string) map[string]any {
	e := map[string]any{"from": a, "to": b}
	if len(extra) > 0 {
		e["effect"] = extra[0]
	}
	return e
}

func ring(over map[string]any) map[string]any {
	p := map[string]any{
		"layout": "loop",
		"loop":   []any{"a", "b", "c"},
		"nodes":  []any{fnode("a"), fnode("b"), fnode("c")},
		"edges":  []any{fedge("a", "b"), fedge("b", "c"), fedge("c", "a")},
	}
	for k, v := range over {
		if v == nil {
			delete(p, k)
			continue
		}
		p[k] = v
	}
	return p
}

func flowIssues(t *testing.T, p map[string]any) map[string]string {
	t.Helper()
	_, issues, err := New(true).ValidateSections([]Section{{Type: "flow", Payload: p}}, "s")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, i := range issues {
		out[i.Path] = i.Code
	}
	return out
}

func TestFlowLoopChecks(t *testing.T) {
	if got := flowIssues(t, ring(nil)); len(got) != 0 {
		t.Fatalf("a valid loop was refused: %v", got)
	}
	out := fnode("x")
	cases := []struct {
		name string
		p    map[string]any
		path string
		code string
	}{
		{"loop missing", ring(map[string]any{"loop": nil}), "s.0.payload.loop", "loop_required"},
		{"loop id unknown", ring(map[string]any{"loop": []any{"a", "b", "zzz"}}), "s.0.payload.loop.2", "unknown_id"},
		{"loop id twice", ring(map[string]any{"loop": []any{"a", "b", "a"}}), "s.0.payload.loop.2", "duplicate_id"},
		{"closing edge missing", ring(map[string]any{"edges": []any{fedge("a", "b"), fedge("b", "c")}}), "s.0.payload.loop.2", "loop_edge_missing"},
		{"shortcut chord", ring(map[string]any{"edges": []any{fedge("a", "b"), fedge("b", "c"), fedge("c", "a"), fedge("a", "c")}}), "s.0.payload.edges.3", "loop_chord"},
		{"outside node not linked", ring(map[string]any{"nodes": []any{fnode("a"), fnode("b"), fnode("c"), out}}), "s.0.payload.nodes.3", "loop_detached"},
		{"loop fields without layout", ring(map[string]any{"layout": "graph"}), "s.0.payload.loop", "loop_fields_without_layout"},
		{"kind contradicts effects", ring(map[string]any{"loop_kind": "reinforcing", "edges": []any{fedge("a", "b", "same"), fedge("b", "c", "opposite"), fedge("c", "a", "same")}}), "s.0.payload.loop_kind", "loop_kind_mismatch"},
	}
	for _, cs := range cases {
		t.Run(cs.name, func(t *testing.T) {
			if got := flowIssues(t, cs.p)[cs.path]; got != cs.code {
				t.Errorf("%s: want %s, got %q", cs.path, cs.code, got)
			}
		})
	}

	ok := ring(map[string]any{"nodes": []any{fnode("a"), fnode("b"), fnode("c"), out}, "edges": []any{fedge("a", "b"), fedge("b", "c"), fedge("c", "a"), fedge("x", "b")}})
	if got := flowIssues(t, ok); len(got) != 0 {
		t.Fatalf("an outside node that feeds the loop was refused: %v", got)
	}
}

func TestFlowLoopHint(t *testing.T) {
	r := New(true)
	derived := ring(map[string]any{"edges": []any{fedge("a", "b", "same"), fedge("b", "c", "opposite"), fedge("c", "a", "same")}})
	h := r.Hints("flow", derived)
	if len(h) != 1 || h[0].Code != "loop_kind_missing" {
		t.Fatalf("want one loop_kind_missing hint, got %v", h)
	}
	derived["loop_kind"] = "balancing"
	if h := r.Hints("flow", derived); len(h) != 0 {
		t.Fatalf("an authored loop_kind needs no hint: %v", h)
	}
	if h := r.Hints("flow", ring(nil)); len(h) != 0 {
		t.Fatalf("edges without effects cannot derive a kind: %v", h)
	}
}

// The loop examples of the AI guide are complete sections: they pass the registry with their sources, and the
// superseded NIST model says so in its note.
func TestFlowLoopExamplesAreValid(t *testing.T) {
	r := New(true)
	infos, err := r.Infos()
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range infos {
		if in.Key != "flow" {
			continue
		}
		if len(in.MoreExamples) != 2 {
			t.Fatalf("want two further flow examples, got %d", len(in.MoreExamples))
		}
		for i, more := range in.MoreExamples {
			var payload, src any
			if err := json.Unmarshal(more.Payload, &payload); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(more.Sources, &src); err != nil || src == nil {
				t.Fatalf("example %d has no sources", i+2)
			}
			if _, issues, err := r.ValidateSections([]Section{{Type: "flow", Heading: more.Heading, Payload: payload, Sources: src}}, "s"); err != nil || len(issues) > 0 {
				t.Errorf("example %d is refused: %v %v", i+2, issues, err)
			}
			if h := r.Hints("flow", payload.(map[string]any)); len(h) != 0 {
				t.Errorf("example %d leaves a hint: %v", i+2, h)
			}
		}
		if !strings.Contains(in.MoreExamples[1].Note, "supersedes") || !strings.Contains(in.MoreExamples[1].Note, "CSF 2.0") {
			t.Errorf("the NIST example must say it is superseded and point to Rev. 3's model: %q", in.MoreExamples[1].Note)
		}
	}
}
