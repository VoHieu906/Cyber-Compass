package blocks

import (
	"fmt"

	"cybercompass/internal/platform/httpx"
)

// checkLayerStack holds the layer-stack rules a schema cannot express (ARCHITECTURE D105): ids are
// unique (layers, scopes, kinds; items per layer), every reference resolves, `uses` has no cycle,
// an item sits inside its layer's span, an explained overlap names two layers that share its scope,
// and kinds stay tellable apart (no two layer kinds on one colour, no two item kinds with the same
// shape and colour, no two link kinds with the same style and colour). A link (D107) joins two items
// named by an id only one layer has, at most once per direction. Layers without an id are fine
// until something refers to them.
func checkLayerStack(_ *Registry, p map[string]any) []httpx.Issue {
	var out []httpx.Issue
	scopes := collectIDs(list(p, "scopes"), "scopes", &out)
	layerKinds := collectIDs(list(p, "layer_kinds"), "layer_kinds", &out)
	itemKinds := collectIDs(list(p, "item_kinds"), "item_kinds", &out)

	colours := map[string]bool{}
	for i, k := range list(p, "layer_kinds") {
		c := str(obj(k)["color"])
		if colours[c] {
			out = append(out, issue(fmt.Sprintf("layer_kinds.%d.color", i), "duplicate_color", "Another layer kind already has this colour: give each layer kind its own."))
		}
		colours[c] = true
	}
	markers := map[string]bool{}
	for i, k := range list(p, "item_kinds") {
		m := str(obj(k)["shape"]) + "/" + str(obj(k)["color"])
		if markers[m] {
			out = append(out, issue(fmt.Sprintf("item_kinds.%d", i), "duplicate_marker", "Another item kind has the same shape and colour: change one of them."))
		}
		markers[m] = true
	}

	layers := list(p, "layers")
	layerIDs := map[string]int{}
	for i, l := range layers {
		id, ok := obj(l)["id"].(string)
		if !ok {
			continue
		}
		if _, dup := layerIDs[id]; dup {
			out = append(out, issue(fmt.Sprintf("layers.%d.id", i), "duplicate_id", fmt.Sprintf("Duplicate id %q.", id)))
			continue
		}
		layerIDs[id] = i
	}

	spans := make([]map[string]bool, len(layers)) // nil: every scope
	for i, l := range layers {
		layer := obj(l)
		path := fmt.Sprintf("layers.%d", i)
		if k, ok := layer["kind"]; ok {
			mustExist(k, layerKinds, path+".kind", &out)
		}
		if _, ok := layer["span"]; ok {
			spans[i] = map[string]bool{}
			for j, s := range list(layer, "span") {
				if mustExist(s, scopes, fmt.Sprintf("%s.span.%d", path, j), &out) {
					spans[i][str(s)] = true
				}
			}
		}
		uses := list(layer, "uses")
		for j, u := range uses {
			mustExist(u, layerIDs, fmt.Sprintf("%s.uses.%d", path, j), &out)
		}
		if _, ok := layer["open_label"]; ok && layer["open"] == nil {
			out = append(out, issue(path+".open_label", "open_label_without_open", "open_label is shown at the layer's open side, but the layer has none: set open or remove open_label."))
		}
		items := list(layer, "items")
		ids := collectIDs(items, path+".items", &out)
		if via, ok := layer["via"]; ok {
			if len(uses) == 0 {
				out = append(out, issue(path+".via", "via_without_uses", "via names the item built from the layers this layer uses, but it uses none: add uses or remove via."))
			} else {
				mustExist(via, ids, path+".via", &out)
			}
		}
		for j, it := range items {
			item := obj(it)
			ipath := fmt.Sprintf("%s.items.%d", path, j)
			if k, ok := item["kind"]; ok {
				mustExist(k, itemKinds, ipath+".kind", &out)
			}
			if at, ok := item["at"]; ok && mustExist(at, scopes, ipath+".at", &out) && spans[i] != nil && !spans[i][str(at)] {
				out = append(out, issue(ipath+".at", "at_outside_span", "This item sits at a scope its layer does not span: add the scope to the layer's span or move the item."))
			}
		}
	}

	for _, i := range cycles(layers, layerIDs) {
		out = append(out, issue(fmt.Sprintf("layers.%d.uses", i), "uses_cycle", "This layer is built, through uses, on itself: a layer can only use layers below it."))
	}

	for i, o := range list(p, "overlaps") {
		ov := obj(o)
		path := fmt.Sprintf("overlaps.%d", i)
		pair := list(ov, "layers")
		known := true
		for j, ref := range pair {
			known = mustExist(ref, layerIDs, fmt.Sprintf("%s.layers.%d", path, j), &out) && known
		}
		atKnown := mustExist(ov["at"], scopes, path+".at", &out)
		if !known || len(pair) != 2 {
			continue
		}
		if str(pair[0]) == str(pair[1]) {
			out = append(out, issue(path+".layers", "overlap_not_shared", "An overlap names two different layers."))
			continue
		}
		at := str(ov["at"])
		for _, ref := range pair {
			if s := spans[layerIDs[str(ref)]]; atKnown && s != nil && !s[at] {
				out = append(out, issue(path+".at", "overlap_not_shared", "Both layers must span this scope for them to overlap here."))
				break
			}
		}
	}
	out = append(out, checkLinks(p, layers)...)
	return out
}

