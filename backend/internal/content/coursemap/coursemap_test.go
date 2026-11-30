package coursemap

import (
	"encoding/json"
	"io/fs"
	"strings"
	"testing"

	"cybercompass/contracts"
	"cybercompass/internal/platform/jsonschema"
)

func fixture(t *testing.T, name string) map[string]any {
	t.Helper()
	data, err := fs.ReadFile(contracts.FS, "coursemap/fixtures/"+name)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// sectionsOf lists the section UUIDs a fixture names, so valid fixtures only fail for real reasons.
func sectionsOf(m map[string]any) []string {
	var out []string
	nodes, _ := m["nodes"].([]any)
	for _, n := range nodes {
		if s, ok := n.(map[string]any)["section"].(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func TestFixtures(t *testing.T) {
	v := NewValidator(jsonschema.NewSet(contracts.FS))
	entries, err := fs.ReadDir(contracts.FS, "coursemap/fixtures")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		valid := strings.HasSuffix(name, ".valid.json")
		data := fixture(t, name)
		var issues []any
		if strings.HasPrefix(name, "course-graph") {
			_, found, err := v.CourseGraph(data, nil, "graph")
			if err != nil {
				t.Fatal(err)
			}
			for _, i := range found {
				issues = append(issues, i)
			}
		} else {
			_, found, err := v.Architecture(data, sectionsOf(data), "architecture")
			if err != nil {
				t.Fatal(err)
			}
			for _, i := range found {
				issues = append(issues, i)
			}
		}
		if valid && len(issues) > 0 {
			t.Errorf("%s refused: %v", name, issues)
		}
		if !valid && len(issues) == 0 {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestFindIssues(t *testing.T) {
	graph := map[string]any{
		"layout":    "manual",
		"placement": map[string]any{"a": map[string]any{}, "gone": map[string]any{}},
		"edges":     []any{map[string]any{"from": "a", "to": "b"}},
	}
	got := FindIssues(graph, []string{"a", "b", "c"}, map[string]map[string]any{
		"a": {"nodes": []any{map[string]any{"id": "n", "lesson": "elsewhere"}}},
	})
	want := map[Issue]bool{
		{Type: "dangling", Lesson: "gone", Detail: "placement"}:  true,
		{Type: "unplaced", Lesson: "b"}:                          true,
		{Type: "unplaced", Lesson: "c"}:                          true,
		{Type: "unconnected", Lesson: "c"}:                       true,
		{Type: "no_problem", Lesson: "b"}:                        true,
		{Type: "no_problem", Lesson: "c"}:                        true,
		{Type: "link_outside", Lesson: "a", Detail: "elsewhere"}: true,
	}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for _, i := range got {
		if !want[i] {
			t.Errorf("unexpected %+v", i)
		}
	}
}
