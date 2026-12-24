package labs

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"cybercompass/contracts"
	"cybercompass/internal/labs/engine"
	"cybercompass/internal/labs/engines/incident"
	"cybercompass/internal/platform/httpx"
)

// What a lab package needs from the labs module (D81, ARCHITECTURE §6.10): the content module's
// package pipeline reaches these through an interface wired in internal/app. A package carries a
// whole definition; the fields it leaves out keep the working copy's values.

// DefinitionFields are the fields of a lab's definition (D74), in the order a package lists them.
var DefinitionFields = []string{"title", "summary", "briefing", "domain", "lesson", "engine", "difficulty", "estimated_minutes", "scenario", "solutions"}

// PackagePlan is a lab package, planned and checked: nothing was written.
type PackagePlan struct {
	ID          uint64
	Exists      bool
	Lock        uint32 // the draft's lock version now (0 without a draft)
	Title       string
	Fingerprint string // of the working copy before the package; "" for a new lab
	After       string // of the planned definition
	Definition  engine.Obj
	Issues      []httpx.Issue // paths inside the definition
	Warnings    []httpx.Issue
	Fields      []FieldChange
	Breaking    bool
}

// FieldChange names a field a package adds or changes (never its value: the scenario and the solutions are answers).
type FieldChange struct{ Field, Change string }

func fingerprintOf(def engine.Obj) string { return Fingerprint(normalizeDefinition(def)) }

// PlanPackage merges the package's fields over the working copy of the lab with this slug and
// validates the result with every rule of §7.2 and the replay of each solution and decoy.
func (a *Admin) PlanPackage(ctx context.Context, slug string, fields engine.Obj) (PackagePlan, error) {
	p := PackagePlan{}
	input := engine.Obj{}
	var current, live engine.Obj
	var r labRow
	id, err := a.q.LabIDBySlug(ctx, slug)
	switch {
	case err == nil:
		if r, err = a.load(ctx, a.q, id, false); err != nil {
			return p, err
		}
		if current, p.Lock, _, err = a.working(ctx, a.q, r); err != nil {
			return p, err
		}
		if live, err = a.live(ctx, a.q, r); err != nil {
			return p, err
		}
		p.ID, p.Exists = id, true
		p.Fingerprint = fingerprintOf(current)
		input = engine.Clone(current)
	case errors.Is(err, sql.ErrNoRows):
	default:
		return p, err
	}
	for k, v := range fields {
		input[k] = v
	}
	def := normalizeDefinition(input)
	rep, _, err := a.check(ctx, a.q, def, true)
	if err != nil {
		return p, err
	}
	p.Definition, p.Title, p.After = def, engine.Str(def, "title"), Fingerprint(def)
	if p.Title == "" {
		p.Title = slug
	}
	p.Issues, p.Warnings = rep.Issues(), rep.WarningIssues()
	for _, f := range DefinitionFields {
		was, now := current[f], def[f]
		switch {
		case !p.Exists && now != nil:
			p.Fields = append(p.Fields, FieldChange{f, "added"})
		case p.Exists && Fingerprint(engine.Obj{f: was}) != Fingerprint(engine.Obj{f: now}):
			p.Fields = append(p.Fields, FieldChange{f, "changed"})
		}
	}
	p.Breaking = p.Exists && breaks(r, live, def)
	return p, nil
}

// ImportPackageIn stores a planned definition as the lab's draft inside tx, creating the lab (status
// draft) when it does not exist, and records `lab.package_imported` (slugs, counts and a fingerprint:
// never scenario or solution text). lock is the draft's lock version the plan saw; a different one is
// 409. Nothing goes live.
func (a *Admin) ImportPackageIn(ctx context.Context, tx *sql.Tx, actor uint64, slug string, def engine.Obj, lock uint32, audit map[string]any) (uint64, error) {
	id, _, err := a.writeIn(ctx, a.q.WithTx(tx), tx, actor, slug, def, &lock, true, false)
	if err != nil {
		return 0, err
	}
	audit["slug"], audit["engine"] = slug, engine.Str(def, "engine")
	return id, a.record(ctx, tx, actor, "lab.package_imported", id, audit)
}

