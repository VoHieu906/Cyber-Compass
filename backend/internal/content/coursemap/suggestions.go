package coursemap

import (
	"fmt"
	"slices"
	"strings"
)

// Rule-based suggestions for keeping a course map current (ARCHITECTURE §6.8, D63). Pure and
// deterministic: nothing here reads or writes anything, and an admin accepts a suggestion into the
// panel's working copy and saves it the usual way. Only live (published) lessons are suggested.

// Grid of a manual layout: a placement stays inside 8 columns and 10 rows.
const (
	gridCols = 8
	gridRows = 10
)

// blockShapes maps a block type to the architecture shape its knowledge already has.
var blockShapes = map[string]string{
	"layer-stack": "layers", "flow": "pipeline", "tree": "tree", "topology": "mesh", "comparison": "matrix",
}

var ordering = []string{"requires", "builds-on", "feeds-into"}

// SuggestLesson is a live lesson as the suggestions see it, in course order.
type SuggestLesson struct {
	Slug         string
	Chapter      uint64
	Summary      string
	Architecture map[string]any // nil: none
	Sections     []SuggestSection
}

// SuggestSection is one block of a lesson.
type SuggestSection struct {
	UUID    string
	Type    string
	Heading string // empty: none
	Payload map[string]any
}

// Suggest lists the suggestions for a course: `relation` (a lesson with no connection), `placement`
// (an unplaced lesson of a manual layout), `start_map` (a course with lessons and no map), and each
// lesson's own `problem` and `shape` suggestions. Each is a JSON object with a stable `key`.
func Suggest(graph map[string]any, lessons []SuggestLesson, courseSummary string) []map[string]any {
	out := []map[string]any{}
	slugs := make([]string, len(lessons))
	for i, l := range lessons {
		slugs[i] = l.Slug
	}
	if graph == nil {
		if len(lessons) > 0 {
			edges := []any{}
			for i, l := range lessons {
				if i == 0 {
					continue
				}
				if e := relation(l.Slug, lessons, edges, false); e != nil {
					edges = append(edges, e)
				}
			}
			problem := strings.TrimSpace(courseSummary)
			if problem == "" {
				problem = lessons[0].Slug
			}
			out = append(out, map[string]any{"key": "start_map", "type": "start_map", "graph": map[string]any{
				"version": CurrentVersion, "problem": clip(problem, 200), "layout": "auto", "edges": edges,
			}})
		}
	} else {
		issues := FindIssues(graph, slugs, nil)
		flagged := func(kind string) []string {
			var s []string
			for _, i := range issues {
				if i.Type == kind {
					s = append(s, i.Lesson)
				}
			}
			return s
		}
		// Each accepted relation is part of the map the next one is checked against, so accepting all stays acyclic.
		edges := slices.Clone(toList(graph["edges"]))
		for _, slug := range flagged("unconnected") {
			if connected(slug, edges) {
				continue
			}
			if e := relation(slug, lessons, edges, true); e != nil {
				edges = append(edges, e)
				out = append(out, map[string]any{"key": "relation:" + slug, "type": "relation", "lesson": slug, "resolves": "unconnected", "edge": e})
			}
		}
		placement := map[string]any{}
		for k, v := range asMap(graph["placement"]) {
			placement[k] = v
		}
		var lanes []string
		for _, l := range toList(graph["lanes"]) {
			lanes = append(lanes, fmt.Sprint(asMap(l)["id"]))
		}
		for _, slug := range flagged("unplaced") {
			if p := place(slug, lessons, placement, lanes); p != nil {
				placement[slug] = p
				out = append(out, map[string]any{"key": "placement:" + slug, "type": "placement", "lesson": slug, "resolves": "unplaced", "placement": p})
			}
		}
	}
	for _, l := range lessons {
		for _, s := range ForLesson(l.Summary, l.Sections, l.Architecture) {
			key := s["type"].(string) + ":" + l.Slug
			if sec, ok := s["section"].(string); ok {
				key += ":" + sec
			}
			s["lesson"], s["key"] = l.Slug, key
			out = append(out, s)
		}
	}
	return out
}

// ForLesson suggests for one lesson's architecture: its problem from the summary while it has
// none, and a shape for every block that has one while the architecture has neither a shape nor a
// problem (an architecture with a problem and no shape is the author's choice, never forced).
func ForLesson(summary string, sections []SuggestSection, architecture map[string]any) []map[string]any {
	out := []map[string]any{}
	problem, _ := architecture["problem"].(string)
	hasProblem := strings.TrimSpace(problem) != ""
	if !hasProblem && strings.TrimSpace(summary) != "" {
		out = append(out, map[string]any{"type": "problem", "resolves": "no_problem", "problem": clip(strings.TrimSpace(summary), 140), "draft": true})
	}
	if architecture["shape"] == nil && !hasProblem {
		for _, s := range sections {
			shape, ok := blockShapes[s.Type]
			if !ok {
				continue
			}
			if s.Type == "flow" && loops(toList(s.Payload["edges"])) {
				shape = "cycle"
			}
			var heading any
			if s.Heading != "" {
				heading = s.Heading
			}
			out = append(out, map[string]any{"type": "shape", "shape": shape, "section": s.UUID, "block": s.Type, "heading": heading})
		}
	}
	return out
}

