package labs

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"cybercompass/contracts"
	"cybercompass/internal/labs/engine"
	"cybercompass/internal/platform/httpx"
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

// Report is what a check found, by path in the definition: errors block publishing, warnings do not.
// Every entry has a stable code and an English message that says what was expected and what was
// found where that is knowable, so it can be pasted back to the chatbot that wrote the lab.
type Report struct{ Errors, Warnings engine.Errors }

// OK says whether there are no errors.
func (r Report) OK() bool { return len(r.Errors) == 0 }

// Messages lists the errors as "path: message", sorted, for logs and the CLI.
func (r Report) Messages() []string {
	var out []string
	for path, list := range r.Errors {
		for _, p := range list {
			out = append(out, path+": "+p.Message)
		}
	}
	sort.Strings(out)
	return out
}

// Issues lists the errors as API issues, sorted by path then code; `expected` and `found` ride in params.
func (r Report) Issues() []httpx.Issue { return issues(r.Errors) }

// WarningIssues lists the warnings the same way.
func (r Report) WarningIssues() []httpx.Issue { return issues(r.Warnings) }

func issues(e engine.Errors) []httpx.Issue {
	paths := make([]string, 0, len(e))
	for p := range e {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	out := []httpx.Issue{}
	for _, p := range paths {
		for _, pr := range e[p] {
			is := httpx.Issue{Path: p, Code: pr.Code, Message: pr.Message}
			if pr.Expected != "" || pr.Found != "" {
				is.Params = map[string]any{}
				if pr.Expected != "" {
					is.Params["expected"] = pr.Expected
				}
				if pr.Found != "" {
					is.Params["found"] = pr.Found
				}
			}
			out = append(out, is)
		}
	}
	return out
}

// Validator checks lab definitions.
type Validator struct {
	provider *Provider
	schemas  *jsonschema.Set
}

// NewValidator builds a validator over the shipped contracts.
func NewValidator(p *Provider) *Validator {
	return &Validator{provider: p, schemas: jsonschema.NewSet(withConclusion{FS: contracts.FS})}
}

// withConclusion is the contracts tree where every engine's schema has the core parts added: the
// `conclusion` checkpoint (D80, labs/core/conclusion.json) and the task map's fields (D118,
// labs/core/plan.json: `phases`, and `phase`, `type`, `optional`, `after` and `why` on every kind of
// checkpoint). They belong to the core, not to an engine, so each has one definition. Whether an
// engine can be cited is the validator's check (Engine.CitableIDs). The authoring guide describes
// the map's fields once, so it reads the schemas without them (noPlan).
type withConclusion struct {
	fs.FS
	noPlan bool
}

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
	if !w.noPlan {
		if err := addPlan(w.FS, schema); err != nil {
			return nil, err
		}
	}
	return json.Marshal(schema)
}

// addPlan adds the task map's optional fields to a combined engine schema.
func addPlan(fsys fs.FS, schema map[string]any) error {
	raw, err := fs.ReadFile(fsys, "labs/core/plan.json")
	if err != nil {
		return err
	}
	var plan struct {
		Phases any            `json:"phases"`
		Task   map[string]any `json:"task"`
	}
	if err := json.Unmarshal(raw, &plan); err != nil {
		return err
	}
	props := engine.Map(schema, "properties")
	props["phases"] = plan.Phases
	defs := engine.Map(schema, "$defs")
	for _, kind := range engine.Items(engine.Map(engine.Map(props, "checkpoints"), "items"), "oneOf") {
		form := engine.AsMap(kind)
		if ref := engine.Str(form, "$ref"); ref != "" {
			form = engine.Map(defs, strings.TrimPrefix(ref, "#/$defs/"))
		}
		for field, def := range plan.Task {
			engine.Map(form, "properties")[field] = def
		}
	}
	return nil
}

// Check validates a definition; with replay it also runs every solution and decoy.
func (v *Validator) Check(def Definition, replay bool) Report {
	errs, warns := engine.Errors{}, engine.Errors{}
	e, known := v.provider.Engine(def.Engine)
	switch {
	case !known:
		errs.Mismatch("engine", "unknown_engine", "This lab names an engine this build does not have.", "one of: "+strings.Join(v.provider.Keys(), ", "), fmt.Sprintf("%q", def.Engine))
	case def.Scenario == nil:
		errs.Mismatch("scenario", "required", "The lab has no scenario.", "an object with the engine's fields and a list of checkpoints", "nothing")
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
		errs.Add("scenario", "schema_unreadable", "The scenario schema could not be read: "+err.Error())
		return
	}
	addSchemaIssues(errs, sc, "scenario", issues)
	if len(issues) > 0 {
		return
	}
	seen := map[string]bool{}
	for i, c := range engine.Items(sc, "checkpoints") {
		cp := engine.AsMap(c)
		kind, id := engine.Str(cp, "kind"), engine.Str(cp, "id")
		if kind != "answer" && kind != "conclusion" && !slices.Contains(e.CheckpointKinds(), kind) {
			errs.Mismatch(engine.Path("scenario.checkpoints", i, "kind"), "unknown_checkpoint_kind", "This engine has no checkpoint of this kind.",
				"one of: answer, conclusion, "+strings.Join(e.CheckpointKinds(), ", "), fmt.Sprintf("%q", kind))
		}
		if seen[id] {
			errs.Mismatch(engine.Path("scenario.checkpoints", i, "id"), "duplicate_id", "Two checkpoints share an id.", "a different id for every checkpoint", fmt.Sprintf("%q used again", id))
		}
		seen[id] = true
		if kind == "conclusion" {
			for field, problems := range conclusion(e, sc, cp) {
				errs[engine.Path("scenario.checkpoints", i, field)] = append(errs[engine.Path("scenario.checkpoints", i, field)], problems...)
			}
		}
	}
	planProblems(sc, errs)
	pictureIcons(sc, errs)
	for path, problems := range e.ValidateScenario(sc) {
		errs["scenario."+path] = append(errs["scenario."+path], problems...)
	}
}

