package blocks

import (
	"fmt"

	"cybercompass/internal/platform/httpx"
)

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

// UpgradeSection is the one rule for a block that may be legacy or invalid (D105), shared by
// content:upgrade-blocks and package import. A legacy block that converts to a valid block comes back
// converted (changed true, the payload normalized). Otherwise the block comes back exactly as given,
// with the issues it is kept with: `conversion_failed` first when a conversion was tried, then the
// converted block's own issues. A valid block comes back with no issues. The given payload is never
// modified.
func (r *Registry) UpgradeSection(typ string, payload any) (string, any, []httpx.Issue, bool, error) {
	newType, newPayload, changed := Upgrade(typ, deepCopy(payload))
	clean, _, err := r.ValidateSections([]Section{{Type: newType, Payload: newPayload, KeepBroken: true}}, "s")
	if err != nil {
		return typ, payload, nil, false, err
	}
	if len(clean) != 1 {
		return typ, payload, nil, false, fmt.Errorf("blocks: no clean section for a %s block", newType)
	}
	issues := clean[0].Issues
	if len(issues) == 0 {
		if changed {
			return newType, clean[0].Payload, nil, true, nil
		}
		return typ, payload, nil, false, nil
	}
	if changed {
		issues = append([]httpx.Issue{{Path: "type", Code: "conversion_failed", Params: map[string]any{"to": newType,
			"expected": "a " + typ + " block that converts to a valid " + newType, "found": "a converted block with the issues below"},
			Message: fmt.Sprintf("This %s block could not be converted to %s; the issues below are those of the converted block.", typ, newType)}}, issues...)
	}
	return typ, payload, issues, false, nil
}
