// Package coursemap validates course maps and lesson architectures (F3, D57) and finds what an
// author should look at (unplaced, unconnected, dangling lessons). One validator for both shapes
// lives here (MapSchemas in the Laravel reference); the schemas are contracts/coursemap.
package coursemap

import (
	"fmt"
	"strings"

	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/jsonschema"
)

// CurrentVersion is the map format version this release writes and understands.
const CurrentVersion = 1

// Validator checks maps and architectures against the contracts.
type Validator struct{ schemas *jsonschema.Set }

func NewValidator(schemas *jsonschema.Set) *Validator { return &Validator{schemas: schemas} }

func issue(path, code, message string) httpx.Issue {
	return httpx.Issue{Path: path, Code: code, Message: message}
}

// upgrade checks the version and brings older formats up to date (no older format exists yet).
func upgrade(data map[string]any, prefix string) []httpx.Issue {
	v, ok := asInt(data["version"])
	switch {
	case !ok || v < 1:
		return []httpx.Issue{issue(prefix+".version", "required", "This field is required.")}
	case v > CurrentVersion:
		return []httpx.Issue{issue(prefix+".version", "version", fmt.Sprintf("Version %d is newer than this release understands.", v))}
	}
	return nil
}

func (v *Validator) schemaIssues(name string, data any, prefix string) ([]httpx.Issue, error) {
	found, err := v.schemas.Validate("coursemap/schemas/"+name+".json", data)
	for i := range found {
		found[i].Path = strings.TrimSuffix(prefix+"."+found[i].Path, ".")
	}
	return found, err
}

// Architecture validates a lesson's architecture whose sub-nodes name sections by UUID. It returns
// the clean architecture (section UUIDs lowercased, defaults filled) or the issues.
func (v *Validator) Architecture(input any, sectionUUIDs []string, prefix string) (map[string]any, []httpx.Issue, error) {
	if input == nil {
		return nil, nil, nil
	}
	data, ok := input.(map[string]any)
	if !ok {
		return nil, []httpx.Issue{issue(prefix, "type", "Expected an object.")}, nil
	}
	if found := upgrade(data, prefix); len(found) > 0 {
		return nil, found, nil
	}
	data = clone(data)
	for _, k := range []string{"nodes", "edges"} {
		if data[k] == nil {
			data[k] = []any{}
		}
	}
	if _, ok := data["shape"]; !ok {
		data["shape"] = nil
	}
	found, err := v.schemaIssues("architecture", data, prefix)
	if err != nil {
		return nil, nil, err
	}
	shape, _ := data["shape"].(string)
	if len(found) == 0 && shape != "" {
		if found, err = v.schemaIssues("shapes/"+shape, data, prefix); err != nil {
			return nil, nil, err
		}
	}
	if len(found) > 0 {
		return nil, found, nil
	}
	at := func(p string) string { return prefix + "." + p }
	nodes := toList(data["nodes"])
	var out []httpx.Issue
	if shape == "" && len(nodes) > 0 {
		out = append(out, issue(at("shape"), "required", "Choose a shape for these nodes, or remove them."))
	}
	if shape != "matrix" {
		for _, k := range []string{"rows", "cols"} {
			if _, ok := data[k]; ok {
				out = append(out, issue(at(k), "unknown_field", "Only a matrix has rows and columns."))
			}
		}
	}
	sections := map[string]bool{}
	for _, u := range sectionUUIDs {
		sections[strings.ToLower(u)] = true
	}
	ids := map[string]int{}
	for i, n := range nodes {
		node := n.(map[string]any)
		id := fmt.Sprint(node["id"])
		if _, dup := ids[id]; dup {
			out = append(out, issue(at(fmt.Sprintf("nodes.%d.id", i)), "duplicate_id", fmt.Sprintf("Duplicate id %q.", id)))
		}
		ids[id] = i
		if s, ok := node["section"].(string); ok {
			s = strings.ToLower(s)
			node["section"] = s
			if !sections[s] {
				out = append(out, issue(at(fmt.Sprintf("nodes.%d.section", i)), "unknown_section", "This section is not in the lesson. Pick one of its blocks, or clear the link."))
			}
		}
	}
	seen := map[string]bool{}
	for i, e := range toList(data["edges"]) {
		edge := e.(map[string]any)
		from, to := fmt.Sprint(edge["from"]), fmt.Sprint(edge["to"])
		for _, end := range []string{"from", "to"} {
			if _, ok := ids[fmt.Sprint(edge[end])]; !ok {
				out = append(out, issue(at(fmt.Sprintf("edges.%d.%s", i, end)), "unknown_id", fmt.Sprintf("Unknown id %q.", fmt.Sprint(edge[end]))))
			}
		}
		if from == to {
			out = append(out, issue(at(fmt.Sprintf("edges.%d.to", i)), "same_ends", "An edge needs two different nodes."))
		} else if seen[from+">"+to] {
			out = append(out, issue(at(fmt.Sprintf("edges.%d", i)), "duplicate_edge", "This edge is listed twice."))
		}
		seen[from+">"+to] = true
	}
	switch shape {
	case "tree":
		out = append(out, checkTree(nodes, ids, at)...)
	case "matrix":
		out = append(out, checkMatrix(data, nodes, at)...)
	}
	if len(out) > 0 {
		return nil, out, nil
	}
	return data, nil, nil
}

