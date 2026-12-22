// Package blocks is the single source of lesson and post block types (ARCHITECTURE D17): each type's
// JSON Schema (contracts/blocks/schemas), the normalization applied before it is stored and the
// checks a schema cannot express (references between ids, loops, link rules). Every caller that
// stores sections (the importer, the editor, packages) validates through Registry.
package blocks

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"unicode/utf8"

	"cybercompass/contracts"
	"cybercompass/internal/content/documents"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/jsonschema"
)

// MaxHeading is the longest section heading (the heading columns hold 160 characters).
const MaxHeading = 160

// Type is one block type.
type Type struct {
	Key string
	// Visual marks a block that shows something prose cannot (D102): the one definition of "visual" for
	// the list counts, the block types endpoint and the AI guide.
	Visual bool
	// Normalize trims and fills defaults before validation; nil keeps the payload as it is.
	Normalize func(p map[string]any) map[string]any
	// Check runs after the schema accepted the payload, for rules a schema cannot express.
	Check func(r *Registry, p map[string]any) []httpx.Issue
	// Hint suggests an improvement to a payload that is valid; a hint never refuses anything.
	Hint func(p map[string]any) []httpx.Issue
}

// Registry knows every block type.
type Registry struct {
	schemas        *jsonschema.Set
	types          map[string]*Type
	order          []string
	scriptedThreeD bool
}

// ScriptedThreeD reports whether `script-3d` blocks may reach readers with their code.
func (r *Registry) ScriptedThreeD() bool { return r.scriptedThreeD }

// New builds the registry over the contracts. scriptedThreeD is CONTENT_SCRIPTED_3D: when false,
// new script-3d blocks are refused (docs/SANDBOXED_3D.md).
func New(scriptedThreeD bool) *Registry {
	r := &Registry{schemas: jsonschema.NewSet(contracts.FS), types: map[string]*Type{}, scriptedThreeD: scriptedThreeD}
	for _, t := range allTypes() {
		r.types[t.Key] = t
		r.order = append(r.order, t.Key)
	}
	return r
}

// Schemas is the schema set the registry validates with (shared with documents and maps).
func (r *Registry) Schemas() *jsonschema.Set { return r.schemas }

// Has reports a known block type.
func (r *Registry) Has(key string) bool { _, ok := r.types[key]; return ok }

// Hints lists the non-blocking suggestions for a valid payload of a block type (none for an unknown type).
func (r *Registry) Hints(key string, p map[string]any) []httpx.Issue {
	if t, ok := r.types[key]; ok && t.Hint != nil {
		return t.Hint(p)
	}
	return nil
}

// IsVisual reports a visual block type (false for an unknown type).
func (r *Registry) IsVisual(key string) bool { t, ok := r.types[key]; return ok && t.Visual }

// Keys lists the block types in registry order.
func (r *Registry) Keys() []string { return slices.Clone(r.order) }

// Section is a section as written in a content file, a package or the editor.
type Section struct {
	Type    string
	Heading any // string or nil; anything else is refused
	// HeadingLevel is 1, 2 or 3, or nil for 1 (D113); see checkHeadingLevels.
	HeadingLevel any
	Payload      any // object; an empty list counts as an empty object
	Sources      any
	// KeepBroken keeps the section exactly as sent, with its issues, when its type or payload fails
	// (D105): only package import and content:upgrade-blocks set it for any section; the editor sets it
	// only for a section identical to a stored broken one. Heading and sources problems still refuse.
	KeepBroken bool
}

// Clean is a validated, normalized section, ready to store.
type Clean struct {
	Type    string
	Heading *string
	// HeadingLevel is 1, 2 or 3 (1 for a section without a heading).
	HeadingLevel int
	Payload      any
	Sources      any
	// Issues are why a KeepBroken section is broken (paths relative to the section: `type`,
	// `payload.layers.0.id`); nil for a valid section.
	Issues []httpx.Issue
}

