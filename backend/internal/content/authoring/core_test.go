package authoring

import (
	"slices"
	"testing"
)

func sec(id, text string) any {
	return map[string]any{"uuid": id, "type": "prose", "heading": nil, "payload": map[string]any{"text": text}, "sources": nil}
}

// ARCHITECTURE §6.7 "Revisions": the change summary against the version before.
func TestCompareSummarisesAgainstThePreviousVersion(t *testing.T) {
	v1 := Snapshot{"title": "A", "summary": "s", "sections": []any{sec("a", "1"), sec("b", "2"), sec("c", "3")}}
	if c := Compare(nil, v1); !c.Initial || c.Sections.Added != 3 || len(c.Fields) != 0 {
		t.Errorf("initial: %+v", c)
	}
	v2 := Snapshot{"title": "B", "summary": "s", "extra": 1.0, "sections": []any{sec("c", "3"), sec("a", "changed"), sec("d", "4")}}
	c := Compare(v1, v2)
	if c.Initial || !slices.Equal(c.Fields, []string{"extra", "title"}) {
		t.Errorf("fields: %+v", c)
	}
	// a and c survive (a edited), b is removed, d is added, and c now comes before a.
	if c.Sections.Added != 1 || c.Sections.Removed != 1 || c.Sections.Edited != 1 || !c.Sections.Reordered {
		t.Errorf("sections: %+v", c.Sections)
	}
	same := Compare(v1, Snapshot{"title": "A", "summary": "s", "sections": []any{sec("a", "1"), sec("b", "2"), sec("c", "3")}})
	if len(same.Fields) != 0 || same.Sections != (SectionChanges{}) {
		t.Errorf("no change: %+v", same)
	}
	// A section stored before sources existed equals one with null sources.
	old := Snapshot{"sections": []any{map[string]any{"uuid": "a", "type": "prose", "heading": nil, "payload": map[string]any{"text": "1"}}}}
	if c := Compare(old, Snapshot{"sections": []any{sec("a", "1")}}); c.Sections.Edited != 0 {
		t.Errorf("missing sources is null: %+v", c)
	}
}

func TestPublishableNeedsASummaryAndASection(t *testing.T) {
	if got := Publishable(Snapshot{"summary": "  ", "sections": []any{}}); len(got) != 2 || got[0].Path != "summary" || got[1].Path != "sections" {
		t.Errorf("%v", got)
	}
	if got := Publishable(Snapshot{"summary": "ok", "sections": []any{sec("a", "x")}}); len(got) != 0 {
		t.Errorf("%v", got)
	}
}

func TestToInputRenamesTheSectionKey(t *testing.T) {
	in := ToInput(Snapshot{"title": "T", "sections": []any{sec("a", "x")}})
	s := in["sections"].([]any)[0].(map[string]any)
	if s["id"] != "a" || in["title"] != "T" || s["uuid"] != nil {
		t.Errorf("%v", in)
	}
}
