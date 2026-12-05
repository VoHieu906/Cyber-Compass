package packages

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"cybercompass/internal/content/authoring"
	"cybercompass/internal/content/coursemap"
	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/store"
)

// A `course` package (ARCHITECTURE §6.9): one lesson per item of `documents`, each `{chapter, document}`
// under `target.course`, and optionally the course itself (`course`), its `chapters` and its map
// (`graph`). Lessons already in the course are replaced in full; new ones go into the named chapter.
// A slug may appear once. Planning writes nothing: the course, the chapters and the map a package
// would create are only described here (coursePlan) and written by writeCourseStructure and
// writeCourseMap inside the import's transaction, so nothing is half-created.

const chapterTitleSchema = "content/course.schema.json#/properties/chapters/items/properties/title"

// coursePlan is what a course package does to the course itself.
type coursePlan struct {
	Slug        string
	ID          uint64 // 0 while the course is new
	Create      bool
	Update      bool
	Fields      map[string]any // the metadata to write (create or update)
	NewChapters []string       // titles to add at the end, in order
	Graph       map[string]any // the cleaned map to write; nil writes none
}

// chapterRef is a chapter a lesson may name: one of the course's, or one the package creates (ID 0).
type chapterRef struct {
	ID    uint64
	Title string
}

func (s *Service) planCourse(ctx context.Context, run *Run) error {
	q, rep := run.Q, run.Report
	slug, _ := run.Env.Target["course"].(string)
	if slug == "" {
		rep.add(documents.Mismatch("target.course", "required", "A course package names its course.", `"target": {"course": "<course slug>"}`, "no course", "computer-architecture-101"))
		return nil
	}
	cp := &coursePlan{Slug: slug}
	run.Course = cp
	out := &CourseReport{Slug: slug, Action: "none", Fields: []string{}, Chapters: []ChapterReport{}, Map: MapReport{Action: "none"}}
	rep.Course = out
	id, err := q.CourseIDBySlug(ctx, slug)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	cp.ID = id
	if cp.ID != 0 {
		out.Action = "unchanged"
	}

	if err := s.planCourseMeta(ctx, run, cp, out); err != nil {
		return err
	}
	if err := s.planChapters(ctx, run, cp, out); err != nil {
		return err
	}

	seen := map[string]int{}
	docAt := map[string]string{}
	links := map[string][]string{} // each lesson's architecture links as written, before validation drops those leaving the course
	for i, raw := range run.Env.Documents {
		at := fmt.Sprintf("documents.%d", i)
		item, ok := raw.(map[string]any)
		if !ok {
			rep.add(documents.Mismatch(at, "type", "", `a lesson item {"chapter": ..., "document": {...}}`, documents.Describe(raw), map[string]any{"chapter": 1, "document": map[string]any{"slug": "a-lesson"}}))
			continue
		}
		rep.add(closed(item, at, []string{"chapter", "document"}, "a course lesson item")...)
		doc, ok := item["document"].(map[string]any)
		if !ok {
			found := "no document field"
			if v, has := item["document"]; has {
				found = documents.Describe(v)
			}
			rep.add(documents.Mismatch(at+".document", "type", "", "a lesson document {slug, title, sections, ...}", found, nil))
			continue
		}
		if s, ok := doc["slug"].(string); ok {
			if first, dup := seen[s]; dup {
				rep.add(documents.Mismatch(at+".document.slug", "duplicate_document", "A course package holds each lesson once.", "a slug used once in the package", fmt.Sprintf("%q again (first at documents.%d)", s, first), nil))
				continue
			}
			seen[s] = i
			docAt[s] = fmt.Sprintf("documents.%d.document", i)
			links[s] = architectureLinks(doc["architecture"])
		}
		j := job{typ: "lesson", slug: doc["slug"], slugAt: at + ".document.slug", doc: doc, docAt: at + ".document",
			course: slug, courseAt: "target.course", chapter: item["chapter"], chapterAt: at + ".chapter"}
		if err := s.planJob(ctx, run, j); err != nil {
			return err
		}
	}
	if err := s.checkLessonLinks(ctx, run, cp, docAt, links); err != nil {
		return err
	}
	return s.planGraph(ctx, run, cp, out)
}