func checkTree(nodes []any, ids map[string]int, at func(string) string) []httpx.Issue {
	var out []httpx.Issue
	roots := 0
	for i, n := range nodes {
		node := n.(map[string]any)
		if node["parent"] == nil {
			roots++
			continue
		}
		if _, ok := ids[fmt.Sprint(node["parent"])]; !ok {
			out = append(out, issue(at(fmt.Sprintf("nodes.%d.parent", i)), "unknown_id", fmt.Sprintf("Unknown id %q.", fmt.Sprint(node["parent"]))))
			continue
		}
		// Walk up: a chain longer than the node count is a loop.
		steps := 0
		for p := node["parent"]; p != nil && steps <= len(nodes); steps++ {
			idx, ok := ids[fmt.Sprint(p)]
			if !ok {
				p = nil
				continue
			}
			p = nodes[idx].(map[string]any)["parent"]
		}
		if steps > len(nodes) {
			out = append(out, issue(at(fmt.Sprintf("nodes.%d.parent", i)), "loop", "These parents form a loop."))
		}
	}
	if roots != 1 {
		out = append(out, issue(at("nodes"), "root_count", "A tree needs exactly one node without a parent."))
	}
	return out
}

func checkMatrix(data map[string]any, nodes []any, at func(string) string) []httpx.Issue {
	var out []httpx.Issue
	rows, cols := len(toList(data["rows"])), len(toList(data["cols"]))
	taken := map[string]bool{}
	for i, n := range nodes {
		cell := toList(n.(map[string]any)["cell"])
		row, _ := asInt(cell[0])
		col, _ := asInt(cell[1])
		key := fmt.Sprintf("%d:%d", row, col)
		if row >= rows || col >= cols {
			out = append(out, issue(at(fmt.Sprintf("nodes.%d.cell", i)), "outside_grid", "This cell is outside the grid."))
		} else if taken[key] {
			out = append(out, issue(at(fmt.Sprintf("nodes.%d.cell", i)), "cell_taken", "Another node already sits in this cell."))
		}
		taken[key] = true
	}
	return out
}

