package packages_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"cybercompass/contracts"
	"cybercompass/internal/content/blocks"
	"cybercompass/internal/content/packages"
	"cybercompass/resources"
)

// The AI authoring guide is what a chatbot reads; the registry and the package reader are what
// the platform enforces. They must agree (ARCHITECTURE §6.9): a block type, a schema, a limit, a
// package kind, an operation or a field named by one and missing from the other fails here.
// It does not check the prose (rules of style) or the examples' content, only the facts above.

func guide(t *testing.T) string {
	t.Helper()
	raw, err := resources.FS.ReadFile("content-format/AI_AUTHORING_GUIDE.md")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestTheGuideAgreesWithTheRegistry(t *testing.T) {
	g := guide(t)
	reference := g[strings.Index(g, "## 10. Block reference"):]

	// Every block type has a section in the reference, and the reference names no other type.
	heading := regexp.MustCompile("(?m)^### `([a-z0-9-]+)`")
	sections := heading.FindAllStringSubmatchIndex(reference, -1)
	inGuide := map[string]string{} // type -> its section text
	for i, m := range sections {
		end := len(reference)
		if i+1 < len(sections) {
			end = sections[i+1][0]
		} else if next := strings.Index(reference[m[0]:], "\n## "); next > 0 {
			end = m[0] + next
		}
		inGuide[reference[m[2]:m[3]]] = reference[m[0]:end]
	}
	reg := blocks.New(true)
	want := map[string]bool{"sources": true}
	for _, k := range reg.Keys() {
		want[k] = true
	}
	for k := range want {
		if _, ok := inGuide[k]; !ok {
			t.Errorf("the guide's block reference lacks %q", k)
		}
	}
	for k := range inGuide {
		if !want[k] {
			t.Errorf("the guide describes %q, which the registry does not know", k)
		}
	}

	// The schema printed for a type is the schema the registry enforces.
	fence := regexp.MustCompile("(?s)Schema:\n\n```json\n(.*?)\n```")
	for k, text := range inGuide {
		m := fence.FindStringSubmatch(text)
		if m == nil {
			t.Errorf("%s: no schema block in the guide", k)
			continue
		}
		path := "blocks/schemas/" + k + ".json"
		if k == "sources" {
			path = "documents/schemas/sources.json"
		}
		file, err := contracts.FS.ReadFile(path)
		if err != nil {
			t.Errorf("%s: %v", k, err)
			continue
		}
		var a, b any
		if err := json.Unmarshal([]byte(m[1]), &a); err != nil {
			t.Errorf("%s: the guide's schema is not JSON: %v", k, err)
		}
		if err := json.Unmarshal(file, &b); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(a, withoutAuthoringKeys(b)) {
			t.Errorf("%s: the schema in the guide differs from its contract; regenerate the guide", k)
		}
	}
}

func TestTheGuideAgreesWithThePackageReader(t *testing.T) {
	g := guide(t)

	// The limits table.
	limits := map[string]string{
		"Operations in one package":                                      fmt.Sprint(packages.MaxOperations),
		"Lessons in one `course` bundle":                                 fmt.Sprint(packages.MaxDocuments),
		"One JSON document (the package, or a `.json` file in a bundle)": fmt.Sprintf("%d MB", packages.MaxDocumentBytes>>20),
		"JSON nesting depth":                                             fmt.Sprint(packages.MaxDepth),
	}
	for what, limit := range limits {
		if !strings.Contains(g, "| "+what+" | "+limit+" |") {
			t.Errorf("the guide's limits table must say %q is %s", what, limit)
		}
	}

	// The kinds: every registered kind is in the guide, and the guide names only registered kinds.
	// (`lab` is registered when the labs are wired and belongs to the lab guide.)
	row := regexp.MustCompile("(?m)^\\| `([a-z-]+)` \\|")
	section := g[strings.Index(g, "`kind` is one of:"):strings.Index(g, "The envelope fields:")]
	inGuide := map[string]bool{}
	for _, m := range row.FindAllStringSubmatch(section, -1) {
		inGuide[m[1]] = true
	}
	registered := map[string]bool{}
	for _, k := range packages.New(nil, blocks.New(true), nil, nil, nil).KindNames() {
		registered[k] = true
		if !inGuide[k] {
			t.Errorf("kind %q is not in the guide", k)
		}
	}
	for k := range inGuide {
		if !registered[k] {
			t.Errorf("the guide names kind %q, which the reader does not know", k)
		}
	}

	// Operations, section fields and document fields appear as the guide spells them.
	for _, op := range packages.Operations {
		if !strings.Contains(g, "| `"+op+"` |") {
			t.Errorf("operation %q is not in the guide's operations table", op)
		}
	}
	for _, f := range packages.SectionFields {
		if !strings.Contains(g, "`"+f+"`") && !strings.Contains(g, `"`+f+`"`) {
			t.Errorf("section field %q is not in the guide", f)
		}
	}
	fields := append(append([]string{}, packages.LessonDocumentFields...), packages.PostDocumentFields...)
	sort.Strings(fields)
	for _, f := range fields {
		if f == "architecture" { // the guide never asks a chatbot to draw a lesson's architecture view
			continue
		}
		if !strings.Contains(g, "`"+f+"`") && !strings.Contains(g, `"`+f+`"`) {
			t.Errorf("document field %q is not in the guide", f)
		}
	}
}

// withoutAuthoringKeys drops what the guide leaves out of a schema it prints: the draft marker, the
// factual flag (printed as "States facts") and the examples (printed as "Example section").
func withoutAuthoringKeys(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, e := range x {
			if k == "$schema" || k == "x-factual" || k == "examples" {
				continue
			}
			out[k] = withoutAuthoringKeys(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = withoutAuthoringKeys(e)
		}
		return out
	}
	return v
}