// ExportCopy is a lab's slug, working copy and fingerprint for a package export.
func (a *Admin) ExportCopy(ctx context.Context, id uint64) (slug string, def engine.Obj, fingerprint string, err error) {
	slug, def, err = a.WorkingCopy(ctx, id)
	return slug, def, fingerprintOf(def), err
}

// Example is a short valid value for the place `path` names in a definition of this engine, taken
// from the engine's starter lab; nil when the starter has nothing at that path. A package problem
// shows it so the author sees the shape that is expected.
func Example(engineKey, path string) any {
	if path == "" {
		return nil
	}
	raw, err := fs.ReadFile(contracts.FS, "labs/fixtures/"+engineKey+"/starter.json")
	if err != nil {
		return nil
	}
	var cur any
	if json.Unmarshal(raw, &cur) != nil {
		return nil
	}
	for _, seg := range strings.Split(path, ".") {
		switch x := cur.(type) {
		case engine.Obj:
			v, ok := x[seg]
			if !ok {
				return nil
			}
			cur = v
		case engine.List:
			i, err := strconv.Atoi(seg)
			if err != nil || len(x) == 0 {
				return nil
			}
			cur = x[min(i, len(x)-1)]
		default:
			return nil
		}
	}
	return cur
}

// Example is Example for the app wiring.
func (a *Admin) Example(engineKey, path string) any { return Example(engineKey, path) }

// GuideEngine is one engine as the lab authoring guide describes it.
type GuideEngine struct {
	Key, Description string
	CheckpointKinds  []string
	CanConclude      bool
	Schema, Starter  json.RawMessage
	Example          json.RawMessage // a larger scenario, when the starter leaves out what the engine can do
}

// Guide is what the guide generator reads from this module: the engines and the limits an author is held to.
type Guide struct {
	Engines                                                      []GuideEngine
	MaxListed, MaxActions, MaxAnswerLength, MaxStateKB, PerMin   int
	MaxCheckpoints, TitleMax, SummaryMax, MinutesMin, MinutesMax int
	// Limits are the other numbers the guide's prose names, by the placeholder `{{name}}` of its source.
	Limits map[string]int
}

