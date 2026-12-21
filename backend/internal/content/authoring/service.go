package authoring

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"cybercompass/internal/content/blocks"
	"cybercompass/internal/content/coursemap"
	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/like"
	"cybercompass/internal/platform/storage"
	"cybercompass/internal/shared/events"
)

// Defaults of the lesson list.
const (
	lessonsPerPage = 20
	maxPerPage     = 50
)

// Obj is a JSON object the HTTP layer converts to its generated type.
type Obj = map[string]any

// Service is the lesson authoring use cases (ARCHITECTURE §6.7).
type Service struct {
	db      *sql.DB
	reg     *blocks.Registry
	preview Previewer
	audit   Auditor
	events  Publisher
	disk    storage.Disk
	lessons *Workflow
	posts   *Workflow
	maps    *coursemap.Validator
}

// New builds the service.
func New(db *sql.DB, reg *blocks.Registry, preview Previewer, audit Auditor, pub Publisher, disk storage.Disk) *Service {
	maps := coursemap.NewValidator(reg.Schemas())
	s := &Service{db: db, reg: reg, preview: preview, audit: audit, events: pub, disk: disk, maps: maps}
	s.lessons = &Workflow{DB: db, Repo: lessonRepo{}, Copy: &lessonCopy{reg: reg, maps: maps}, Audit: audit}
	s.posts = &Workflow{DB: db, Repo: postRepo{}, Copy: &postCopy{reg: reg}, Audit: audit}
	return s
}

// Lessons is the workflow of lessons.
func (s *Service) Lessons() *Workflow { return s.lessons }

// Posts is the workflow of posts, over the same core.
func (s *Service) Posts() *Workflow { return s.posts }

func iso(t time.Time) any { return t.UTC().Format(time.RFC3339) }

func nullTime(t sql.NullTime) any {
	if !t.Valid {
		return nil
	}
	return iso(t.Time)
}

func record(ctx context.Context, a Auditor, tx *sql.Tx, actor uint64, action, subject string, id uint64, changes Obj) error {
	return a.Record(ctx, tx, Entry{Actor: actor, Action: action, SubjectType: subject, SubjectID: id, Changes: changes})
}

// ---- block types ----

// BlockTypes lists the block types the editor offers.
func (s *Service) BlockTypes() ([]blocks.Info, error) { return s.reg.Infos() }

// ---- courses and structure ----

// Courses is every course with its chapters and lessons in order, any status.
func (s *Service) Courses(ctx context.Context) ([]Obj, error) {
	q := store.New(s.db)
	courses, err := q.AdminCourses(ctx)
	if err != nil {
		return nil, err
	}
	chapters, err := q.AdminChapters(ctx)
	if err != nil {
		return nil, err
	}
	lessons, err := q.AdminCourseLessons(ctx)
	if err != nil {
		return nil, err
	}
	// Broken blocks (D105) roll up from lessons to chapters and courses.
	byChapter := map[uint64][]any{}
	brokenIn := map[uint64]int64{}
	for _, l := range lessons {
		byChapter[l.CourseChapterID] = append(byChapter[l.CourseChapterID], Obj{
			"id": l.ID, "slug": l.Slug, "title": l.Title, "status": string(l.Status),
			"has_unpublished_changes": l.HasDraft, "position": l.Position, "broken_count": l.BrokenCount,
		})
		brokenIn[l.CourseChapterID] += l.BrokenCount
	}
	byCourse := map[uint64][]any{}
	brokenOf := map[uint64]int64{}
	for _, c := range chapters {
		ls := byChapter[c.ID]
		if ls == nil {
			ls = []any{}
		}
		byCourse[c.CourseID] = append(byCourse[c.CourseID], Obj{"id": c.ID, "title": c.Title, "position": c.Position, "lessons": ls, "broken_count": brokenIn[c.ID]})
		brokenOf[c.CourseID] += brokenIn[c.ID]
	}
	out := make([]Obj, len(courses))
	for i, c := range courses {
		chs := byCourse[c.ID]
		if chs == nil {
			chs = []any{}
		}
		out[i] = Obj{"id": c.ID, "slug": c.Slug, "title": c.Title, "is_published": c.IsPublished, "chapters": chs, "broken_count": brokenOf[c.ID]}
	}
	return out, nil
}

