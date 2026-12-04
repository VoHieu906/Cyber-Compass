// Package incident simulates responding to an incident by technical actions and seeing their effect
// on technical state (D80, ARCHITECTURE §7). The scenario is a data-driven state machine:
// `variables` (each with a few named values and a starting one), `nodes` with `choices` (an action,
// the effects it has on variables, the attacker's next move, a trade-off the author explains in the
// debrief, the node it leads to), and outcome checkpoints on the variables, so different orders can
// pass. A choice may list `requires`: alternatives (any of them), each a set of variable values
// that must all hold.
//
// The validator walks every reachable state (at most 500) and refuses scenarios with a node that
// cannot be reached, a state with nothing to choose, a state from which no ending can be reached,
// or a task no sequence of choices can pass. During play the engine only looks the state up in that
// table: when a learner's choices leave a task out of reach, the view says so plainly, never which
// choice would have saved it, and points to starting over.
//
// State: {node, vars, history [{node, choice, changes [{var, from, to}]}]}.
package incident

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"cybercompass/internal/labs/engine"
)

// maxHistory is the most choices one run may take: a scenario with a loop cannot grow the state
// for ever.
const maxHistory = 60

// Engine is the incident-response engine.
type Engine struct{}

// Key implements engine.Engine.
func (Engine) Key() string { return "incident-response" }

// Description implements engine.Engine.
func (Engine) Description() string {
	return strings.NewReplacer("{choices}", strconv.Itoa(maxHistory)).Replace("A technical incident as a state machine. Visible variables (host isolated, evidence preserved, attacker access, services up) change as the learner takes technical actions; each action shows its effect and the attacker's next move. Tasks are `outcome` checkpoints on the state, so several orders can pass, and a choice that makes a task impossible is a dead end the learner is told about. Good for containment, evidence handling and recovery. A run allows at most {choices} choices, and the validator refuses an incident whose shortest way to finish is longer.\n\nActions a solution or decoy sends:\n- `{\"type\": \"choose\", \"choice\": \"isolate-port\"}` takes a choice that is open in the current state.\n- `{\"type\": \"answer\", \"checkpoint\": \"id\", \"value\": \"text\"}` answers an `answer` checkpoint.\n- `{\"type\": \"conclude\", \"checkpoint\": \"id\", \"option\": \"option-id\", \"cited\": [\"evidence-id\"]}` answers a `conclusion` checkpoint.")
}

// CheckpointKinds implements engine.Engine.
func (Engine) CheckpointKinds() []string { return []string{"outcome"} }

func parse(sc engine.Obj) scenario {
	raw, _ := json.Marshal(sc)
	var s scenario
	_ = json.Unmarshal(raw, &s)
	return s
}

