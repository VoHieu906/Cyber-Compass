package packages

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"cybercompass/internal/content/authoring"
	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
)

// planCourse plans a `course` package: one lesson per item of `documents`, each `{chapter, document}`
// under `target.course`. Lessons already in the course are replaced in full; new ones go into the
// named chapter. A slug may appear once.
func (s *Service) planCourse(ctx context.Context, run *Run) error {
	seen := map[string]int{}
	for i, raw := range run.Env.Documents {
		at := fmt.Sprintf("documents.%d", i)
		item, ok := raw.(map[string]any)
		if !ok {
			run.Report.add(documents.Mismatch(at, "type", "", `a lesson item {"chapter": ..., "document": {...}}`, documents.Describe(raw), map[string]any{"chapter": 1, "document": map[string]any{"slug": "a-lesson"}}))
			continue
		}
		run.Report.add(closed(item, at, []string{"chapter", "document"}, "a course lesson item")...)
		doc, ok := item["document"].(map[string]any)
		if !ok {
			found := "no document field"
			if v, has := item["document"]; has {
				found = documents.Describe(v)
			}
			run.Report.add(documents.Mismatch(at+".document", "type", "", "a lesson document {slug, title, sections, ...}", found, nil))
			continue
		}
		if slug, ok := doc["slug"].(string); ok {
			if first, dup := seen[slug]; dup {
				run.Report.add(documents.Mismatch(at+".document.slug", "duplicate_document", "A course package holds each lesson once.", "a slug used once in the package", fmt.Sprintf("%q again (first at documents.%d)", slug, first), nil))
				continue
			}
			seen[slug] = i
		}
		j := job{typ: "lesson", slug: doc["slug"], slugAt: at + ".document.slug", doc: doc, docAt: at + ".document",
			course: run.Env.Target["course"], courseAt: "target.course", chapter: item["chapter"], chapterAt: at + ".chapter"}
		if err := s.planJob(ctx, run, j); err != nil {
			return err
		}
	}
	return nil
}

// ---- lab packages (D81) ----

// LabFields are the fields of a lab's definition a lab package may carry besides `slug`.
var LabFields = []string{"title", "summary", "briefing", "domain", "lesson", "engine", "difficulty", "estimated_minutes", "scenario", "solutions"}

// Labs is what the lab package kind needs from the labs module (wired in internal/app: the content
// module never imports labs). A lab is a decoded JSON definition.
type Labs interface {
	// PlanLab merges fields over the working copy of the lab with this slug (a new lab starts empty),
	// validates the result with the replay of every solution and decoy, and describes it.
	PlanLab(ctx context.Context, slug string, fields map[string]any) (LabPlan, error)
	// ImportLabIn stores def as the lab's draft inside tx, creating the lab (status draft) when there is
	// none; lock is the draft's lock version the plan saw. It records `lab.package_imported`.
	ImportLabIn(ctx context.Context, tx *sql.Tx, actor uint64, slug string, def map[string]any, lock uint32, audit map[string]any) (id uint64, err error)
	// LabWorkingCopy is a lab's slug, working copy and its fingerprint (64 hex digits), for an export.
	LabWorkingCopy(ctx context.Context, id uint64) (slug string, def map[string]any, fingerprint string, err error)
	// LabExample is a short valid value for the place `path` names in a lab of this engine (from the
	// engine's starter), or nil.
	LabExample(engine, path string) any
}

// labFieldExamples are valid values for the fields a definition has apart from the engine's scenario and solutions.
var labFieldExamples = map[string]any{
	"title": "Review a vulnerable profile page", "summary": "Read a small PHP page and decide whether it can ship.", "briefing": "A pull request adds a page. You are the reviewer. Everything here is a simulation.",
	"domain": "web-security", "lesson": nil, "difficulty": 2, "estimated_minutes": 15,
	"solutions": map[string]any{"solutions": []any{map[string]any{"name": "Direct route", "actions": []any{}}}, "decoys": []any{}},
}

// LabPlan is a planned lab package.
type LabPlan struct {
	ID          uint64
	Exists      bool
	Lock        uint32 // the draft's lock version now (0 without a draft)
	Title       string
	Fingerprint string // the working copy's before the package, 64 hex digits; "" for a new lab
	After       string // the planned definition's
	Definition  map[string]any
	Issues      []httpx.Issue // paths inside the definition (`scenario.checkpoints.0.path`)
	Warnings    []httpx.Issue
	Fields      []FieldChange
	Breaking    bool
}

// RegisterLabs adds the `lab` kind (D81).
func (s *Service) RegisterLabs(l Labs) {
	s.labs = l
	s.Register(Kind{Name: "lab", Base: []string{"lab_fingerprint"}, Body: "document", Plan: s.planLab})
}

