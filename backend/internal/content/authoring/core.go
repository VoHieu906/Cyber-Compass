// Package authoring is the admin side of block documents (ARCHITECTURE §6.7): the working copy and
// its lock, validation keyed by body path, publishing with revisions, restore and discard, shared
// by lessons and (Phase 10b) posts. A document type supplies a Repo (its twin tables) and a Copy
// (its snapshot rules); Workflow runs the rules once for both.
package authoring

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"slices"

	"github.com/go-sql-driver/mysql"

	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
)

// Snapshot is a document's working copy or a revision, as stored: metadata plus
// `sections [{uuid, type, heading, payload, sources}]`. Values are JSON-native (maps, slices,
// float64, strings), so two snapshots compare with reflect.DeepEqual.
type Snapshot = map[string]any

// Entry is one audit entry (the content-local shape of admin's entry).
type Entry struct {
	Actor       uint64
	Action      string
	SubjectType string
	SubjectID   uint64
	Changes     map[string]any
}

// Auditor writes an audit entry inside the caller's transaction (implemented over admin.Service.Record).
type Auditor interface {
	Record(ctx context.Context, tx *sql.Tx, e Entry) error
}

// Announcer queues the message that tells learners about new lessons of one course, inside the
// caller's transaction (implemented by notifications.Service).
type Announcer interface {
	AnnounceLessons(ctx context.Context, tx *sql.Tx, lessonIDs []uint64) error
}

// Previewer serializes sections the way readers receive them (images resolved, 3D code withheld).
type Previewer interface {
	Preview(ctx context.Context, sections []documents.SectionRow) ([]map[string]any, error)
}

// Doc is the live row of a document, as far as the workflow needs it.
type Doc struct {
	ID        uint64
	Slug      string
	Status    string
	Published bool // it was published at least once
}

// Draft is a document's draft row.
type Draft struct {
	Snapshot Snapshot
	Lock     uint32
}

// Repo is the access to one document type's twin tables. q is already bound to the transaction.
type Repo interface {
	// Name is the audit subject type and action prefix: "lesson" or "post".
	Name() string
	MaxSections() int
	// Lock reads the document row FOR UPDATE; an unknown id is httpx.ErrNotFound.
	Lock(ctx context.Context, q *store.Queries, id uint64) (Doc, error)
	// Draft is the draft row, nil when there is none.
	Draft(ctx context.Context, q *store.Queries, id uint64) (*Draft, error)
	// SaveDraft inserts the draft (lock 1) or replaces it and bumps its lock.
	SaveDraft(ctx context.Context, q *store.Queries, id uint64, exists bool, snap Snapshot, actor uint64) error
	DeleteDraft(ctx context.Context, q *store.Queries, id uint64) error
	LastVersion(ctx context.Context, q *store.Queries, id uint64) (int, error)
	AddRevision(ctx context.Context, q *store.Queries, id uint64, version int, snap Snapshot, note *string, actor uint64) error
	// Revision is httpx.ErrNotFound for an unknown version.
	Revision(ctx context.Context, q *store.Queries, id uint64, version int) (Snapshot, error)
	// ForeignSections are those of uuids that are live sections of another document.
	ForeignSections(ctx context.Context, q *store.Queries, id uint64, uuids []string) (map[string]bool, error)
	WriteSections(ctx context.Context, q *store.Queries, id uint64, rows []documents.SectionRow) error
}

// Copy is the part of a document type that differs: what its snapshot holds.
type Copy interface {
	// FromLive builds the working copy of a document with no draft.
	FromLive(ctx context.Context, q *store.Queries, doc Doc) (Snapshot, error)
	// Validate builds a snapshot from request-shaped input (sections carry `id`, not `uuid`):
	// the snapshot, or issues keyed by body path.
	Validate(ctx context.Context, q *store.Queries, doc Doc, input map[string]any) (Snapshot, []httpx.Issue, error)
	// Apply writes the snapshot's metadata to the live row (and extras such as an architecture),
	// not its sections.
	Apply(ctx context.Context, q *store.Queries, doc Doc, snap Snapshot, actor uint64) error
}

// Workflow runs save, publish, restore and discard for one document type.
type Workflow struct {
	DB    *sql.DB
	Repo  Repo
	Copy  Copy
	Audit Auditor
}

