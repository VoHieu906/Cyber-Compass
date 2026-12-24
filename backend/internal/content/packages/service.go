package packages

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"cybercompass/internal/content/authoring"
	"cybercompass/internal/content/blocks"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/storage"
)

// Service reads, checks, imports and exports packages and builds the course overview.
type Service struct {
	db    *sql.DB
	reg   *blocks.Registry
	auth  *authoring.Service
	audit authoring.Auditor
	disk  storage.Disk // where a bundle's images are stored (the uploads disk)
	labs  Labs
	kinds map[string]Kind
	order []string
}

// New builds the service with the lesson, post and course kinds registered; RegisterLabs adds `lab`.
func New(db *sql.DB, reg *blocks.Registry, auth *authoring.Service, audit authoring.Auditor, disk storage.Disk) *Service {
	s := &Service{db: db, reg: reg, auth: auth, audit: audit, disk: disk, kinds: map[string]Kind{}}
	s.registerDocumentKinds()
	return s
}

// Register adds a kind of package (Phase 11c: `course`, `lab`).
func (s *Service) Register(k Kind) {
	if _, dup := s.kinds[k.Name]; !dup {
		s.order = append(s.order, k.Name)
	}
	s.kinds[k.Name] = k
}

// KindNames lists the registered kinds in registration order.
func (s *Service) KindNames() []string { return append([]string(nil), s.order...) }

// Source is a package to read: the bytes of a `.ccpkg.json`, or an opened zip bundle.
type Source struct {
	Data    []byte
	Bundle  *Bundle
	Options Options
}

// Check reads and plans a package and answers the report. It reads the database and writes nothing.
func (s *Service) Check(ctx context.Context, data []byte) (*Report, error) {
	return s.CheckSource(ctx, Source{Data: data})
}

// CheckSource is Check for a json file or a zip bundle.
func (s *Service) CheckSource(ctx context.Context, src Source) (*Report, error) {
	rep, _, err := s.plan(ctx, store.New(s.db), false, src)
	return rep, err
}

func (s *Service) plan(ctx context.Context, q *store.Queries, lock bool, src Source) (*Report, *Run, error) {
	ctx = authoring.WithImport(ctx) // block problems are kept as broken blocks, not refused (D105)
	rep := &Report{}
	var env *Envelope
	var issues []httpx.Issue
	if src.Bundle == nil {
		env, issues = s.Read(src.Data)
		if env == nil {
			rep.fillIdentity(src.Data)
		}
	} else {
		root, found := src.Bundle.Manifest()
		obj, isObj := root.(map[string]any)
		switch {
		case isObj:
			rep.fillFrom(obj)
			env, issues = s.readRoot(obj, true)
			issues = append(found, issues...)
			if len(found) > 0 {
				env = nil // a reference that cannot be resolved leaves holes the planner would misreport
			}
		default:
			issues = found
		}
	}
	if env != nil {
		k := env.Kind
		rep.Kind = &k
		if env.Generator != "" {
			g := env.Generator
			rep.Generator = &g
		}
	}
	if len(issues) > 0 {
		rep.add(issues...)
		rep.finish()
		return rep, nil, nil
	}
	media, err := newMediaPlan(ctx, q, src.Bundle)
	if err != nil {
		return nil, nil, err
	}
	run := &Run{S: s, Q: q, Lock: lock, Env: env, Report: rep, Media: media, Opts: src.Options}
	if err := s.kinds[env.Kind].Plan(run.Media.context(ctx), run); err != nil {
		return nil, nil, err
	}
	rep.finish()
	return rep, run, nil
}

// fillIdentity names the kind and generator of a package whose envelope was refused, when they can be read.
func (r *Report) fillIdentity(data []byte) {
	root, issues := parse(data)
	if len(issues) > 0 {
		return
	}
	r.fillFrom(root.(map[string]any))
}

func (r *Report) fillFrom(obj map[string]any) {
	if k, ok := obj["kind"].(string); ok && len(k) <= 40 {
		r.Kind = &k
	}
	if g, ok := obj["generator"].(string); ok && len(g) <= MaxGenerator {
		r.Generator = &g
	}
}

// Import applies a package to the drafts: it plans again in one transaction with the documents'
// rows locked, refuses everything when anything is wrong (422, the report's issues) or when a
// document changed since the preview (expected maps "type:slug" to the lock version the preview
// showed; nil skips the check), and otherwise stores every changed document as its draft and writes
// one audit entry each. It never publishes. The report is returned even when the import is refused.
func (s *Service) Import(ctx context.Context, actor uint64, data []byte, expected map[string]uint32) (*Report, error) {
	return s.ImportSource(ctx, actor, Source{Data: data}, expected, nil)
}

