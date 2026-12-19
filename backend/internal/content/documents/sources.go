package documents

import (
	"regexp"
	"strings"

	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/jsonschema"
	"cybercompass/internal/platform/texts"
)

// Trim removes the content trim set (platform/texts) from both ends of s; never strings.TrimSpace.
func Trim(s string) string { return texts.Trim(s) }

// TrimRight removes the content trim set from the end of s.
func TrimRight(s string) string { return texts.TrimRight(s) }

// ValidateSources checks a section's `sources` (D68): null or an empty list means none; otherwise a
// list whose string values are trimmed, checked by documents/schemas/sources.json. It returns the
// cleaned list (nil when none) and issues with paths relative to the field.
func ValidateSources(schemas *jsonschema.Set, sources any) (any, []httpx.Issue, error) {
	if sources == nil {
		return nil, nil, nil
	}
	list, ok := sources.([]any)
	if !ok {
		return nil, []httpx.Issue{{Path: "", Code: "type", Params: map[string]any{"expected": "array"}, Message: "Expected a list."}}, nil
	}
	if len(list) == 0 {
		return nil, nil, nil
	}
	clean := make([]any, len(list))
	for i, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			clean[i] = item
			continue
		}
		c := make(map[string]any, len(m))
		for k, v := range m {
			if s, ok := v.(string); ok {
				v = Trim(s)
			}
			c[k] = v
		}
		clean[i] = c
	}
	issues, err := schemas.Validate("documents/schemas/sources.json", clean)
	if err != nil || len(issues) > 0 {
		return nil, issues, err
	}
	return clean, nil, nil
}

var (
	words       = regexp.MustCompile(`[\pL\pN][\pL\pN'’-]*`)
	interactive = map[string]bool{"scene-3d": true, "script-3d": true, "step-through": true, "spectrum": true, "tension": true, "cluster": true, "calculator": true, "knowledge-check": true, "bitfield": true}
	skipKeys    = map[string]bool{"id": true, "key": true, "from": true, "to": true, "parent": true, "tone": true, "scale": true, "unit": true, "language": true, "color": true, "media": true, "url": true, "code": true, "kind": true, "shape": true, "icon": true, "target": true, "layout": true, "loop": true, "loop_kind": true, "effect": true, "at": true, "via": true, "uses": true, "span": true, "style": true, "open": true}
)

// ReadingSection is what reading time is computed from.
type ReadingSection struct {
	Type    string
	Heading *string
	Payload any
}

// ReadingMinutes estimates a document's reading time (posts, D55): every word of headings and
// payload strings at 200 words a minute (identifiers skipped), code at one "word" per line, and
// half a minute per interactive block. At least one minute.
func ReadingMinutes(sections []ReadingSection) int {
	n, interactives := 0, 0
	for _, s := range sections {
		if s.Heading != nil {
			n += len(words.FindAllString(*s.Heading, -1))
		}
		n += countWords(s.Payload, "")
		if s.Type == "code" {
			if m, ok := s.Payload.(map[string]any); ok {
				code, _ := m["code"].(string)
				n += strings.Count(code, "\n") + 1
			} else {
				n++
			}
		}
		if interactive[s.Type] {
			interactives++
		}
	}
	minutes := float64(n)/200 + float64(interactives)/2
	whole := int(minutes)
	if float64(whole) < minutes {
		whole++
	}
	return max(1, whole)
}

func countWords(v any, key string) int {
	switch x := v.(type) {
	case string:
		if skipKeys[key] {
			return 0
		}
		return len(words.FindAllString(x, -1))
	case map[string]any:
		n := 0
		for k, val := range x {
			n += countWords(val, k)
		}
		return n
	case []any:
		n := 0
		for _, val := range x {
			n += countWords(val, key) // list items inherit their list's key
		}
		return n
	}
	return 0
}
