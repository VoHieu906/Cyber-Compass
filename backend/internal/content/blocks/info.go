package blocks

import (
	"encoding/json"
	"fmt"
	"slices"

	"cybercompass/contracts"
)

// Info is what the admin editor knows about a block type (GET /admin/content/block-types).
type Info struct {
	Key         string
	Label       string
	Description string
	// Editor is form (generated fields), json (a validated JSON editor), scene or script (the 3D editors).
	Editor  string
	Visual  bool // a visual block (D102)
	Schema  json.RawMessage
	Example json.RawMessage // the first valid fixture of the type
	// ExampleSources are the sources of the example section, when the type has a sourced example
	// (fixtures/<type>.example-sources.json): chatbots copy examples, so a figure never goes without one.
	ExampleSources json.RawMessage
	// MoreExamples are further sourced examples (fixtures/<type>.example-2.json, -3, ...), each {payload, sources}.
	MoreExamples []ExtraExample
	DiagramKeys  []string // diagram only: the keys offered for new blocks
}

// ExtraExample is a complete further example section of a block type.
type ExtraExample struct {
	// Heading names the example's section (default: the block's label); Note says in one line what it
	// teaches or what to watch for, shown above it in the AI guide.
	Heading string          `json:"heading,omitempty"`
	Note    string          `json:"note,omitempty"`
	Payload json.RawMessage `json:"payload"`
	Sources json.RawMessage `json:"sources"`
}

type meta struct{ label, description, editor string }

var metas = map[string]meta{
	"prose":           {"Text", "Paragraphs, bullet and numbered lists, **bold**, `code` and [links](https://example.com).", "form"},
	"callout":         {"Callout", "A short note set apart from the text: info, tip, warning, a recap that says the block before it another way, or a fun fact.", "form"},
	"steps":           {"Steps", "A numbered procedure or worked example.", "form"},
	"code":            {"Code", "A command, script, log or config file, shown verbatim with a copy button.", "form"},
	"diagram":         {"Bespoke diagram", "A purpose-built interactive diagram, chosen by key, drawing data from the lesson.", "json"},
	"media":           {"Image", "An uploaded screenshot or figure with alt text and an optional caption.", "form"},
	"layer-stack":     {"Layer stack", "Ordered layers (OSI, TCP/IP, defence in depth); learners select a layer for its details.", "json"},
	"sequence":        {"Sequence", "Messages between two to five actors, stepped through one at a time.", "json"},
	"flow":            {"Flow", "A process or decision flow of steps and choices, laid out automatically.", "json"},
	"tree":            {"Tree", "A hierarchy with one root, such as the DNS hierarchy or a folder structure.", "json"},
	"topology":        {"Network topology", "Devices and links placed on a canvas, with optional zones such as a DMZ.", "json"},
	"comparison":      {"Comparison", "Two to four things compared attribute by attribute.", "form"},
	"timeline":        {"Timeline", "Events in order, each with a time and an optional detail.", "form"},
	"bitfield":        {"Bit field", "Bits split into labelled fields, such as an IPv4 address and its mask.", "json"},
	"calculator":      {"Calculator", "A tool learners try themselves: subnet (CIDR), chmod permissions or password strength.", "form"},
	"step-through":    {"Step-through", "An annotated walkthrough with parts and values that change from step to step.", "json"},
	"zoom":            {"Zoom", "The same pattern at smaller and smaller scales (memory hierarchy, page tables, nested directories); learners zoom in level by level.", "form"},
	"spectrum":        {"Spectrum", "Things placed along one scale (linear, log across orders of magnitude, or ordinal), with bands; learners select two markers to compare them.", "form"},
	"tension":         {"Tension", "A trade-off between two sides: learners move a slider through named settings and watch a balance tilt, with what each side gains and loses.", "form"},
	"cluster":         {"Cluster", "Things grouped by what they have in common (ATT&CK techniques by tactic, assets by trust level, weaknesses by class); an item can sit in two groups, and security identifiers link to their official page.", "form"},
	"knowledge-check": {"Knowledge check", "One to three practice questions with explanations. Ungraded; never affects progress.", "form"},
	"scene-3d":        {"3D scene", "An interactive 3D scene built from shapes, labels, links with moving packets, animations and guided steps.", "scene"},
	"script-3d":       {"3D script", "Three.js code for 3D content a scene cannot express, run in an isolated sandbox.", "script"},
}

