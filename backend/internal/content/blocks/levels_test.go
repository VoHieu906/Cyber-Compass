package blocks

import (
	"encoding/json"
	"io/fs"
	"slices"
	"testing"

	"cybercompass/contracts"
)

// D113: the heading level cases the zod mirror also checks (documents/fixtures/heading-levels.cases.json):
// each list of sections gives exactly the listed issues ("<index>.heading_level <code>").
func TestHeadingLevelRules(t *testing.T) {
	data, err := fs.ReadFile(contracts.FS, "documents/fixtures/heading-levels.cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name     string
		Sections []struct {
			Type         string
			Heading      any
			HeadingLevel any `json:"heading_level"`
			Payload      any
		}
		Issues []string
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	reg := New(true)
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			in := make([]Section, len(c.Sections))
			for i, s := range c.Sections {
				in[i] = Section{Type: s.Type, Heading: s.Heading, HeadingLevel: s.HeadingLevel, Payload: s.Payload}
			}
			clean, issues, err := reg.ValidateSections(in, "s")
			if err != nil {
				t.Fatal(err)
			}
			got := []string{}
			for _, is := range issues {
				got = append(got, is.Path[len("s."):]+" "+is.Code)
			}
			if want := c.Issues; !slices.Equal(got, want) {
				t.Fatalf("want %v, got %v", want, got)
			}
			if len(issues) == 0 {
				for i, s := range c.Sections {
					want := readLevelOr1(s.HeadingLevel)
					if h, _ := s.Heading.(string); h == "" || s.Type == "callout" {
						want = 1
					}
					if clean[i].HeadingLevel != want {
						t.Errorf("section %d: level %d, want %d", i, clean[i].HeadingLevel, want)
					}
				}
			}
		})
	}
}

func readLevelOr1(v any) int {
	if n, ok := v.(float64); ok {
		return int(n)
	}
	return 1
}

// A YAML content file decodes integers, not float64: they are read the same.
func TestHeadingLevelFromYAML(t *testing.T) {
	in := []Section{
		{Type: "prose", Heading: "A", HeadingLevel: 1, Payload: map[string]any{"text": "x"}},
		{Type: "prose", Heading: "B", HeadingLevel: uint64(2), Payload: map[string]any{"text": "x"}},
		{Type: "prose", Heading: "C", HeadingLevel: int64(3), Payload: map[string]any{"text": "x"}},
	}
	clean, issues, err := New(true).ValidateSections(in, "s")
	if err != nil || len(issues) > 0 {
		t.Fatal(err, issues)
	}
	for i, want := range []int{1, 2, 3} {
		if clean[i].HeadingLevel != want {
			t.Errorf("section %d: level %d, want %d", i, clean[i].HeadingLevel, want)
		}
	}
}