// InTx runs fn in a transaction, committed when fn returns nil.
func InTx(ctx context.Context, db *sql.DB, fn func(q *store.Queries, tx *sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	if err := fn(store.New(tx), tx); err != nil {
		return err
	}
	return tx.Commit()
}

const (
	mysqlDeadlock   = 1213
	publishAttempts = 8
)

// inPublishTx is InTx that starts again when MySQL ended the transaction to break a deadlock: two
// publishes of different new documents wait for each other's gap in the sections table. fn may run
// more than once, so it changes nothing outside its transaction but its own results.
func inPublishTx(ctx context.Context, db *sql.DB, fn func(q *store.Queries, tx *sql.Tx) error) error {
	for attempt := 1; ; attempt++ {
		err := InTx(ctx, db, fn)
		var failure *mysql.MySQLError
		if attempt == publishAttempts || !errors.As(err, &failure) || failure.Number != mysqlDeadlock {
			return err
		}
	}
}

// Normalize makes a snapshot JSON-native (whole numbers as float64, typed slices as []any).
func Normalize(s Snapshot) (Snapshot, error) {
	raw, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	var out Snapshot
	err = json.Unmarshal(raw, &out)
	return out, err
}

func conflict(name string) *httpx.Problem {
	return httpx.NewProblem(http.StatusConflict).WithCode("conflict",
		"Someone else changed this "+name+" since you opened it. Reload to see their changes, then make yours again.")
}

// current is the working copy: the draft's snapshot, else the live one.
func (w *Workflow) current(ctx context.Context, q *store.Queries, doc Doc, draft *Draft) (Snapshot, error) {
	if draft != nil {
		return draft.Snapshot, nil
	}
	return w.Copy.FromLive(ctx, q, doc)
}

// Current is the working copy and its lock version (0 without a draft), read without a lock.
func (w *Workflow) Current(ctx context.Context, q *store.Queries, doc Doc) (Snapshot, uint32, bool, error) {
	draft, err := w.Repo.Draft(ctx, q, doc.ID)
	if err != nil {
		return nil, 0, false, err
	}
	snap, err := w.current(ctx, q, doc, draft)
	if draft == nil {
		return snap, 0, false, err
	}
	return snap, draft.Lock, true, err
}

func lockOf(d *Draft) uint32 {
	if d == nil {
		return 0
	}
	return d.Lock
}

// Save validates the whole working copy and stores it as the draft. Not audited.
func (w *Workflow) Save(ctx context.Context, actor, id uint64, lock uint32, input map[string]any) error {
	return InTx(ctx, w.DB, func(q *store.Queries, _ *sql.Tx) error {
		return w.SaveIn(ctx, q, actor, id, lock, input)
	})
}

// SaveIn is Save inside the caller's transaction (q is bound to it): packages store a draft in the
// transaction of their audit entry.
func (w *Workflow) SaveIn(ctx context.Context, q *store.Queries, actor, id uint64, lock uint32, input map[string]any) error {
	doc, err := w.Repo.Lock(ctx, q, id)
	if err != nil {
		return err
	}
	draft, err := w.Repo.Draft(ctx, q, id)
	if err != nil {
		return err
	}
	if lockOf(draft) != lock {
		return conflict(w.Repo.Name())
	}
	cur, err := w.current(ctx, q, doc, draft)
	if err != nil {
		return err
	}
	snap, issues, err := w.Copy.Validate(WithStored(ctx, cur), q, doc, input)
	if err != nil || len(issues) > 0 {
		return orValidation(err, issues)
	}
	return w.Repo.SaveDraft(ctx, q, id, draft != nil, snap, actor)
}

// Publish makes the working copy live and writes revision n+1.
func (w *Workflow) Publish(ctx context.Context, actor, id uint64, lock uint32, note *string) error {
	return inPublishTx(ctx, w.DB, func(q *store.Queries, tx *sql.Tx) error {
		doc, err := w.Repo.Lock(ctx, q, id)
		if err != nil {
			return err
		}
		draft, err := w.Repo.Draft(ctx, q, id)
		if err != nil {
			return err
		}
		if lockOf(draft) != lock {
			return conflict(w.Repo.Name())
		}
		cur, err := w.current(ctx, q, doc, draft)
		if err != nil {
			return err
		}
		return w.publishIn(ctx, q, tx, actor, doc, draft != nil, cur, note)
	})
}

// publishIn makes cur, the working copy of a locked document, live as revision n+1, with its audit entry.
func (w *Workflow) publishIn(ctx context.Context, q *store.Queries, tx *sql.Tx, actor uint64, doc Doc, hasDraft bool, cur Snapshot, note *string) error {
	snap, issues, err := w.Copy.Validate(WithStored(ctx, cur), q, doc, ToInput(cur))
	if err != nil || len(issues) > 0 {
		return orValidation(err, issues)
	}
	if issues := Publishable(snap); len(issues) > 0 {
		return httpx.Validation(issues...)
	}
	if err := w.Copy.Apply(ctx, q, doc, snap, actor); err != nil {
		return err
	}
	if err := w.Repo.WriteSections(ctx, q, doc.ID, SnapshotSections(snap)); err != nil {
		return err
	}
	last, err := w.Repo.LastVersion(ctx, q, doc.ID)
	if err != nil {
		return err
	}
	if err := w.Repo.AddRevision(ctx, q, doc.ID, last+1, snap, note, actor); err != nil {
		return err
	}
	if hasDraft {
		if err := w.Repo.DeleteDraft(ctx, q, doc.ID); err != nil {
			return err
		}
	}
	changes := map[string]any{"version": last + 1}
	if note != nil {
		changes["note"] = *note
	}
	return w.Audit.Record(ctx, tx, Entry{Actor: actor, Action: w.Repo.Name() + ".published", SubjectType: w.Repo.Name(), SubjectID: doc.ID, Changes: changes})
}

// Restore copies a revision into the draft; the live document is untouched.
func (w *Workflow) Restore(ctx context.Context, actor, id uint64, lock uint32, version int) error {
	return InTx(ctx, w.DB, func(q *store.Queries, tx *sql.Tx) error {
		doc, err := w.Repo.Lock(ctx, q, id)
		if err != nil {
			return err
		}
		draft, err := w.Repo.Draft(ctx, q, id)
		if err != nil {
			return err
		}
		if lockOf(draft) != lock {
			return conflict(w.Repo.Name())
		}
		rev, err := w.Repo.Revision(ctx, q, id, version)
		if err != nil {
			return err
		}
		snap, issues, err := w.Copy.Validate(WithStored(ctx, rev), q, doc, ToInput(rev))
		if err != nil || len(issues) > 0 {
			return orValidation(err, issues)
		}
		if err := w.Repo.SaveDraft(ctx, q, id, draft != nil, snap, actor); err != nil {
			return err
		}
		return w.Audit.Record(ctx, tx, Entry{Actor: actor, Action: w.Repo.Name() + ".revision_restored", SubjectType: w.Repo.Name(), SubjectID: id, Changes: map[string]any{"version": version}})
	})
}

// Discard drops unpublished changes. A never-published document has nothing to fall back to
// (422 never_published); with no draft it does nothing.
func (w *Workflow) Discard(ctx context.Context, actor, id uint64) error {
	return InTx(ctx, w.DB, func(q *store.Queries, tx *sql.Tx) error {
		doc, err := w.Repo.Lock(ctx, q, id)
		if err != nil {
			return err
		}
		if !doc.Published {
			return httpx.Validation(httpx.Issue{Path: w.Repo.Name(), Code: "never_published",
				Message: "This " + w.Repo.Name() + " was never published, so there is nothing to go back to. Delete it instead."})
		}
		draft, err := w.Repo.Draft(ctx, q, id)
		if err != nil || draft == nil {
			return err
		}
		if err := w.Repo.DeleteDraft(ctx, q, id); err != nil {
			return err
		}
		return w.Audit.Record(ctx, tx, Entry{Actor: actor, Action: w.Repo.Name() + ".draft_discarded", SubjectType: w.Repo.Name(), SubjectID: id})
	})
}

func orValidation(err error, issues []httpx.Issue) error {
	if err != nil {
		return err
	}
	return httpx.Validation(issues...)
}

// Publishable are the issues that keep a valid snapshot from being published: a summary and at
// least one section.
func Publishable(snap Snapshot) []httpx.Issue {
	var issues []httpx.Issue
	if s, _ := snap["summary"].(string); documents.Trim(s) == "" {
		issues = append(issues, httpx.Issue{Path: "summary", Code: "required", Message: "Write a summary before publishing."})
	}
	if l, _ := snap["sections"].([]any); len(l) == 0 {
		issues = append(issues, httpx.Issue{Path: "sections", Code: "min_items", Params: map[string]any{"min": 1}, Message: "Add at least one section before publishing."})
	}
	return issues
}

// ToInput turns a snapshot into the request shape Validate takes (sections carry `id`).
func ToInput(snap Snapshot) map[string]any {
	in := make(map[string]any, len(snap))
	for k, v := range snap {
		in[k] = v
	}
	list, _ := snap["sections"].([]any)
	sections := make([]any, len(list))
	for i, s := range list {
		m, _ := s.(map[string]any)
		sections[i] = map[string]any{"id": m["uuid"], "type": m["type"], "heading": m["heading"], "heading_level": m["heading_level"], "payload": m["payload"], "sources": m["sources"]}
	}
	in["sections"] = sections
	return in
}

// SectionsToSnapshot is the stored shape of validated sections.
func SectionsToSnapshot(rows []documents.SectionRow) []any {
	out := make([]any, len(rows))
	for i, r := range rows {
		var heading any
		if r.Heading != nil {
			heading = *r.Heading
		}
		sec := map[string]any{"uuid": r.UUID, "type": r.Type, "heading": heading, "payload": r.Payload, "sources": r.Sources}
		if level := documents.Deeper(r.HeadingLevel); level != nil {
			sec["heading_level"] = level // level 1 is left out, so snapshots without levels stay as they were
		}
		if len(r.Issues) > 0 {
			sec["issues"] = r.Issues
		}
		out[i] = sec
	}
	return out
}

// SnapshotSections reads the sections of a snapshot back into rows.
func SnapshotSections(snap Snapshot) []documents.SectionRow {
	list, _ := snap["sections"].([]any)
	rows := make([]documents.SectionRow, len(list))
	for i, s := range list {
		m, _ := s.(map[string]any)
		r := documents.SectionRow{Payload: m["payload"], Sources: m["sources"]}
		r.UUID, _ = m["uuid"].(string)
		r.Type, _ = m["type"].(string)
		if h, ok := m["heading"].(string); ok {
			r.Heading = &h
		}
		r.HeadingLevel = documents.LevelOf(m["heading_level"])
		r.Issues = snapshotIssues(m["issues"])
		rows[i] = r
	}
	return rows
}

// snapshotIssues reads a section's stored issues (JSON-native in a snapshot, typed when fresh).
func snapshotIssues(v any) []httpx.Issue {
	switch x := v.(type) {
	case nil:
		return nil
	case []httpx.Issue:
		return x
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out []httpx.Issue
	if json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return out
}

// Changes is what a revision changed against the version before (computed on read).
type Changes struct {
	Initial  bool
	Fields   []string
	Sections SectionChanges
}

// SectionChanges counts section changes between two versions.
type SectionChanges struct {
	Added, Removed, Edited int
	Reordered              bool
}

// Compare summarises after against before (nil before: the first version).
func Compare(before, after Snapshot) Changes {
	asList := func(s Snapshot) []map[string]any {
		var out []map[string]any
		l, _ := s["sections"].([]any)
		for _, x := range l {
			m, _ := x.(map[string]any)
			out = append(out, m)
		}
		return out
	}
	if before == nil {
		return Changes{Initial: true, Fields: []string{}, Sections: SectionChanges{Added: len(asList(after))}}
	}
	keys := map[string]bool{}
	for k := range before {
		keys[k] = true
	}
	for k := range after {
		keys[k] = true
	}
	delete(keys, "sections")
	fields := []string{}
	for k := range keys {
		if !reflect.DeepEqual(before[k], after[k]) {
			fields = append(fields, k)
		}
	}
	slices.Sort(fields)
	old := map[string]map[string]any{}
	var oldOrder, newOrder []string
	for _, s := range asList(before) {
		id, _ := s["uuid"].(string)
		old[id] = s
	}
	var c SectionChanges
	seen := map[string]bool{}
	for _, s := range asList(after) {
		id, _ := s["uuid"].(string)
		seen[id] = true
		o, ok := old[id]
		if !ok {
			c.Added++
			continue
		}
		newOrder = append(newOrder, id)
		// A snapshot without `sources` equals one with null.
		if !reflect.DeepEqual(withSources(o), withSources(s)) {
			c.Edited++
		}
	}
	for _, s := range asList(before) {
		id, _ := s["uuid"].(string)
		if !seen[id] {
			c.Removed++
		} else {
			oldOrder = append(oldOrder, id)
		}
	}
	c.Reordered = !slices.Equal(oldOrder, newOrder)
	return Changes{Fields: fields, Sections: c}
}

func withSources(m map[string]any) map[string]any {
	if _, ok := m["sources"]; ok {
		return m
	}
	c := make(map[string]any, len(m)+1)
	for k, v := range m {
		c[k] = v
	}
	c["sources"] = nil
	return c
}

var errNotFound = httpx.ErrNotFound

func notFoundOr(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return errNotFound
	}
	return err
}
