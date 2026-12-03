package labs

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/oapi-codegen/nullable"

	"cybercompass/contracts"
	"cybercompass/internal/labs/apigen"
	"cybercompass/internal/labs/engine"
	"cybercompass/internal/labs/store"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/httpx/apicommon"
	"cybercompass/internal/platform/jsonschema"
)

// Admin is the admin side of labs (ARCHITECTURE §7.2, D73 to D79): the working copy, saving,
// checking, publishing with the replay of the reference solutions, archive, order, revisions, the
// side-effect-free preview and the overview. Everything here carries answers, so it is reached only
// by admin routes. A lab's definition is decoded JSON (engine.Obj); one validator, `Validator.Check`,
// is behind every write (D76).
type Admin struct {
	db        *sql.DB
	q         *store.Queries
	svc       *Service // the presenter the preview shares with learners
	validator *Validator
	meta      *jsonschema.Set
	audit     AuditWriter
	previews  *previews
	now       func() time.Time
}

// NewAdmin builds the admin side over the learner service (whose presenter the preview reuses).
func NewAdmin(db *sql.DB, svc *Service, audit AuditWriter) *Admin {
	return &Admin{db: db, q: store.New(db), svc: svc, validator: NewValidator(svc.provider), meta: jsonschema.NewSet(contracts.FS),
		audit: audit, previews: newPreviews(), now: time.Now}
}

// ---- the definition ----

func noSolutions() engine.Obj { return engine.Obj{"solutions": engine.List{}, "decoys": engine.List{}} }

// normalizeDefinition gives a definition its canonical form: JSON-native values, no `provider`, the three
// texts trimmed, `lesson` present and solutions defaulted. Unknown fields stay so validation names them.
func normalizeDefinition(in engine.Obj) engine.Obj {
	d := engine.Clone(in)
	if d == nil {
		d = engine.Obj{}
	}
	delete(d, "provider")
	for _, f := range []string{"title", "summary", "briefing"} {
		if s, ok := d[f].(string); ok {
			d[f] = strings.TrimSpace(s)
		}
	}
	if _, ok := d["lesson"]; !ok {
		d["lesson"] = nil
	}
	if d["solutions"] == nil {
		d["solutions"] = noSolutions()
	}
	return d
}

