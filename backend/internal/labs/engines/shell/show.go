package shell

import (
	"regexp"
	"strconv"
	"strings"

	"cybercompass/internal/labs/engine"
)

// The visual side of a shell (D120): a command's text read as a table, and the picture of the
// system. Both come from what the learner has already seen; the text stays the source.

var gapRe = regexp.MustCompile(`\s{2,}|\t`)

// tableOf reads text as rows of the given columns: split at gaps of two spaces or more, else at every
// space with the rest in the last column. nil when a line does not fit, so a wrong table never shows.
func tableOf(text string, columns []string) engine.List {
	rows := engine.List{}
	for i, line := range linesOf(text) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		cells := gapRe.Split(line, -1)
		if len(cells) != len(columns) {
			cells = strings.Fields(line)
		}
		if len(cells) < len(columns) {
			if i == 0 {
				continue // a heading of another shape
			}
			return nil
		}
		last := len(columns) - 1
		cells = append(cells[:last:last], strings.Join(cells[last:], " "))
		if i == 0 && strings.EqualFold(strings.Join(cells, " "), strings.Join(columns, " ")) {
			continue
		}
		rows = append(rows, engine.ToList(cells))
	}
	if len(rows) == 0 {
		return nil
	}
	return rows
}

// drawn is a history entry's output as the browser may draw it, or nil.
func drawn(entry engine.Obj) any {
	s := engine.Map(entry, "show")
	if s == nil {
		return nil
	}
	rows := tableOf(engine.Str(entry, "output"), engine.Strings(s, "columns"))
	if rows == nil {
		return nil
	}
	return engine.Obj{"as": s["as"], "unit": engine.Str(s, "unit"), "columns": s["columns"], "rows": rows}
}

// picture is the system as the learner knows it. A part is unnamed until something in `hidden_until`
// is found, and its condition is unknown until something in `status_after` is; ids are positions, so
// they say nothing. A known part then follows the system, so a fix, or a mistake, shows.
func picture(sc, state engine.Obj) any {
	source := engine.Map(sc, "picture")
	if source == nil {
		return nil
	}
	found, now := engine.Strings(state, "found"), values(sc, state)
	known := func(item engine.Obj, field string) bool {
		needs := engine.Strings(item, field)
		for _, id := range needs {
			if engine.Contains(found, id) {
				return true
			}
		}
		return len(needs) == 0
	}
	condition := func(item, out engine.Obj) {
		out["status"], out["text"] = "unknown", nil
		if !known(item, "status_after") {
			return
		}
		out["status"] = "plain"
		for _, s := range engine.Items(item, "states") {
			if one := engine.AsMap(s); holds(engine.Map(one, "when"), now, nil) {
				out["status"], out["text"] = one["status"], fill(engine.Str(one, "text"), nil, now)
				return
			}
		}
	}
	ids := map[string]string{}
	named := map[string]bool{}
	nodes, links := engine.List{}, engine.List{}
	for i, n := range engine.Items(source, "nodes") {
		node := engine.AsMap(n)
		id := "n" + strconv.Itoa(i+1)
		ids[engine.Str(node, "id")] = id
		out := engine.Obj{"id": id, "label": nil, "icon": nil, "status": "unknown", "text": nil}
		if known(node, "hidden_until") {
			named[engine.Str(node, "id")] = true
			out["label"], out["icon"] = node["label"], node["icon"]
			condition(node, out)
		}
		nodes = append(nodes, out)
	}
	for _, l := range engine.Items(source, "links") {
		link := engine.AsMap(l)
		from, to := engine.Str(link, "from"), engine.Str(link, "to")
		out := engine.Obj{"from": ids[from], "to": ids[to], "status": "unknown", "text": nil}
		if named[from] && named[to] {
			condition(link, out)
		}
		links = append(links, out)
	}
	return engine.Obj{"title": source["title"], "nodes": nodes, "links": links}
}
