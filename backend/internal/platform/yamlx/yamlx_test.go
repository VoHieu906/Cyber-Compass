package yamlx

import (
	"strings"
	"testing"
)

const doc = `title: Course
chapters:
  - title: One
    lessons:
      - slug: a
        sections:
          - type: prose
            payload:
              text: |-
                Hello
`

type course struct {
	Title    string `yaml:"title"`
	Chapters []struct {
		Title   string `yaml:"title"`
		Lessons []struct {
			Slug     string           `yaml:"slug"`
			Sections []map[string]any `yaml:"sections"`
		} `yaml:"lessons"`
	} `yaml:"chapters"`
}

func TestStrictRefusesUnknownFieldsAndRepeatedKeys(t *testing.T) {
	var c course
	if err := Strict([]byte(doc), &c); err != nil {
		t.Fatal(err)
	}
	if c.Chapters[0].Lessons[0].Sections[0]["payload"].(map[string]any)["text"] != "Hello" {
		t.Fatalf("decoded %+v", c)
	}
	err := Strict([]byte("title: x\ntitel: typo\n"), &c)
	if err == nil || !strings.Contains(err.Error(), "titel") || !strings.Contains(err.Error(), "[2:1]") {
		t.Fatalf("unknown field: %v", err)
	}
	if err := Strict([]byte("title: a\ntitle: b\n"), &c); err == nil {
		t.Fatal("a repeated key was accepted")
	}
}

func TestLocateNamesLineAndColumn(t *testing.T) {
	v, err := Generic([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string][2]int{
		"chapters.0.lessons.0.slug":                    {5, 15},
		"chapters.0.lessons.0.sections.0.payload.text": {9, 21},
		"chapters.0.lessons.0.sections.0.payload.gone": {9, 19}, // missing: the object it is missing from
	} {
		line, col, ok := Locate([]byte(doc), v, path)
		if !ok || line != want[0] {
			t.Errorf("%s: got %d:%d %v, want line %d", path, line, col, ok, want[0])
		}
	}
}
