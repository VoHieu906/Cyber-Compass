package inline

import (
	"regexp"
	"strconv"
	"strings"
)

// Change is one line the reader shows differently from release 1.2.0.
type Change struct {
	Path   string
	Before string
	After  string
}

// inlineFields are the payload fields the reader renders inline (frontend `renderInline`), by block
// type. `*` is every item of a list; an item written as a plain string ends the path early.
var inlineFields = map[string][]string{
	"prose":           {"text"},
	"callout":         {"text"},
	"steps":           {"items.*.text"},
	"comparison":      {"rows.*.values.*"},
	"timeline":        {"events.*.detail"},
	"step-through":    {"steps.*.text"},
	"spectrum":        {"markers.*.detail"},
	"tension":         {"left.description", "right.description", "settings.*.text"},
	"knowledge-check": {"questions.*.prompt", "questions.*.options.*.text", "questions.*.explanation"},
}

// SectionChanges lists the lines of a section that render differently.
func SectionChanges(blockType string, payload any) []Change {
	var changes []Change
	for _, field := range inlineFields[blockType] {
		changes = append(changes, fieldChanges(payload, strings.Split(field, "."), nil, blockType == "prose")...)
	}
	return changes
}

func fieldChanges(value any, field, path []string, isProse bool) []Change {
	at := func(step string) []string { return append(append([]string{}, path...), step) }
	switch typed := value.(type) {
	case string:
		lines := []string{typed}
		if isProse {
			lines = Lines(typed)
		}
		var changes []Change
		for _, line := range lines {
			if change, changed := Compare(line); changed {
				change.Path = strings.Join(path, ".")
				changes = append(changes, change)
			}
		}
		return changes
	case map[string]any:
		if len(field) > 0 {
			return fieldChanges(typed[field[0]], field[1:], at(field[0]), isProse)
		}
	case []any:
		var changes []Change
		if len(field) > 0 && field[0] == "*" {
			for index, entry := range typed {
				changes = append(changes, fieldChanges(entry, field[1:], at(strconv.Itoa(index)), isProse)...)
			}
		}
		return changes
	}
	return nil
}

// Compare renders a line as 1.2.0 did and as the reader does now.
func Compare(line string) (Change, bool) {
	before, after := renderedBefore(line), Rendered(Parse(line))
	return Change{Before: before, After: after}, before != after
}

// tokensBefore is the whole inline syntax of 1.2.0: code, bold without nesting, and links.
var tokensBefore = regexp.MustCompile("`[^`]+`|\\*\\*[^*]+\\*\\*|\\[[^\\]\\n]+\\]\\([^)\\s]*\\)")

func renderedBefore(line string) string {
	return tokensBefore.ReplaceAllStringFunc(line, func(token string) string {
		if strings.HasPrefix(token, "**") {
			return "<b>" + token[2:len(token)-2] + "</b>"
		}
		return Rendered(Parse(token))
	})
}

// excerptContext is how many characters around the difference an excerpt keeps on each side.
const excerptContext = 60

// Excerpt cuts both versions of a changed line to the part that differs, with some context.
func Excerpt(change Change) (before, after string) {
	old, now := []rune(change.Before), []rune(change.After)
	shortest := min(len(old), len(now))
	start := 0
	for start < shortest && old[start] == now[start] {
		start++
	}
	end := 0
	for end < shortest-start && old[len(old)-1-end] == now[len(now)-1-end] {
		end++
	}
	return cut(old, start, end), cut(now, start, end)
}

func cut(text []rune, start, end int) string {
	from, to := max(0, start-excerptContext), min(len(text), len(text)-end+excerptContext)
	excerpt := string(text[from:to])
	if from > 0 {
		excerpt = "…" + excerpt
	}
	if to < len(text) {
		excerpt += "…"
	}
	return excerpt
}
