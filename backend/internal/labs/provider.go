// Package labs runs practical labs (ARCHITECTURE §7, D28, D73 to D81): the engines that simulate
// them live under engines/, this package is what is common to all of them. A lab is an engine key,
// a scenario the engine runs and its reference solutions; a run is a state advanced by one action
// at a time, with no persistence and no events, so a learner's attempt, an admin's preview and the
// replay of the reference solutions (definition.go) can never behave differently from each other.
package labs

import (
	"slices"
	"strings"

	"cybercompass/internal/labs/engine"
	"cybercompass/internal/labs/engines"
)

// MaxCited is the most items one conclusion may cite when the lab sets no `max_cited`.
const MaxCited = 6

// Lab is what a run needs of a lab.
type Lab struct {
	Engine   string
	Scenario engine.Obj
}

// Provider runs labs on the in-memory engines (D28). The state of a run is an envelope:
// {engine: the engine's state, answers: {checkpoint id: true}, tries: {checkpoint id: n}, solved:
// {checkpoint id: how}}. Answer and conclusion checkpoints work the same for every engine, and their
// answers never leave the server. `solved` is the action that last passed a task, for the review.
type Provider struct{ engines map[string]engine.Engine }

// NewProvider builds a provider over the given engines (engines.All() in the app).
func NewProvider(es ...engine.Engine) *Provider {
	p := &Provider{engines: map[string]engine.Engine{}}
	for _, e := range es {
		p.engines[e.Key()] = e
	}
	return p
}

// Default is the provider over every shipped engine.
func Default() *Provider { return NewProvider(engines.All()...) }

