// Package blocks is the single source of lesson and post block types (ARCHITECTURE D17): each type's
// JSON Schema (contracts/blocks/schemas), the normalization applied before it is stored and the
// checks a schema cannot express (references between ids, loops, link rules). Every caller that
// stores sections (the importer, the editor, packages) validates through Registry.
package blocks

import (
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
	// Normalize trims and fills defaults before validation; nil keeps the payload as it is.
	Normalize func(p map[string]any) map[string]any
	// Check runs after the schema accepted the payload, for rules a schema cannot express.
	Check func(r *Registry, p map[string]any) []httpx.Issue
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

// Keys lists the block types in registry order.
func (r *Registry) Keys() []string { return slices.Clone(r.order) }

// Section is a section as written in a content file, a package or the editor.
type Section struct {
	Type    string
	Heading any // string or nil; anything else is refused
	Payload any // object; an empty list counts as an empty object, as PHP decoded it
	Sources any
}

// Clean is a validated, normalized section, ready to store.
type Clean struct {
	Type    string
	Heading *string
	Payload any
	Sources any
}

// ValidateSections validates and normalizes sections in order. Issue paths start with prefix
// ("lessons.osi-model.sections") followed by the section index. Either every section is clean or
// issues are returned.
func (r *Registry) ValidateSections(sections []Section, prefix string) ([]Clean, []httpx.Issue, error) {
	var issues []httpx.Issue
	clean := make([]Clean, 0, len(sections))
	at := func(i int, rest string) string { return join(fmt.Sprintf("%s.%d", prefix, i), rest) }
	for i, s := range sections {
		t, ok := r.types[s.Type]
		if !ok {
			issues = append(issues, httpx.Issue{Path: at(i, "type"), Code: "enum", Params: map[string]any{"values": r.order},
				Message: "Unknown block type. Allowed: " + strings.Join(r.order, ", ")})
			continue
		}
		var heading *string
		switch h := s.Heading.(type) {
		case nil:
		case string:
			if utf8.RuneCountInString(h) > MaxHeading {
				issues = append(issues, httpx.Issue{Path: at(i, "heading"), Code: "max_length", Params: map[string]any{"max": MaxHeading},
					Message: "The heading must be text of at most 160 characters."})
			}
			if trimmed := documents.Trim(h); trimmed != "" {
				heading = &trimmed
			}
		default:
			issues = append(issues, httpx.Issue{Path: at(i, "heading"), Code: "type", Params: map[string]any{"expected": "string"},
				Message: "The heading must be text of at most 160 characters."})
		}
		payload, isObject, ok := asPayload(s.Payload)
		if !ok {
			issues = append(issues, httpx.Issue{Path: at(i, "payload"), Code: "type", Params: map[string]any{"expected": "object"}, Message: "The payload must be an object."})
			continue
		}
		var stored any
		if isObject {
			if t.Normalize != nil {
				payload = t.Normalize(payload)
			}
			stored = payload
			found, err := r.validatePayload(t, payload)
			if err != nil {
				return nil, nil, err
			}
			for _, iss := range found {
				iss.Path = at(i, join("payload", iss.Path))
				issues = append(issues, iss)
			}
		} else {
			// A non-empty list: PHP validated it as a JSON array, which no block schema accepts.
			stored = s.Payload
			found, err := r.schemas.Validate("blocks/schemas/"+t.Key+".json", s.Payload)
			if err != nil {
				return nil, nil, err
			}
			for _, iss := range found {
				iss.Path = at(i, join("payload", iss.Path))
				issues = append(issues, iss)
			}
		}
		sources, found, err := documents.ValidateSources(r.schemas, s.Sources)
		if err != nil {
			return nil, nil, err
		}
		for _, iss := range found {
			iss.Path = at(i, join("sources", iss.Path))
			issues = append(issues, iss)
		}
		clean = append(clean, Clean{Type: s.Type, Heading: heading, Payload: stored, Sources: sources})
	}
	if len(issues) > 0 {
		return nil, issues, nil
	}
	return clean, nil, nil
}

// asPayload reads a payload: an object, or a list (PHP arrays decode either way). An empty list is
// an empty object for validation and stays an empty list when stored, as in PHP.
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
	if len(issues) > 0 || t.Check == nil {
		return issues, nil
	}
	return t.Check(r, p), nil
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
