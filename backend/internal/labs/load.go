package labs

import "cybercompass/internal/labs/engine"

// FromContent reads a lab as the content files and packages hold it (the decoded YAML or JSON of
// content/labs/<slug>.yaml): its engine, scenario and reference solutions. Values are normalised to
// JSON types whatever the decoder produced.
func FromContent(raw map[string]any) Definition {
	norm := engine.Clone(raw)
	def := Definition{Engine: engine.Str(norm, "engine"), Scenario: engine.Map(norm, "scenario")}
	sol := engine.Map(norm, "solutions")
	read := func(kind string) []Solution {
		var out []Solution
		for _, s := range engine.Items(sol, kind) {
			m := engine.AsMap(s)
			one := Solution{Name: engine.Str(m, "name")}
			for _, a := range engine.Items(m, "actions") {
				action := engine.AsMap(a)
				if action == nil {
					action = engine.Obj{"type": ""} // not an object: the replay refuses it
				}
				one.Actions = append(one.Actions, action)
			}
			out = append(out, one)
		}
		return out
	}
	def.Solutions, def.Decoys = read("solutions"), read("decoys")
	return def
}