// Course is one course of Courses.
func (s *Service) Course(ctx context.Context, id uint64) (Obj, error) {
	all, err := s.Courses(ctx)
	if err != nil {
		return nil, err
	}
	for _, c := range all {
		if c["id"] == id {
			return c, nil
		}
	}
	return nil, httpx.ErrNotFound
}

func chapterTitle(raw string) (string, []httpx.Issue) {
	title, issues := text(raw, "title", 160, true)
	return title, issues
}

// CreateChapter adds a chapter at the end of a course.
func (s *Service) CreateChapter(ctx context.Context, actor, course uint64, title string) error {
	title, issues := chapterTitle(title)
	if len(issues) > 0 {
		return httpx.Validation(issues...)
	}
	return InTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) error {
		if _, err := q.LockCourse(ctx, course); err != nil {
			return notFoundOr(err)
		}
		max, err := q.MaxChapterPosition(ctx, course)
		if err != nil {
			return err
		}
		id, err := q.InsertChapter(ctx, store.InsertChapterParams{CourseID: course, Title: title, Position: uint16(max + 1)}) //nolint:gosec // a few chapters
		if err != nil {
			return err
		}
		return record(ctx, s.audit, tx, actor, "chapter.created", "chapter", uint64(id), Obj{"title": title, "course_id": course}) //nolint:gosec // an auto-increment id
	})
}

// RenameChapter renames a chapter and returns its course. The same title does nothing.
func (s *Service) RenameChapter(ctx context.Context, actor, chapter uint64, title string) (uint64, error) {
	title, issues := chapterTitle(title)
	if len(issues) > 0 {
		return 0, httpx.Validation(issues...)
	}
	var course uint64
	err := InTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) error {
		ch, err := q.LockChapter(ctx, chapter)
		if err != nil {
			return notFoundOr(err)
		}
		course = ch.CourseID
		if ch.Title == title {
			return nil
		}
		if err := q.RenameChapter(ctx, store.RenameChapterParams{Title: title, ID: chapter}); err != nil {
			return err
		}
		return record(ctx, s.audit, tx, actor, "chapter.renamed", "chapter", chapter, Obj{"title": []any{ch.Title, title}})
	})
	return course, err
}

func sameSet(current, given []uint64) bool {
	a, b := slices.Clone(current), slices.Clone(given)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

func setMismatch(field, what string) error {
	return httpx.Validation(httpx.Issue{Path: field, Code: "set_mismatch", Message: "Send every " + what + " exactly once."})
}

// ReorderChapters puts a course's chapters in the given order (every chapter once).
func (s *Service) ReorderChapters(ctx context.Context, actor, course uint64, ids []uint64) error {
	return InTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) error {
		if _, err := q.LockCourse(ctx, course); err != nil {
			return notFoundOr(err)
		}
		current, err := q.ChapterIDsOfCourse(ctx, course)
		if err != nil {
			return err
		}
		if !sameSet(current, ids) || len(ids) != len(current) {
			return setMismatch("chapter_ids", "chapter of this course")
		}
		if slices.Equal(current, ids) {
			return nil
		}
		if err := q.ParkChapters(ctx, ids); err != nil {
			return err
		}
		for i, id := range ids {
			if err := q.SetChapterPosition(ctx, store.SetChapterPositionParams{Position: uint16(i + 1), ID: id}); err != nil { //nolint:gosec // a few chapters
				return err
			}
		}
		return record(ctx, s.audit, tx, actor, "chapters.reordered", "course", course, Obj{"chapter_ids": []any{current, ids}})
	})
}

// ReorderLessons puts a chapter's lessons (any status) in the given order. They become
// admin-owned, so a later import keeps the order (D19).
func (s *Service) ReorderLessons(ctx context.Context, actor, chapter uint64, ids []uint64) (uint64, error) {
	var course uint64
	err := InTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) error {
		ch, err := q.LockChapter(ctx, chapter)
		if err != nil {
			return notFoundOr(err)
		}
		course = ch.CourseID
		current, err := q.LessonIDsOfChapter(ctx, chapter)
		if err != nil {
			return err
		}
		if !sameSet(current, ids) || len(ids) != len(current) {
			return setMismatch("lesson_ids", "lesson of this chapter")
		}
		if slices.Equal(current, ids) {
			return nil
		}
		if err := q.ParkLessons(ctx, ids); err != nil {
			return err
		}
		for i, id := range ids {
			if err := q.SetLessonPosition(ctx, store.SetLessonPositionParams{Position: uint16(i + 1), ID: id}); err != nil { //nolint:gosec // a few lessons
				return err
			}
		}
		if err := q.SetLessonsOwner(ctx, store.SetLessonsOwnerParams{UpdatedBy: sql.NullInt64{Int64: int64(actor), Valid: true}, Ids: ids}); err != nil { //nolint:gosec // an auto-increment id
			return err
		}
		return record(ctx, s.audit, tx, actor, "lessons.reordered", "chapter", chapter, Obj{"lesson_ids": []any{current, ids}})
	})
	return course, err
}

