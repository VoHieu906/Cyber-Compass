package labs

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"reflect"
	"sort"
	"strings"

	"cybercompass/contracts"
	"cybercompass/internal/labs/engine"
	"cybercompass/internal/labs/store"
	"cybercompass/internal/platform/jsonschema"
	"cybercompass/internal/platform/yamlx"
)

// Loader loads the lab files (content/labs/<slug>.yaml) with the rules of the other loaders (D19,
// D73): the whole set is validated first (the file's schema, then the lab validator with every
// solution and decoy replayed), labs upsert by slug, and a lab that leaves the files is archived,
// never deleted.
//
// Once an admin edits a lab (`updated_by` set, or a draft or a revision exists: a deleted admin
// account must not hand the lab back to the files) the database owns it and the loader skips it
// unless forced. Admin-created labs are never in the files, so only file-owned labs are ever
// archived. `position` is written only when a lab is created: the order is the admin's after that. A
// changed engine or scenario restarts learners' attempts (D75), as a publish does.
type Loader struct {
	db        *sql.DB
	validator *Validator
	schemas   *jsonschema.Set
}

// NewLoader builds a loader over the shipped engines.
func NewLoader(db *sql.DB) *Loader {
	return &Loader{db: db, validator: NewValidator(Default()), schemas: jsonschema.NewSet(contracts.FS)}
}

// LoadReport says what a load did.
type LoadReport struct {
	Labs     int // written (created or updated)
	Skipped  []string
	Archived []string
}

type fileLab struct {
	slug string
	data map[string]any
	def  Definition
}

// Load reads labs/*.yaml of fsys. A directory without labs loads nothing and archives nothing: the
// files are the only source and a missing directory is not a decision to remove every lab.
func (l *Loader) Load(ctx context.Context, fsys fs.FS, force bool) (*LoadReport, error) {
	files, err := fs.Glob(fsys, "labs/*.yaml")
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	if len(files) == 0 {
		return &LoadReport{}, nil
	}
	var labs []fileLab
	var problems []string
	for _, f := range files {
		slug := strings.TrimSuffix(path.Base(f), ".yaml")
		raw, err := fs.ReadFile(fsys, f)
		if err != nil {
			return nil, err
		}
		generic, err := yamlx.Generic(raw)
		data, ok := generic.(map[string]any)
		if err != nil || !ok {
			problems = append(problems, fmt.Sprintf("lab %s: not a YAML object", slug))
			continue
		}
		issues, err := l.schemas.Validate("content/lab.schema.json", data)
		if err != nil {
			return nil, err
		}
		for _, is := range issues {
			problems = append(problems, fmt.Sprintf("lab %s: %s: %s", slug, is.Path, is.Message))
		}
		if len(issues) > 0 {
			continue
		}
		if got, _ := data["slug"].(string); got != slug {
			problems = append(problems, fmt.Sprintf("lab %s: slug: a lab file is named for its slug (%q here)", slug, got))
			continue
		}
		def := FromContent(data)
		for _, m := range l.validator.Check(def, true).Messages() {
			problems = append(problems, fmt.Sprintf("lab %s: %s", slug, m))
		}
		labs = append(labs, fileLab{slug: slug, data: engine.Clone(data), def: def})
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	q := store.New(tx)
	domains, err := domainIDs(ctx, q)
	if err != nil {
		return nil, err
	}
	var lessonSlugs []string
	for _, lab := range labs {
		if s, _ := lab.data["lesson"].(string); s != "" {
			lessonSlugs = append(lessonSlugs, s)
		}
	}
	lessons := map[string]uint64{}
	if len(lessonSlugs) > 0 {
		rows, err := q.LessonIDs(ctx, lessonSlugs)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			lessons[r.Slug] = r.ID
		}
	}
	for _, lab := range labs {
		if _, ok := domains[engine.Str(lab.data, "domain")]; !ok {
			problems = append(problems, fmt.Sprintf("lab %s: domain: no domain has the slug %q", lab.slug, engine.Str(lab.data, "domain")))
		}
		if s := engine.Str(lab.data, "lesson"); s != "" && lessons[s] == 0 {
			problems = append(problems, fmt.Sprintf("lab %s: lesson: no lesson has the slug %q", lab.slug, s))
		}
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("the lab files are invalid:\n- %s", strings.Join(problems, "\n- "))
	}

	slugs := make([]string, len(labs))
	inFiles := map[string]bool{}
	for i, lab := range labs {
		slugs[i], inFiles[lab.slug] = lab.slug, true
	}
	existingRows, err := q.LabsBySlugs(ctx, slugs)
	if err != nil {
		return nil, err
	}
	existing := map[string]store.LabsBySlugsRow{}
	for _, r := range existingRows {
		existing[r.Slug] = r
	}
	report := &LoadReport{}
	for _, lab := range labs {
		cur, found := existing[lab.slug]
		if found && !force && (cur.Edited || cur.HasDraft || cur.HasRevisions) {
			report.Skipped = append(report.Skipped, lab.slug)
			continue
		}
		report.Labs++
		d := lab.data
		scenario, _ := json.Marshal(d["scenario"])
		solutions, _ := json.Marshal(d["solutions"])
		lesson := sql.NullInt64{}
		if id := lessons[engine.Str(d, "lesson")]; id != 0 {
			lesson = sql.NullInt64{Int64: int64(id), Valid: true} //nolint:gosec // an auto-increment id
		}
		if !found {
			err = q.InsertLab(ctx, store.InsertLabParams{
				Slug: lab.slug, Title: engine.Str(d, "title"), Summary: engine.Str(d, "summary"), Briefing: engine.Str(d, "briefing"),
				DomainID: domains[engine.Str(d, "domain")], LessonID: lesson, Engine: engine.Str(d, "engine"), Scenario: scenario, Solutions: solutions,
				Difficulty: uint8(engine.Int(d, "difficulty")), EstimatedMinutes: uint16(engine.Int(d, "estimated_minutes")), Position: uint16(engine.Int(d, "position")), //nolint:gosec // bounded by the schema
			})
		} else {
			version := cur.ScenarioVersion
			if breakingKey(cur.Engine, decode(cur.Scenario)) != breakingKey(lab.def.Engine, lab.def.Scenario) {
				version++
			}
			// An admin who has the lab open must get a 409, but re-importing an untouched file invalidates nothing.
			// shortcut: only the fields below count as a change (solutions follow the scenario in practice).
			var bump uint32
			if force || cur.Title != engine.Str(d, "title") || cur.Summary != engine.Str(d, "summary") || cur.Briefing != engine.Str(d, "briefing") ||
				cur.DomainID != domains[engine.Str(d, "domain")] || cur.LessonID != lesson || cur.Engine != engine.Str(d, "engine") ||
				!sameJSON(cur.Scenario, scenario) {
				bump = 1
			}
			err = q.UpdateLab(ctx, store.UpdateLabParams{Bump: bump,
				Title: engine.Str(d, "title"), Summary: engine.Str(d, "summary"), Briefing: engine.Str(d, "briefing"),
				DomainID: domains[engine.Str(d, "domain")], LessonID: lesson, Engine: engine.Str(d, "engine"), Scenario: scenario, Solutions: solutions,
				Difficulty: uint8(engine.Int(d, "difficulty")), EstimatedMinutes: uint16(engine.Int(d, "estimated_minutes")), ScenarioVersion: version, ID: cur.ID, //nolint:gosec // bounded by the schema
			})
		}
		if err != nil {
			return nil, err
		}
		if found && force { // the working copy an admin has open is now stale: their next save is a 409 (a lab with a draft is only reached by --force)
			if err := q.BumpLabDraft(ctx, cur.ID); err != nil {
				return nil, err
			}
		}
	}
	owned, err := q.FileOwnedLabs(ctx)
	if err != nil {
		return nil, err
	}
	for _, slug := range owned {
		if !inFiles[slug] {
			if err := q.ArchiveLab(ctx, slug); err != nil {
				return nil, err
			}
			report.Archived = append(report.Archived, slug)
		}
	}
	return report, tx.Commit()
}

