package inline

import (
	"reflect"
	"strings"
	"testing"
)

// What 1.2.0 showed against what the reader shows now, for the fields the reader renders inline.
func TestChangesInSection(t *testing.T) {
	section := func(kind string, payload map[string]any) []Change { return SectionChanges(kind, payload) }

	got := section("prose", map[string]any{"text": "Plain **bold**.\n\n- a *term*\n- **`fork()`**\n- 2 * 3"})
	want := []Change{
		{Path: "text", Before: "a *term*", After: "a <i>term</i>"},
		{Path: "text", Before: "<b>`fork()`</b>", After: "<b><code>fork()</code></b>"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("prose: got %+v", got)
	}

	got = section("steps", map[string]any{"items": []any{"*one*", map[string]any{"text": "*two*", "icon": "lock"}}})
	want = []Change{{"items.0", "*one*", "<i>one</i>"}, {"items.1.text", "*two*", "<i>two</i>"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("steps: got %+v", got)
	}

	for kind, payload := range map[string]map[string]any{
		"code": {"code": "/*a*/ *b*"},
		"tree": {"nodes": []any{map[string]any{"detail": "*shown as written*"}}},
	} {
		if got := section(kind, payload); len(got) != 0 {
			t.Errorf("%s is not rendered inline: %+v", kind, got)
		}
	}
}

func TestBoldWithSpacesInsideIsReported(t *testing.T) {
	got := SectionChanges("callout", map[string]any{"text": "2 ** 3 ** 4"})
	if want := []Change{{"text", "2 <b> 3 </b> 4", "2 ** 3 ** 4"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestExcerptKeepsTheDifferenceAndSomeContext(t *testing.T) {
	long := strings.Repeat("ơ", 100)
	before, after := Excerpt(Change{Before: long + " *x* " + long, After: long + " <i>x</i> " + long})
	context := strings.Repeat("ơ", excerptContext-1)
	if before != "…"+context+" *x* "+context+"…" || after != "…"+context+" <i>x</i> "+context+"…" {
		t.Errorf("got\n%s\n%s", before, after)
	}
	if before, after := Excerpt(Change{Before: "*x*", After: "<i>x</i>"}); before != "*x*" || after != "<i>x</i>" {
		t.Errorf("a short line is whole: %q, %q", before, after)
	}
}