// CourseGraph validates a course map. lessonSlugs, when not nil, are the lessons the map may name.
func (v *Validator) CourseGraph(input any, lessonSlugs []string, prefix string) (map[string]any, []httpx.Issue, error) {
	data, ok := input.(map[string]any)
	if !ok {
		return nil, []httpx.Issue{issue(prefix, "type", "Expected an object.")}, nil
	}
	if found := upgrade(data, prefix); len(found) > 0 {
		return nil, found, nil
	}
	data = clone(data)
	if data["edges"] == nil {
		data["edges"] = []any{}
	}
	found, err := v.schemaIssues("course-graph", data, prefix)
	if err != nil || len(found) > 0 {
		return nil, found, err
	}
	at := func(p string) string { return prefix + "." + p }
	var out []httpx.Issue
	lanes := map[string]bool{}
	for i, l := range toList(data["lanes"]) {
		id := fmt.Sprint(l.(map[string]any)["id"])
		if lanes[id] {
			out = append(out, issue(at(fmt.Sprintf("lanes.%d.id", i)), "duplicate_id", fmt.Sprintf("Duplicate id %q.", id)))
		}
		lanes[id] = true
	}
	var known map[string]bool
	if lessonSlugs != nil {
		known = map[string]bool{}
		for _, s := range lessonSlugs {
			known[s] = true
		}
	}
	placement, _ := data["placement"].(map[string]any)
	for _, slug := range sortedKeys(placement) {
		place, _ := placement[slug].(map[string]any)
		if lane, ok := place["lane"]; ok && lane != nil && !lanes[fmt.Sprint(lane)] {
			out = append(out, issue(at("placement."+slug+".lane"), "unknown_id", fmt.Sprintf("Unknown id %q.", fmt.Sprint(lane))))
		}
		if known != nil && !known[slug] {
			out = append(out, issue(at("placement."+slug), "unknown_lesson", fmt.Sprintf("No lesson %q in this course.", slug)))
		}
	}
	seen := map[string]bool{}
	for i, e := range toList(data["edges"]) {
		edge := e.(map[string]any)
		from, to := fmt.Sprint(edge["from"]), fmt.Sprint(edge["to"])
		if from == to {
			out = append(out, issue(at(fmt.Sprintf("edges.%d.to", i)), "same_ends", "An edge needs two different lessons."))
		}
		key := from + ">" + to + ">" + fmt.Sprint(edge["type"])
		if seen[key] {
			out = append(out, issue(at(fmt.Sprintf("edges.%d", i)), "duplicate_edge", "This edge is listed twice."))
		}
		seen[key] = true
		for _, end := range []string{"from", "to"} {
			if known != nil && !known[fmt.Sprint(edge[end])] {
				out = append(out, issue(at(fmt.Sprintf("edges.%d.%s", i, end)), "unknown_lesson", fmt.Sprintf("No lesson %q in this course.", fmt.Sprint(edge[end]))))
			}
		}
	}
	if len(out) > 0 {
		return nil, out, nil
	}
	return data, nil, nil
}

// Issue is something an author should look at on a course with a map; nothing is refused for it.
type Issue struct {
	Type   string // unplaced, unconnected, dangling, link_outside, no_problem
	Lesson string
	Detail string
}

// FindIssues lists the issues of a course map over the course's live lessons and their
// architectures (keyed by lesson slug; a nil architecture means none).
func FindIssues(graph map[string]any, liveSlugs []string, architectures map[string]map[string]any) []Issue {
	var out []Issue
	add := func(i Issue) {
		for _, o := range out {
			if o == i {
				return
			}
		}
		out = append(out, i)
	}
	live := map[string]bool{}
	for _, s := range liveSlugs {
		live[s] = true
	}
	if graph != nil {
		connected := map[string]bool{}
		for _, e := range toList(graph["edges"]) {
			edge := e.(map[string]any)
			for _, end := range []string{"from", "to"} {
				slug := fmt.Sprint(edge[end])
				if !live[slug] {
					add(Issue{Type: "dangling", Lesson: slug, Detail: "edge"})
				}
				connected[slug] = true
			}
		}
		placement, _ := graph["placement"].(map[string]any)
		for _, slug := range sortedKeys(placement) {
			if !live[slug] {
				add(Issue{Type: "dangling", Lesson: slug, Detail: "placement"})
			}
		}
		layout, _ := graph["layout"].(string)
		for _, slug := range liveSlugs {
			if _, placed := placement[slug]; layout == "manual" && !placed {
				add(Issue{Type: "unplaced", Lesson: slug})
			}
			if len(liveSlugs) > 1 && !connected[slug] {
				add(Issue{Type: "unconnected", Lesson: slug})
			}
		}
	}
	for _, slug := range liveSlugs {
		arch := architectures[slug]
		if arch == nil {
			if graph != nil {
				add(Issue{Type: "no_problem", Lesson: slug})
			}
			continue
		}
		for _, n := range toList(arch["nodes"]) {
			if link, ok := n.(map[string]any)["lesson"].(string); ok && !live[link] {
				add(Issue{Type: "link_outside", Lesson: slug, Detail: link})
			}
		}
	}
	return out
}
