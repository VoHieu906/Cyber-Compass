package blocks

import "fmt"

// Upgrade converts a payload of a retired block type to its replacement (D105): `zoom` becomes
// `layer-stack`. Any other type comes back unchanged with ok false. The result is not validated
// here: callers run it through ValidateSections and keep the original when it fails, so content is
// never lost. Fields the converter does not know are carried over, so validation refuses them
// instead of the conversion dropping them.
func Upgrade(typ string, payload any) (string, any, bool) {
	if typ != "zoom" {
		return typ, payload, false
	}
	levels, ok := obj(payload)["levels"].([]any)
	if !ok || len(obj(payload)) != 1 {
		return typ, payload, false
	}
	layers := make([]any, len(levels))
	for i, l := range levels {
		level, ok := l.(map[string]any)
		if !ok {
			return typ, payload, false
		}
		// The outer level is built from the inner one, so level i uses level i+1 and sits above it.
		layer := map[string]any{"id": fmt.Sprintf("level-%d", i+1)}
		for k, v := range level {
			switch k {
			case "title":
				layer["name"] = v
			case "caption":
				layer["description"] = v
			case "same_as_above":
				layer["repeats"] = v
			case "focus":
				layer["via"] = v
			default:
				layer[k] = v
			}
		}
		if i < len(levels)-1 {
			layer["uses"] = []any{fmt.Sprintf("level-%d", i+2)}
		}
		layers[i] = layer
	}
	return "layer-stack", map[string]any{"layers": layers}, true
}