// ImportSource is Import for a json file or a zip bundle; a bundle's images are stored in the same
// transaction as the drafts that name them. `commit`, when given, runs last inside that transaction
// with the finished report: the transfer that applies the package records that it did so there, so
// the content and the fact that it was applied stand or fall together.
func (s *Service) ImportSource(ctx context.Context, actor uint64, src Source, expected map[string]uint32, commit func(ctx context.Context, tx *sql.Tx, rep *Report) error) (*Report, error) {
	var rep *Report
	var written []string
	ctx = authoring.WithImport(ctx) // the drafts keep the broken blocks the plan reported (D105)
	err := authoring.InTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) error {
		written = nil
		r, run, err := s.plan(ctx, q, true, src)
		if err != nil {
			return err
		}
		rep = r
		if !r.Valid {
			return httpx.Validation(r.Issues...)
		}
		for _, d := range run.Docs {
			if want, ok := expected[d.Type+":"+d.Slug]; ok && want != d.Lock {
				return httpx.NewProblem(http.StatusConflict).WithCode("conflict",
					fmt.Sprintf("The %s %q changed since this preview. Check the package again to see the current changes.", d.Type, d.Slug))
			}
		}
		if written, err = run.Media.store(ctx, q, s.disk, actor); err != nil {
			return err
		}
		if err := s.writeCourseStructure(ctx, q, tx, actor, run); err != nil { // the course and its chapters, before the lessons that go in them
			return err
		}
		for i, d := range run.Docs {
			id, err := s.write(ctx, q, tx, actor, run.Env, d)
			if err != nil {
				return err
			}
			rep.Documents[i].ID = &id
		}
		if err := s.writeCourseMap(ctx, q, tx, actor, run); err != nil { // the map, once its lessons exist
			return err
		}
		if commit != nil {
			return commit(ctx, tx, rep)
		}
		return nil
	})
	if err != nil {
		for _, name := range written { // images of an import that did not happen
			_ = s.disk.Delete(context.WithoutCancel(ctx), name)
		}
	}
	return rep, err
}

func (s *Service) write(ctx context.Context, q *store.Queries, tx *sql.Tx, actor uint64, env *Envelope, d *DocPlan) (uint64, error) {
	if d.Type == "lab" {
		return s.writeLab(ctx, tx, actor, env, d)
	}
	wf := s.auth.Lessons()
	if d.Type == "post" {
		wf = s.auth.Posts()
	}
	if d.Unchanged {
		return d.ID, nil
	}
	id, lock := d.ID, d.Lock
	if d.IsNew {
		var err error
		if d.Type == "lesson" {
			id, err = s.auth.CreateLessonIn(ctx, q, tx, actor, d.ChapterID, d.Title, d.Slug)
		} else {
			id, err = s.auth.CreatePostIn(ctx, q, tx, actor, d.Title, d.Slug)
		}
		if err != nil {
			return 0, err
		}
		lock = 1 // a new document starts with its first draft
	}
	if err := wf.SaveIn(ctx, q, actor, id, lock, d.Input); err != nil {
		return 0, err
	}
	changes := map[string]any{
		"kind": env.Kind, "created": d.IsNew, "fingerprint": d.After,
		"sections": map[string]any{"added": d.Added, "replaced": d.Replaced, "removed": d.Removed},
	}
	if env.Generator != "" {
		changes["generator"] = strings.TrimSpace(env.Generator)
	}
	return id, s.audit.Record(ctx, tx, authoring.Entry{Actor: actor, Action: d.Type + ".package_imported", SubjectType: d.Type, SubjectID: id, Changes: changes})
}

// the editor's field names for the package's, per document type
var (
	lessonFields = [][2]string{{"slug", "slug"}, {"title", "title"}, {"minutes", "estimated_minutes"}, {"summary", "summary"}, {"objectives", "objectives"}, {"takeaways", "key_takeaways"}, {"resources", "resources"}}
	postFields   = [][2]string{{"slug", "slug"}, {"title", "title"}, {"summary", "summary"}, {"tags", "tags"}, {"cover", "cover"}}
)

func (s *Service) registerDocumentKinds() {
	plan := func(typ string) func(context.Context, *Run) error {
		return func(ctx context.Context, run *Run) error { return s.planDocumentKind(ctx, run, typ) }
	}
	s.Register(Kind{Name: "lesson", Target: []string{"course", "chapter"}, Base: []string{"lesson_fingerprint"}, Body: "document", Plan: plan("lesson")})
	s.Register(Kind{Name: "lesson-sections", Target: []string{"lesson", "course", "chapter"}, Base: []string{"lesson_fingerprint"}, Body: "operations", Plan: plan("lesson")})
	s.Register(Kind{Name: "post", Target: nil, Base: []string{"post_fingerprint"}, Body: "document", Plan: plan("post")})
	s.Register(Kind{Name: "post-sections", Target: []string{"post"}, Base: []string{"post_fingerprint"}, Body: "operations", Plan: plan("post")})
	s.Register(Kind{Name: "course", Target: []string{"course"}, Body: "documents", Extra: []string{"course", "chapters", "graph"}, ZipOnly: true, Plan: s.planCourse})
}

// IDBySlug finds a lesson ("lesson"), post ("post") or course ("course") by slug, for the command
// line, which names documents by slug. A missing one is a 404.
func (s *Service) IDBySlug(ctx context.Context, typ, slug string) (uint64, error) {
	q := store.New(s.db)
	var (
		id  uint64
		err error
	)
	switch typ {
	case "lesson":
		var r store.LessonBySlugRow
		r, err = q.LessonBySlug(ctx, slug)
		id = r.ID
	case "post":
		var r store.PostBySlugRow
		r, err = q.PostBySlug(ctx, slug)
		id = r.ID
	default:
		id, err = q.CourseIDBySlug(ctx, slug)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return 0, httpx.ErrNotFound
	}
	return id, err
}