// Keys lists the engine keys, sorted.
func (p *Provider) Keys() []string {
	keys := make([]string, 0, len(p.engines))
	for k := range p.engines {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// Engine returns an engine by key.
func (p *Provider) Engine(key string) (engine.Engine, bool) { e, ok := p.engines[key]; return e, ok }

// Start is the state of a run that has not begun.
func (p *Provider) Start(l Lab) engine.Obj {
	e, ok := p.engines[l.Engine]
	if !ok {
		return engine.Obj{"engine": engine.Obj{}, "answers": engine.Obj{}, "tries": engine.Obj{}}
	}
	return engine.Obj{"engine": e.InitialState(l.Scenario), "answers": engine.Obj{}, "tries": engine.Obj{}}
}

// Step applies one action to a copy of the state. A malformed action, or a state that grew past
// its cap, is a *engine.Rejected.
func (p *Provider) Step(l Lab, state, action engine.Obj) (Step, error) {
	if _, ok := p.engines[l.Engine]; !ok {
		return Step{}, engine.Reject("This lab uses an engine that is not available.")
	}
	before, _ := p.Progress(l, state)
	state = engine.Clone(state)
	var res engine.Result
	var err error
	switch engine.Str(action, "type") {
	case "answer":
		res, err = answer(l, state, action)
	case "conclude":
		res, err = p.conclude(l, state, action)
	default:
		var r engine.Result
		r, err = p.engines[l.Engine].Apply(l.Scenario, engine.Map(state, "engine"), action)
		if err == nil {
			state["engine"] = r.State
			res = engine.Result{State: state, Output: r.Output}
		}
	}
	if err != nil {
		return Step{}, err
	}
	passed, complete := p.Progress(l, res.State)
	recordSolved(l, res.State, action, before, passed)
	if engine.Size(res.State) > engine.MaxStateBytes {
		return Step{}, engine.Reject("This lab has stored as much as it can. Reset it to start over.")
	}
	// The output is the caller's to change: never a part of the scenario.
	return Step{State: res.State, Output: engine.Clone(res.Output), Passed: passed, Complete: complete}, nil
}

// Step is the result of one action.
type Step struct {
	State    engine.Obj
	Output   engine.Obj
	Passed   []string // ids of the checkpoints passed
	Complete bool
}

// Progress says which checkpoints a state has passed and whether the lab is complete: every required
// one is passed. An optional task never holds completion back (D118).
func (p *Provider) Progress(l Lab, state engine.Obj) (passed []string, complete bool) {
	e, ok := p.engines[l.Engine]
	if !ok {
		return nil, false
	}
	answers := engine.Map(state, "answers")
	complete = true
	for _, c := range engine.Items(l.Scenario, "checkpoints") {
		cp := engine.AsMap(c)
		id, kind := engine.Str(cp, "id"), engine.Str(cp, "kind")
		ok := false
		if kind == "answer" || kind == "conclusion" {
			ok, _ = answers[id].(bool)
		} else {
			ok = e.CheckpointPassed(l.Scenario, engine.Map(state, "engine"), cp)
		}
		if ok {
			passed = append(passed, id)
		} else if !isOptional(cp) {
			complete = false
		}
	}
	return passed, complete
}

// Debrief is what a learner may read once the lab is complete: the engine's reasoning and the
// conclusions' explanations; nil when there is none. The caller checks completion (D80).
func (p *Provider) Debrief(l Lab, state engine.Obj) engine.Obj {
	e, ok := p.engines[l.Engine]
	if !ok {
		return nil
	}
	own := e.Debrief(l.Scenario, engine.Map(state, "engine"))
	tries, answers := engine.Map(state, "tries"), engine.Map(state, "answers")
	conclusions := engine.List{}
	for _, c := range engine.Items(l.Scenario, "checkpoints") {
		cp := engine.AsMap(c)
		if right, _ := answers[engine.Str(cp, "id")].(bool); right && engine.Str(cp, "kind") == "conclusion" { // an optional one still open keeps its answer
			conclusions = append(conclusions, engine.Obj{"checkpoint": cp["id"], "title": cp["title"], "explanation": cp["explanation"], "tries": tries[engine.Str(cp, "id")]})
		}
	}
	if own == nil {
		own = engine.Obj{}
	}
	own["conclusions"] = conclusions
	own["review"] = review(l, state, passedOf(p, l, state))
	return own
}

func passedOf(p *Provider, l Lab, state engine.Obj) []string {
	passed, _ := p.Progress(l, state)
	return passed
}

// normalize compares typed answers like blanks in an exercise (ARCHITECTURE §6.4): lowercased,
// trimmed, every run of whitespace one space.
func normalize(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

func answer(l Lab, state, action engine.Obj) (engine.Result, error) {
	var cp engine.Obj
	for _, c := range engine.Items(l.Scenario, "checkpoints") {
		if m := engine.AsMap(c); engine.Str(m, "kind") == "answer" && engine.Str(m, "id") == engine.Str(action, "checkpoint") {
			cp = m
		}
	}
	if cp == nil {
		return engine.Result{}, engine.Reject("There is no question with that id in this lab.")
	}
	value, ok := action["value"].(string)
	if !ok || strings.TrimSpace(value) == "" || len([]rune(value)) > engine.MaxAnswerLength {
		return engine.Result{}, engine.Reject("Answer with text of at most %d characters.", engine.MaxAnswerLength)
	}
	correct := false
	for _, a := range engine.Strings(cp, "answers") {
		correct = correct || normalize(a) == normalize(value)
	}
	if correct {
		engine.Map(state, "answers")[engine.Str(cp, "id")] = true
	}
	return engine.Result{State: state, Output: engine.Obj{"checkpoint": cp["id"], "correct": correct}}, nil
}

// conclude takes a verdict with the evidence that backs it (D80). Right when the option is the
// answer, at least `min_cited` of the cited items are among the checkpoint's evidence, no more than
// `max_cited` are cited, and every cited item is one the learner can cite now. The reply says only
// right or not yet, never which half was wrong.
func (p *Provider) conclude(l Lab, state, action engine.Obj) (engine.Result, error) {
	var cp engine.Obj
	for _, c := range engine.Items(l.Scenario, "checkpoints") {
		if m := engine.AsMap(c); engine.Str(m, "kind") == "conclusion" && engine.Str(m, "id") == engine.Str(action, "checkpoint") {
			cp = m
		}
	}
	if cp == nil {
		return engine.Result{}, engine.Reject("There is no conclusion with that id in this lab.")
	}
	option, optOK := action["option"].(string)
	citedRaw, listOK := action["cited"].(engine.List)
	var optionIDs []string
	for _, o := range engine.Items(cp, "options") {
		optionIDs = append(optionIDs, engine.Str(engine.AsMap(o), "id"))
	}
	var cited []string
	allStrings := true
	for _, c := range citedRaw {
		s, ok := c.(string)
		allStrings = allStrings && ok
		if ok && !slices.Contains(cited, s) {
			cited = append(cited, s)
		}
	}
	maxCited, minCited := MaxCited, 1 // the lab's own max_cited and min_cited (schema: up to 30) replace the defaults
	if v, ok := cp["max_cited"]; ok {
		maxCited = engine.AsInt(v)
	}
	if v, ok := cp["min_cited"]; ok {
		minCited = engine.AsInt(v)
	}
	if !optOK || !slices.Contains(optionIDs, option) || !listOK || len(citedRaw) > maxCited || !allStrings {
		return engine.Result{}, engine.Reject("Choose one of the options and cite at most %d items.", maxCited)
	}
	id := engine.Str(cp, "id")
	answers, tries := engine.Map(state, "answers"), engine.Map(state, "tries")
	// Every submission counts, right or wrong, until it is right; the debrief says how many it took.
	if done, _ := answers[id].(bool); !done {
		tries[id] = float64(engine.AsInt(tries[id]) + 1)
	}
	var available []string
	for _, c := range p.engines[l.Engine].Citable(l.Scenario, engine.Map(state, "engine")) {
		available = append(available, c.ID)
	}
	evidence := engine.Strings(cp, "evidence")
	backed := 0
	for _, c := range cited {
		if slices.Contains(evidence, c) {
			backed++
		}
	}
	correct := option == engine.Str(cp, "answer") && len(cited) <= maxCited && backed >= minCited
	for _, c := range cited {
		correct = correct && slices.Contains(available, c)
	}
	if correct {
		answers[id] = true
	}
	return engine.Result{State: state, Output: engine.Obj{"checkpoint": id, "correct": correct}}, nil
}