// ---- lessons ----

// ListParams is the lesson list query.
type ListParams struct {
	Q               string
	Course, Chapter uint64
	Status          string
	HasDraft        *bool
	Broken          bool // only those with a block kept although it no longer validates (D105)
	Sort            string
	Page, PerPage   int
}

// ListLessons is the admin lesson list.
func (s *Service) ListLessons(ctx context.Context, p ListParams) ([]Obj, PageInfo, error) {
	per := p.PerPage
	if per < 1 {
		per = lessonsPerPage
	}
	per = min(per, maxPerPage)
	page := max(p.Page, 1)
	sort := p.Sort
	if sort == "" {
		sort = "-updated_at"
	}
	hasDraft := -1
	if p.HasDraft != nil {
		hasDraft = 0
		if *p.HasDraft {
			hasDraft = 1
		}
	}
	q := store.New(s.db)
	term := strings.TrimSpace(p.Q)
	pattern := ""
	if term != "" {
		pattern = like.Pattern(term)
	}
	rows, err := q.ListAdminLessons(ctx, store.ListAdminLessonsParams{
		Q: term, Pattern: pattern, Course: p.Course, Chapter: p.Chapter, Status: store.LessonsStatus(p.Status),
		HasDraft: hasDraft, Broken: boolInt(p.Broken), Sort: sort, Limit: int32(per), Offset: int32((page - 1) * per), //nolint:gosec // bounded by maxPerPage and the page count
	})
	if err != nil {
		return nil, PageInfo{}, err
	}
	total, err := q.CountAdminLessons(ctx, store.CountAdminLessonsParams{
		Q: term, Pattern: pattern, Course: p.Course, Chapter: p.Chapter, Status: store.LessonsStatus(p.Status), HasDraft: hasDraft, Broken: boolInt(p.Broken),
	})
	if err != nil {
		return nil, PageInfo{}, err
	}
	out := make([]Obj, len(rows))
	for i, r := range rows {
		title := r.Title
		if t := draftTitle(r.DraftTitle); t != "" {
			title = t
		}
		editedAt, editor := nullTime(r.UpdatedAt), r.LiveEditor
		if r.DraftUpdatedAt.Valid {
			editedAt, editor = iso(r.DraftUpdatedAt.Time), r.DraftEditor
		}
		var by any
		if editor != "" {
			by = editor
		}
		total, visuals, live := s.blockCounts(r.DraftUpdatedAt.Valid, r.DraftTypes, r.LiveTypes)
		out[i] = Obj{
			"id": r.ID, "slug": r.Slug, "title": title, "status": string(r.Status), "has_unpublished_changes": r.DraftUpdatedAt.Valid,
			"course":   Obj{"id": r.CourseID, "title": r.CourseTitle},
			"chapter":  Obj{"id": r.ChapterID, "title": r.ChapterTitle, "position": r.ChapterPosition},
			"position": r.Position, "section_count": total, "visual_count": visuals, "broken_count": r.BrokenCount, "live": live, "lock_version": r.LockVersion,
			"published_at": nullTime(r.PublishedAt), "last_edited_at": editedAt, "last_edited_by": by,
		}
	}
	return out, PageInfo{Page: page, PerPage: per, Total: int(total), LastPage: max(1, (int(total)+per-1)/per)}, nil
}

