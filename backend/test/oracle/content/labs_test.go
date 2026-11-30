package content

import (
	"encoding/json"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	contentfiles "cybercompass/content"
	"cybercompass/contracts"
	"cybercompass/internal/platform/jsonschema"
	"cybercompass/internal/platform/yamlx"
)

// withConclusion is the lab tree with the core `conclusion` checkpoint added to every engine's
// checkpoint kinds, as Laravel's LabScenarios::withConclusion does. shortcut: a test copy of that
// rule; the Phase 8 lab validator owns it and this test then calls it instead.
func withConclusion(t *testing.T) fs.FS {
	t.Helper()
	tree := fstest.MapFS{}
	err := fs.WalkDir(contracts.FS, "labs", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(contracts.FS, p)
		if err != nil {
			return err
		}
		if strings.Count(p, "/") == 1 { // an engine schema
			var s map[string]any
			if err := json.Unmarshal(data, &s); err != nil {
				return err
			}
			defs, _ := s["$defs"].(map[string]any)
			if defs == nil {
				defs = map[string]any{}
				s["$defs"] = defs
			}
			defs["conclusion"] = map[string]any{"$ref": "core/conclusion.json"}
			items := s["properties"].(map[string]any)["checkpoints"].(map[string]any)["items"].(map[string]any)
			items["oneOf"] = append(items["oneOf"].([]any), map[string]any{"$ref": "#/$defs/conclusion"})
			if data, err = json.Marshal(s); err != nil {
				return err
			}
		}
		tree[p] = &fstest.MapFile{Data: data}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

// The labs are loaded only in F8 Phase 8; until then every converted lab file must pass its file
// schema and its engine's scenario schema (go-migration-plan J.2).
func TestLabFilesMatchTheirSchemas(t *testing.T) {
	names, err := fs.Glob(contentfiles.FS, "labs/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 5 {
		t.Fatalf("found %d lab files, want the 5 converted labs", len(names))
	}
	files := jsonschema.NewSet(contracts.FS)
	engines := jsonschema.NewSet(withConclusion(t))
	for _, name := range names {
		var lab map[string]any
		if _, err := yamlx.Read(contentfiles.FS, name, files, "content/lab.schema.json", &lab); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		engine, _ := lab["engine"].(string)
		issues, err := engines.Validate("labs/"+engine+".json", lab["scenario"])
		if err != nil {
			t.Fatal(err)
		}
		for _, i := range issues {
			t.Errorf("%s scenario.%s: %s", name, i.Path, i.Message)
		}
	}
}
