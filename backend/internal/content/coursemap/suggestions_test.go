package coursemap

import (
	"reflect"
	"strings"
	"testing"
)

// The rules are ARCHITECTURE §6.8.

func lesson(slug string, chapter uint64) SuggestLesson {
	return SuggestLesson{Slug: slug, Chapter: chapter}
}

func edge(from, to, kind string) map[string]any {
	return map[string]any{"from": from, "to": to, "type": kind}
}

func keys(s []map[string]any) []string {
	out := []string{}
	for _, m := range s {
		out = append(out, m["key"].(string))
	}
	return out
}

func TestStartMapChainsTheLessons(t *testing.T) {
	lessons := []SuggestLesson{lesson("a", 1), lesson("b", 1), lesson("c", 2)}
	got := Suggest(nil, lessons, "  The big problem  ")
	if len(got) != 1 || got[0]["key"] != "start_map" {
		t.Fatalf("%v", got)
	}
	g := got[0]["graph"].(map[string]any)
	want := []any{edge("a", "b", "builds-on"), edge("b", "c", "requires")}
	if g["problem"] != "The big problem" || g["layout"] != "auto" || g["version"] != 1 || !reflect.DeepEqual(g["edges"], want) {
		t.Errorf("%v", g)
	}
	if g := Suggest(nil, lessons[:1], "")[0]["graph"].(map[string]any); g["problem"] != "a" {
		t.Errorf("no summary: the first lesson's slug, got %v", g["problem"])
	}
	long := Suggest(nil, lessons, strings.Repeat("é", 250))[0]["graph"].(map[string]any)["problem"].(string)
	if r := []rune(long); len(r) != 200 || r[199] != '…' {
		t.Errorf("clipped to 200 runes with an ellipsis: %d", len(r))
	}
	if len(Suggest(nil, nil, "x")) != 0 {
		t.Error("no lessons, no start map")
	}
}

func TestRelationsForUnconnectedLessons(t *testing.T) {
	lessons := []SuggestLesson{lesson("a", 1), lesson("b", 1), lesson("c", 2), lesson("d", 2)}
	tests := []struct {
		name  string
		edges []any
		want  []string
	}{
		{"nothing is connected: each gets one, the next counts as an edge", []any{}, []string{"relation:a", "relation:c", "relation:d"}},
		{"a connected lesson gets nothing", []any{edge("a", "b", "builds-on"), edge("b", "c", "requires"), edge("c", "d", "builds-on")}, []string{}},
	}
	for _, tc := range tests {
		got := keys(Suggest(map[string]any{"version": 1, "problem": "p", "layout": "auto", "edges": tc.edges}, lessons, ""))
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %v", tc.name, got)
		}
	}
}

func TestRelationDirectionAndLoops(t *testing.T) {
	lessons := []SuggestLesson{lesson("a", 1), lesson("b", 1), lesson("c", 2)}
	// a is first: it points forward (builds-on b). c is in another chapter: requires from b.
	g := map[string]any{"version": 1, "problem": "p", "layout": "auto", "edges": []any{edge("b", "c", "feeds-into")}}
	got := Suggest(g, lessons, "")
	if len(got) != 1 || !reflect.DeepEqual(got[0]["edge"], edge("a", "b", "builds-on")) || got[0]["resolves"] != "unconnected" {
		t.Fatalf("%v", got)
	}
	// The previous edge would close a loop (c already leads to b): the forward candidate is tried, then none.
	g = map[string]any{"version": 1, "problem": "p", "layout": "auto", "edges": []any{edge("b", "a", "requires"), edge("c", "b", "requires")}}
	if got := Suggest(g, []SuggestLesson{lesson("a", 1), lesson("b", 1), lesson("c", 2), lesson("d", 2)}, ""); len(got) != 1 || !reflect.DeepEqual(got[0]["edge"], edge("c", "d", "builds-on")) {
		t.Errorf("d: %v", got)
	}
	if !closesLoop(edge("a", "b", "requires"), []any{edge("b", "c", "builds-on"), edge("c", "a", "feeds-into")}) {
		t.Error("a loop of ordering edges")
	}
	if closesLoop(edge("a", "b", "requires"), []any{edge("b", "a", "contrasts-with")}) || closesLoop(edge("a", "b", "parallel-to"), []any{edge("b", "a", "requires")}) {
		t.Error("only ordering edges count")
	}
}

