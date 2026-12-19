package importer

import (
	"encoding/json"
	"testing"

	"github.com/google/go-cmp/cmp"

	contentfiles "cybercompass/content"
	"cybercompass/contracts"
	"cybercompass/internal/content/blocks"
	"cybercompass/internal/platform/jsonschema"
)

// J9: YAML content files and JSON packages share one source of block rules. A package carries a
// lesson's sections as JSON ({key, type, heading, payload, sources}); this test sends every lesson
// of the content files through that JSON form and checks that both forms pass the same registry
// (the same contracts/blocks schemas) with the same normalized result.
func TestYAMLLessonAndItsPackageFormPassTheSameBlockSchemas(t *testing.T) {
	c, err := read(contentfiles.FS, jsonschema.NewSet(contracts.FS))
	if err != nil {
		t.Fatal(err)
	}
	reg := blocks.New(true)
	lessons := 0
	for _, course := range c.courses {
		for _, ch := range course.Chapters {
			for _, l := range ch.Lessons {
				lessons++
				sameInBothForms(t, reg, l.Slug, withoutImages(l.Sections))
			}
		}
	}
	if lessons == 0 {
		t.Fatal("no lessons found")
	}
	for _, p := range c.posts {
		sameInBothForms(t, reg, p.Slug, withoutImages(p.Sections))
	}
	if len(c.posts) == 0 {
		t.Fatal("no posts found")
	}

	// And a broken block fails identically in both forms: one rule, not two.
	bad := []blocks.Section{{Type: "callout", Payload: map[string]any{"tone": "no-such-tone"}}}
	_, yamlIssues, _ := reg.ValidateSections(bad, "lesson")
	raw, _ := json.Marshal(bad[0].Payload)
	var back any
	_ = json.Unmarshal(raw, &back)
	_, pkgIssues, _ := reg.ValidateSections([]blocks.Section{{Type: "callout", Payload: back}}, "lesson")
	if len(yamlIssues) == 0 || cmp.Diff(yamlIssues, pkgIssues) != "" {
		t.Fatalf("a broken block must fail the same way in both forms:\n%v\n%v", yamlIssues, pkgIssues)
	}
}

func fromYAML2JSON(in []sectionFile) []map[string]any {
	out := make([]map[string]any, len(in))
	for i, s := range in {
		out[i] = map[string]any{"key": s.Key, "type": s.Type, "heading": s.Heading, "payload": s.Payload, "sources": s.Sources}
	}
	return out
}

// normalize compares through JSON, so int and float64 spellings of the same number are equal.
func normalize(t *testing.T, v any) any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// sameInBothForms sends one document's sections through the YAML form and the JSON package form and
// compares what the registry makes of them.
func sameInBothForms(t *testing.T, reg *blocks.Registry, slug string, sections []sectionFile) {
	t.Helper()
	var fromYAML []blocks.Section
	for _, s := range sections {
		fromYAML = append(fromYAML, blocks.Section{Type: s.Type, Heading: s.Heading, Payload: s.Payload, Sources: s.Sources})
	}
	// The package form: the same sections as a JSON document, decoded the way a package reader does.
	doc, err := json.Marshal(map[string]any{"sections": fromYAML2JSON(sections)})
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Sections []struct {
			Type    string `json:"type"`
			Heading any    `json:"heading"`
			Payload any    `json:"payload"`
			Sources any    `json:"sources"`
		} `json:"sections"`
	}
	if err := json.Unmarshal(doc, &decoded); err != nil {
		t.Fatal(err)
	}
	var fromPackage []blocks.Section
	for _, s := range decoded.Sections {
		fromPackage = append(fromPackage, blocks.Section{Type: s.Type, Heading: s.Heading, Payload: s.Payload, Sources: s.Sources})
	}

	yamlClean, yamlIssues, err := reg.ValidateSections(fromYAML, "lesson")
	if err != nil || len(yamlIssues) > 0 {
		t.Fatalf("%s as YAML: %v %v", slug, err, yamlIssues)
	}
	pkgClean, pkgIssues, err := reg.ValidateSections(fromPackage, "lesson")
	if err != nil || len(pkgIssues) > 0 {
		t.Fatalf("%s as a package: %v %v", slug, err, pkgIssues)
	}
	if diff := cmp.Diff(normalize(t, yamlClean), normalize(t, pkgClean)); diff != "" {
		t.Fatalf("%s: the two forms normalize differently:\n%s", slug, diff)
	}
}

// withoutImages drops media blocks: a content file names its image as a file, which the importer resolves to a
// media id before validation, so the YAML form of an image block never passes the block schema as written.
func withoutImages(in []sectionFile) []sectionFile {
	var out []sectionFile
	for _, s := range in {
		if s.Type != "media" {
			out = append(out, s)
		}
	}
	return out
}
