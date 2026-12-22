package authoring

import (
	"fmt"
	"strings"
	"testing"
)

// live is a snapshot section; an empty text makes it untitled.
func live(id, text string, level int) any {
	m := map[string]any{"uuid": id, "type": "prose", "heading": text}
	if text == "" {
		m["heading"] = nil
	}
	if level > 1 {
		m["heading_level"] = float64(level)
	}
	return m
}

// ARCHITECTURE §6.7 "Heading levels of admin-owned lessons": the file is A > (B > C), D > E.
func TestPlanLevels(t *testing.T) {
	want := []OutlineHeading{{"a", "A", 1}, {"b", "B", 2}, {"c", "C", 3}, {"d", "D", 1}, {"e", "E", 2}}
	cases := []struct {
		name     string
		sections []any
		set      string
		skipped  []string // text: part of the reason
	}{
		{"all match", []any{live("a", "A", 1), live("x0", "", 1), live("b", "B", 1), live("c", "C", 1), live("d", "D", 1), live("e", "E", 1)}, "map[b:2 c:3 e:2]", nil},
		{"done already", []any{live("a", "A", 1), live("b", "B", 2), live("c", "C", 3), live("d", "D", 1), live("e", "E", 2)}, "map[]", nil},
		{"renamed parent holds its children, not the next topic", []any{live("a", "A", 1), live("b", "B!", 1), live("c", "C", 1), live("d", "D", 1), live("e", "E", 1)}, "map[e:2]",
			[]string{`B!: the content file says "B"`, `C: would not put it under "B"`}},
		{"case and spaces count as a different text", []any{live("a", "A", 1), live("b", "b", 1), live("c", "C", 1), live("d", "D", 1), live("e", "E ", 1)}, "map[]",
			[]string{"b: the text differs", "C: would not", "E : the text differs"}},
		{"missing parent", []any{live("a", "A", 1), live("b", "B", 1), live("c", "C", 1), live("e", "E", 1)}, "map[b:2 c:3]",
			[]string{`E: would not put it under "D"`, "D: not in this site's lesson"}},
		{"an added heading does not adopt the next ones", []any{live("a", "A", 1), live("n", "New", 1), live("b", "B", 1), live("c", "C", 1), live("d", "D", 1), live("e", "E", 1)}, "map[e:2]",
			[]string{"New: not in the content file", `B: would not put it under "A"`, "C: would not"}},
		{"an added heading at the end of a part is harmless", []any{live("a", "A", 1), live("b", "B", 1), live("c", "C", 1), live("n", "New", 1), live("d", "D", 1), live("e", "E", 1)}, "map[b:2 c:3 e:2]",
			[]string{"New: not in the content file"}},
		{"a moved heading", []any{live("a", "A", 1), live("d", "D", 1), live("b", "B", 1), live("c", "C", 1), live("e", "E", 1)}, "map[]",
			[]string{"B: would not", "C: would not", "E: would not"}},
		{"a level chosen in the admin stays", []any{live("a", "A", 1), live("b", "B", 1), live("c", "C", 2), live("d", "D", 2), live("e", "E", 1)}, "map[]",
			[]string{`B: would move "C"`, "C: already has level 2", "D: already has level 2", `E: would not put it under "D"`}},
		{"a level the admin already set as in the file", []any{live("a", "A", 1), live("b", "B", 1), live("c", "C", 1), live("d", "D", 1), live("e", "E", 2)}, "map[b:2 c:3]", nil},
		{"a new text on the parent does not matter: it is the same section", []any{live("a", "A!", 1), live("b", "B", 1), live("c", "C", 1), live("d", "D", 1), live("e", "E", 1)}, "map[b:2 c:3 e:2]",
			[]string{"A!: the text differs"}},
		{"turned into a callout", []any{live("a", "A", 1), map[string]any{"uuid": "b", "type": "callout", "heading": "B"}, live("c", "C", 1), live("d", "D", 1), live("e", "", 1)}, "map[]",
			[]string{"B: no longer a heading", "C: would not", "E: no longer a heading"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			set, res := planLevels(c.sections, want)
			if fmt.Sprint(set) != c.set || len(res.Set) != len(set) {
				t.Errorf("set %v (%v), want %s", set, res.Set, c.set)
			}
			if len(res.Skipped) != len(c.skipped) {
				t.Fatalf("skipped %v, want %v", res.Skipped, c.skipped)
			}
			for i, s := range c.skipped {
				text, reason, _ := strings.Cut(s, ": ")
				if res.Skipped[i].Text != text || !strings.Contains(res.Skipped[i].Reason, reason) {
					t.Errorf("skipped %v, want %q", res.Skipped[i], s)
				}
			}
		})
	}
}
