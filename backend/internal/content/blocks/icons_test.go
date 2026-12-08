package blocks

import (
	"regexp"
	"strings"
	"testing"

	"cybercompass/contracts"
)

var iconID = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

// The registry is a long-lived vocabulary: ids are unique, kebab-case, grouped, labelled in both languages.
func TestIconRegistryIsConsistent(t *testing.T) {
	reg := Icons()
	groups := map[string]bool{}
	for _, g := range reg.Groups {
		groups[g.ID] = true
		if g.Label["en"] == "" || g.Label["vi"] == "" {
			t.Errorf("group %s lacks a label", g.ID)
		}
	}
	seen := map[string]bool{}
	for _, i := range reg.Icons {
		switch {
		case !iconID.MatchString(i.ID) || len(i.ID) > 32:
			t.Errorf("id %q is not kebab-case within 32 characters", i.ID)
		case seen[i.ID]:
			t.Errorf("duplicate id %q", i.ID)
		case !groups[i.Group]:
			t.Errorf("%s: unknown group %q", i.ID, i.Group)
		case i.Lucide == "" || i.Label["en"] == "" || i.Label["vi"] == "" || len(i.Keywords) == 0:
			t.Errorf("%s: needs lucide, en and vi labels and keywords", i.ID)
		}
		seen[i.ID] = true
	}
	for kind, id := range reg.Kinds {
		if !seen[id] {
			t.Errorf("device kind %s maps to unknown icon %q", kind, id)
		}
	}
}

// Every existing device kind of topology and cluster has an icon, so old content keeps drawing.
func TestEveryDeviceKindHasAnIcon(t *testing.T) {
	raw, err := contracts.FS.ReadFile("blocks/schemas/topology.json")
	if err != nil {
		t.Fatal(err)
	}
	for kind := range Icons().Kinds {
		if kind != "concept" && !strings.Contains(string(raw), `"`+kind+`"`) {
			t.Errorf("kind %s is mapped but topology no longer has it", kind)
		}
	}
	for _, kind := range []string{"router", "switch", "firewall", "server", "database", "workstation", "laptop", "phone", "access-point", "cloud", "internet", "attacker", "concept"} {
		if _, ok := Icons().Kinds[kind]; !ok {
			t.Errorf("kind %s has no icon", kind)
		}
	}
}

func iconIssues(t *testing.T, typ string, p map[string]any) map[string]string {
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

func TestIconsAreCheckedAgainstTheRegistry(t *testing.T) {
	cases := []struct {
		name, typ string
		payload   map[string]any
		want      map[string]string
	}{
		{"callout ok", "callout", map[string]any{"text": "Mind this.", "tone": "warning", "icon": "lock"}, map[string]string{}},
		{"callout unknown", "callout", map[string]any{"text": "Mind this.", "tone": "warning", "icon": "padlock"}, map[string]string{"s.0.payload.icon": "unknown_icon"}},
		{"steps mixed", "steps", map[string]any{"items": []any{"Plain.", map[string]any{"text": "With icon.", "icon": "terminal"}}}, map[string]string{}},
		{"steps unknown", "steps", map[string]any{"items": []any{"Plain.", map[string]any{"text": "x", "icon": "nope"}}}, map[string]string{"s.0.payload.items.1.icon": "unknown_icon"}},
		{"comparison column", "comparison", map[string]any{"columns": []any{map[string]any{"label": "TCP", "icon": "link"}, "UDP"},
			"rows": []any{map[string]any{"label": "Setup", "values": []any{"Handshake", "None"}}}}, map[string]string{}},
		{"timeline unknown", "timeline", map[string]any{"events": []any{map[string]any{"when": "09:00", "title": "Mail", "icon": "hard-drive"}, map[string]any{"when": "09:05", "title": "Click"}}}, map[string]string{"s.0.payload.events.0.icon": "unknown_icon"}},
		{"not an id", "callout", map[string]any{"text": "Mind this.", "tone": "info", "icon": "Hard Drive"}, map[string]string{"s.0.payload.icon": "pattern"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := iconIssues(t, c.typ, c.payload)
			if len(got) != len(c.want) {
				t.Fatalf("issues = %v, want %v", got, c.want)
			}
			for path, code := range c.want {
				if got[path] != code {
					t.Fatalf("issues = %v, want %v", got, c.want)
				}
			}
		})
	}
}

// A wrong id names the nearest registry ids; a Lucide name or a synonym finds the registry's one id.
func TestUnknownIconListsCloseMatches(t *testing.T) {
	reg := Icons()
	for wrong, want := range map[string]string{"hard-drive": "disk", "ram": "memory", "padlock": "lock", "docker": "container", "serverr": "server"} {
		near := reg.Close(wrong, 3)
		found := false
		for _, id := range near {
			found = found || id == want
		}
		if !found {
			t.Errorf("Close(%q) = %v, want it to include %q", wrong, near, want)
		}
	}
	_, issues, _ := New(true).ValidateSections([]Section{{Type: "callout", Payload: map[string]any{"text": "x", "tone": "info", "icon": "hard-drive"}}}, "s")
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "disk") {
		t.Fatalf("the issue should name close matches, got %+v", issues)
	}
}

// An icon that will not be drawn is a hint, never a refusal.
func TestHintsSayWhenAnIconWillNotBeDrawn(t *testing.T) {
	r := New(true)
	codes := func(typ string, p map[string]any) map[string]string {
		out := map[string]string{}
		for _, h := range r.Hints(typ, p) {
			out[h.Path] = h.Code
		}
		return out
	}
	flow := map[string]any{"nodes": []any{
		map[string]any{"id": "a", "label": "Start", "icon": "lock"},
		map[string]any{"id": "b", "label": "Known?", "kind": "decision", "icon": "help"},
		map[string]any{"id": "c", "label": "End", "kind": "decision"},
	}, "edges": []any{map[string]any{"from": "a", "to": "b"}, map[string]any{"from": "b", "to": "c"}}}
	if got := codes("flow", flow); len(got) != 1 || got["nodes.1.icon"] != "icon_not_drawn" {
		t.Fatalf("flow hints = %v, want only the decision with an icon", got)
	}
	if _, issues, err := r.ValidateSections([]Section{{Type: "flow", Payload: flow}}, "s"); err != nil || len(issues) != 0 {
		t.Fatalf("the flow must stay valid: %v %v", issues, err)
	}

	three := clusterOf([]any{grp("a"), grp("b"), grp("c")}, itm("x", "a"), itm("y", "b"), itm("z", "c"))
	three["items"].([]any)[1].(map[string]any)["icon"] = "lock"
	if got := codes("cluster", three); len(got) != 1 || got["items.1.icon"] != "icon_not_drawn" {
		t.Fatalf("three groups drawn as circles: hints = %v", got)
	}
	two := clusterOf([]any{grp("a"), grp("b")}, itm("x", "a"), itm("y", "b"))
	two["items"].([]any)[0].(map[string]any)["icon"] = "lock"
	if got := codes("cluster", two); len(got) != 0 {
		t.Fatalf("two groups draw the icon: hints = %v", got)
	}
	four := clusterOf([]any{grp("a"), grp("b"), grp("c"), grp("d")}, itm("x", "a"), itm("y", "b"), itm("z", "c"), itm("w", "d"))
	four["items"].([]any)[0].(map[string]any)["icon"] = "lock"
	if got := codes("cluster", four); len(got) != 0 {
		t.Fatalf("four groups are cards with icons: hints = %v", got)
	}
}
