package labs

import (
	"fmt"
	"slices"
	"strings"

	"cybercompass/internal/labs/engine"
)

// The task map (ARCHITECTURE §7.3, D118): what is common to every engine about how tasks relate.
// Phases, types, `optional` and `after` say how to show the tasks; only `optional` changes what
// completes a lab. `why` and how a task was solved are the review, and leave the server only inside
// the debrief, once the lab is complete.

// maxHow bounds the stored text of how a task was solved.
const maxHow = 300

func isOptional(checkpoint engine.Obj) bool { on, _ := checkpoint["optional"].(bool); return on }

// recordSolved notes the action that made tasks pass, replacing an earlier note when a task that had
// stopped being true passes again.
func recordSolved(lab Lab, state, action engine.Obj, before, passed []string) {
	var newly []string
	for _, id := range passed {
		if !slices.Contains(before, id) {
			newly = append(newly, id)
		}
	}
	if len(newly) == 0 {
		return
	}
	solved := engine.Map(state, "solved")
	if solved == nil {
		solved = engine.Obj{}
		state["solved"] = solved
	}
	for _, id := range newly {
		solved[id] = engine.Obj{"by": engine.Str(action, "type"), "text": describeAction(lab, action)}
	}
}

// describeAction is one action as short text, the way its console writes it.
func describeAction(lab Lab, action engine.Obj) string {
	text := ""
	switch engine.Str(action, "type") {
	case "command":
		text = strings.TrimSpace(engine.Str(action, "command"))
	case "write":
		text = "nano " + engine.Str(action, "path")
	case "answer":
		text = engine.Str(action, "value")
	case "conclude":
		for _, item := range engine.Items(lab.Scenario, "checkpoints") {
			if cp := engine.AsMap(item); engine.Str(cp, "id") == engine.Str(action, "checkpoint") {
				text = labelOf(engine.Items(cp, "options"), engine.Str(action, "option"), "text")
			}
		}
	case "choose":
		for _, node := range engine.Items(lab.Scenario, "nodes") {
			if label := labelOf(engine.Items(engine.AsMap(node), "choices"), engine.Str(action, "choice"), "label"); label != "" {
				text = label
				break
			}
		}
	case "add_rule":
		rule := engine.Map(action, "rule")
		port := "any port"
		if count, ok := engine.IsInt(rule["port"]); ok {
			port = fmt.Sprint(count)
		}
		text = strings.Join([]string{engine.Str(rule, "action"), engine.Str(rule, "proto"), port, "from", engine.Str(rule, "source")}, " ")
	case "remove_rule":
		text = fmt.Sprintf("remove rule %d", engine.Int(action, "index")+1)
	case "move_rule":
		text = fmt.Sprintf("move rule %d to %d", engine.Int(action, "from")+1, engine.Int(action, "to")+1)
	case "set_default":
		text = "default " + engine.Str(action, "policy")
	case "send":
		request := engine.Map(action, "request")
		text = engine.Str(request, "method") + " " + engine.Str(request, "path")
	case "mark":
		text = fmt.Sprintf("%s, line %d", engine.Str(action, "artifact"), engine.Int(action, "line"))
	}
	if runes := []rune(text); len(runes) > maxHow {
		text = string(runes[:maxHow]) + "…"
	}
	return text
}

func labelOf(items engine.List, id, field string) string {
	for _, it := range items {
		if entry := engine.AsMap(it); engine.Str(entry, "id") == id {
			return engine.Str(entry, field)
		}
	}
	return ""
}

// review is how each task was solved and why it mattered. A task still open is left out: an optional
// one may be solved after the lab is complete, so its `why` stays on the server until then.
func review(lab Lab, state engine.Obj, passed []string) engine.List {
	solved := engine.Map(state, "solved")
	out := engine.List{}
	for _, item := range engine.Items(lab.Scenario, "checkpoints") {
		cp := engine.AsMap(item)
		id := engine.Str(cp, "id")
		how := engine.Map(solved, id)
		if how == nil && !slices.Contains(passed, id) {
			continue
		}
		entry := engine.Obj{"checkpoint": id, "how": nil, "why": nil}
		if how != nil {
			entry["how"] = how
		}
		if why := engine.Str(cp, "why"); why != "" {
			entry["why"] = why
		} else if explanation := engine.Str(cp, "explanation"); explanation != "" && how != nil {
			entry["why"] = explanation
		}
		out = append(out, entry)
	}
	return out
}

