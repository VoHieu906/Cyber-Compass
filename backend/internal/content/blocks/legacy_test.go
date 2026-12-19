package blocks

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the converter's golden files")

// Every zoom block of the dev database (testdata/upgrade/<lesson>.zoom.json) converts to a valid
// layer-stack equal to its golden file; the fail-* inputs come back with validation issues, so the
// caller keeps the original. Run with -update after an intended change and review the diff.
func TestUpgradeZoom(t *testing.T) {
	files, err := filepath.Glob("testdata/upgrade/*.zoom.json")
	if err != nil || len(files) == 0 {
		t.Fatal("no inputs", err)
	}
	r := New(true)
	for _, in := range files {
		name := strings.TrimSuffix(filepath.Base(in), ".zoom.json")
		t.Run(name, func(t *testing.T) {
			var payload any
			raw, _ := os.ReadFile(in)
			if err := json.Unmarshal(raw, &payload); err != nil {
				t.Fatal(err)
			}
			original, _ := json.Marshal(payload)
			typ, out, changed := Upgrade("zoom", payload)
			var issues []string
			if changed {
				_, found, err := r.ValidateSections([]Section{{Type: typ, Payload: out}}, "s")
				if err != nil {
					t.Fatal(err)
				}
				for _, i := range found {
					issues = append(issues, i.Path+" "+i.Code)
				}
			}
			after, _ := json.Marshal(payload)
			if !bytes.Equal(original, after) {
				t.Fatal("Upgrade changed its input")
			}
			if strings.HasPrefix(name, "fail-") {
				if changed && len(issues) == 0 {
					t.Fatalf("converted to a valid block: %v", out)
				}
				return
			}
			if !changed || len(issues) > 0 {
				t.Fatalf("not converted (changed %v): %v", changed, issues)
			}
			golden := filepath.Join("testdata/upgrade", name+".layer-stack.json")
			got, _ := json.MarshalIndent(out, "", "  ")
			got = append(got, '\n')
			if *update {
				if err := os.WriteFile(golden, got, 0o600); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err, "(run with -update)")
			}
			var a, b any
			_ = json.Unmarshal(got, &a)
			_ = json.Unmarshal(want, &b)
			if !reflect.DeepEqual(a, b) {
				t.Errorf("differs from %s:\n%s", golden, got)
			}
		})
	}
}

func TestUpgradeLeavesOtherTypes(t *testing.T) {
	p := map[string]any{"layers": []any{}}
	if typ, out, changed := Upgrade("layer-stack", p); changed || typ != "layer-stack" || !reflect.DeepEqual(out, p) {
		t.Fatal("a current type was changed")
	}
}
