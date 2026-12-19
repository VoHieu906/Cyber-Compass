package golden

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/google/go-cmp/cmp"

	contentfiles "cybercompass/content"
	"cybercompass/internal/platform/yamlx"
)

// TestLessonLayerFixtures: the frontend's geometry tests (F20 review 3) lay out the layer stacks of
// the five lessons whose zoom blocks became layer stacks, from contracts/blocks/fixtures/
// layer-stack.lessons.json (the frontend has no YAML parser). That file must equal the blocks in
// the course file, so the tests prove the drawing learners get.
func TestLessonLayerFixtures(t *testing.T) {
	raw, err := os.ReadFile("../../contracts/blocks/fixtures/layer-stack.lessons.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	data, err := contentfiles.FS.ReadFile("courses/computer-architecture-101.yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := yamlx.Generic(data)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]any{}
	var walk func(v any)
	walk = func(v any) {
		switch n := v.(type) {
		case map[string]any:
			if slug, ok := n["slug"].(string); ok && want[slug] != nil {
				for _, s := range asList(n["sections"]) {
					sec, _ := s.(map[string]any)
					// The converted block is the lesson's layer stack with a pattern (the plain stacks have none).
					if p, _ := sec["payload"].(map[string]any); sec["type"] == "layer-stack" && p["pattern"] != nil {
						got[slug] = normal(t, p)
					}
				}
			}
			for _, c := range n {
				walk(c)
			}
		case []any:
			for _, c := range n {
				walk(c)
			}
		}
	}
	walk(doc)
	if diff := cmp.Diff(normal(t, want), normal(t, got)); diff != "" {
		t.Errorf("layer-stack.lessons.json differs from the course file (-fixture +course):\n%s", diff)
	}
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

// normal round-trips through JSON so YAML and JSON numbers compare equal.
func normal(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}
