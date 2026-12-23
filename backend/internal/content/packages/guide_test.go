package packages_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
	"unicode/utf8"

	"cybercompass/contracts"
	"cybercompass/internal/content/authoring"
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

// maxGuideCharacters keeps the guide small enough to leave a chatbot room for the course overview and
// its answer (the owner's budget, F31).
const maxGuideCharacters = 110_000

func TestTheGuideFitsItsBudget(t *testing.T) {
	if length := utf8.RuneCountInString(guide(t)); length > maxGuideCharacters {
		t.Errorf("the guide has %d characters, the budget is %d: shorten a rule or an example", length, maxGuideCharacters)
	}
}

// The reader of the guide has no repository: a file path, a component or a decision number tells it nothing.
func TestTheGuideNamesNothingOnlyADeveloperKnows(t *testing.T) {
	_, text, _ := strings.Cut(guide(t), "\n") // the first line says how the file is generated
	forbidden := regexp.MustCompile(`frontend/|backend/(?:internal|contracts|content)|docs/|\.source\.md|ARCHITECTURE|DESIGN_SYSTEM|SANDBOXED|CONTENT_SCRIPTED|[A-Z][a-z]+[A-Za-z0-9]*Block\b|\([DF][0-9]{1,3}|§|\bYAML files?\b|=> \[`)
	for _, found := range forbidden.FindAllString(text, -1) {
		t.Errorf("the guide mentions %q", found)
	}
}

func TestTheGuideAgreesWithTheRegistry(t *testing.T) {
	g := guide(t)
	reference := g[strings.Index(g, "## 6. Block reference"):strings.Index(g, "## 7. A complete lesson package")]

	// Every block type has one entry, and the reference names no other type.
	heading := regexp.MustCompile("(?m)^### `([a-z0-9-]+)`")
	entries := heading.FindAllStringSubmatchIndex(reference, -1)
	inGuide := map[string]string{} // type -> its entry
	for i, m := range entries {
		end := len(reference)
		if i+1 < len(entries) {
			end = entries[i+1][0]
		}
		key := reference[m[2]:m[3]]
		if _, twice := inGuide[key]; twice {
			t.Errorf("%s has two entries", key)
		}
		inGuide[key] = reference[m[0]:end]
	}
	known := map[string]bool{}
	for _, key := range blocks.New(true).Keys() {
		known[key] = true
		if _, ok := inGuide[key]; !ok {
			t.Errorf("the guide's block reference lacks %q", key)
		}
	}
	for key := range inGuide {
		if !known[key] {
			t.Errorf("the guide describes %q, which the registry does not know", key)
		}
	}

	// The schema printed for a type is the schema the registry enforces.
	for key, entry := range inGuide {
		sameSchema(t, key, entry, "\nSchema:\n\n", "blocks/schemas/"+key+".json")
	}
	sameSchema(t, "cia-triad", inGuide["diagram"], "\nSchema of `data` for `cia-triad`:\n\n", "blocks/schemas/diagrams/cia-triad.json")
	sameSchema(t, "sources", g, "The schema of `sources`:\n\n", "documents/schemas/sources.json")

	icons := g[strings.Index(g, "The icon ids"):strings.Index(g, "## 6. Block reference")]
	for _, icon := range blocks.Icons().Icons {
		if !strings.Contains(icons, "`"+icon.ID+"`") {
			t.Errorf("the icon %q is not in the guide", icon.ID)
		}
	}
}

func sameSchema(t *testing.T, name, text, intro, path string) {
	t.Helper()
	m := regexp.MustCompile("(?s)" + regexp.QuoteMeta(intro) + "```json\n(.*?)\n```").FindStringSubmatch(text)
	if m == nil {
		t.Errorf("%s: no schema in the guide", name)
		return
	}
	file, err := contracts.FS.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var printed, enforced map[string]any
	if err := json.Unmarshal([]byte(m[1]), &printed); err != nil {
		t.Errorf("%s: the guide's schema is not JSON: %v", name, err)
	}
	if err := json.Unmarshal(file, &enforced); err != nil {
		t.Fatal(err)
	}
	// Not constraints: the draft marker, the name (it is the heading), the factual flag (printed as
	// "States facts") and the examples (printed as sections).
	for _, key := range []string{"$schema", "title", "x-factual", "examples"} {
		delete(enforced, key)
	}
	if name == "sources" {
		delete(printed, "title")
	}
	if !reflect.DeepEqual(printed, enforced) {
		t.Errorf("%s: the schema in the guide differs from its contract; regenerate the guide", name)
	}
}

func TestTheGuideAgreesWithThePackageReader(t *testing.T) {
	g := guide(t)

	// The limits table.
	if want := fmt.Sprintf("A lesson holds at most %d sections.", authoring.MaxLessonSections); !strings.Contains(g, want) {
		t.Errorf("the content rules must say: %s", want)
	}
	limits := map[string]string{
		"Sections":                        fmt.Sprintf("%d in a lesson, %d in a blog post", authoring.MaxLessonSections, authoring.MaxPostSections),
		"Operations in one package":       fmt.Sprint(packages.MaxOperations),
		"Lessons in one `course` package": fmt.Sprint(packages.MaxDocuments),
		"One JSON document (the package, or a `.json` file in a bundle)": fmt.Sprintf("%d MB", packages.MaxDocumentBytes>>20),
		"JSON nesting depth": fmt.Sprint(packages.MaxDepth),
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