// Infos lists every block type in registry order. The example is the type's first valid fixture,
// so the editor's "new block" template is checked by the same tests as the schema.
func (r *Registry) Infos() ([]Info, error) {
	out := make([]Info, 0, len(r.order))
	for _, key := range r.order {
		m := metas[key]
		schema, err := contracts.FS.ReadFile("blocks/schemas/" + key + ".json")
		if err != nil {
			return nil, err
		}
		raw, err := contracts.FS.ReadFile("blocks/fixtures/" + key + ".valid.json")
		if err != nil {
			return nil, err
		}
		var examples []json.RawMessage
		if err := json.Unmarshal(raw, &examples); err != nil || len(examples) == 0 {
			examples = []json.RawMessage{json.RawMessage(`{}`)}
		}
		info := Info{Key: key, Label: m.label, Description: m.description, Editor: m.editor, Visual: r.IsVisual(key), Schema: schema, Example: examples[0]}
		if sources, err := contracts.FS.ReadFile("blocks/fixtures/" + key + ".example-sources.json"); err == nil {
			info.ExampleSources = sources
		}
		for n := 2; ; n++ {
			raw, err := contracts.FS.ReadFile(fmt.Sprintf("blocks/fixtures/%s.example-%d.json", key, n))
			if err != nil {
				break
			}
			var more ExtraExample
			if err := json.Unmarshal(raw, &more); err != nil {
				return nil, fmt.Errorf("%s example %d: %w", key, n, err)
			}
			info.MoreExamples = append(info.MoreExamples, more)
		}
		if key == "diagram" {
			info.DiagramKeys = slices.DeleteFunc(DiagramKeys(), func(k string) bool { return k == "osi-model" || k == "tcp-handshake" })
		}
		out = append(out, info)
	}
	return out, nil
}

// Example is the first valid fixture of a block type (a complete payload), or nil.
func (r *Registry) Example(key string) any {
	raw, err := contracts.FS.ReadFile("blocks/fixtures/" + key + ".valid.json")
	if err != nil {
		return nil
	}
	var list []any
	if json.Unmarshal(raw, &list) != nil || len(list) == 0 {
		return nil
	}
	return list[0]
}

// StatesFacts reports whether a payload of this type states facts that need sources (D69): the
// schema's `x-factual` is true, false, or a condition on one payload property. A type without it
// counts as factual.
func (r *Registry) StatesFacts(key string, payload any) bool {
	rule := r.factual(key)
	switch f := rule.(type) {
	case bool:
		return f
	case map[string]any:
		prop, _ := f["property"].(string)
		list, _ := f["in"].([]any)
		p, _ := payload.(map[string]any)
		v, _ := p[prop].(string)
		for _, x := range list {
			if x == v {
				return true
			}
		}
		return false
	}
	return true
}

// FactualNote is the schema's note for the payload's value of the conditional property, or "".
func (r *Registry) FactualNote(key string, payload any) string {
	f, _ := r.factual(key).(map[string]any)
	prop, _ := f["property"].(string)
	notes, _ := f["notes"].(map[string]any)
	p, _ := payload.(map[string]any)
	v, _ := p[prop].(string)
	n, _ := notes[v].(string)
	return n
}

func (r *Registry) factual(key string) any {
	raw, err := contracts.FS.ReadFile("blocks/schemas/" + key + ".json")
	if err != nil {
		return nil
	}
	var schema map[string]any
	if json.Unmarshal(raw, &schema) != nil {
		return nil
	}
	return schema["x-factual"]
}
