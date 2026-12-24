// Package evidence simulates evidence review: the learner reads artifacts (a suspicious email's raw
// headers and what the recipient saw, a log, code with numbered lines), each with one or more views
// of plain text lines, and marks the lines that show a problem. Nothing is executed, fetched or
// interpreted: every line is text, and the browser shows it as text (ARCHITECTURE §7.1).
//
// Scenario: artifacts [{id, title, max_marks, views [{id, label, lines, mono?}]}], indicators
// [{id, title, explanation, lines [{artifact, view, line}]}] (an indicator is found when any of its
// lines is marked), checkpoints. Checkpoint kind `findings`: every listed indicator is found and no
// artifact holds more marks than its `max_marks`, so marking everything cannot pass. The cap is
// the author's, not derived from the indicators (a derived cap would tell how many lines to mark),
// but it must be at least the lines the indicators point to. It is public; the indicators and
// their explanations are not, until the lab is complete.
package evidence

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"cybercompass/internal/labs/engine"
)

const maxLines = 600

// Engine is the evidence-review engine.
type Engine struct{}

// Key implements engine.Engine.
func (Engine) Key() string { return "evidence-review" }

// Description implements engine.Engine.
func (Engine) Description() string {
	return "Read evidence and mark the lines that matter: a message's raw headers and what the mail client displays, a log, or code with numbered lines. Indicators say which lines are the evidence and why; each artifact has a cap on marks so marking everything fails; a `conclusion` asks for a verdict that cites marked lines. Tasks are `findings`. Good for email and log analysis and code review.\n\nActions a solution or decoy sends:\n- `{\"type\": \"mark\", \"artifact\": \"message\", \"view\": \"raw\", \"line\": 4, \"on\": true}` marks (or, with `\"on\": false`, unmarks) line 4 of a view. Lines count from 1.\n- `{\"type\": \"answer\", \"checkpoint\": \"id\", \"value\": \"text\"}` answers an `answer` checkpoint.\n- `{\"type\": \"conclude\", \"checkpoint\": \"id\", \"option\": \"option-id\", \"cited\": [\"evidence-id\"]}` answers a `conclusion` checkpoint."
}

// CheckpointKinds implements engine.Engine.
func (Engine) CheckpointKinds() []string { return []string{"findings"} }

func lineKey(artifact, view string, line int) string {
	return artifact + ":" + view + ":" + strconv.Itoa(line)
}

// ValidateScenario implements engine.Engine.
func (Engine) ValidateScenario(sc engine.Obj) engine.Errors {
	errs := engine.Errors{}
	counts := map[string]map[string]int{} // artifact -> view -> number of lines
	total := 0
	evidence := evidenceCounts(sc)
	seenArtifact := map[string]bool{}
	for i, a := range engine.Items(sc, "artifacts") {
		art := engine.AsMap(a)
		id := engine.Str(art, "id")
		if seenArtifact[id] {
			errs.Mismatch(engine.Path("artifacts", i, "id"), "duplicate_id", "Two artifacts share an id.", "a different id for every artifact", fmt.Sprintf("%q used again", id))
		}
		seenArtifact[id] = true
		if engine.Int(art, "max_marks") < evidence[id] {
			errs.Mismatch(engine.Path("artifacts", i, "max_marks"), "max_marks_too_low", "max_marks is the most lines a learner may mark in this artifact, and it must cover the lines the indicators point to.", fmt.Sprintf("at least %d", evidence[id]), fmt.Sprint(engine.Int(art, "max_marks")))
		}
		views := map[string]bool{}
		for j, v := range engine.Items(art, "views") {
			view := engine.AsMap(v)
			vid := engine.Str(view, "id")
			if views[vid] {
				errs.Mismatch(engine.Path("artifacts", i, "views", j, "id"), "duplicate_id", "Two views of one artifact share an id.", "a different id for every view of the artifact", fmt.Sprintf("%q used again", vid))
			}
			views[vid] = true
			if counts[id] == nil {
				counts[id] = map[string]int{}
			}
			n := len(engine.Items(view, "lines"))
			counts[id][vid] = n
			total += n
		}
	}
	if total > maxLines {
		errs.Mismatch("artifacts", "too_large", "The artifacts hold too many lines in total.", fmt.Sprintf("at most %d lines", maxLines), fmt.Sprintf("%d lines", total))
	}
	indicators := map[string]bool{}
	for i, in := range engine.Items(sc, "indicators") {
		ind := engine.AsMap(in)
		id := engine.Str(ind, "id")
		if indicators[id] {
			errs.Mismatch(engine.Path("indicators", i, "id"), "duplicate_id", "Two indicators share an id.", "a different id for every indicator", fmt.Sprintf("%q used again", id))
		}
		indicators[id] = true
		for j, r := range engine.Items(ind, "lines") {
			ref := engine.AsMap(r)
			count, ok := counts[engine.Str(ref, "artifact")][engine.Str(ref, "view")]
			switch {
			case !ok:
				errs.Mismatch(engine.Path("indicators", i, "lines", j), "unknown_reference", "An indicator points to a line that does not exist.", "the id of an artifact and of one of its views", fmt.Sprintf("artifact %q, view %q", engine.Str(ref, "artifact"), engine.Str(ref, "view")))
			case engine.Int(ref, "line") > count:
				errs.Mismatch(engine.Path("indicators", i, "lines", j, "line"), "line_out_of_range", "An indicator points past the end of its view.", fmt.Sprintf("a line from 1 to %d", count), fmt.Sprint(engine.Int(ref, "line")))
			}
		}
	}
	for i, c := range engine.Items(sc, "checkpoints") {
		cp := engine.AsMap(c)
		if engine.Str(cp, "kind") != "findings" {
			continue
		}
		for j, id := range engine.Strings(cp, "indicators") {
			if !indicators[id] {
				errs.Mismatch(engine.Path("checkpoints", i, "indicators", j), "unknown_reference", "A findings checkpoint names an indicator that does not exist.", "the id of an indicator of this scenario", fmt.Sprintf("%q", id))
			}
		}
	}
	return errs
}