// checkLessonLinks holds the architecture links of the package's lessons to the course's own lessons
// (the package's and the course's existing ones), like the content files do (`link_outside`): never
// to another course's. docAt maps a planned lesson's slug to its place in the package.
func (s *Service) checkLessonLinks(ctx context.Context, run *Run, cp *coursePlan, docAt map[string]string, links map[string][]string) error {
	course := map[string]bool{}
	if cp.ID != 0 {
		rows, err := run.Q.CourseLessonsForMap(ctx, cp.ID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			course[r.Slug] = true
		}
	}
	for _, d := range run.Docs {
		course[d.Slug] = true
	}
	for _, d := range run.Docs {
		for i, link := range links[d.Slug] {
			if link == "" {
				continue
			}
			if link == d.Slug || !course[link] {
				run.Report.add(documents.Mismatch(fmt.Sprintf("%s.architecture.nodes.%d.lesson", docAt[d.Slug], i), "link_outside",
					"A node links to another lesson of this course.", "the slug of another lesson of "+cp.Slug, documents.Describe(link), nil))
			}
		}
	}
	return nil
}

// planCourseMeta plans the package's `course` object: a missing course is created from it; an existing
// one is updated, unless it is published (D67: a package never changes what learners see; the admin form does).
func (s *Service) planCourseMeta(ctx context.Context, run *Run, cp *coursePlan, out *CourseReport) error {
	q, rep := run.Q, run.Report
	raw, present := run.Env.Extra["course"]
	if !present {
		return nil
	}
	m, ok := raw.(map[string]any)
	if !ok {
		rep.add(documents.Mismatch("course", "type", "", "an object with the course's title, summary, description, domain, difficulty, ...", documents.Describe(raw), courseExample()))
		return nil
	}
	rep.add(closed(m, "course", append([]string{"slug"}, authoring.CourseFieldNames...), "the course")...)
	fields := map[string]any{}
	for k, v := range m {
		fields[k] = v
	}
	if given, has := fields["slug"]; has && given != cp.Slug {
		rep.add(documents.Mismatch("course.slug", "slug_mismatch", "The course object describes the course of target.course.", "the slug "+cp.Slug+" or no slug", documents.Describe(given), nil))
		return nil
	}
	fields["slug"] = cp.Slug

	if cp.ID == 0 {
		_, issues, err := s.auth.PlanCourse(ctx, q, fields, nil, 0, "course")
		if err != nil {
			return err
		}
		rep.add(issues...)
		// Planned as created even with issues, so the chapters, lessons and map are checked against it.
		cp.Create, cp.Fields, out.Action = true, fields, "create"
		out.Fields = append(out.Fields, authoring.CourseFieldNames...)
		return nil
	}
	cur, err := s.auth.CourseViewIn(ctx, q, cp.ID)
	if err != nil {
		return err
	}
	plan, issues, err := s.auth.PlanCourse(ctx, q, fields, cur, cp.ID, "course")
	if err != nil {
		return err
	}
	rep.add(issues...)
	if len(issues) > 0 || len(plan.Changes) == 0 {
		return nil
	}
	for _, f := range authoring.CourseFieldNames {
		if _, changed := plan.Changes[f]; changed {
			out.Fields = append(out.Fields, f)
		}
	}
	if cur["is_published"] == true {
		out.Action = "skipped"
		rep.warn("course", "course_published", "This course is published, so a package does not change its details: edit them in the course form. The chapters, lessons and map of the package are still applied.")
		return nil
	}
	cp.Update, cp.Fields, out.Action = true, fields, "update"
	if cur["owned_by_admin"] != true {
		rep.warn("course", "content_file", "This course comes from a content file. Once the package is imported the database owns it, and content:import skips its metadata unless forced (D19).")
	}
	return nil
}

func courseExample() map[string]any {
	return map[string]any{"title": "Computer Architecture 101", "summary": "How a computer is built.", "description": "From gates to caches.", "domain": "operating-systems", "difficulty": 1,
		"objectives": []any{"Name the parts of a CPU"}, "skills": []any{}, "prerequisites": []any{}}
}

