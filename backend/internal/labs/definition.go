package labs

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"sort"
	"strings"
	"sync"

	"cybercompass/contracts"
	"cybercompass/internal/labs/engine"
	"cybercompass/internal/platform/jsonschema"
)

// The one validator of a lab definition (D76): metadata is the content file's schema; this checks
// the scenario against the engine's JSON Schema, then the engine's own reference checks, then the
// shape of the solutions, then (when asked) replays every solution and decoy through the engine
// (D78). Messages are keyed by path in the definition (`scenario.checkpoints.0.path`) and name
// places, never the values an answer holds.

// Limits on the reference solutions.
const (
	MaxListed  = 5   // solutions, and decoys, per lab
	MaxActions = 200 // actions in one solution
)

// Solution is the actions of a learner who completes the lab (or, for a decoy, who tries a tempting
// wrong path).
type Solution struct {
	Name    string
	Actions []engine.Obj
}

// Definition is a lab as the validator reads it: decoded JSON.
type Definition struct {
	Engine    string
	Scenario  engine.Obj
	Solutions []Solution
	Decoys    []Solution
}

// Report is what a check found: errors block publishing, warnings do not.
type Report struct{ Errors, Warnings engine.Errors }

// OK says whether there are no errors.
func (r Report) OK() bool { return len(r.Errors) == 0 }

// Messages lists the errors as "path: message", sorted, for logs and the CLI.
func (r Report) Messages() []string {
	var out []string
	for path, msgs := range r.Errors {
		for _, m := range msgs {
			out = append(out, path+": "+m)
		}
	}
	sort.Strings(out)
	return out
}

// Validator checks lab definitions.
type Validator struct {
	provider *Provider
	schemas  *jsonschema.Set
}

// NewValidator builds a validator over the shipped contracts.
func NewValidator(p *Provider) *Validator {
	return &Validator{provider: p, schemas: jsonschema.NewSet(withConclusion{contracts.FS})}
}

// withConclusion is the contracts tree where every engine's schema has the core `conclusion`
// checkpoint added to its checkpoint kinds (D80): the conclusion belongs to the core, not to an
// engine, so its one definition (labs/core/conclusion.json) is added to each. Whether an engine can
// be cited is the validator's check (Engine.CitableIDs).
type withConclusion struct{ fs.FS }

var conclusionMu sync.Mutex

func (w withConclusion) Open(name string) (fs.File, error) { return w.FS.Open(name) }

// ReadFile makes the jsonschema loader see the combined schema.
func (w withConclusion) ReadFile(name string) ([]byte, error) {
	raw, err := fs.ReadFile(w.FS, name)
	if err != nil || !strings.HasPrefix(name, "labs/") || strings.Count(name, "/") != 1 || !strings.HasSuffix(name, ".json") {
		return raw, err
	}
	conclusionMu.Lock()
	defer conclusionMu.Unlock()
	core, err := fs.ReadFile(w.FS, "labs/core/conclusion.json")
	if err != nil {
		return nil, err
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		return nil, err
	}
	defs, _ := schema["$defs"].(map[string]any)
	if defs == nil {
		defs = map[string]any{}
		schema["$defs"] = defs
	}
	var conclusion any
	if err := json.Unmarshal(core, &conclusion); err != nil {
		return nil, err
	}
	defs["conclusion"] = conclusion
	if props, ok := schema["properties"].(map[string]any); ok {
		if cps, ok := props["checkpoints"].(map[string]any); ok {
			if items, ok := cps["items"].(map[string]any); ok {
				items["oneOf"] = append(items["oneOf"].([]any), map[string]any{"$ref": "#/$defs/conclusion"})
			}
		}
	}
	return json.Marshal(schema)
}

// Check validates a definition; with replay it also runs every solution and decoy.
func (v *Validator) Check(def Definition, replay bool) Report {
	errs, warns := engine.Errors{}, engine.Errors{}
	e, known := v.provider.Engine(def.Engine)
	switch {
	case !known:
		errs.Add("engine", "Choose one of: "+strings.Join(v.provider.Keys(), ", ")+".")
	case def.Scenario == nil:
		errs.Add("scenario", "The scenario is an object.")
	default:
		v.scenario(e, def.Scenario, errs)
	}
	solutionShape(def, errs)
	if len(errs) == 0 && replay {
		v.replay(def, errs, warns)
	}
	return Report{Errors: errs, Warnings: warns}
}

func (v *Validator) scenario(e engine.Engine, sc engine.Obj, errs engine.Errors) {
	issues, err := v.schemas.Validate("labs/"+e.Key()+".json", sc)
	if err != nil {
		errs.Add("scenario", "The scenario schema could not be read: "+err.Error())
		return
	}
	for _, is := range issues {
		path := "scenario"
		if is.Path != "" {
			path += "." + is.Path
		}
		errs.Add(path, is.Message)
	}
	if len(issues) > 0 {
		return
	}
	seen := map[string]bool{}
	for i, c := range engine.Items(sc, "checkpoints") {
		cp := engine.AsMap(c)
		kind, id := engine.Str(cp, "kind"), engine.Str(cp, "id")
		if kind != "answer" && kind != "conclusion" && !slices.Contains(e.CheckpointKinds(), kind) {
			errs.Add(engine.Path("scenario.checkpoints", i, "kind"), "This engine has no checkpoint of this kind.")
		}
		if seen[id] {
			errs.Add(engine.Path("scenario.checkpoints", i, "id"), "Another checkpoint has this id.")
		}
		seen[id] = true
		if kind == "conclusion" {
			for field, message := range conclusion(e, sc, cp) {
				errs.Add(engine.Path("scenario.checkpoints", i, field), message)
			}
		}
	}
	for path, msgs := range e.ValidateScenario(sc) {
		for _, m := range msgs {
			errs.Add("scenario."+path, m)
		}
	}
}