// sameJSON compares two JSON documents by value (key order and spacing do not matter).
func sameJSON(a, b []byte) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

func domainIDs(ctx context.Context, q *store.Queries) (map[string]uint64, error) {
	rows, err := q.DomainIDs(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]uint64{}
	for _, r := range rows {
		out[r.Slug] = r.ID
	}
	return out, nil
}

// stripSystemWords leaves out what a declared system (D119) only says or draws; what a command
// prints, sets or reveals stays, because an attempt was played against it.
func stripSystemWords(sc engine.Obj, strip func(items engine.List, fields ...string)) {
	delete(sc, "picture")
	discoveries := engine.Map(sc, "discoveries")
	for id := range discoveries {
		discoveries[id] = ""
	}
	strip(engine.Items(sc, "tools"), "about")
	for _, tool := range engine.Items(sc, "tools") {
		strip(engine.Items(engine.AsMap(tool), "flags"), "means")
	}
	strip(engine.Items(sc, "commands"), "goal", "about", "parts")
	for _, c := range engine.Items(sc, "commands") {
		command := engine.AsMap(c)
		strip(engine.Items(command, "flags"), "means")
		for _, argument := range engine.Map(command, "args") {
			delete(engine.AsMap(argument), "means")
		}
		strip(engine.Items(command, "outcomes"), "consequence", "show")
	}
}

// breakingKey identifies what an attempt's state is built from (D75): the engine and the scenario
// without the words a learner reads (a checkpoint's title and hint, an incident's wording, labels) and
// without the task map (D118): neither is part of an attempt's state.
// A change of the key restarts attempts; texts, difficulty and the lesson link never do. Map keys
// are sorted by the encoder, so the key does not depend on the order they were written in.
func breakingKey(engineKey string, scenario engine.Obj) string {
	sc := engine.Clone(scenario)
	strip := func(items engine.List, fields ...string) {
		for _, it := range items {
			for _, f := range fields {
				delete(engine.AsMap(it), f)
			}
		}
	}
	delete(sc, "phases")
	strip(engine.Items(sc, "checkpoints"), "title", "hint", "question", "explanation", "phase", "type", "optional", "after", "why")
	strip(engine.Items(sc, "indicators"), "title", "explanation")
	for _, n := range engine.Items(sc, "nodes") {
		node := engine.AsMap(n)
		delete(node, "event")
		strip(engine.Items(node, "choices"), "label", "consequence", "attacker", "tradeoff")
	}
	for _, v := range engine.Items(sc, "variables") {
		variable := engine.AsMap(v)
		delete(variable, "label")
		strip(engine.Items(variable, "values"), "label")
	}
	stripSystemWords(sc, strip)
	raw, _ := json.Marshal(map[string]any{"engine": engineKey, "scenario": sc})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