// Guide reads every engine's schema (with the core `conclusion`), starter and description, and the
// limits, from the engines and the shipped contracts, so the AI lab guide cannot drift from them.
func (a *Admin) Guide() (Guide, error) {
	g := Guide{MaxListed: MaxListed, MaxActions: MaxActions, MaxAnswerLength: engine.MaxAnswerLength, MaxStateKB: engine.MaxStateBytes / 1024, PerMin: engine.ActionsPerMinute, MaxCheckpoints: 1 << 30}
	combined := withConclusion{FS: contracts.FS, noPlan: true}
	for _, key := range a.svc.provider.Keys() {
		e, _ := a.svc.provider.Engine(key)
		schema, err := combined.ReadFile("labs/" + key + ".json")
		if err != nil {
			return g, err
		}
		starter, err := fs.ReadFile(contracts.FS, "labs/fixtures/"+key+"/starter.json")
		if err != nil {
			return g, err
		}
		var parsed struct {
			Scenario engine.Obj `json:"scenario"`
		}
		if err := json.Unmarshal(starter, &parsed); err != nil {
			return g, err
		}
		canConclude := len(e.CitableIDs(parsed.Scenario)) > 0
		example, err := fs.ReadFile(contracts.FS, "labs/fixtures/"+key+"/system.json")
		if err == nil {
			if err := json.Unmarshal(example, &parsed); err != nil {
				return g, err
			}
			canConclude = canConclude || len(e.CitableIDs(parsed.Scenario)) > 0
		} else if !errors.Is(err, fs.ErrNotExist) {
			return g, err
		}
		var sc struct {
			Properties struct {
				Checkpoints struct {
					MaxItems int `json:"maxItems"`
				} `json:"checkpoints"`
			} `json:"properties"`
		}
		if json.Unmarshal(schema, &sc) == nil && sc.Properties.Checkpoints.MaxItems > 0 {
			g.MaxCheckpoints = min(g.MaxCheckpoints, sc.Properties.Checkpoints.MaxItems)
		}
		g.Engines = append(g.Engines, GuideEngine{Key: key, Description: e.Description(), CheckpointKinds: append([]string{"answer", "conclusion"}, e.CheckpointKinds()...),
			CanConclude: canConclude, Schema: schema, Starter: starter, Example: example})
	}
	raw, err := fs.ReadFile(contracts.FS, "content/lab.schema.json")
	if err != nil {
		return g, err
	}
	var meta struct {
		Properties struct {
			Title   struct{ MaxLength int }        `json:"title"`
			Summary struct{ MaxLength int }        `json:"summary"`
			Minutes struct{ Minimum, Maximum int } `json:"estimated_minutes"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return g, err
	}
	g.TitleMax, g.SummaryMax, g.MinutesMin, g.MinutesMax = meta.Properties.Title.MaxLength, meta.Properties.Summary.MaxLength, meta.Properties.Minutes.Minimum, meta.Properties.Minutes.Maximum
	g.Limits, err = guideLimits(g)
	return g, err
}

// guideLimits are the numbers the lab guide's prose states, each read from the constant or the
// schema that enforces it (a changed one changes the guide on the next `content:format-guide`, and
// the sync test fails until it has).
func guideLimits(g Guide) (map[string]int, error) {
	out := map[string]int{
		"checkpoints_max": g.MaxCheckpoints, "minutes_min": g.MinutesMin, "minutes_max": g.MinutesMax,
		"solutions_max": MaxListed, "actions_max": MaxActions, "max_cited_default": MaxCited, "states_max": incident.MaxStates,
	}
	// Stated once for every engine, so every schema must agree: a difference is an error, never a guess.
	same := func(name string, files []string, path ...string) error {
		for i, f := range files {
			n, err := schemaNumber(f, path...)
			if err != nil {
				return err
			}
			if i > 0 && n != out[name] {
				return fmt.Errorf("the schemas disagree on %s (%s says %d, %s says %d): the guide states one number", name, files[0], out[name], f, n)
			}
			out[name] = n
		}
		return nil
	}
	var engines []string
	for _, e := range g.Engines {
		engines = append(engines, "labs/"+e.Key+".json")
	}
	for name, where := range map[string][]string{
		"checkpoint_title_max": {"$defs", "title", "maxLength"},
		"hint_max":             {"$defs", "hint", "maxLength"},
		"checkpoints_min":      {"properties", "checkpoints", "minItems"},
	} {
		if err := same(name, engines, where...); err != nil {
			return nil, err
		}
	}
	for name, where := range map[string][]string{
		"variables_max": {"labs/incident-response.json", "properties", "variables", "maxItems"},
		"values_min":    {"labs/incident-response.json", "properties", "variables", "items", "properties", "values", "minItems"},
		"values_max":    {"labs/incident-response.json", "properties", "variables", "items", "properties", "values", "maxItems"},
		"options_min":   {"labs/core/conclusion.json", "properties", "options", "minItems"},
		"options_max":   {"labs/core/conclusion.json", "properties", "options", "maxItems"},
	} {
		n, err := schemaNumber(where[0], where[1:]...)
		if err != nil {
			return nil, err
		}
		out[name] = n
	}
	return out, nil
}

// schemaNumber reads the number at a path of keys in one of the shipped JSON files.
func schemaNumber(file string, path ...string) (int, error) {
	raw, err := fs.ReadFile(contracts.FS, file)
	if err != nil {
		return 0, err
	}
	var node any
	if err := json.Unmarshal(raw, &node); err != nil {
		return 0, err
	}
	for _, k := range path {
		m, _ := node.(map[string]any)
		if node = m[k]; node == nil {
			return 0, fmt.Errorf("%s: nothing at %s", file, strings.Join(path, "."))
		}
	}
	v, ok := node.(float64)
	if !ok {
		return 0, fmt.Errorf("%s: %s is not a number", file, strings.Join(path, "."))
	}
	return int(v), nil
}