// planChapters plans `chapters`: a title the course has is kept, a new one goes at the end, in order.
func (s *Service) planChapters(ctx context.Context, run *Run, cp *coursePlan, out *CourseReport) error {
	q, rep := run.Q, run.Report
	raw, present := run.Env.Extra["chapters"]
	if !present {
		return nil
	}
	list, ok := raw.([]any)
	example := []any{map[string]any{"title": "Chapter title"}}
	if !ok {
		rep.add(documents.Mismatch("chapters", "type", "", "a list of chapters, each {title}", documents.Describe(raw), example))
		return nil
	}
	have := map[string]bool{}
	if cp.ID != 0 {
		rows, err := q.ChapterTitlesOfCourse(ctx, cp.ID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			have[r.Title] = true
		}
	}
	named := map[string]int{}
	for i, item := range list {
		at := fmt.Sprintf("chapters.%d", i)
		m, ok := item.(map[string]any)
		if !ok {
			rep.add(documents.Mismatch(at, "type", "", "a chapter {title}", documents.Describe(item), example[0]))
			continue
		}
		rep.add(closed(m, at, []string{"title"}, "a chapter")...)
		title, isString := m["title"].(string)
		if !isString {
			code, lead, found := "type", "", documents.Describe(m["title"])
			if _, has := m["title"]; !has {
				code, lead, found = "required", "This field is required.", "no title"
			}
			rep.add(documents.Mismatch(at+".title", code, lead, "the chapter's title (1 to 160 characters)", found, "Chapter title"))
			continue
		}
		title = documents.Trim(title)
		found, err := s.reg.Schemas().Validate(chapterTitleSchema, title)
		if err != nil {
			return err
		}
		if len(found) > 0 {
			for _, is := range found {
				is.Path = strings.TrimSuffix(join(at+".title", is.Path), ".")
				rep.add(is)
			}
			continue
		}
		if first, dup := named[title]; dup {
			rep.add(documents.Mismatch(at+".title", "duplicate_chapter", "A chapter is named once; lessons find it by its title.", "a title used once in chapters", fmt.Sprintf("%q again (first at chapters.%d)", title, first), nil))
			continue
		}
		named[title] = i
		action := "exists"
		if !have[title] {
			action = "create"
			cp.NewChapters = append(cp.NewChapters, title)
		}
		out.Chapters = append(out.Chapters, ChapterReport{Title: title, Action: action})
	}
	return nil
}

// chapterRefs are the chapters a lesson of this course may name, in order.
func (s *Service) chapterRefs(ctx context.Context, run *Run, courseID uint64) ([]chapterRef, error) {
	var refs []chapterRef
	if courseID != 0 {
		rows, err := run.Q.ChapterTitlesOfCourse(ctx, courseID)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			refs = append(refs, chapterRef{ID: r.ID, Title: r.Title})
		}
	}
	if cp := run.Course; cp != nil && courseID == cp.ID {
		for _, t := range cp.NewChapters {
			refs = append(refs, chapterRef{Title: t})
		}
	}
	return refs, nil
}