func (s *Service) planLab(ctx context.Context, run *Run) error {
	rep, doc := run.Report, run.Env.Document
	slug, _ := doc["slug"].(string)
	if !labSlug(slug) {
		found := "no slug"
		if v, has := doc["slug"]; has {
			found = documents.Describe(v)
		}
		rep.add(documents.Mismatch("document.slug", "slug", "A lab is named by its slug.", "lowercase words joined by single hyphens, at most 120 characters", found, "review-a-vulnerable-profile-page"))
		return nil
	}
	rep.add(closed(doc, "document", append([]string{"slug"}, LabFields...), "a lab document")...)
	fields := map[string]any{}
	for _, f := range LabFields {
		if v, has := doc[f]; has {
			fields[f] = v
		}
	}
	p, err := s.labs.PlanLab(ctx, slug, fields)
	if err != nil {
		return err
	}
	engineKey, _ := p.Definition["engine"].(string)
	for _, is := range p.Issues {
		if _, has := is.Params["example"]; !has {
			ex, top := labFieldExamples[is.Path]
			if !top {
				ex = s.labs.LabExample(engineKey, is.Path)
			}
			is = documents.WithExample(is, ex)
		}
		is.Path = join("document", is.Path)
		rep.add(is)
	}
	for _, w := range p.Warnings {
		rep.warn(join("document", w.Path), w.Code, w.Message)
	}
	before := ""
	if p.Exists {
		before = p.Fingerprint[:16]
	}
	if given, ok := run.Env.Base["lab_fingerprint"].(string); ok && p.Exists && given != before {
		rep.warn("base", "stale_base", fmt.Sprintf("This lab was written against an older version of %q: it changed since it was exported. Check the preview carefully.", slug))
	}
	if p.Breaking {
		rep.warn("document.scenario", "breaking", "This lab is published and the package changes its scenario: publishing the draft restarts the attempts in progress (D75).")
	}
	if p.Exists && p.Lock > 0 {
		rep.warn("document.slug", "has_draft", "The lab has unpublished changes; the package replaces them with the working copy it changes.")
	}
	dr := DocReport{Type: "lab", Slug: slug, Title: p.Title, IsNew: !p.Exists, LockVersion: p.Lock, Changes: []Change{}, Fields: p.Fields, Breaking: p.Breaking}
	if p.Exists {
		id := p.ID
		dr.ID = &id
		dr.Fingerprint = &before
	}
	after := ""
	if p.After != "" {
		after = p.After[:16]
	}
	run.Docs = append(run.Docs, &DocPlan{Type: "lab", Slug: slug, ID: p.ID, IsNew: !p.Exists, Title: p.Title, Lock: p.Lock, After: after,
		Unchanged: p.Exists && p.Fingerprint == p.After, Lab: p.Definition})
	rep.Documents = append(rep.Documents, dr)
	return nil
}

func labSlug(s string) bool {
	return s != "" && len(s) <= 120 && keyPattern(s)
}

func (s *Service) writeLab(ctx context.Context, tx *sql.Tx, actor uint64, env *Envelope, d *DocPlan) (uint64, error) {
	if d.Unchanged {
		return d.ID, nil
	}
	audit := map[string]any{"kind": env.Kind, "created": d.IsNew, "fingerprint": d.After}
	if env.Generator != "" {
		audit["generator"] = strings.TrimSpace(env.Generator)
	}
	return s.labs.ImportLabIn(ctx, tx, actor, d.Slug, d.Lab, d.Lock, audit)
}

// ExportLab writes a lab's working copy as a `lab` package (it holds the scenario and the
// solutions: answers). It audits `lab.package_exported` in the same transaction.
func (s *Service) ExportLab(ctx context.Context, actor, id uint64) (*Exported, error) {
	var out *Exported
	err := authoring.InTx(ctx, s.db, func(_ *store.Queries, tx *sql.Tx) error {
		slug, def, fp, err := s.labs.LabWorkingCopy(ctx, id)
		if err != nil {
			return err
		}
		exp := exportEnvelope{Format: Format, FormatVersion: FormatVersion, Kind: "lab", Generator: "CyberCompass export, " + time.Now().UTC().Format("2006-01-02"),
			Target: map[string]any{}, Base: map[string]any{"lab_fingerprint": fp[:16]},
			Document: labDocument{Slug: slug, Title: def["title"], Summary: def["summary"], Briefing: def["briefing"], Domain: def["domain"], Lesson: def["lesson"],
				Engine: def["engine"], Difficulty: def["difficulty"], EstimatedMinutes: def["estimated_minutes"], Scenario: def["scenario"], Solutions: def["solutions"]}}
		if out, err = encodeExport(&built{env: exp, filename: slug + ".ccpkg.json"}); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, authoring.Entry{Actor: actor, Action: "lab.package_exported", SubjectType: "lab", SubjectID: id, Changes: map[string]any{"fingerprint": fp[:16]}})
	})
	return out, err
}
