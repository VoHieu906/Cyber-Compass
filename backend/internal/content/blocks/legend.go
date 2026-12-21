package blocks

import (
	"fmt"
	"strings"

	"cybercompass/internal/platform/httpx"
)

// checkLegend holds the colour rules of the graph-style blocks (ARCHITECTURE D112) that a schema cannot express.
// The schema limits `color` to the palette slots k1 to k6. A `legend` names each slot once. With a legend, every
// colour a node or connector uses (in the lists named by keys; "list:field" names another field than `color`, such as
// a tree child's `edge_color`) is in it, and every entry is used, so the key under
// the drawing never names a colour that is not there. Without a legend, colours are allowed and mean nothing beyond
// grouping.
func checkLegend(p map[string]any, keys ...string) []httpx.Issue {
	legend := list(p, "legend")
	if len(legend) == 0 {
		return nil
	}
	var out []httpx.Issue
	named := map[string]bool{}
	for i, e := range legend {
		c := str(obj(e)["color"])
		if named[c] {
			out = append(out, issue(fmt.Sprintf("legend.%d.color", i), "duplicate_color", "Another legend entry already has this colour: give each colour one meaning."))
		}
		named[c] = true
	}
	used := map[string]bool{}
	for _, spec := range keys {
		key, field, found := strings.Cut(spec, ":")
		if !found {
			field = "color"
		}
		for i, item := range list(p, key) {
			c, ok := obj(item)[field].(string)
			if !ok {
				continue
			}
			used[c] = true
			if !named[c] {
				out = append(out, issue(fmt.Sprintf("%s.%d.%s", key, i, field), "color_not_in_legend", fmt.Sprintf("The legend does not say what %q means: add it to the legend or remove the colour.", c)))
			}
		}
	}
	for i, e := range legend {
		if c := str(obj(e)["color"]); !used[c] {
			out = append(out, issue(fmt.Sprintf("legend.%d", i), "unused_legend_color", fmt.Sprintf("Nothing in the drawing uses %q: remove the entry or colour what it means.", c)))
		}
	}
	return out
}