// relation connects a lesson: from the one before it (same chapter: builds-on; the chapter before:
// requires), else, with forward, to the one after it. Nil when every candidate would duplicate a
// pair or close a loop.
func relation(slug string, lessons []SuggestLesson, edges []any, forward bool) map[string]any {
	at := slices.IndexFunc(lessons, func(l SuggestLesson) bool { return l.Slug == slug })
	kind := func(a, b SuggestLesson) string {
		if a.Chapter == b.Chapter {
			return "builds-on"
		}
		return "requires"
	}
	var candidates []map[string]any
	if at > 0 {
		candidates = append(candidates, map[string]any{"from": lessons[at-1].Slug, "to": slug, "type": kind(lessons[at-1], lessons[at])})
	}
	if forward && at+1 < len(lessons) {
		candidates = append(candidates, map[string]any{"from": slug, "to": lessons[at+1].Slug, "type": kind(lessons[at+1], lessons[at])})
	}
	for _, e := range candidates {
		if !duplicate(e, edges) && !closesLoop(e, edges) {
			return e
		}
	}
	return nil
}

// place is the lane most of the lesson's chapter sits in (the first on a tie, in course order), and
// the first free cell after the nearest lesson before it in that lane. Lanes are never added.
func place(slug string, lessons []SuggestLesson, placement map[string]any, lanes []string) map[string]any {
	at := slices.IndexFunc(lessons, func(l SuggestLesson) bool { return l.Slug == slug })
	chapter := lessons[at].Chapter
	laneOf := func(s string) (string, bool) {
		p, ok := placement[s]
		if !ok {
			return "", false
		}
		lane, _ := asMap(p)["lane"].(string)
		return lane, true
	}
	counts := map[string]int{}
	var order []string // lanes in first-seen order
	for _, l := range lessons {
		if lane, ok := laneOf(l.Slug); ok && l.Chapter == chapter {
			if counts[lane] == 0 {
				order = append(order, lane)
			}
			counts[lane]++
		}
	}
	lane, found := "", false
	best := 0
	for _, l := range order {
		if counts[l] > best {
			lane, best, found = l, counts[l], true
		}
	}
	for i := at - 1; i >= 0 && !found; i-- { // nothing of its chapter is placed: follow the nearest placed lesson
		lane, found = laneOf(lessons[i].Slug)
	}
	if lane != "" && !slices.Contains(lanes, lane) {
		lane = ""
	}
	taken := map[string]bool{}
	for _, p := range placement {
		pm := asMap(p)
		if l, _ := pm["lane"].(string); l == lane {
			row, _ := asInt(pm["row"])
			col, _ := asInt(pm["col"])
			taken[fmt.Sprintf("%d:%d", row, col)] = true
		}
	}
	startRow, startCol := 0, 0
	for i := at - 1; i >= 0; i-- {
		if l, ok := laneOf(lessons[i].Slug); ok && l == lane {
			pm := asMap(placement[lessons[i].Slug])
			startRow, _ = asInt(pm["row"])
			startCol, _ = asInt(pm["col"])
			startCol++
			break
		}
	}
	for row := startRow; row < gridRows; row++ {
		col := 0
		if row == startRow {
			col = startCol
		}
		for ; col < gridCols; col++ {
			if !taken[fmt.Sprintf("%d:%d", row, col)] {
				p := map[string]any{"col": col, "row": row}
				if lane != "" {
					p["lane"] = lane
				}
				return p
			}
		}
	}
	return nil
}

func connected(slug string, edges []any) bool {
	for _, e := range edges {
		m := asMap(e)
		if m["from"] == slug || m["to"] == slug {
			return true
		}
	}
	return false
}

func duplicate(edge map[string]any, edges []any) bool {
	for _, e := range edges {
		m := asMap(e)
		if (m["from"] == edge["from"] && m["to"] == edge["to"]) || (m["from"] == edge["to"] && m["to"] == edge["from"]) {
			return true
		}
	}
	return false
}

// closesLoop is whether an ordering edge would close a loop: its target already leads back to its source.
func closesLoop(edge map[string]any, edges []any) bool {
	if !slices.Contains(ordering, fmt.Sprint(edge["type"])) {
		return false
	}
	next := map[string][]string{}
	for _, e := range edges {
		m := asMap(e)
		if slices.Contains(ordering, fmt.Sprint(m["type"])) {
			from := fmt.Sprint(m["from"])
			next[from] = append(next[from], fmt.Sprint(m["to"]))
		}
	}
	seen := map[string]bool{}
	stack := []string{fmt.Sprint(edge["to"])}
	for len(stack) > 0 {
		at := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if at == edge["from"] {
			return true
		}
		if !seen[at] {
			seen[at] = true
			stack = append(stack, next[at]...)
		}
	}
	return false
}

// loops is whether a flow block's edges contain a cycle (depth-first with colours).
func loops(edges []any) bool {
	next := map[string][]string{}
	var nodes []string
	for _, e := range edges {
		m := asMap(e)
		from := fmt.Sprint(m["from"])
		if _, ok := next[from]; !ok {
			nodes = append(nodes, from)
		}
		next[from] = append(next[from], fmt.Sprint(m["to"]))
	}
	state := map[string]int{}
	var visit func(string) bool
	visit = func(n string) bool {
		state[n] = 1
		for _, m := range next[n] {
			if state[m] == 1 || (state[m] == 0 && visit(m)) {
				return true
			}
		}
		state[n] = 2
		return false
	}
	for _, n := range nodes {
		if state[n] == 0 && visit(n) {
			return true
		}
	}
	return false
}

func clip(text string, max int) string {
	r := []rune(text)
	if len(r) <= max {
		return text
	}
	return strings.TrimRight(string(r[:max-1]), " \t\n\r") + "…"
}

func asMap(v any) map[string]any { m, _ := v.(map[string]any); return m }