// refreshReview brings a stored debrief up to date with the tasks solved since it was written.
func (p *Provider) refreshReview(lab Lab, state, debrief engine.Obj) {
	fresh := p.Debrief(lab, state)
	for _, part := range []string{"review", "conclusions", "indicators"} {
		if fresh != nil && fresh[part] != nil {
			debrief[part] = fresh[part]
		}
	}
}

// broken says a task that was true (from the start, or solved) no longer is.
func broken(state engine.Obj, id string, startsTrue, passed bool) bool {
	return !passed && (startsTrue || engine.Map(engine.Map(state, "solved"), id) != nil)
}

// planProblems checks the task map's references: phases and tasks that exist, no circle of `after`,
// nothing waiting for a later phase, and at least one task that completes the lab.
func planProblems(sc engine.Obj, errs engine.Errors) {
	phases := map[string]int{}
	for position, item := range engine.Items(sc, "phases") {
		id := engine.Str(engine.AsMap(item), "id")
		if _, twice := phases[id]; twice {
			errs.Mismatch(engine.Path("scenario.phases", position, "id"), "duplicate_id", "Two phases share an id.", "a different id for every phase", fmt.Sprintf("%q used again", id))
		}
		phases[id] = position
	}
	type task struct {
		index    int
		phase    string
		after    []string
		required bool
	}
	tasks := map[string]task{}
	used := map[string]bool{}
	required := false
	for position, entry := range engine.Items(sc, "checkpoints") {
		cp := engine.AsMap(entry)
		t := task{index: position, phase: engine.Str(cp, "phase"), after: engine.Strings(cp, "after"), required: !isOptional(cp)}
		tasks[engine.Str(cp, "id")] = t
		required = required || t.required
		used[t.phase] = true
		if _, ok := phases[t.phase]; t.phase != "" && !ok {
			errs.Mismatch(engine.Path("scenario.checkpoints", position, "phase"), "unknown_reference", "The task names a phase this lab does not have.", "the id of one of the scenario's `phases`", fmt.Sprintf("%q", t.phase))
		} else if t.phase == "" && len(phases) > 0 {
			errs.Mismatch(engine.Path("scenario.checkpoints", position, "phase"), "required", "This lab has phases, so every task belongs to one.", "the id of one of the scenario's `phases`", "nothing")
		}
	}
	if !required && len(tasks) > 0 {
		errs.Mismatch("scenario.checkpoints", "no_required_task", "Every task is optional, so nothing completes the lab.", "at least one task without `optional`", "none")
	}
	for position, item := range engine.Items(sc, "phases") {
		if id := engine.Str(engine.AsMap(item), "id"); !used[id] {
			errs.Mismatch(engine.Path("scenario.phases", position), "unused", "A phase has no task.", "at least one task that names the phase", fmt.Sprintf("none for %q", id))
		}
	}
	const visiting, done = 1, 2
	mark := map[string]int{}
	var walk func(id string) bool
	walk = func(id string) bool {
		if mark[id] != 0 {
			return mark[id] == visiting
		}
		mark[id] = visiting
		for _, before := range tasks[id].after {
			if _, ok := tasks[before]; ok && walk(before) {
				return true
			}
		}
		mark[id] = done
		return false
	}
	for _, entry := range engine.Items(sc, "checkpoints") {
		id := engine.Str(engine.AsMap(entry), "id")
		t := tasks[id]
		at := engine.Path("scenario.checkpoints", t.index, "after")
		for _, before := range t.after {
			other, ok := tasks[before]
			switch {
			case !ok || before == id:
				errs.Mismatch(at, "unknown_reference", "`after` names something that is not another task.", "ids of other tasks of this lab", fmt.Sprintf("%q", before))
			case phases[other.phase] > phases[t.phase]:
				errs.Mismatch(at, "later_phase", "A task comes after one of a later phase.", "tasks of the same or an earlier phase", fmt.Sprintf("%q", before))
			}
		}
		if walk(id) {
			errs.Mismatch(at, "circular", "The tasks wait for each other in a circle.", "an order with a first task", fmt.Sprintf("a circle through %q", id))
			break
		}
	}
}
