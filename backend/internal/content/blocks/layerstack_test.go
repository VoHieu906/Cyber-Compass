package blocks

import (
	"encoding/json"
	"io/fs"
	"testing"

	"cybercompass/contracts"
)

// The rule cases the zod mirror also checks (layer-stack.cases.json): each payload is refused with the
// named code at the named path, and with no other code (a cycle names each of its layers).
func TestLayerStackRules(t *testing.T) {
	data, err := fs.ReadFile(contracts.FS, "blocks/fixtures/layer-stack.cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name, Path, Code string
		Payload          map[string]any
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	r := New(true)
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			_, issues, err := r.ValidateSections([]Section{{Type: "layer-stack", Payload: c.Payload}}, "s")
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]string{}
			for _, i := range issues {
				got[i.Path] = i.Code
			}
			if got["s.0.payload."+c.Path] != c.Code {
				t.Errorf("want %s at %s, got %v", c.Code, c.Path, got)
			}
			for path, code := range got {
				if code != c.Code {
					t.Errorf("a spurious %s at %s", code, path)
				}
			}
		})
	}
}
