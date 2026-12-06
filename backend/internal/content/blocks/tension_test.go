package blocks

import "testing"

func side(label string) map[string]any { return map[string]any{"label": label} }

func setting(id string, position float64) map[string]any {
	return map[string]any{"id": id, "label": id, "position": position, "text": "text"}
}

func tense(over map[string]any, settings ...any) map[string]any {
	p := map[string]any{"left": side("Left"), "right": side("Right"), "settings": settings}
	for k, v := range over {
		p[k] = v
	}
	return p
}

func tensionIssues(t *testing.T, payload map[string]any) map[string]string {
	t.Helper()
	_, issues, err := New(true).ValidateSections([]Section{{Type: "tension", Payload: payload}}, "s")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, i := range issues {
		out[i.Path] = i.Code
	}
	return out
}

func TestTensionChecks(t *testing.T) {
	a, b, c := setting("a", 0), setting("b", 40), setting("c", 100)
	if got := tensionIssues(t, tense(map[string]any{"initial": "b", "recommended": map[string]any{"setting": "c", "note": "n"}}, a, b, c)); len(got) != 0 {
		t.Fatalf("a valid tension was refused: %v", got)
	}

	cases := []struct {
		name    string
		payload map[string]any
		path    string
		code    string
	}{
		{"duplicate setting id", tense(nil, a, setting("a", 50), c), "s.0.payload.settings.1.id", "duplicate_id"},
		{"positions equal", tense(nil, a, setting("b", 0)), "s.0.payload.settings.1.position", "position_order"},
		{"positions descending", tense(nil, setting("a", 60), setting("b", 20)), "s.0.payload.settings.1.position", "position_order"},
		{"initial unknown", tense(map[string]any{"initial": "zzz"}, a, b), "s.0.payload.initial", "unknown_id"},
		{"recommended unknown", tense(map[string]any{"recommended": map[string]any{"setting": "zzz"}}, a, b), "s.0.payload.recommended.setting", "unknown_id"},
		{"position above 100", tense(nil, a, setting("b", 101)), "s.0.payload.settings.1.position", "maximum"},
		{"position below 0", tense(nil, setting("a", -1), b), "s.0.payload.settings.0.position", "minimum"},
	}
	for _, cs := range cases {
		t.Run(cs.name, func(t *testing.T) {
			if got := tensionIssues(t, cs.payload)[cs.path]; got != cs.code {
				t.Errorf("%s: want %s, got %q", cs.path, cs.code, got)
			}
		})
	}
}