func TestPlacementOfUnplacedLessons(t *testing.T) {
	lessons := []SuggestLesson{lesson("a", 1), lesson("b", 1), lesson("c", 1), lesson("d", 2)}
	lanes := []any{map[string]any{"id": "x", "label": "X"}}
	base := func(placement map[string]any) map[string]any {
		return map[string]any{"version": 1, "problem": "p", "layout": "manual", "lanes": lanes, "placement": placement,
			"edges": []any{edge("a", "b", "builds-on"), edge("b", "c", "builds-on"), edge("c", "d", "requires")}}
	}
	cell := func(col, row int, lane string) map[string]any {
		p := map[string]any{"col": col, "row": row}
		if lane != "" {
			p["lane"] = lane
		}
		return p
	}
	var placed []map[string]any
	for _, s := range Suggest(base(map[string]any{"a": cell(0, 0, "x"), "b": cell(1, 0, "x")}), lessons, "") {
		if s["type"] == "placement" {
			placed = append(placed, s)
		}
	}
	// c: its chapter sits in lane x, first free cell after b. d: its chapter has nothing placed, so the nearest placed lesson before it (c, just suggested) gives the lane.
	if len(placed) != 2 || placed[0]["lesson"] != "c" || !reflect.DeepEqual(placed[0]["placement"], cell(2, 0, "x")) {
		t.Fatalf("%v", placed)
	}
	if placed[1]["lesson"] != "d" || !reflect.DeepEqual(placed[1]["placement"], cell(3, 0, "x")) || placed[1]["key"] != "placement:d" {
		t.Errorf("d: %v", placed[1])
	}
	// The end of a row wraps to the next; a full grid gives none.
	p := place("b", lessons, map[string]any{"a": cell(7, 3, "")}, []string{"x"})
	if !reflect.DeepEqual(p, cell(0, 4, "")) {
		t.Errorf("wrap: %v", p)
	}
	full := map[string]any{}
	for r := 0; r < gridRows; r++ {
		for c := 0; c < gridCols; c++ {
			full[strings.Repeat("z", 1)+string(rune('a'+r))+string(rune('a'+c))] = cell(c, r, "")
		}
	}
	if place("b", lessons, full, nil) != nil {
		t.Error("a full grid has no free cell")
	}
	// An automatic layout never needs a placement.
	auto := base(nil)
	auto["layout"] = "auto"
	for _, s := range Suggest(auto, lessons, "") {
		if s["type"] == "placement" {
			t.Errorf("auto: %v", s)
		}
	}
}

func TestLessonSuggestions(t *testing.T) {
	sections := []SuggestSection{
		{UUID: "u1", Type: "prose"},
		{UUID: "u2", Type: "layer-stack", Heading: "Layers"},
		{UUID: "u3", Type: "flow", Payload: map[string]any{"edges": []any{map[string]any{"from": "a", "to": "b"}}}},
		{UUID: "u4", Type: "flow", Payload: map[string]any{"edges": []any{map[string]any{"from": "a", "to": "b"}, map[string]any{"from": "b", "to": "a"}}}},
		{UUID: "u5", Type: "comparison"},
	}
	got := ForLesson("  A summary.  ", sections, nil)
	if len(got) != 5 || got[0]["type"] != "problem" || got[0]["problem"] != "A summary." || got[0]["draft"] != true {
		t.Fatalf("%v", got)
	}
	var shapes []string
	for _, s := range got[1:] {
		shapes = append(shapes, s["shape"].(string)+"@"+s["section"].(string))
	}
	if !reflect.DeepEqual(shapes, []string{"layers@u2", "pipeline@u3", "cycle@u4", "matrix@u5"}) || got[1]["heading"] != "Layers" || got[2]["heading"] != nil || got[1]["block"] != "layer-stack" {
		t.Errorf("%v", shapes)
	}
	// A written problem stops both; a shape-less architecture with a problem is the author's choice.
	if got := ForLesson("A summary.", sections, map[string]any{"problem": "Why"}); len(got) != 0 {
		t.Errorf("problem written: %v", got)
	}
	if got := ForLesson("A summary.", sections, map[string]any{"problem": " ", "shape": "tree"}); len(got) != 1 || got[0]["type"] != "problem" {
		t.Errorf("a shape stops shape suggestions: %v", got)
	}
	if got := ForLesson(" ", nil, nil); len(got) != 0 {
		t.Errorf("nothing to suggest: %v", got)
	}
	if got := ForLesson(strings.Repeat("x", 200), nil, nil)[0]["problem"].(string); len([]rune(got)) != 140 {
		t.Errorf("clipped to 140: %d", len([]rune(got)))
	}
	// In a course, a lesson's suggestions carry its slug and a key with the section for a shape.
	l := lesson("l", 1)
	l.Summary, l.Sections = "S", sections[:2]
	all := Suggest(map[string]any{"version": 1, "problem": "p", "layout": "auto", "edges": []any{}}, []SuggestLesson{l}, "")
	if !reflect.DeepEqual(keys(all), []string{"problem:l", "shape:l:u2"}) || all[1]["lesson"] != "l" {
		t.Errorf("%v", keys(all))
	}
}

// D91: a zoom block repeats one pattern at several scales, so it has no single architecture shape.
func TestZoomBlockSuggestsNoShape(t *testing.T) {
	got := ForLesson("A summary.", []SuggestSection{{UUID: "z", Type: "zoom", Heading: "Memory"}}, nil)
	if len(got) != 1 || got[0]["type"] != "problem" {
		t.Errorf("only the problem is suggested for a zoom block: %v", got)
	}
}

// D92 and D93: a scale and a trade-off are not architecture shapes either.
func TestSpectrumAndTensionBlocksSuggestNoShape(t *testing.T) {
	for _, kind := range []string{"spectrum", "tension", "cluster"} {
		got := ForLesson("A summary.", []SuggestSection{{UUID: "z", Type: kind, Heading: "Heading"}}, nil)
		if len(got) != 1 || got[0]["type"] != "problem" {
			t.Errorf("only the problem is suggested for a %s block: %v", kind, got)
		}
	}
}