// ValidateScenario implements engine.Engine.
func (Engine) ValidateScenario(sc engine.Obj) engine.Errors {
	s := parse(sc)
	errs := engine.Errors{}
	values := map[string][]string{}
	seenVar := map[string]bool{}
	for i, v := range s.Variables {
		if seenVar[v.ID] {
			errs.Mismatch(engine.Path("variables", i, "id"), "duplicate_id", "Two variables share an id.", "a different id for every variable", fmt.Sprintf("%q used again", v.ID))
		}
		seenVar[v.ID] = true
		var ids []string
		for _, x := range v.Values {
			ids = append(ids, x.ID)
		}
		if len(ids) != len(uniq(ids)) {
			errs.Mismatch(engine.Path("variables", i, "values"), "duplicate_id", "Two values of one variable share an id.", "a different id for every value of the variable", strings.Join(ids, ", "))
		}
		if !slices.Contains(ids, v.Initial) {
			errs.Mismatch(engine.Path("variables", i, "initial"), "unknown_reference", "A variable starts at a value it does not have.", "one of its values: "+strings.Join(ids, ", "), fmt.Sprintf("%q", v.Initial))
		}
		values[v.ID] = ids
	}
	check := func(m map[string]string, at string) {
		for _, name := range sortedKeys(m) {
			vals, ok := values[name]
			switch {
			case !ok:
				errs.Mismatch(at, "unknown_reference", "A condition or effect names a variable that does not exist.", "the id of a variable: "+strings.Join(sortedKeys(values), ", "), fmt.Sprintf("%q", name))
			case !slices.Contains(vals, m[name]):
				errs.Mismatch(at, "unknown_reference", fmt.Sprintf("A condition or effect sets %s to something that is not one of its values.", name), "one of: "+strings.Join(vals, ", "), fmt.Sprintf("%q", m[name]))
			}
		}
	}
	var nodeIDs []string
	for _, n := range s.Nodes {
		nodeIDs = append(nodeIDs, n.ID)
	}
	if len(nodeIDs) != len(uniq(nodeIDs)) {
		errs.Mismatch("nodes", "duplicate_id", "Two nodes share an id.", "a different id for every node", strings.Join(nodeIDs, ", "))
	}
	if !slices.Contains(nodeIDs, s.Start) {
		errs.Mismatch("start", "unknown_reference", "The incident starts at a node that does not exist.", "the id of a node: "+strings.Join(nodeIDs, ", "), fmt.Sprintf("%q", s.Start))
	}
	for i, n := range s.Nodes {
		if n.Ending && len(n.Choices) > 0 {
			errs.Mismatch(engine.Path("nodes", i, "choices"), "ending_has_choices", "An ending is where the incident stops.", "no choices", fmt.Sprintf("%d choices", len(n.Choices)))
		}
		if !n.Ending && len(n.Choices) == 0 {
			errs.Mismatch(engine.Path("nodes", i, "choices"), "no_choices", "A node that is not an ending needs a way on.", "at least one choice (or mark the node as an ending)", "no choices")
		}
		seen := map[string]bool{}
		for j, c := range n.Choices {
			if seen[c.ID] {
				errs.Mismatch(engine.Path("nodes", i, "choices", j, "id"), "duplicate_id", "Two choices of one node share an id.", "a different id for every choice of the node", fmt.Sprintf("%q used again", c.ID))
			}
			seen[c.ID] = true
			if !slices.Contains(nodeIDs, c.Next) {
				errs.Mismatch(engine.Path("nodes", i, "choices", j, "next"), "unknown_reference", "A choice leads to a node that does not exist.", "the id of a node: "+strings.Join(nodeIDs, ", "), fmt.Sprintf("%q", c.Next))
			}
			check(c.Effects, engine.Path("nodes", i, "choices", j, "effects"))
			for k, all := range c.Requires {
				check(all, engine.Path("nodes", i, "choices", j, "requires", k))
			}
		}
	}
	for i, c := range s.Checkpoints {
		if c.Kind == "outcome" {
			check(c.When, engine.Path("checkpoints", i, "when"))
		}
	}
	if len(errs) > 0 {
		return errs
	}
	return graphErrors(s)
}

// graphErrors is what a walk of every reachable state finds wrong (D80): too many states, a node
// nothing reaches, a state with no way on, a state that cannot reach an ending, a task nothing
// passes.
func graphErrors(s scenario) engine.Errors {
	t := tableOf(s)
	if t.truncated {
		errs := engine.Errors{}
		errs.Mismatch("nodes", "too_large", "The incident has too many reachable states (a state is a node plus the values of the variables). Use fewer variables or values, or fewer ways to change them.", fmt.Sprintf("at most %d reachable states", MaxStates), "more than that")
		return errs
	}
	errs := engine.Errors{}
	reached := map[string]bool{}
	for _, key := range t.order {
		r := t.states[key]
		reached[r.node] = true
		n, idx := s.node(r.node)
		if !n.Ending && len(r.succ) == 0 {
			errs.Add(engine.Path("nodes", idx, "choices"), "dead_end", "In some states every choice of this node is unavailable, so the incident cannot go on. Add a choice that is always available there.")
		}
		if !r.ends {
			errs.Add(engine.Path("nodes", idx), "no_ending", "From some states of this node no choices lead to an ending: a cycle that never ends.")
		}
	}
	for i, n := range s.Nodes {
		if !reached[n.ID] {
			errs.Add(engine.Path("nodes", i), "unreachable_node", "No sequence of choices reaches this node.")
		}
	}
	start := t.states[t.start]
	for i, c := range s.Checkpoints {
		if c.Kind == "outcome" && !slices.Contains(start.reach, c.ID) {
			errs.Add(engine.Path("checkpoints", i), "unreachable_task", "No sequence of choices makes this task true, so nobody could finish the lab.")
		}
	}
	hasCheckpointError := false
	for k := range errs {
		if k == "checkpoints" || strings.HasPrefix(k, "checkpoints.") {
			hasCheckpointError = true
		}
	}
	if !start.complete && !hasCheckpointError {
		errs.Add("checkpoints", "tasks_conflict", "Each task can be passed, but no sequence of choices passes them all together.")
	}
	// A run allows maxHistory choices: a lab whose shortest way to finish is longer cannot be finished.
	if n := t.shortest(); n > maxHistory {
		errs.Mismatch("nodes", "too_long", "The shortest way to finish this incident is too long.", fmt.Sprintf("at most %d choices (the most a run allows)", maxHistory), fmt.Sprintf("%d choices", n))
	}
	return dedupe(errs)
}

