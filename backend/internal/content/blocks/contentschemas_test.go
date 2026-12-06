package blocks

import (
	"encoding/json"
	"io/fs"
	"slices"
	"testing"

	"cybercompass/contracts"
)

// The content file schemas (course, post) hand-list every block type. A type added to the registry
// without them would pass the admin and fail on import, so both lists must match the registry.
func TestContentSchemasListEveryBlockType(t *testing.T) {
	keys := New(true).Keys()
	for _, file := range []string{"content/course.schema.json", "content/post.schema.json"} {
		t.Run(file, func(t *testing.T) {
			data, err := fs.ReadFile(contracts.FS, file)
			if err != nil {
				t.Fatal(err)
			}
			var doc struct {
				Defs map[string]struct {
					Properties struct {
						Type struct {
							Enum []string `json:"enum"`
						} `json:"type"`
					} `json:"properties"`
					AllOf []struct {
						If struct {
							Properties struct {
								Type struct {
									Const string `json:"const"`
								} `json:"type"`
							} `json:"properties"`
						} `json:"if"`
						Then struct {
							Properties struct {
								Payload struct {
									Ref string `json:"$ref"`
								} `json:"payload"`
							} `json:"properties"`
						} `json:"then"`
					} `json:"allOf"`
				} `json:"$defs"`
			}
			if err := json.Unmarshal(data, &doc); err != nil {
				t.Fatal(err)
			}
			found := false
			for name, def := range doc.Defs {
				if len(def.Properties.Type.Enum) == 0 || len(def.AllOf) == 0 {
					continue
				}
				found = true
				enum := slices.Clone(def.Properties.Type.Enum)
				want := slices.Clone(keys)
				slices.Sort(enum)
				slices.Sort(want)
				if !slices.Equal(enum, want) {
					t.Errorf("%s: type enum %v differs from the registry %v", name, enum, want)
				}
				refs := map[string]string{}
				for _, c := range def.AllOf {
					refs[c.If.Properties.Type.Const] = c.Then.Properties.Payload.Ref
				}
				for _, k := range want {
					wantRef := "../blocks/schemas/" + k + ".json"
					if k == "media" {
						wantRef = "#/$defs/media_payload" // the image payload is the one defined inside the file
					}
					if refs[k] != wantRef {
						t.Errorf("%s: type %q has no payload rule pointing at its schema (want %q, got %q)", name, k, wantRef, refs[k])
					}
				}
			}
			if !found {
				t.Fatal("no block-type definition found in the schema: the test needs updating")
			}
		})
	}
}