// conclusion checks the references of a `conclusion` checkpoint (D80): the answer is one of the
// options, and what it cites is evidence this engine offers. Messages by field.
func conclusion(e engine.Engine, sc, cp engine.Obj) map[string]string {
	out := map[string]string{}
	var ids []string
	for _, o := range engine.Items(cp, "options") {
		ids = append(ids, engine.Str(engine.AsMap(o), "id"))
	}
	if len(ids) != len(compact(ids)) {
		out["options"] = "Two options have the same id."
	}
	if !slices.Contains(ids, engine.Str(cp, "answer")) {
		out["answer"] = "The answer must be the id of one of the options."
	}
	citable := e.CitableIDs(sc)
	evidence := engine.Strings(cp, "evidence")
	if len(citable) == 0 {
		out["kind"] = "This lab has nothing to cite, so it cannot have a conclusion."
	} else if slices.ContainsFunc(evidence, func(x string) bool { return !slices.Contains(citable, x) }) {
		out["evidence"] = "Every item of evidence must be one this lab offers to cite."
	}
	minCited := 1
	if v, ok := cp["min_cited"]; ok {
		minCited = engine.AsInt(v)
	}
	if minCited > len(compact(evidence)) {
		out["min_cited"] = "More than the evidence listed."
	}
	if v, ok := cp["max_cited"]; ok && engine.AsInt(v) < minCited {
		out["max_cited"] = "Less than the least a learner must cite."
	}
	return out
}

func compact(in []string) []string {
	var out []string
	for _, s := range in {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func solutionShape(def Definition, errs engine.Errors) {
	for kind, list := range map[string][]Solution{"solutions": def.Solutions, "decoys": def.Decoys} {
		if len(list) > MaxListed {
			errs.Add("solutions."+kind, fmt.Sprintf("Use a list of at most %d entries.", MaxListed))
			continue
		}
		for i, s := range list {
			at := engine.Path("solutions", kind, i)
			if strings.TrimSpace(s.Name) == "" || len([]rune(s.Name)) > 100 {
				errs.Add(at+".name", "Give it a name of up to 100 characters.")
			}
			if len(s.Actions) == 0 || len(s.Actions) > MaxActions {
				errs.Add(at+".actions", fmt.Sprintf("Use a list of 1 to %d actions.", MaxActions))
			}
		}
	}
}

// replay proves a lab works (D78): every reference solution is replayed from the initial state and
// must complete every checkpoint; a decoy must never complete the lab. Completion counts at the
// first moment every checkpoint passes, which is how a learner's attempt is stamped.
func (v *Validator) replay(def Definition, errs, warns engine.Errors) {
	l := Lab{Engine: def.Engine, Scenario: def.Scenario}
	if len(def.Solutions) == 0 {
		errs.Add("solutions.solutions", "Add at least one reference solution: the actions of a learner who completes the lab.")
	}
	for _, kind := range []string{"solutions", "decoys"} {
		list := def.Solutions
		if kind == "decoys" {
			list = def.Decoys
		}
		for i, s := range list {
			run := v.run(l, s.Actions)
			at := engine.Path("solutions", kind, i)
			switch {
			case run.refused != "":
				errs.Add(at, fmt.Sprintf("Action %d was refused: %s", run.step, run.refused))
			case kind == "solutions" && !run.completed:
				errs.Add(at, "This solution does not complete the lab. Not passed at the end: "+strings.Join(run.missing, ", ")+".")
			case kind == "decoys" && run.completed:
				errs.Add(at, "This decoy completes the lab, so it is not a wrong path. Change the decoy or the checkpoints.")
			}
		}
	}
	if start, _ := v.provider.Progress(l, v.provider.Start(l)); len(start) > 0 {
		warns.Add("scenario.checkpoints", "Already passed before the learner does anything: "+strings.Join(start, ", ")+".")
	}
}

type runResult struct {
	completed bool
	missing   []string
	refused   string
	step      int
}

func (v *Validator) run(l Lab, actions []engine.Obj) runResult {
	var ids []string
	for _, c := range engine.Items(l.Scenario, "checkpoints") {
		ids = append(ids, engine.Str(engine.AsMap(c), "id"))
	}
	state := v.provider.Start(l)
	var res runResult
	var passed []string
	for n, a := range actions {
		step, err := v.provider.Step(l, state, a)
		if err != nil {
			res.refused, res.step = err.Error(), n+1
			return res
		}
		state, passed = step.State, step.Passed
		res.completed = res.completed || step.Complete
	}
	for _, id := range ids {
		if !slices.Contains(passed, id) {
			res.missing = append(res.missing, id)
		}
	}
	return res
}