// blockCounts counts the working copy of a list row (D102): the draft's section types when a draft
// exists, else the live ones. live is the published counts, only when there are live sections and
// they differ from the working copy's; otherwise nil.
func (s *Service) blockCounts(hasDraft bool, draftTypes, liveTypes any) (total, visuals int, live Obj) {
	count := func(raw any) (n, v int) {
		var types []string
		switch x := raw.(type) { // a COALESCEd JSON expression comes back as text or bytes
		case string:
			_ = json.Unmarshal([]byte(x), &types)
		case []byte:
			_ = json.Unmarshal(x, &types) // empty or null: no sections
		}
		for _, t := range types {
			if s.reg.IsVisual(t) {
				v++
			}
		}
		return len(types), v
	}
	liveN, liveV := count(liveTypes)
	if !hasDraft {
		return liveN, liveV, nil
	}
	total, visuals = count(draftTypes)
	if liveN > 0 && (liveN != total || liveV != visuals) {
		live = Obj{"section_count": liveN, "visual_count": liveV}
	}
	return total, visuals, live
}

// PageInfo is the pagination meta of a list (E4).
type PageInfo struct{ Page, PerPage, Total, LastPage int }

// Lesson is the editor's view of a lesson (GET /lessons/{id} and every answer that changes it).
func (s *Service) Lesson(ctx context.Context, id uint64) (Obj, error) {
	q := store.New(s.db)
	row, err := q.LessonByID(ctx, id)
	if err != nil {
		return nil, notFoundOr(err)
	}
	doc := Doc{ID: id, Slug: row.Slug, Status: string(row.Status), Published: row.PublishedAt.Valid}
	snap, lock, hasDraft, err := s.lessons.Current(ctx, q, doc)
	if err != nil {
		return nil, err
	}
	rows := SnapshotSections(snap)
	preview, err := s.preview.Preview(ctx, rows)
	if err != nil {
		return nil, err
	}
	chapter, err := q.ChapterWithCourse(ctx, row.CourseChapterID)
	if err != nil {
		return nil, err
	}
	topics, err := q.LessonTopics(ctx, id)
	if err != nil {
		return nil, err
	}
	topicList := make([]any, len(topics))
	for i, t := range topics {
		topicList[i] = Obj{"slug": t.Slug, "title": t.Title}
	}
	canDelete, err := s.canDelete(ctx, q, id, row.PublishedAt.Valid)
	if err != nil {
		return nil, err
	}
	refs, err := q.ReferencedLessonSections(ctx, id)
	if err != nil {
		return nil, err
	}
	exercise := Obj{}
	for _, r := range refs {
		l, _ := exercise[r.Uuid].([]any)
		exercise[r.Uuid] = append(l, row.Slug+"/"+r.Key)
	}
	var draft any
	if hasDraft {
		d, err := q.LessonDraft(ctx, id)
		if err != nil {
			return nil, err
		}
		var by any
		if d.Editor != "" {
			by = d.Editor
		}
		draft = Obj{"updated_at": nullTime(d.UpdatedAt), "updated_by": by}
	}
	hidden, err := s.hiddenLinks(ctx, q, snap["architecture"], chapter.CourseID)
	if err != nil {
		return nil, err
	}
	working := Obj{}
	for k, v := range snap {
		working[k] = v
	}
	working["sections"] = editorSections(snap)
	return Obj{
		"id": id, "slug": row.Slug, "status": string(row.Status), "published_at": nullTime(row.PublishedAt),
		"slug_editable": !row.PublishedAt.Valid, "has_unpublished_changes": hasDraft, "lock_version": lock, "draft": draft,
		"course":  Obj{"id": chapter.CourseID, "slug": chapter.CourseSlug, "title": chapter.CourseTitle, "is_published": chapter.IsPublished},
		"chapter": Obj{"id": chapter.ID, "title": chapter.Title},
		"topics":  topicList, "can_delete": canDelete, "exercise_references": exercise,
		"architecture_issues": hidden, "architecture_suggestions": lessonSuggestions(snap, rows),
		"working_copy": working, "preview_sections": preview,
	}, nil
}

func editorSections(snap Snapshot) []any {
	list, _ := snap["sections"].([]any)
	out := make([]any, len(list))
	for i, s := range list {
		m, _ := s.(map[string]any)
		payload := m["payload"]
		if _, ok := payload.(map[string]any); !ok {
			payload = Obj{} // an empty list is stored as written; the editor holds an object
		}
		sec := Obj{"id": m["uuid"], "type": m["type"], "heading": m["heading"], "heading_level": documents.LevelOf(m["heading_level"]), "payload": payload, "sources": m["sources"]}
		if m["issues"] != nil {
			sec["issues"] = m["issues"]
		}
		out[i] = sec
	}
	return out
}