// ValidateSections validates and normalizes sections in order. Issue paths start with prefix
// ("lessons.osi-model.sections") followed by the section index. Either every section is clean or
// issues are returned.
func (r *Registry) ValidateSections(sections []Section, prefix string) ([]Clean, []httpx.Issue, error) {
	var issues []httpx.Issue
	clean := make([]Clean, 0, len(sections))
	at := func(i int, rest string) string { return join(fmt.Sprintf("%s.%d", prefix, i), rest) }
	levels, levelIssues := checkHeadingLevels(sections, at)
	for i, s := range sections {
		var original any
		if s.KeepBroken {
			original = deepCopy(s.Payload) // normalizers change the map; a broken block keeps what was sent
		}
		var block []httpx.Issue // type and payload issues: the ones a KeepBroken section may keep
		var heading *string
		switch h := s.Heading.(type) {
		case nil:
		case string:
			if utf8.RuneCountInString(h) > MaxHeading {
				is := documents.Mismatch(at(i, "heading"), "max_length", "The heading is too long.", "text of at most 160 characters", fmt.Sprintf("%d characters", utf8.RuneCountInString(h)), nil)
				is.Params["max"] = MaxHeading
				issues = append(issues, is)
			}
			if trimmed := documents.Trim(h); trimmed != "" {
				heading = &trimmed
			}
		default:
			issues = append(issues, documents.Mismatch(at(i, "heading"), "type", "", "text of at most 160 characters, or null", documents.Describe(s.Heading), nil))
		}
		var stored any
		if t, ok := r.types[s.Type]; !ok {
			is := documents.Mismatch(at(i, "type"), "enum", "Unknown block type.", "one of: "+strings.Join(r.order, ", "), documents.Describe(s.Type),
				map[string]any{"type": "prose", "heading": "A heading", "payload": map[string]any{"text": "Some text."}})
			is.Params["values"] = r.order
			block = append(block, is)
		} else if payload, isObject, ok := asPayload(s.Payload); !ok {
			is := documents.Mismatch(at(i, "payload"), "type", "", "an object", documents.Describe(s.Payload), r.Example(s.Type))
			is.Params["expected_type"] = "object"
			block = append(block, is)
		} else if isObject {
			if t.Normalize != nil {
				payload = t.Normalize(payload)
			}
			stored = payload
			found, err := r.validatePayload(t, payload)
			if err != nil {
				return nil, nil, err
			}
			block = append(block, r.located(at(i, "payload"), s.Type, payload, found)...)
		} else {
			// A non-empty list is validated as a JSON array, which no block schema accepts.
			stored = s.Payload
			found, err := r.schemas.Validate("blocks/schemas/"+t.Key+".json", s.Payload)
			if err != nil {
				return nil, nil, err
			}
			block = append(block, r.located(at(i, "payload"), s.Type, s.Payload, found)...)
		}
		if !s.KeepBroken {
			issues = append(issues, block...) // the order readers of a report expect: heading, block, sources
		}
		sources, found, err := documents.ValidateSources(r.schemas, s.Sources)
		if err != nil {
			return nil, nil, err
		}
		for _, iss := range documents.Enrich(s.Sources, found, nil) {
			iss.Path = at(i, join("sources", iss.Path))
			issues = append(issues, iss)
		}
		issues = append(issues, levelIssues[i]...)
		c := Clean{Type: s.Type, Heading: heading, HeadingLevel: levels[i], Payload: stored, Sources: sources}
		if len(block) > 0 {
			if !s.KeepBroken {
				continue
			}
			c.Payload = original
			for _, is := range block {
				is.Path = strings.TrimPrefix(strings.TrimPrefix(is.Path, at(i, "")), ".")
				c.Issues = append(c.Issues, is)
			}
		}
		clean = append(clean, c)
	}
	if len(issues) > 0 {
		return nil, issues, nil
	}
	return clean, nil, nil
}

// located completes schema issues with what was expected and found, adds the block's example to
// the ones about the payload's own fields, and moves their paths under prefix.
func (r *Registry) located(prefix, typ string, payload any, found []httpx.Issue) []httpx.Issue {
	out := documents.Enrich(payload, found, nil)
	for i, iss := range out {
		shallow := !strings.Contains(iss.Path, ".")
		if shallow && (iss.Code == "required" || iss.Code == "unknown_field" || iss.Code == "type") {
			out[i] = documents.WithExample(iss, r.Example(typ))
		}
		out[i].Path = join(prefix, out[i].Path)
	}
	return out
}

// shortcut: numbers come back as float64 (exact up to 2^53, which every stored value is); payloads
// are already decoded that way before they reach here. Use json.Decoder.UseNumber end to end if a
// block ever stores larger integers.
func deepCopy(v any) any {
	raw, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var out any
	_ = json.Unmarshal(raw, &out)
	return out
}

// asPayload reads a payload: an object, or a list (old data holds an empty object as an empty list). An empty
// list is an empty object for validation and stays an empty list when stored.
func asPayload(v any) (payload map[string]any, isObject, ok bool) {
	switch x := v.(type) {
	case map[string]any:
		return x, true, true
	case []any:
		if len(x) == 0 {
			return map[string]any{}, true, true
		}
		return nil, false, true
	}
	return nil, false, false
}

// validatePayload is the schema check, then the type's own checks on a well-formed payload.
func (r *Registry) validatePayload(t *Type, p map[string]any) ([]httpx.Issue, error) {
	if t.Key == "script-3d" && !r.scriptedThreeD {
		return []httpx.Issue{{Path: "code", Code: "disabled", Message: "3D scripts are turned off on this server. Use a 3D scene instead."}}, nil
	}
	issues, err := r.schemas.Validate("blocks/schemas/"+t.Key+".json", p)
	if err != nil {
		return nil, err
	}
	if t.Key == "diagram" {
		// The diagram key decides the data schema, so its checks run even when the schema failed.
		return append(issues, r.checkDiagram(p)...), nil
	}
	if len(issues) > 0 {
		return issues, nil
	}
	issues = checkIcons(p)
	if t.Check == nil {
		return issues, nil
	}
	return append(issues, t.Check(r, p)...), nil
}

// DiagramKeys lists every diagram data schema, legacy ones included (osi-model, tcp-handshake).
func DiagramKeys() []string {
	entries, _ := fs.ReadDir(contracts.FS, "blocks/schemas/diagrams")
	var keys []string
	for _, e := range entries {
		keys = append(keys, strings.TrimSuffix(e.Name(), ".json"))
	}
	return keys
}

func join(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + "." + b
}
