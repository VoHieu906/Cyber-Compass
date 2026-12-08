package blocks

import (
	"fmt"

	"cybercompass/internal/platform/httpx"
)

// loopRing reads the ring of a flow with layout "loop": ids in order, the position of each id, and
// whether every id is known. A ring id that is unknown or repeated is reported by checkFlowLoop.
func loopRing(p map[string]any, nodes map[string]int, out *[]httpx.Issue) []string {
	var ring []string
	seen := map[string]bool{}
	for i, v := range list(p, "loop") {
		path := fmt.Sprintf("loop.%d", i)
		id := str(v)
		if !mustExist(v, nodes, path, out) {
			continue
		}
		if seen[id] {
			*out = append(*out, issue(path, "duplicate_id", fmt.Sprintf("Duplicate id %q.", id)))
			continue
		}
		seen[id] = true
		ring = append(ring, id)
	}
	return ring
}

// checkFlowLoop: the rules of the feedback-loop layout. The ring is the loop's nodes in order; every
// step, and the one that closes the ring, is an edge; no other edge joins two ring nodes (a shortcut
// is modelled as an outside node or a second flow); every other node is linked to the ring.
func checkFlowLoop(p map[string]any, nodes map[string]int) []httpx.Issue {
	var out []httpx.Issue
	if p["layout"] != "loop" {
		for _, k := range []string{"loop", "loop_kind", "loop_label"} {
			if _, has := p[k]; has {
				out = append(out, issue(k, "loop_fields_without_layout", `This field only applies with layout "loop".`))
			}
		}
		return out
	}
	if _, has := p["loop"]; !has {
		return append(out, issue("loop", "loop_required", `layout "loop" needs "loop": the node ids of the ring, in order.`))
	}
	ring := loopRing(p, nodes, &out)
	if len(out) > 0 {
		return out
	}
	pos := map[string]int{}
	for i, id := range ring {
		pos[id] = i
	}
	edges := list(p, "edges")
	has := map[string]bool{}
	linked := map[string]bool{}
	for i, e := range edges {
		edge := obj(e)
		a, b := str(edge["from"]), str(edge["to"])
		has[a+">"+b] = true
		pa, inA := pos[a]
		pb, inB := pos[b]
		switch {
		case inA && inB:
			if (pa+1)%len(ring) != pb {
				out = append(out, issue(fmt.Sprintf("edges.%d", i), "loop_chord", "This edge joins two nodes of the loop without being a step of it. Draw it as an outside node or a second flow."))
			}
		case inA:
			linked[b] = true
		case inB:
			linked[a] = true
		}
	}
	for i, id := range ring {
		next := ring[(i+1)%len(ring)]
		if !has[id+">"+next] {
			out = append(out, issue(fmt.Sprintf("loop.%d", i), "loop_edge_missing", fmt.Sprintf("The loop needs an edge from %q to %q.", id, next)))
		}
	}
	for i, n := range list(p, "nodes") {
		id := str(obj(n)["id"])
		if _, in := pos[id]; !in && !linked[id] {
			out = append(out, issue(fmt.Sprintf("nodes.%d", i), "loop_detached", fmt.Sprintf("Node %q is not in the loop and no edge joins it to the loop.", id)))
		}
	}
	if kind, ok := derivedLoopKind(p, ring); ok && p["loop_kind"] != nil && p["loop_kind"] != kind {
		out = append(out, issue("loop_kind", "loop_kind_mismatch", fmt.Sprintf("The effects on the loop's edges make it %s.", kind)))
	}
	return out
}

// derivedLoopKind is the kind the effects give: an odd number of "opposite" edges balances, an even
// number reinforces. It needs an effect on every edge of the ring.
func derivedLoopKind(p map[string]any, ring []string) (string, bool) {
	if len(ring) < 2 {
		return "", false
	}
	step := map[string]string{}
	for _, e := range list(p, "edges") {
		edge := obj(e)
		step[str(edge["from"])+">"+str(edge["to"])] = str(edge["effect"])
	}
	opposite := 0
	for i, id := range ring {
		switch step[id+">"+ring[(i+1)%len(ring)]] {
		case "same":
		case "opposite":
			opposite++
		default:
			return "", false
		}
	}
	if opposite%2 == 1 {
		return "balancing", true
	}
	return "reinforcing", true
}

// hintFlow suggests loop_kind when the effects decide it and the author left it out.
func hintFlow(p map[string]any) []httpx.Issue {
	out := hintDecisionIcons(p)
	return append(out, hintLoopKind(p)...)
}

// hintDecisionIcons: a decision is drawn as a diamond, whose text box has no room for a picture.
func hintDecisionIcons(p map[string]any) []httpx.Issue {
	if p["layout"] == "loop" {
		return nil
	}
	var out []httpx.Issue
	for i, n := range list(p, "nodes") {
		if node := obj(n); node["kind"] == "decision" && node["icon"] != nil {
			out = append(out, issue(fmt.Sprintf("nodes.%d.icon", i), "icon_not_drawn", "A decision is drawn as a diamond and has no room for an icon, so this one will not be shown. Remove it, or make the node a step."))
		}
	}
	return out
}

func hintLoopKind(p map[string]any) []httpx.Issue {
	if p["layout"] != "loop" || p["loop_kind"] != nil {
		return nil
	}
	nodes := collectIDs(list(p, "nodes"), "nodes", &[]httpx.Issue{})
	ring := loopRing(p, nodes, &[]httpx.Issue{})
	kind, ok := derivedLoopKind(p, ring)
	if !ok || len(ring) != len(list(p, "loop")) {
		return nil
	}
	return []httpx.Issue{issue("loop_kind", "loop_kind_missing", fmt.Sprintf("Every edge of the loop has an effect, so it is %s: add loop_kind: %s.", kind, kind))}
}