// hiddenLinks lists the lessons an architecture links to that readers will not see (not live in the course).
func (s *Service) hiddenLinks(ctx context.Context, q *store.Queries, arch any, course uint64) ([]any, error) {
	m, _ := arch.(map[string]any)
	nodes, _ := m["nodes"].([]any)
	var linked []string
	for _, n := range nodes {
		if nm, ok := n.(map[string]any); ok {
			if l, ok := nm["lesson"].(string); ok && l != "" && !slices.Contains(linked, l) {
				linked = append(linked, l)
			}
		}
	}
	out := []any{}
	if len(linked) == 0 {
		return out, nil
	}
	live, err := q.PublishedLessonSlugsOfCourse(ctx, course)
	if err != nil {
		return nil, err
	}
	for _, l := range linked {
		if !slices.Contains(live, l) {
			out = append(out, l)
		}
	}
	return out, nil
}

func (s *Service) canDelete(ctx context.Context, q *store.Queries, id uint64, published bool) (bool, error) {
	if published {
		return false, nil
	}
	progress, err := q.LessonHasProgress(ctx, id)
	if err != nil || progress {
		return false, err
	}
	topics, err := q.LessonHasTopics(ctx, id)
	if err != nil || topics {
		return false, err
	}
	exercise, err := q.LessonHasExercise(ctx, id)
	if err != nil || exercise {
		return false, err
	}
	lab, err := q.LessonHasLab(ctx, sql.NullInt64{Int64: int64(id), Valid: true}) //nolint:gosec // an auto-increment id
	return !lab, err
}

// CreateLesson adds a draft lesson at the end of a chapter.
func (s *Service) CreateLesson(ctx context.Context, actor uint64, chapter uint64, title, slug string) (uint64, error) {
	var id uint64
	err := InTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) (err error) {
		id, err = s.CreateLessonIn(ctx, q, tx, actor, chapter, title, slug)
		return err
	})
	return id, err
}

// CreateLessonIn is CreateLesson inside the caller's transaction (q is bound to tx).
func (s *Service) CreateLessonIn(ctx context.Context, q *store.Queries, tx *sql.Tx, actor, chapter uint64, title, slug string) (uint64, error) {
	var issues []httpx.Issue
	if _, err := q.LockChapter(ctx, chapter); errors.Is(err, sql.ErrNoRows) {
		issues = append(issues, issueAt("chapter_id", "unknown_chapter", "This chapter does not exist.", nil))
	} else if err != nil {
		return 0, err
	}
	t, found := text(title, "title", 160, true)
	issues = append(issues, found...)
	sl, found, err := lessonSlug(ctx, q, slug, 0)
	if err != nil {
		return 0, err
	}
	issues = append(issues, found...)
	if len(issues) > 0 {
		return 0, httpx.Validation(issues...)
	}
	max, err := q.MaxLessonPosition(ctx, chapter)
	if err != nil {
		return 0, err
	}
	by := sql.NullInt64{Int64: int64(actor), Valid: true} //nolint:gosec // an auto-increment id
	last, err := q.InsertAuthoredLesson(ctx, store.InsertAuthoredLessonParams{
		CourseChapterID: chapter, Slug: sl, Title: t, Position: uint16(max + 1), CreatedBy: by, UpdatedBy: by, //nolint:gosec // a few lessons
	})
	if err != nil {
		return 0, err
	}
	id := uint64(last) //nolint:gosec // an auto-increment id
	snap, err := s.lessons.Copy.FromLive(ctx, q, Doc{ID: id})
	if err != nil {
		return 0, err
	}
	if err := s.lessons.Repo.SaveDraft(ctx, q, id, false, snap, actor); err != nil {
		return 0, err
	}
	return id, record(ctx, s.audit, tx, actor, "lesson.created", "lesson", id, Obj{"slug": sl, "chapter_id": chapter})
}

// SaveDraft stores the working copy.
func (s *Service) SaveDraft(ctx context.Context, actor, id uint64, lock uint32, input Obj) error {
	return s.lessons.Save(ctx, actor, id, lock, input)
}

// DiscardDraft drops unpublished changes.
func (s *Service) DiscardDraft(ctx context.Context, actor, id uint64) error {
	return s.lessons.Discard(ctx, actor, id)
}

// Publish makes the working copy live; the first publication raises LessonPublished after the commit.
func (s *Service) Publish(ctx context.Context, actor, id uint64, lock uint32, note string) error {
	first, err := s.lessons.Publish(ctx, actor, id, lock, noteOf(note))
	if err != nil {
		return err
	}
	if first {
		s.events.Publish(ctx, events.LessonPublished{LessonID: id})
	}
	return nil
}