// iconNames are the ids of the icon registry (D96).
var iconNames = sync.OnceValue(func() map[string]bool {
	out := map[string]bool{}
	raw, err := fs.ReadFile(contracts.FS, "icons/registry.json")
	var registry struct {
		Icons []struct {
			ID string `json:"id"`
		} `json:"icons"`
	}
	if err == nil && json.Unmarshal(raw, &registry) == nil {
		for _, icon := range registry.Icons {
			out[icon.ID] = true
		}
	}
	return out
})

func pictureIcons(sc engine.Obj, errs engine.Errors) {
	for i, n := range engine.Items(engine.Map(sc, "picture"), "nodes") {
		if icon := engine.Str(engine.AsMap(n), "icon"); !iconNames()[icon] {
			errs.Mismatch(engine.Path("scenario.picture.nodes", i, "icon"), "unknown_icon", "The icon registry has no such icon.", "an icon id, such as server, laptop, router, dns, globe, database or cloud", fmt.Sprintf("%q", icon))
		}
	}
}

// conclusion checks the references of a `conclusion` checkpoint (D80): the answer is one of the
// options, and what it cites is evidence this engine offers. Problems by field.
func conclusion(e engine.Engine, sc, cp engine.Obj) engine.Errors {
	out := engine.Errors{}
	var ids []string
	for _, o := range engine.Items(cp, "options") {
		ids = append(ids, engine.Str(engine.AsMap(o), "id"))
	}
	if len(ids) != len(compact(ids)) {
		out.Mismatch("options", "duplicate_id", "Two options share an id.", "a different id for every option", strings.Join(ids, ", "))
	}
	if !slices.Contains(ids, engine.Str(cp, "answer")) {
		out.Mismatch("answer", "unknown_reference", "The answer is not one of the options.", "the id of one of the options: "+strings.Join(ids, ", "), fmt.Sprintf("%q", engine.Str(cp, "answer")))
	}
	citable := e.CitableIDs(sc)
	evidence := engine.Strings(cp, "evidence")
	if len(citable) == 0 {
		out.Add("kind", "nothing_to_cite", "This lab has nothing a learner can cite, so it cannot have a conclusion checkpoint. Use an engine that offers evidence, or an `answer` checkpoint.")
	} else if bad := slices.DeleteFunc(slices.Clone(evidence), func(x string) bool { return slices.Contains(citable, x) }); len(bad) > 0 {
		out.Mismatch("evidence", "unknown_reference", "The evidence lists items this lab does not offer to cite.", "ids from: "+strings.Join(citable, ", "), strings.Join(bad, ", "))
	}
	minCited := 1
	if v, ok := cp["min_cited"]; ok {
		minCited = engine.AsInt(v)
	}
	if minCited > len(compact(evidence)) {
		out.Mismatch("min_cited", "min_cited_too_high", "A learner must cite more items than the evidence lists.", fmt.Sprintf("at most %d (the evidence listed)", len(compact(evidence))), fmt.Sprint(minCited))
	}
	if v, ok := cp["max_cited"]; ok && engine.AsInt(v) < minCited {
		out.Mismatch("max_cited", "max_cited_too_low", "A learner may cite fewer items than the least they must cite.", fmt.Sprintf("at least %d (min_cited)", minCited), fmt.Sprint(engine.AsInt(v)))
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
			errs.Mismatch("solutions."+kind, "max_items", "Too many entries in this list.", fmt.Sprintf("at most %d", MaxListed), fmt.Sprint(len(list)))
			continue
		}
		for i, s := range list {
			at := engine.Path("solutions", kind, i)
			if strings.TrimSpace(s.Name) == "" || len([]rune(s.Name)) > 100 {
				errs.Mismatch(at+".name", "name", "Every solution and decoy needs a name.", "a name of 1 to 100 characters", fmt.Sprintf("%d characters", len([]rune(strings.TrimSpace(s.Name)))))
			}
			if len(s.Actions) == 0 || len(s.Actions) > MaxActions {
				errs.Mismatch(at+".actions", "actions", "A solution or decoy is a list of the learner's actions.", fmt.Sprintf("1 to %d actions", MaxActions), fmt.Sprintf("%d actions", len(s.Actions)))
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
		errs.Mismatch("solutions.solutions", "no_solution", "A lab needs a reference solution: the actions of a learner who completes it.", "at least one solution", "none")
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
				errs.Mismatch(at+".actions."+fmt.Sprint(run.step-1), "action_refused", fmt.Sprintf("The engine refused action %d of this %s.", run.step, strings.TrimSuffix(kind, "s")), "an action the engine accepts", fmt.Sprintf("refused: %s", run.refused))
			case kind == "solutions" && !run.completed:
				errs.Mismatch(at, "solution_incomplete", "This solution does not complete the lab.", "every checkpoint passed at the end", "not passed: "+strings.Join(run.missing, ", "))
			case kind == "decoys" && run.completed:
				errs.Mismatch(at, "decoy_completes", "This decoy completes the lab, so it is not a wrong path. Change the decoy or the checkpoints.", "at least one checkpoint left unpassed", "every checkpoint passed")
			}
		}
	}
	if start, _ := v.provider.Progress(l, v.provider.Start(l)); len(start) > 0 {
		warns.Mismatch("scenario.checkpoints", "already_passed", "Some checkpoints are true before the learner does anything.", "checkpoints that start unpassed", strings.Join(start, ", ")+" already passed")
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

// addSchemaIssues adds the issues of a JSON Schema check under prefix. Alternatives that each name
// one allowed value at the same path (a checkpoint's kind is one of several forms) become one issue
// that lists them all.
func addSchemaIssues(errs engine.Errors, root engine.Obj, prefix string, issues []httpx.Issue) {
	merged := map[string]int{} // path -> index in out of its enum issue
	var out []httpx.Issue
	for _, is := range issues {
		if is.Code == "enum" {
			if i, ok := merged[is.Path]; ok {
				have, _ := out[i].Params["values"].([]any)
				more, _ := is.Params["values"].([]any)
				for _, v := range more {
					if !slices.Contains(have, v) {
						have = append(have, v)
					}
				}
				parts := make([]string, len(have))
				for j, v := range have {
					parts[j] = fmt.Sprint(v)
				}
				out[i].Params = map[string]any{"values": have}
				out[i].Message = "Choose one of: " + strings.Join(parts, ", ") + "."
				continue
			}
			merged[is.Path] = len(out)
		}
		out = append(out, is)
	}
	for _, is := range out {
		path := is.Path
		if prefix != "" {
			path = strings.TrimSuffix(prefix+"."+is.Path, ".")
		}
		errs[path] = append(errs[path], schemaProblem(root, is))
	}
}

// schemaProblem turns a JSON Schema issue into a problem that also says what was found at the path
// (its type, and its value when it is a short scalar that is not an answer).
func schemaProblem(sc engine.Obj, is httpx.Issue) engine.Problem {
	p := engine.Problem{Code: is.Code, Message: is.Message}
	switch is.Code {
	case "required":
		p.Found = "missing"
	case "type":
		p.Expected = fmt.Sprint(is.Params["expected"])
	case "enum":
		parts := []string{}
		if list, ok := is.Params["values"].([]any); ok {
			for _, x := range list {
				parts = append(parts, fmt.Sprint(x))
			}
		}
		p.Expected = "one of: " + strings.Join(parts, ", ")
	case "min_length", "max_length", "min_items", "max_items", "minimum", "maximum", "pattern", "format", "unique_items":
		p.Expected = strings.TrimSuffix(is.Message, ".")
	}
	if p.Found == "" {
		if v, ok := valueAt(sc, is.Path); ok && is.Path != "" {
			p.Found = describe(v, !answerPath(is.Path))
		}
	}
	if p.Found != "" {
		p.Message += " Found: " + p.Found + "."
	}
	return p
}

func answerPath(path string) bool {
	return slices.ContainsFunc(strings.Split(path, "."), func(s string) bool {
		return s == "answers" || s == "answer" || s == "value" || s == "expect" || s == "evidence"
	})
}

// valueAt reads a dotted path of a decoded JSON value.
func valueAt(v any, path string) (any, bool) {
	if path == "" {
		return v, true
	}
	for _, key := range strings.Split(path, ".") {
		switch n := v.(type) {
		case engine.Obj:
			x, ok := n[key]
			if !ok {
				return nil, false
			}
			v = x
		case engine.List:
			i, err := strconv.Atoi(key)
			if err != nil || i < 0 || i >= len(n) {
				return nil, false
			}
			v = n[i]
		default:
			return nil, false
		}
	}
	return v, true
}

// describe says what a value is, and shows it when it is short text or a number (never an answer's).
func describe(v any, show bool) string {
	switch n := v.(type) {
	case nil:
		return "nothing (null)"
	case string:
		if !show || len([]rune(n)) > 60 {
			return fmt.Sprintf("text of %d characters", len([]rune(n)))
		}
		return fmt.Sprintf("%q", n)
	case float64:
		return fmt.Sprint(n)
	case bool:
		return fmt.Sprint(n)
	case engine.List:
		return fmt.Sprintf("a list of %d items", len(n))
	case engine.Obj:
		return "an object"
	}
	return fmt.Sprint(v)
}