// dedupe drops repeated messages: a node can be flagged once per state that shows the problem.
func dedupe(e engine.Errors) engine.Errors {
	for k, msgs := range e {
		var out []engine.Problem
		for _, m := range msgs {
			if !slices.Contains(out, m) {
				out = append(out, m)
			}
		}
		e[k] = out
	}
	return e
}

// InitialState implements engine.Engine.
func (Engine) InitialState(sc engine.Obj) engine.Obj {
	s := parse(sc)
	vars := engine.Obj{}
	for k, v := range s.initialVars() {
		vars[k] = v
	}
	return engine.Obj{"node": s.Start, "vars": vars, "history": engine.List{}}
}

func varsOf(state engine.Obj) map[string]string {
	out := map[string]string{}
	for k, v := range engine.Map(state, "vars") {
		out[k], _ = v.(string)
	}
	return out
}

// Apply implements engine.Engine.
func (Engine) Apply(sc, state, action engine.Obj) (engine.Result, error) {
	if engine.Str(action, "type") != "choose" {
		return engine.Result{}, engine.Reject("Unknown action. Use choose.")
	}
	s := parse(sc)
	n, _ := s.node(engine.Str(state, "node"))
	vars := varsOf(state)
	var chosen *choice
	for i := range n.Choices {
		if n.Choices[i].ID == engine.Str(action, "choice") {
			chosen = &n.Choices[i]
		}
	}
	if n.Ending || chosen == nil || !available(*chosen, vars) {
		return engine.Result{}, engine.Reject("That choice is not available now.")
	}
	history := engine.Items(state, "history")
	if len(history) >= maxHistory {
		return engine.Result{}, engine.Reject("This incident has gone on for too long. Start over.")
	}
	var changes []change
	for _, name := range sortedKeys(chosen.Effects) {
		if vars[name] != chosen.Effects[name] {
			changes = append(changes, change{name, vars[name], chosen.Effects[name]})
		}
	}
	changeList := engine.List{}
	for _, c := range changes {
		changeList = append(changeList, engine.Obj{"var": c.Var, "from": c.From, "to": c.To})
	}
	state["history"] = append(history, engine.Obj{"node": state["node"], "choice": chosen.ID, "changes": changeList})
	merged := maps2(vars, chosen.Effects)
	newVars := engine.Obj{}
	for k, v := range merged {
		newVars[k] = v
	}
	state["vars"], state["node"] = newVars, chosen.Next
	return engine.Result{State: state, Output: engine.Obj{"consequence": chosen.Consequence, "attacker": chosen.Attacker, "changes": labelled(s, changes)}}, nil
}

type change struct{ Var, From, To string }

func labelled(s scenario, changes []change) engine.List {
	out := engine.List{}
	for _, c := range changes {
		v := s.variable(c.Var)
		out = append(out, engine.Obj{"label": v.Label, "from": v.valueLabel(c.From), "to": v.valueLabel(c.To)})
	}
	return out
}

func changesOf(entry engine.Obj) []change {
	var out []change
	for _, c := range engine.Items(entry, "changes") {
		m := engine.AsMap(c)
		out = append(out, change{engine.Str(m, "var"), engine.Str(m, "from"), engine.Str(m, "to")})
	}
	return out
}

// CheckpointPassed implements engine.Engine.
func (Engine) CheckpointPassed(sc, state, cp engine.Obj) bool {
	s := parse(sc)
	n, _ := s.node(engine.Str(state, "node"))
	raw, _ := json.Marshal(cp)
	var c checkpoint
	_ = json.Unmarshal(raw, &c)
	return holds(c, n.Ending, varsOf(state))
}