// Fingerprint identifies a whole definition (encoding/json sorts object keys).
func Fingerprint(def engine.Obj) string {
	raw, _ := json.Marshal(def)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

type labRow = store.AdminLabByIDRow

func (a *Admin) load(ctx context.Context, q *store.Queries, id uint64, lock bool) (labRow, error) {
	var r labRow
	var err error
	if lock {
		var l store.LockAdminLabRow
		l, err = q.LockAdminLab(ctx, id)
		r = labRow(l)
	} else {
		r, err = q.AdminLabByID(ctx, id)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return r, httpx.ErrNotFound
	}
	return r, err
}

// live is the definition of the live row, the domain and lesson named by slug.
func (a *Admin) live(ctx context.Context, q *store.Queries, r labRow) (engine.Obj, error) {
	domains, err := q.AdminDomains(ctx)
	if err != nil {
		return nil, err
	}
	var domain string
	for _, d := range domains {
		if d.ID == r.DomainID {
			domain = d.Slug
		}
	}
	var lesson any
	if r.LessonID.Valid {
		slug, err := q.LessonSlugByID(ctx, uint64(r.LessonID.Int64)) //nolint:gosec // an auto-increment id
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if slug != "" {
			lesson = slug
		}
	}
	sol := decode(r.Solutions)
	if len(sol) == 0 {
		sol = noSolutions()
	}
	return engine.Obj{
		"title": r.Title, "summary": r.Summary, "briefing": r.Briefing, "domain": domain, "lesson": lesson, "engine": r.Engine,
		"difficulty": float64(r.Difficulty), "estimated_minutes": float64(r.EstimatedMinutes), "scenario": decode(r.Scenario), "solutions": sol,
	}, nil
}

// working is the working copy and the draft's lock version (0 without a draft).
func (a *Admin) working(ctx context.Context, q *store.Queries, r labRow) (def engine.Obj, lock uint32, hasDraft bool, err error) {
	d, err := q.LabDraftOf(ctx, r.ID)
	if errors.Is(err, sql.ErrNoRows) {
		def, err = a.live(ctx, q, r)
		return def, 0, false, err
	}
	if err != nil {
		return nil, 0, false, err
	}
	var snap engine.Obj
	_ = json.Unmarshal(d.Snapshot, &snap)
	return normalizeDefinition(snap), d.LockVersion, true, nil
}

func asDefinition(def engine.Obj) Definition { return FromContent(def) }

// resolved are the database ids a valid definition names.
type resolved struct {
	domain uint64
	lesson sql.NullInt64
}

// check validates a definition with every rule of §7.2: the metadata (the content file's schema),
// the domain and lesson, then the one lab validator. replay also plays every solution and decoy.
func (a *Admin) check(ctx context.Context, q *store.Queries, def engine.Obj, replay bool) (Report, resolved, error) {
	rep := Report{Errors: engine.Errors{}, Warnings: engine.Errors{}}
	probe := engine.Clone(def)
	probe["slug"], probe["position"] = "probe", float64(1)
	issues, err := a.meta.Validate("content/lab.schema.json", probe)
	if err != nil {
		return rep, resolved{}, err
	}
	addSchemaIssues(rep.Errors, def, "", issues)
	var res resolved
	domains, err := q.AdminDomains(ctx)
	if err != nil {
		return rep, res, err
	}
	if slug, ok := def["domain"].(string); ok && len(rep.Errors["domain"]) == 0 {
		var all []string
		for _, d := range domains {
			all = append(all, d.Slug)
			if d.Slug == slug {
				res.domain = d.ID
			}
		}
		if res.domain == 0 {
			rep.Errors.Mismatch("domain", "unknown_domain", "No domain has this slug.", "one of: "+strings.Join(all, ", "), fmt.Sprintf("%q", slug))
		}
	}
	if slug, ok := def["lesson"].(string); ok && len(rep.Errors["lesson"]) == 0 {
		rows, err := q.LessonIDs(ctx, []string{slug})
		if err != nil {
			return rep, res, err
		}
		if len(rows) == 0 {
			rep.Errors.Mismatch("lesson", "unknown_lesson", "No lesson has this slug.", "null, or the slug of a lesson listed in the labs overview", fmt.Sprintf("%q", slug))
		} else {
			res.lesson = sql.NullInt64{Int64: int64(rows[0].ID), Valid: true} //nolint:gosec // an auto-increment id
		}
	}
	// The scenario and solutions are the validator's, unless they are not even objects (the schema said so already).
	if _, isObj := def["scenario"].(engine.Obj); isObj {
		r := a.validator.Check(asDefinition(def), replay)
		for path, list := range r.Errors {
			if path == "engine" && len(rep.Errors["engine"]) > 0 {
				continue
			}
			rep.Errors[path] = append(rep.Errors[path], list...)
		}
		for path, list := range r.Warnings {
			rep.Warnings[path] = append(rep.Warnings[path], list...)
		}
	}
	return rep, res, nil
}

func conflict() *httpx.Problem {
	return httpx.NewProblem(http.StatusConflict).WithCode("conflict",
		"Someone else changed this lab since you opened it. Reload to see their changes, then make yours again.")
}

func inTx(ctx context.Context, db *sql.DB, q *store.Queries, fn func(q *store.Queries, tx *sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	if err := fn(q.WithTx(tx), tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (a *Admin) record(ctx context.Context, tx *sql.Tx, actor uint64, action string, id uint64, changes map[string]any) error {
	return a.audit.Record(ctx, tx, AuditEntry{Actor: actor, Action: action, SubjectType: "lab", SubjectID: id, Changes: changes})
}

func marshal(v any) json.RawMessage { raw, _ := json.Marshal(v); return raw }

// ---- reading ----

// List is every lab, archived too, in learners' order, with the engines a new lab can use.
func (a *Admin) List(ctx context.Context) (apigen.LabAdminIndex, error) {
	rows, err := a.q.AdminLabs(ctx)
	if err != nil {
		return apigen.LabAdminIndex{}, err
	}
	out := apigen.LabAdminIndex{Data: make([]apigen.LabAdminRow, len(rows))}
	for i, r := range rows {
		out.Data[i] = apigen.LabAdminRow{
			Id: int(r.ID), Slug: r.Slug, Title: r.Title, Engine: apigen.LabAdminRowEngine(r.Engine), Status: apigen.LabAdminRowStatus(r.Status), //nolint:gosec // an auto-increment id
			IsArchived: r.IsArchived, Difficulty: int(r.Difficulty), Domain: apicommon.DomainRef{Slug: r.DomainSlug, Name: r.DomainName},
			HasDraft: r.HasDraft, Owned: r.Owned.Bool, Started: int(r.Started), Completed: int(r.Completed),
		}
	}
	out.Meta.Domains, err = a.domains(ctx, a.q)
	out.Meta.Engines = a.engineInfos()
	return out, err
}

func (a *Admin) domains(ctx context.Context, q *store.Queries) ([]apicommon.DomainRef, error) {
	rows, err := q.AdminDomains(ctx)
	out := make([]apicommon.DomainRef, len(rows))
	for i, r := range rows {
		out[i] = apicommon.DomainRef{Slug: r.Slug, Name: r.Name}
	}
	return out, err
}

func (a *Admin) engineInfos() []apigen.LabAdminEngine {
	var out []apigen.LabAdminEngine
	for _, k := range a.svc.provider.Keys() {
		e, _ := a.svc.provider.Engine(k)
		out = append(out, apigen.LabAdminEngine{Key: k, CheckpointKinds: append([]string{"answer", "conclusion"}, e.CheckpointKinds()...)})
	}
	return out
}

// Detail is one lab for editing: the working copy, its lock version and what publishing would do.
func (a *Admin) Detail(ctx context.Context, id uint64) (apigen.LabAdmin, error) {
	r, err := a.load(ctx, a.q, id, false)
	if err != nil {
		return apigen.LabAdmin{}, err
	}
	return a.detail(ctx, a.q, r)
}

func (a *Admin) detail(ctx context.Context, q *store.Queries, r labRow) (apigen.LabAdmin, error) {
	def, lock, hasDraft, err := a.working(ctx, q, r)
	if err != nil {
		return apigen.LabAdmin{}, err
	}
	live, err := a.live(ctx, q, r)
	if err != nil {
		return apigen.LabAdmin{}, err
	}
	counts, err := q.LabAttemptCounts(ctx, r.ID)
	if err != nil {
		return apigen.LabAdmin{}, err
	}
	domains, err := a.domains(ctx, q)
	if err != nil {
		return apigen.LabAdmin{}, err
	}
	return apigen.LabAdmin{
		Id: int(r.ID), Slug: r.Slug, Status: apigen.LabAdminStatus(r.Status), IsArchived: r.IsArchived, Position: int(r.Position), HasDraft: hasDraft, //nolint:gosec // an auto-increment id
		Owned: r.Edited || hasDraft || r.HasRevisions, LockVersion: int(lock), ScenarioVersion: int(r.ScenarioVersion), Definition: def,
		Impact:  apigen.LabAdminImpact{Breaking: breaks(r, live, def), InProgress: int(counts.InProgress), Completed: int(counts.Completed)},
		Domains: domains,
	}, nil
}

// breaks says whether publishing def would restart attempts (D75): the lab is published and what an
// attempt's state is built from changes.
func breaks(r labRow, live, def engine.Obj) bool {
	return r.Status == "published" && breakingKey(engine.Str(live, "engine"), engine.Map(live, "scenario")) != breakingKey(engine.Str(def, "engine"), engine.Map(def, "scenario"))
}

// ---- writing ----

// Create makes a lab from the engine's starter: status draft, never offered, with its first draft.
func (a *Admin) Create(ctx context.Context, actor uint64, slug, engineKey, title, domain string) (uint64, error) {
	if _, ok := a.svc.provider.Engine(engineKey); !ok {
		return 0, httpx.Validation(httpx.Issue{Path: "engine", Code: "unknown_engine", Message: "This build has no engine " + engineKey + "."})
	}
	raw, err := fs.ReadFile(contracts.FS, "labs/fixtures/"+engineKey+"/starter.json")
	if err != nil {
		return 0, err
	}
	var starter engine.Obj
	if err := json.Unmarshal(raw, &starter); err != nil {
		return 0, err
	}
	def := engine.Obj{
		"title": title, "summary": "Describe the lab in one or two sentences.",
		"briefing": "Tell the learner the situation and what to find or fix.\n\nEverything here is simulated.",
		"domain":   domain, "lesson": nil, "engine": engineKey, "difficulty": float64(1), "estimated_minutes": float64(15),
		"scenario": starter["scenario"], "solutions": starter["solutions"],
	}
	id, _, err := a.write(ctx, actor, slug, def, nil, false, true)
	return id, err
}

// ImportDraft is how a lab package lands (D81): a whole validated definition becomes the draft of
// the lab with this slug, creating the lab (status draft) when there is none. Every solution and
// decoy is replayed first. An existing lab's draft is replaced when lock is nil or the draft's lock
// version (409 otherwise); nothing goes live. created says which happened.
func (a *Admin) ImportDraft(ctx context.Context, actor uint64, slug string, def engine.Obj, lock *uint32) (id uint64, created bool, err error) {
	return a.write(ctx, actor, slug, def, lock, true, false)
}

// write creates the lab or, unless mustCreate, saves the draft of the lab that has this slug, validating first.
func (a *Admin) write(ctx context.Context, actor uint64, slug string, input engine.Obj, lock *uint32, replay, mustCreate bool) (id uint64, created bool, err error) {
	err = inTx(ctx, a.db, a.q, func(q *store.Queries, tx *sql.Tx) error {
		id, created, err = a.writeIn(ctx, q, tx, actor, slug, input, lock, replay, mustCreate)
		return err
	})
	return id, created, err
}

// writeIn is write inside the caller's transaction.
func (a *Admin) writeIn(ctx context.Context, q *store.Queries, tx *sql.Tx, actor uint64, slug string, input engine.Obj, lock *uint32, replay, mustCreate bool) (id uint64, created bool, err error) {
	existing, err := q.LabIDBySlug(ctx, slug)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}
	if err == nil && mustCreate {
		return 0, false, slugTaken()
	}
	if err == nil {
		return existing, false, a.saveIn(ctx, q, actor, existing, lock, input, replay)
	}
	def := normalizeDefinition(input)
	rep, res, err := a.check(ctx, q, def, replay)
	if err != nil {
		return 0, false, err
	}
	if !rep.OK() {
		return 0, false, httpx.Validation(rep.Issues()...)
	}
	last, err := q.MaxLabPosition(ctx)
	if err != nil {
		return 0, false, err
	}
	actorID := sql.NullInt64{Int64: int64(actor), Valid: true} //nolint:gosec // an auto-increment id
	newID, err := q.InsertAdminLab(ctx, store.InsertAdminLabParams{
		Slug: slug, Title: engine.Str(def, "title"), Summary: engine.Str(def, "summary"), Briefing: engine.Str(def, "briefing"), DomainID: res.domain,
		LessonID: res.lesson, Engine: engine.Str(def, "engine"), UpdatedBy: actorID, Scenario: marshal(def["scenario"]), Solutions: marshal(def["solutions"]),
		Difficulty: uint8(engine.Int(def, "difficulty")), EstimatedMinutes: uint16(engine.Int(def, "estimated_minutes")), Position: uint16(last) + 1, //nolint:gosec // bounded by the schema
	})
	var dup *mysql.MySQLError
	if errors.As(err, &dup) && dup.Number == 1062 { // another request took the slug
		return 0, false, slugTaken()
	}
	if err != nil {
		return 0, false, err
	}
	id = uint64(newID) //nolint:gosec // an auto-increment id
	if err := q.InsertLabDraft(ctx, store.InsertLabDraftParams{LabID: id, Snapshot: marshal(def), UpdatedBy: actorID}); err != nil {
		return 0, false, err
	}
	return id, true, a.record(ctx, tx, actor, "lab.created", id, map[string]any{"slug": slug, "engine": engine.Str(def, "engine")})
}

func slugTaken() *httpx.Problem {
	return httpx.Validation(httpx.Issue{Path: "slug", Code: "slug_taken", Message: "Another lab already has this slug."})
}

// SaveDraft validates the whole working copy and stores it as the draft. Not audited.
func (a *Admin) SaveDraft(ctx context.Context, actor, id uint64, lock uint32, input engine.Obj) error {
	return inTx(ctx, a.db, a.q, func(q *store.Queries, _ *sql.Tx) error {
		return a.saveIn(ctx, q, actor, id, &lock, input, false)
	})
}

func lockOf(d store.LabDraftOfRow, has bool) uint32 {
	if !has {
		return 0
	}
	return d.LockVersion
}

func (a *Admin) draftOf(ctx context.Context, q *store.Queries, id uint64) (store.LabDraftOfRow, bool, error) {
	d, err := q.LabDraftOf(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return d, false, nil
	}
	return d, err == nil, err
}

// saveIn is a save inside a transaction: lock the row, check the lock, validate, store, own.
func (a *Admin) saveIn(ctx context.Context, q *store.Queries, actor, id uint64, lock *uint32, input engine.Obj, replay bool) error {
	if _, err := a.load(ctx, q, id, true); err != nil {
		return err
	}
	d, has, err := a.draftOf(ctx, q, id)
	if err != nil {
		return err
	}
	if lock != nil && *lock != lockOf(d, has) {
		return conflict()
	}
	def := normalizeDefinition(input)
	rep, _, err := a.check(ctx, q, def, replay)
	if err != nil {
		return err
	}
	if !rep.OK() {
		return httpx.Validation(rep.Issues()...)
	}
	return a.storeDraft(ctx, q, actor, id, has, def)
}

func (a *Admin) storeDraft(ctx context.Context, q *store.Queries, actor, id uint64, has bool, def engine.Obj) error {
	actorID := sql.NullInt64{Int64: int64(actor), Valid: true} //nolint:gosec // an auto-increment id
	var err error
	if has {
		err = q.SaveLabDraft(ctx, store.SaveLabDraftParams{Snapshot: marshal(def), UpdatedBy: actorID, LabID: id})
	} else {
		err = q.InsertLabDraft(ctx, store.InsertLabDraftParams{LabID: id, Snapshot: marshal(def), UpdatedBy: actorID})
	}
	if err != nil {
		return err
	}
	return q.TouchLab(ctx, store.TouchLabParams{UpdatedBy: actorID, ID: id}) // an admin write: the database owns the lab (D73)
}

// Check reports errors and warnings without saving; the definition is the working copy when input is empty.
func (a *Admin) Check(ctx context.Context, id uint64, input engine.Obj) (Report, error) {
	r, err := a.load(ctx, a.q, id, false)
	if err != nil {
		return Report{}, err
	}
	def := normalizeDefinition(input)
	if len(input) == 0 {
		if def, _, _, err = a.working(ctx, a.q, r); err != nil {
			return Report{}, err
		}
	}
	rep, _, err := a.check(ctx, a.q, def, true)
	return rep, err
}

// WorkingCopy is the lab's working copy and slug, for a package export.
func (a *Admin) WorkingCopy(ctx context.Context, id uint64) (slug string, def engine.Obj, err error) {
	r, err := a.load(ctx, a.q, id, false)
	if err != nil {
		return "", nil, err
	}
	def, _, _, err = a.working(ctx, a.q, r)
	return r.Slug, def, err
}

// LabID finds a lab by slug (404 when there is none).
func (a *Admin) LabID(ctx context.Context, slug string) (uint64, error) {
	id, err := a.q.LabIDBySlug(ctx, slug)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, httpx.ErrNotFound
	}
	return id, err
}

// Publish makes the draft live after replaying every solution, writing revision n+1 (D74, D75).
func (a *Admin) Publish(ctx context.Context, actor, id uint64, lock uint32, note *string, confirmRestart bool) error {
	if note != nil {
		n := strings.TrimSpace(*note)
		note = &n
		if n == "" {
			note = nil
		}
	}
	return inTx(ctx, a.db, a.q, func(q *store.Queries, tx *sql.Tx) error {
		r, err := a.load(ctx, q, id, true)
		if err != nil {
			return err
		}
		d, has, err := a.draftOf(ctx, q, id)
		if err != nil {
			return err
		}
		if lock != lockOf(d, has) {
			return conflict()
		}
		if !has {
			return httpx.Validation(httpx.Issue{Path: "lab", Code: "no_changes", Message: "There is nothing to publish: this lab has no unpublished changes."})
		}
		var snap engine.Obj
		_ = json.Unmarshal(d.Snapshot, &snap)
		def := normalizeDefinition(snap)
		rep, res, err := a.check(ctx, q, def, true)
		if err != nil {
			return err
		}
		if !rep.OK() {
			return httpx.Validation(rep.Issues()...)
		}
		live, err := a.live(ctx, q, r)
		if err != nil {
			return err
		}
		breaking := breaks(r, live, def)
		counts, err := q.LabAttemptCounts(ctx, id)
		if err != nil {
			return err
		}
		attempts := int(counts.InProgress + counts.Completed)
		if breaking && attempts > 0 && !confirmRestart {
			return httpx.Validation(httpx.Issue{Path: "confirm_restart", Code: "confirm_restart",
				Params:  map[string]any{"in_progress": counts.InProgress, "completed": counts.Completed},
				Message: fmt.Sprintf("This change restarts the lab for %d learners in progress (%d finished it before, and keep that). Confirm to publish.", counts.InProgress, counts.Completed)})
		}
		version := r.ScenarioVersion
		if breaking {
			version++
		}
		actorID := sql.NullInt64{Int64: int64(actor), Valid: true} //nolint:gosec // an auto-increment id
		if err := q.PublishLabRow(ctx, store.PublishLabRowParams{
			Title: engine.Str(def, "title"), Summary: engine.Str(def, "summary"), Briefing: engine.Str(def, "briefing"), DomainID: res.domain, LessonID: res.lesson,
			Engine: engine.Str(def, "engine"), Scenario: marshal(def["scenario"]), Solutions: marshal(def["solutions"]),
			Difficulty: uint8(engine.Int(def, "difficulty")), EstimatedMinutes: uint16(engine.Int(def, "estimated_minutes")), UpdatedBy: actorID, ScenarioVersion: version, ID: id, //nolint:gosec // bounded by the schema
		}); err != nil {
			return err
		}
		last, err := q.LastLabRevision(ctx, id)
		if err != nil {
			return err
		}
		n := sql.NullString{}
		if note != nil {
			n = sql.NullString{String: *note, Valid: true}
		}
		if err := q.InsertLabRevision(ctx, store.InsertLabRevisionParams{LabID: id, Version: uint32(last) + 1, Snapshot: marshal(def), Note: n, CreatedBy: actorID}); err != nil { //nolint:gosec // a revision count
			return err
		}
		if err := q.DeleteLabDraft(ctx, id); err != nil {
			return err
		}
		return a.record(ctx, tx, actor, "lab.published", id, map[string]any{"version": last + 1, "restarts_attempts": breaking, "attempts": attempts})
	})
}

// Discard drops unpublished changes. A lab that was never published has nothing to fall back to.
func (a *Admin) Discard(ctx context.Context, actor, id uint64) error {
	return inTx(ctx, a.db, a.q, func(q *store.Queries, tx *sql.Tx) error {
		r, err := a.load(ctx, q, id, true)
		if err != nil {
			return err
		}
		if r.Status == "draft" {
			return httpx.Validation(httpx.Issue{Path: "lab", Code: "never_published", Message: "This lab was never published, so there is nothing to go back to. Archive it instead."})
		}
		if _, has, err := a.draftOf(ctx, q, id); err != nil || !has {
			return err
		}
		if err := q.DeleteLabDraft(ctx, id); err != nil {
			return err
		}
		return a.record(ctx, tx, actor, "lab.draft_discarded", id, nil)
	})
}

// Archive hides a lab from learners (attempts are kept) or offers it again; the state it already has is a no-op.
func (a *Admin) Archive(ctx context.Context, actor, id uint64, archived bool) error {
	return inTx(ctx, a.db, a.q, func(q *store.Queries, tx *sql.Tx) error {
		r, err := a.load(ctx, q, id, true)
		if err != nil || r.IsArchived == archived {
			return err
		}
		if err := q.SetLabArchived(ctx, store.SetLabArchivedParams{IsArchived: archived, UpdatedBy: sql.NullInt64{Int64: int64(actor), Valid: true}, ID: id}); err != nil { //nolint:gosec // an auto-increment id
			return err
		}
		action := "lab.unarchived"
		if archived {
			action = "lab.archived"
		}
		return a.record(ctx, tx, actor, action, id, map[string]any{"is_archived": []any{!archived, archived}})
	})
}

// Order sets the order learners see: every lab id exactly once. The order it already has is a no-op.
func (a *Admin) Order(ctx context.Context, actor uint64, ids []uint64) error {
	return inTx(ctx, a.db, a.q, func(q *store.Queries, tx *sql.Tx) error {
		current, err := q.LockLabOrder(ctx)
		if err != nil {
			return err
		}
		sorted := slices.Clone(ids)
		slices.Sort(sorted)
		all := slices.Clone(current)
		slices.Sort(all)
		if !slices.Equal(sorted, all) {
			return httpx.Validation(httpx.Issue{Path: "ids", Code: "set_mismatch", Message: fmt.Sprintf("List every lab exactly once: expected the %d lab ids, found %d ids that do not match.", len(all), len(ids))})
		}
		if slices.Equal(ids, current) {
			return nil
		}
		for i, id := range ids {
			if err := q.SetLabPosition(ctx, store.SetLabPositionParams{Position: uint16(i + 1), ID: id}); err != nil { //nolint:gosec // bounded by the spec
				return err
			}
		}
		return a.record(ctx, tx, actor, "labs.reordered", 0, map[string]any{"lab_ids": []any{current, ids}})
	})
}

// Revision is one published version.
type Revision = apigen.LabAdminRevision

// Revisions lists the published versions, newest first.
func (a *Admin) Revisions(ctx context.Context, id uint64) ([]Revision, error) {
	if _, err := a.load(ctx, a.q, id, false); err != nil {
		return nil, err
	}
	rows, err := a.q.LabRevisionList(ctx, id)
	out := make([]Revision, len(rows))
	for i, r := range rows {
		out[i] = Revision{Id: int(r.ID), Version: int(r.Version)} //nolint:gosec // an auto-increment id
		out[i].Note.SetNull()
		if r.Note.Valid {
			out[i].Note = nullable.NewNullableWithValue(r.Note.String)
		}
		out[i].CreatedBy.SetNull()
		if r.CreatedBy.Valid {
			out[i].CreatedBy = nullable.NewNullableWithValue(int(r.CreatedBy.Int64))
		}
		out[i].CreatedAt.SetNull()
		if r.CreatedAt.Valid {
			out[i].CreatedAt = nullable.NewNullableWithValue(r.CreatedAt.Time)
		}
	}
	return out, err
}

// Restore puts a revision into the draft (checked with today's rules); the live lab is untouched.
func (a *Admin) Restore(ctx context.Context, actor, id uint64, version int, lock *uint32) error {
	return inTx(ctx, a.db, a.q, func(q *store.Queries, tx *sql.Tx) error {
		if _, err := a.load(ctx, q, id, true); err != nil {
			return err
		}
		d, has, err := a.draftOf(ctx, q, id)
		if err != nil {
			return err
		}
		if lock != nil && *lock != lockOf(d, has) {
			return conflict()
		}
		raw, err := q.LabRevisionSnapshot(ctx, store.LabRevisionSnapshotParams{LabID: id, Version: uint32(version)}) //nolint:gosec // at least 1 by the spec
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		var snap engine.Obj
		_ = json.Unmarshal(raw, &snap)
		def := normalizeDefinition(snap)
		rep, _, err := a.check(ctx, q, def, false)
		if err != nil {
			return err
		}
		if !rep.OK() {
			return httpx.Validation(rep.Issues()...)
		}
		if err := a.storeDraft(ctx, q, actor, id, has, def); err != nil {
			return err
		}
		return a.record(ctx, tx, actor, "lab.revision_restored", id, map[string]any{"version": version})
	})
}