// InitialState implements engine.Engine.
func (Engine) InitialState(engine.Obj) engine.Obj { return engine.Obj{"marks": engine.List{}} }

// Apply implements engine.Engine.
func (Engine) Apply(sc, state, action engine.Obj) (engine.Result, error) {
	if engine.Str(action, "type") != "mark" {
		return engine.Result{}, engine.Reject("Unknown action. Use mark.")
	}
	artifact, view := engine.Str(action, "artifact"), engine.Str(action, "view")
	line, isInt := engine.IsInt(action["line"])
	on, isBool := action["on"].(bool)
	count := -1
	for _, a := range engine.Items(sc, "artifacts") {
		art := engine.AsMap(a)
		for _, v := range engine.Items(art, "views") {
			if engine.Str(art, "id") == artifact && engine.Str(engine.AsMap(v), "id") == view {
				count = len(engine.Items(engine.AsMap(v), "lines"))
			}
		}
	}
	if count < 0 || !isInt || line < 1 || line > count || !isBool {
		return engine.Result{}, engine.Reject("Mark a line of one of the artifacts, with on set to true or false.")
	}
	key := lineKey(artifact, view, line)
	marks := slices.DeleteFunc(engine.Strings(state, "marks"), func(m string) bool { return m == key })
	if on {
		marks = append(marks, key)
	}
	state["marks"] = engine.ToList(marks)
	return engine.Result{State: state, Output: engine.Obj{"marked": on, "count": float64(len(marks))}}, nil
}

// CheckpointPassed implements engine.Engine.
func (Engine) CheckpointPassed(sc, state, cp engine.Obj) bool {
	marks := engine.Strings(state, "marks")
	byID := map[string]engine.Obj{}
	for _, in := range engine.Items(sc, "indicators") {
		byID[engine.Str(engine.AsMap(in), "id")] = engine.AsMap(in)
	}
	for _, id := range engine.Strings(cp, "indicators") {
		if !found(byID[id], marks) {
			return false
		}
	}
	return len(over(sc, marks)) == 0
}

// CitableIDs implements engine.Engine: every line of every view.
func (Engine) CitableIDs(sc engine.Obj) []string {
	var ids []string
	for _, a := range engine.Items(sc, "artifacts") {
		art := engine.AsMap(a)
		for _, v := range engine.Items(art, "views") {
			view := engine.AsMap(v)
			for n := range engine.Items(view, "lines") {
				ids = append(ids, lineKey(engine.Str(art, "id"), engine.Str(view, "id"), n+1))
			}
		}
	}
	return ids
}

// Citable is what the learner has marked, in reading order.
func (Engine) Citable(sc, state engine.Obj) []engine.Citable {
	marks := engine.Strings(state, "marks")
	var out []engine.Citable
	for _, a := range engine.Items(sc, "artifacts") {
		art := engine.AsMap(a)
		for _, v := range engine.Items(art, "views") {
			view := engine.AsMap(v)
			for n, t := range engine.Items(view, "lines") {
				key := lineKey(engine.Str(art, "id"), engine.Str(view, "id"), n+1)
				if slices.Contains(marks, key) {
					text, _ := t.(string)
					out = append(out, engine.Citable{ID: key, Label: fmt.Sprintf("%s, %s, line %d: %s", engine.Str(art, "title"), engine.Str(view, "label"), n+1, trim(text, 80))})
				}
			}
		}
	}
	return out
}

// trim cuts text to width characters, the last of them an ellipsis when it was cut.
func trim(s string, width int) string {
	r := []rune(s)
	if len(r) <= width {
		return s
	}
	return string(r[:width-1]) + "…"
}