// checkLinks: link kinds are unique and tellable apart; a link's ends are item ids that exactly one
// layer has (item ids are unique per layer only), differ from each other, and a pair is linked at
// most once in one direction (D107).
func checkLinks(p map[string]any, layers []any) []httpx.Issue {
	var out []httpx.Issue
	linkKinds := collectIDs(list(p, "link_kinds"), "link_kinds", &out)
	looks := map[string]bool{}
	for i, k := range list(p, "link_kinds") {
		m := str(obj(k)["style"]) + "/" + str(obj(k)["color"])
		if looks[m] {
			out = append(out, issue(fmt.Sprintf("link_kinds.%d", i), "duplicate_marker", "Another link kind has the same style and colour: change one of them."))
		}
		looks[m] = true
	}
	owners := map[string]int{}
	for _, l := range layers {
		for _, it := range list(obj(l), "items") {
			owners[str(obj(it)["id"])]++
		}
	}
	end := func(ref any, path string) bool {
		switch owners[str(ref)] {
		case 0:
			out = append(out, issue(path, "unknown_id", fmt.Sprintf("Unknown item id %q.", str(ref))))
			return false
		case 1:
			return true
		default:
			out = append(out, issue(path, "ambiguous_id", fmt.Sprintf("More than one layer has an item %q: give the item a unique id to link it.", str(ref))))
			return false
		}
	}
	pairs := map[string]bool{}
	for i, l := range list(p, "links") {
		link := obj(l)
		path := fmt.Sprintf("links.%d", i)
		if k, ok := link["kind"]; ok {
			mustExist(k, linkKinds, path+".kind", &out)
		}
		from, to := end(link["from"], path+".from"), end(link["to"], path+".to")
		if !from || !to {
			continue
		}
		if str(link["from"]) == str(link["to"]) {
			out = append(out, issue(path+".to", "link_to_itself", "A link joins two different items."))
			continue
		}
		pair := str(link["from"]) + ">" + str(link["to"])
		if pairs[pair] {
			out = append(out, issue(path, "duplicate_link", "These two items are already linked in this direction: keep one link."))
		}
		pairs[pair] = true
	}
	return out
}

// cycles lists the layers (by index) that reach themselves through uses.
func cycles(layers []any, ids map[string]int) []int {
	var found []int
	for start := range layers {
		seen := map[int]bool{}
		stack := []int{start}
		for len(stack) > 0 {
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, u := range list(obj(layers[n]), "uses") {
				next, ok := ids[str(u)]
				if !ok || seen[next] {
					continue
				}
				if next == start {
					found = append(found, start)
					stack = nil
					break
				}
				seen[next] = true
				stack = append(stack, next)
			}
		}
	}
	return found
}