// planGraph plans `graph`, after the lessons: its slugs may name any lesson of the package or of the course.
func (s *Service) planGraph(ctx context.Context, run *Run, cp *coursePlan, out *CourseReport) error {
	q, rep := run.Q, run.Report
	raw, present := run.Env.Extra["graph"]
	if !present {
		return nil
	}
	var slugs []string
	archs := map[string]map[string]any{}
	if cp.ID != 0 {
		rows, err := q.CourseLessonsForMap(ctx, cp.ID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			if r.Status == store.LessonsStatusArchived {
				continue
			}
			slugs = append(slugs, r.Slug)
			var a map[string]any
			if json.Unmarshal(r.Architecture, &a) == nil {
				archs[r.Slug] = a
			}
		}
	}
	for _, d := range run.Docs {
		if d.Type != "lesson" {
			continue
		}
		if !slices.Contains(slugs, d.Slug) {
			slugs = append(slugs, d.Slug)
		}
		a, _ := d.Input["architecture"].(map[string]any)
		archs[d.Slug] = a
	}
	graph, issues, err := s.auth.CheckCourseGraph(raw, slugs, "graph")
	if err != nil {
		return err
	}
	if len(issues) > 0 {
		rep.add(issues...)
		return nil
	}
	action, owned := "create", false
	if cp.ID != 0 {
		cur, err := q.CourseGraph(ctx, cp.ID)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return err
		default:
			owned = cur.UpdatedBy.Valid
			var before any
			_ = json.Unmarshal(cur.Graph, &before)
			action = "replace"
			if sameValue(before, graph) {
				action = "unchanged"
			} else if owned && !run.Opts.ReplaceMap {
				action = "skip"
			}
		}
	}
	out.Map = MapReport{Action: action}
	switch action {
	case "skip":
		rep.warn("graph", "graph_skipped", "The course map was saved in the admin, so the package's map is not applied. Choose \"replace the map\" (--replace-map on the command line) to replace it.")
		return nil
	case "replace":
		if owned {
			rep.warn("graph", "graph_replaced", "The package replaces the course map that was saved in the admin. It stays in the map's history, so it can be restored.")
		}
	case "unchanged":
		return nil
	}
	cp.Graph = graph
	for _, is := range coursemap.FindIssues(graph, slugs, archs) {
		rep.warn("graph", "map_"+is.Type, fmt.Sprintf("Course map: lesson %s is %s (%s).", is.Lesson, is.Type, is.Detail))
	}
	return nil
}

func sameValue(a, b any) bool {
	norm := func(v any) any {
		raw, _ := json.Marshal(v)
		var out any
		_ = json.Unmarshal(raw, &out)
		return out
	}
	return reflect.DeepEqual(norm(a), norm(b))
}

// writeCourseStructure creates or updates the course and adds its new chapters, then gives the lessons
// of those chapters their ids. It runs before the lessons.
func (s *Service) writeCourseStructure(ctx context.Context, q *store.Queries, tx *sql.Tx, actor uint64, run *Run) error {
	cp := run.Course
	if cp == nil {
		return nil
	}
	switch {
	case cp.Create:
		id, err := s.auth.CreateCourseIn(ctx, q, tx, actor, cp.Fields, "course")
		if err != nil {
			return err
		}
		cp.ID = id
	case cp.Update:
		if err := s.auth.UpdateCourseIn(ctx, q, tx, actor, cp.ID, cp.Fields, "course"); err != nil {
			return err
		}
	}
	created := map[string]uint64{}
	for _, title := range cp.NewChapters {
		id, err := s.auth.CreateChapterIn(ctx, q, tx, actor, cp.ID, title)
		if err != nil {
			return err
		}
		created[title] = id
	}
	for _, d := range run.Docs {
		if d.Type == "lesson" && d.ChapterID == 0 {
			d.ChapterID = created[d.ChapterTitle]
			d.Input["chapter_id"] = float64(d.ChapterID)
		}
	}
	return nil
}

// writeCourseMap saves the planned map, once the lessons it places exist.
func (s *Service) writeCourseMap(ctx context.Context, q *store.Queries, tx *sql.Tx, actor uint64, run *Run) error {
	cp := run.Course
	if cp == nil || cp.Graph == nil {
		return nil
	}
	extra := authoring.Obj{"source": "package", "kind": run.Env.Kind}
	if g := run.Env.Generator; g != "" {
		extra["generator"] = documents.Trim(g)
	}
	return s.auth.SaveCourseGraphIn(ctx, q, tx, actor, cp.ID, cp.Graph, extra)
}

// architectureLinks is the `lesson` of each node of an architecture, in order ("" for none).
func architectureLinks(a any) []string {
	m, _ := a.(map[string]any)
	nodes, _ := m["nodes"].([]any)
	out := make([]string, len(nodes))
	for i, n := range nodes {
		node, _ := n.(map[string]any)
		out[i], _ = node["lesson"].(string)
	}
	return out
}