// CitableIDs are the facts a conclusion can cite, `variable:value`.
func (Engine) CitableIDs(sc engine.Obj) []string {
	var ids []string
	for _, v := range parse(sc).Variables {
		for _, x := range v.Values {
			ids = append(ids, v.ID+":"+x.ID)
		}
	}
	return ids
}

// Citable is the current facts.
func (Engine) Citable(sc, state engine.Obj) []engine.Citable {
	vars := varsOf(state)
	var out []engine.Citable
	for _, v := range parse(sc).Variables {
		out = append(out, engine.Citable{ID: v.ID + ":" + vars[v.ID], Label: v.Label + ": " + v.valueLabel(vars[v.ID])})
	}
	return out
}

// PublicScenario is only the variables: where the incident goes next stays in the nodes until the
// learner gets there.
func (Engine) PublicScenario(sc engine.Obj) engine.Obj {
	out := engine.List{}
	for _, v := range engine.Items(sc, "variables") {
		m := engine.AsMap(v)
		out = append(out, engine.Obj{"id": m["id"], "label": m["label"], "values": m["values"]})
	}
	return engine.Obj{"variables": out}
}

// View implements engine.Engine.
func (Engine) View(sc, state engine.Obj) engine.Obj {
	s := parse(sc)
	n, _ := s.node(engine.Str(state, "node"))
	vars := varsOf(state)
	timeline := engine.List{}
	var last *choice
	for _, e := range engine.Items(state, "history") {
		entry := engine.AsMap(e)
		c := s.choice(engine.Str(entry, "node"), engine.Str(entry, "choice"))
		timeline = append(timeline, engine.Obj{"decision": c.Label, "consequence": c.Consequence, "attacker": c.Attacker, "changes": labelled(s, changesOf(entry))})
		cc := c
		last = &cc
	}
	t := tableOf(s)
	var r *row
	if !t.truncated {
		r = t.states[stateKey(n.ID, vars)]
	}
	situation := n.Event
	if !n.Ending && last != nil {
		situation = last.Attacker
	}
	varViews := engine.List{}
	for _, v := range s.Variables {
		varViews = append(varViews, engine.Obj{"id": v.ID, "label": v.Label, "value": vars[v.ID], "value_label": v.valueLabel(vars[v.ID])})
	}
	choices := engine.List{}
	if !n.Ending {
		for _, c := range n.Choices {
			choices = append(choices, engine.Obj{"id": c.ID, "label": c.Label, "available": available(c, vars)})
		}
	}
	var deadEnd any
	if r != nil && !r.complete {
		unreachable := engine.List{}
		for _, o := range s.outcomes() {
			if !slices.Contains(r.reach, o.ID) {
				unreachable = append(unreachable, o.ID)
			}
		}
		deadEnd = engine.Obj{"unreachable": unreachable}
	}
	return engine.Obj{"situation": situation, "ended": n.Ending, "vars": varViews, "choices": choices, "timeline": timeline, "dead_end": deadEnd}
}

// Debrief is the path the learner took, with the alternatives at each step and their trade-offs.
func (Engine) Debrief(sc, state engine.Obj) engine.Obj {
	s := parse(sc)
	t := tableOf(s)
	vars := s.initialVars()
	path := engine.List{}
	for _, e := range engine.Items(state, "history") {
		entry := engine.AsMap(e)
		n, _ := s.node(engine.Str(entry, "node"))
		alternatives := engine.List{}
		for _, c := range n.Choices {
			if c.ID == engine.Str(entry, "choice") || !available(c, vars) {
				continue
			}
			after := t.states[stateKey(c.Next, maps2(vars, c.Effects))]
			alternatives = append(alternatives, engine.Obj{"label": c.Label, "tradeoff": c.Tradeoff, "keeps_open": after != nil && after.complete})
		}
		chosen := s.choice(engine.Str(entry, "node"), engine.Str(entry, "choice"))
		path = append(path, engine.Obj{"decision": chosen.Label, "tradeoff": chosen.Tradeoff, "alternatives": alternatives})
		vars = maps2(vars, chosen.Effects)
	}
	final := engine.List{}
	cur := varsOf(state)
	for _, v := range s.Variables {
		final = append(final, engine.Obj{"label": v.Label, "value": v.valueLabel(cur[v.ID])})
	}
	return engine.Obj{"path": path, "final": final}
}

func uniq(in []string) []string {
	var out []string
	for _, s := range in {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