// noteOf is a revision note: trimmed, nil when empty.
func noteOf(note string) *string {
	if t := documents.Trim(note); t != "" {
		return &t
	}
	return nil
}

// Restore copies a revision into the draft.
func (s *Service) Restore(ctx context.Context, actor, id uint64, lock uint32, version int) error {
	return s.lessons.Restore(ctx, actor, id, lock, version)
}

// Archive hides a published lesson from learners.
func (s *Service) Archive(ctx context.Context, actor, id uint64) error {
	return InTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) error {
		doc, err := s.lessons.Repo.Lock(ctx, q, id)
		if err != nil {
			return err
		}
		if doc.Status != string(store.LessonsStatusPublished) {
			return httpx.Validation(httpx.Issue{Path: "lesson", Code: "not_published", Message: "Only a published lesson can be archived."})
		}
		if err := q.ArchiveLessonByAdmin(ctx, store.ArchiveLessonByAdminParams{UpdatedBy: sql.NullInt64{Int64: int64(actor), Valid: true}, ID: id}); err != nil { //nolint:gosec // an auto-increment id
			return err
		}
		return record(ctx, s.audit, tx, actor, "lesson.archived", "lesson", id, Obj{"status": []any{"published", "archived"}})
	})
}

// Delete removes a lesson that never reached learners; anything else is a 409.
func (s *Service) Delete(ctx context.Context, actor, id uint64) error {
	return InTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) error {
		doc, err := s.lessons.Repo.Lock(ctx, q, id)
		if err != nil {
			return err
		}
		ok, err := s.canDelete(ctx, q, id, doc.Published)
		if err != nil {
			return err
		}
		if !ok {
			return httpx.NewProblem(http.StatusConflict).WithCode("conflict",
				"This lesson has been published or is linked to progress, a roadmap topic, an exercise or a lab. Archive it instead.")
		}
		row, err := q.LessonByID(ctx, id)
		if err != nil {
			return err
		}
		if err := record(ctx, s.audit, tx, actor, "lesson.deleted", "lesson", id, Obj{"slug": row.Slug, "title": row.Title}); err != nil {
			return err
		}
		return q.DeleteLesson(ctx, id)
	})
}

// Revisions lists the published versions of a lesson, newest first, with what each changed.
func (s *Service) Revisions(ctx context.Context, id uint64) ([]Obj, error) {
	q := store.New(s.db)
	if _, err := q.LessonByID(ctx, id); err != nil {
		return nil, notFoundOr(err)
	}
	rows, err := q.LessonRevisions(ctx, id)
	if err != nil {
		return nil, err
	}
	revs := make([]revision, len(rows))
	for i, r := range rows {
		revs[i] = revision{r.Version, r.Snapshot, r.Note, r.CreatedAt, r.Author}
	}
	return revisionViews(revs)
}

// revision is a stored revision row of either document type.
type revision struct {
	Version   uint32
	Snapshot  json.RawMessage
	Note      sql.NullString
	CreatedAt time.Time
	Author    string
}

// revisionViews is the list answer, newest first, from rows oldest first.
func revisionViews(rows []revision) ([]Obj, error) {
	out := make([]Obj, len(rows))
	var previous Snapshot
	for i, r := range rows {
		var snap Snapshot
		if err := json.Unmarshal(r.Snapshot, &snap); err != nil {
			return nil, err
		}
		c := Compare(previous, snap)
		previous = snap
		title, _ := snap["title"].(string)
		sections, _ := snap["sections"].([]any)
		var note, author any
		if r.Note.Valid {
			note = r.Note.String
		}
		if r.Author != "" {
			author = r.Author
		}
		out[len(rows)-1-i] = Obj{
			"version": r.Version, "title": title, "note": note, "author": author, "created_at": iso(r.CreatedAt), "section_count": len(sections),
			"changes": Obj{"initial": c.Initial, "fields": c.Fields, "sections": Obj{
				"added": c.Sections.Added, "removed": c.Sections.Removed, "edited": c.Sections.Edited, "reordered": c.Sections.Reordered,
			}},
		}
	}
	return out, nil
}

// draftTitle reads the draft's title, which the driver returns as text or bytes.
func draftTitle(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	}
	return ""
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
