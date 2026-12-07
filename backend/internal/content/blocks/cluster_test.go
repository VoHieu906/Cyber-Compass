package blocks

import (
	"encoding/json"
	"testing"

	"cybercompass/contracts"
)

func grp(id string) map[string]any {
	return map[string]any{"id": id, "label": id, "tone": "neutral", "common": "What " + id + " members share."}
}

func itm(id string, groups ...string) map[string]any {
	gs := make([]any, len(groups))
	for i, g := range groups {
		gs[i] = g
	}
	return map[string]any{"id": id, "label": id, "groups": gs}
}

func clusterOf(groups []any, items ...any) map[string]any {
	return map[string]any{"groups": groups, "items": items}
}

func clusterIssues(t *testing.T, p map[string]any) map[string]string {
	t.Helper()
	_, issues, err := New(true).ValidateSections([]Section{{Type: "cluster", Payload: p}}, "s")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, i := range issues {
		out[i.Path] = i.Code
	}
	return out
}

func TestClusterChecks(t *testing.T) {
	two := []any{grp("a"), grp("b")}
	ok := clusterOf(two, itm("x", "a"), itm("y", "a", "b"), itm("z", "b"))
	if got := clusterIssues(t, ok); len(got) != 0 {
		t.Fatalf("a valid cluster was refused: %v", got)
	}
	region := func(n int) []any { // n items in group a alone
		out := []any{itm("shared", "a", "b"), itm("only-b", "b")}
		for i := 0; i < n; i++ {
			out = append(out, itm("a"+string(rune('a'+i)), "a"))
		}
		return out
	}
	four := []any{grp("a"), grp("b"), grp("c"), grp("d")}
	cases := []struct {
		name string
		p    map[string]any
		path string
		code string
	}{
		{"duplicate group id", clusterOf([]any{grp("a"), grp("a")}, itm("x", "a"), itm("y", "a")), "s.0.payload.groups.1.id", "duplicate_id"},
		{"duplicate item id", clusterOf(two, itm("x", "a"), itm("x", "b")), "s.0.payload.items.1.id", "duplicate_id"},
		{"unknown group", clusterOf(two, itm("x", "a"), itm("y", "zzz")), "s.0.payload.items.1.groups.0", "unknown_id"},
		{"same group twice", clusterOf(two, itm("x", "a", "a"), itm("y", "b")), "s.0.payload.items.0.groups.1", "duplicate_id"},
		{"three groups on one item", clusterOf([]any{grp("a"), grp("b"), grp("c")}, itm("x", "a", "b", "c")), "s.0.payload.items.0.groups", "max_items"},
		{"a group without items", clusterOf(two, itm("x", "a"), itm("y", "a")), "s.0.payload.groups.1", "group_empty"},
		{"a venn region over its limit", clusterOf(two, region(7)...), "s.0.payload.items.8", "region_full"},
		{"bad ref", map[string]any{"groups": two, "items": []any{itm("x", "a"), map[string]any{"id": "y", "label": "y", "groups": []any{"b"}, "ref": "T12"}}}, "s.0.payload.items.1.ref", "pattern"},
	}
	for _, cs := range cases {
		t.Run(cs.name, func(t *testing.T) {
			if got := clusterIssues(t, cs.p)[cs.path]; got != cs.code {
				t.Errorf("%s: want %s, got %q", cs.path, cs.code, got)
			}
		})
	}
	// Four or more groups are drawn as cards, so no region limit applies.
	items := []any{itm("shared", "a", "b"), itm("only-c", "c"), itm("only-d", "d")}
	for i := 0; i < 8; i++ {
		items = append(items, itm("a"+string(rune('a'+i)), "a"))
	}
	if got := clusterIssues(t, clusterOf(four, items...)); len(got) != 0 {
		t.Fatalf("cards have no region limit: %v", got)
	}
}

func TestClusterHintWarnsWhenCirclesWontBeDrawn(t *testing.T) {
	r := New(true)
	two := []any{grp("a"), grp("b")}
	four := func(n int) map[string]any {
		items := []any{itm("only-b", "b")}
		for i := 0; i < n; i++ {
			items = append(items, itm("a"+string(rune('a'+i)), "a"))
		}
		return clusterOf(two, items...)
	}
	if h := r.Hints("cluster", four(3)); len(h) != 0 {
		t.Fatalf("three items in a region still draw circles: %v", h)
	}
	h := r.Hints("cluster", four(4))
	if len(h) != 1 || h[0].Code != "region_cards" || h[0].Path != "items.4" {
		t.Fatalf("want one region_cards hint at the fourth item of the region, got %v", h)
	}
	// Four groups are always cards, so there is nothing to warn about.
	g4 := clusterOf([]any{grp("a"), grp("b"), grp("c"), grp("d")}, itm("1", "a"), itm("2", "a"), itm("3", "a"), itm("4", "a"), itm("5", "b"), itm("6", "c"), itm("7", "d"))
	if h := r.Hints("cluster", g4); len(h) != 0 {
		t.Fatalf("cards by design need no hint: %v", h)
	}
	// The hint never refuses: four items validate.
	if got := clusterIssues(t, four(4)); len(got) != 0 {
		t.Fatalf("a region of four is valid: %v", got)
	}
}

// Both languages build a reference's URL from one table of pairs, never from free text.
func TestRefURLs(t *testing.T) {
	var pairs []struct{ Ref, URL string }
	raw, err := contracts.FS.ReadFile("blocks/fixtures/cluster.refs.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &pairs); err != nil {
		t.Fatal(err)
	}
	for _, p := range pairs {
		if got, ok := RefURL(p.Ref); !ok || got != p.URL {
			t.Errorf("%s: want %s, got %q (%v)", p.Ref, p.URL, got, ok)
		}
	}
	for _, bad := range []string{"", "t1557", "T155", "T1557.1", "CWE-", "CVE-21-1", "CAPEC-12345", "T1557 ", "https://x.test/T1557"} {
		if got, ok := RefURL(bad); ok {
			t.Errorf("%q must not make a link, got %s", bad, got)
		}
	}
}