// PublicScenario implements engine.Engine.
func (Engine) PublicScenario(sc engine.Obj) engine.Obj {
	var artifacts engine.List
	for _, a := range engine.Items(sc, "artifacts") {
		art := engine.AsMap(a)
		var views engine.List
		for _, v := range engine.Items(art, "views") {
			view := engine.AsMap(v)
			mono := true
			if m, ok := view["mono"].(bool); ok {
				mono = m
			}
			views = append(views, engine.Obj{"id": view["id"], "label": view["label"], "lines": view["lines"], "mono": mono})
		}
		artifacts = append(artifacts, engine.Obj{"id": art["id"], "title": art["title"], "views": views, "max_marks": art["max_marks"]})
	}
	if artifacts == nil {
		artifacts = engine.List{}
	}
	return engine.Obj{"artifacts": artifacts}
}

// View implements engine.Engine.
func (Engine) View(_, state engine.Obj) engine.Obj { return engine.Obj{"marks": state["marks"]} }

// Debrief says which indicators were found and which marks were wrong.
func (Engine) Debrief(sc, state engine.Obj) engine.Obj {
	marks := engine.Strings(state, "marks")
	required := map[string]bool{}
	stillOpen := map[string]bool{} // of an optional task the learner may still solve (D118)
	for _, c := range engine.Items(sc, "checkpoints") {
		cp := engine.AsMap(c)
		if engine.Str(cp, "kind") == "findings" && cp["optional"] == true && !(Engine{}).CheckpointPassed(sc, state, cp) {
			for _, id := range engine.Strings(cp, "indicators") {
				stillOpen[id] = true
			}
			continue
		}
		if engine.Str(cp, "kind") == "findings" {
			for _, id := range engine.Strings(cp, "indicators") {
				required[id] = true
			}
		}
	}
	isEvidence := map[string]bool{}
	indicators := engine.List{}
	for _, in := range engine.Items(sc, "indicators") {
		ind := engine.AsMap(in)
		var lines engine.List
		for _, r := range engine.Items(ind, "lines") {
			ref := engine.AsMap(r)
			isEvidence[lineKey(engine.Str(ref, "artifact"), engine.Str(ref, "view"), engine.Int(ref, "line"))] = true
			lines = append(lines, describe(sc, engine.Str(ref, "artifact"), engine.Str(ref, "view"), engine.Int(ref, "line")))
		}
		if lines == nil {
			lines = engine.List{}
		}
		if id := engine.Str(ind, "id"); stillOpen[id] && !required[id] && !found(ind, marks) {
			continue
		}
		indicators = append(indicators, engine.Obj{
			"id": ind["id"], "title": ind["title"], "explanation": ind["explanation"],
			"required": required[engine.Str(ind, "id")], "found": found(ind, marks), "lines": lines,
		})
	}
	wrong := engine.List{}
	for _, key := range marks {
		if !isEvidence[key] {
			parts := strings.Split(key, ":")
			n, _ := strconv.Atoi(parts[len(parts)-1])
			wrong = append(wrong, describe(sc, parts[0], parts[1], n))
		}
	}
	return engine.Obj{"indicators": indicators, "wrong": wrong}
}

func found(indicator engine.Obj, marks []string) bool {
	for _, r := range engine.Items(indicator, "lines") {
		ref := engine.AsMap(r)
		if slices.Contains(marks, lineKey(engine.Str(ref, "artifact"), engine.Str(ref, "view"), engine.Int(ref, "line"))) {
			return true
		}
	}
	return false
}

// evidenceCounts is how many distinct lines the indicators point to, by artifact.
func evidenceCounts(sc engine.Obj) map[string]int {
	seen := map[string]string{}
	for _, in := range engine.Items(sc, "indicators") {
		for _, r := range engine.Items(engine.AsMap(in), "lines") {
			ref := engine.AsMap(r)
			seen[lineKey(engine.Str(ref, "artifact"), engine.Str(ref, "view"), engine.Int(ref, "line"))] = engine.Str(ref, "artifact")
		}
	}
	out := map[string]int{}
	for _, artifact := range seen {
		out[artifact]++
	}
	return out
}

// over lists the artifacts with more marks than their cap.
func over(sc engine.Obj, marks []string) []string {
	var out []string
	for _, a := range engine.Items(sc, "artifacts") {
		art := engine.AsMap(a)
		made := 0
		for _, m := range marks {
			if strings.HasPrefix(m, engine.Str(art, "id")+":") {
				made++
			}
		}
		if made > engine.Int(art, "max_marks") {
			out = append(out, engine.Str(art, "id"))
		}
	}
	return out
}

func describe(sc engine.Obj, artifact, view string, line int) engine.Obj {
	for _, a := range engine.Items(sc, "artifacts") {
		art := engine.AsMap(a)
		for _, v := range engine.Items(art, "views") {
			vw := engine.AsMap(v)
			if engine.Str(art, "id") == artifact && engine.Str(vw, "id") == view {
				text := ""
				if lines := engine.Items(vw, "lines"); line >= 1 && line <= len(lines) {
					text, _ = lines[line-1].(string)
				}
				return engine.Obj{"artifact": art["title"], "view": vw["label"], "line": float64(line), "text": text}
			}
		}
	}
	return engine.Obj{"artifact": artifact, "view": view, "line": float64(line), "text": ""}
}
