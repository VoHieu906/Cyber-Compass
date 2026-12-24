package authoring

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"cybercompass/internal/content/blocks"
	"cybercompass/internal/content/coursemap"
	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
)

// Limits of a lesson's fields (ARCHITECTURE §6.7); a post shares the ones it has. The AI authoring guide prints them.
const (
	MaxLessonSections = 60
	MaxSlug           = 120
	MaxTitle          = 160
	MaxSummary        = 300
	MaxMinutes        = 240
	MaxListItems      = 10 // objectives, takeaways and resources
	MaxListText       = 200
	MaxResourceLabel  = 120
	MaxResourceURL    = 500
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// lessonRepo is Repo over the lesson tables.
type lessonRepo struct{}

func (lessonRepo) Name() string     { return "lesson" }
func (lessonRepo) MaxSections() int { return MaxLessonSections }

func (lessonRepo) Lock(ctx context.Context, q *store.Queries, id uint64) (Doc, error) {
	r, err := q.LockLesson(ctx, id)
	if err != nil {
		return Doc{}, notFoundOr(err)
	}
	return Doc{ID: r.ID, Slug: r.Slug, Status: string(r.Status), Published: r.PublishedAt.Valid}, nil
}

func (lessonRepo) Draft(ctx context.Context, q *store.Queries, id uint64) (*Draft, error) {
	r, err := q.LessonDraftForUpdate(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var snap Snapshot
	if err := json.Unmarshal(r.Snapshot, &snap); err != nil {
		return nil, err
	}
	return &Draft{Snapshot: snap, Lock: r.LockVersion}, nil
}

func (lessonRepo) SaveDraft(ctx context.Context, q *store.Queries, id uint64, exists bool, snap Snapshot, actor uint64) error {
	raw, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	by := sql.NullInt64{Int64: int64(actor), Valid: true} //nolint:gosec // an auto-increment id
	if exists {
		return q.UpdateLessonDraft(ctx, store.UpdateLessonDraftParams{Snapshot: raw, UpdatedBy: by, LessonID: id})
	}
	return q.InsertLessonDraft(ctx, store.InsertLessonDraftParams{LessonID: id, Snapshot: raw, UpdatedBy: by})
}

func (lessonRepo) DeleteDraft(ctx context.Context, q *store.Queries, id uint64) error {
	return q.DeleteLessonDraft(ctx, id)
}

func (lessonRepo) LastVersion(ctx context.Context, q *store.Queries, id uint64) (int, error) {
	v, err := q.LastLessonRevision(ctx, id)
	return int(v), err
}

func (lessonRepo) AddRevision(ctx context.Context, q *store.Queries, id uint64, version int, snap Snapshot, note *string, actor uint64) error {
	raw, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	n := sql.NullString{}
	if note != nil {
		n = sql.NullString{String: *note, Valid: true}
	}
	return q.InsertLessonRevision(ctx, store.InsertLessonRevisionParams{
		LessonID: id, Version: uint32(version), Snapshot: raw, Note: n, //nolint:gosec // the next version
		CreatedBy: sql.NullInt64{Int64: int64(actor), Valid: true}, //nolint:gosec // an auto-increment id
	})
}

func (lessonRepo) Revision(ctx context.Context, q *store.Queries, id uint64, version int) (Snapshot, error) {
	if version < 1 {
		return nil, httpx.ErrNotFound
	}
	raw, err := q.LessonRevisionSnapshot(ctx, store.LessonRevisionSnapshotParams{LessonID: id, Version: uint32(version)}) //nolint:gosec // checked above
	if err != nil {
		return nil, notFoundOr(err)
	}
	var snap Snapshot
	return snap, json.Unmarshal(raw, &snap)
}

func (lessonRepo) ForeignSections(ctx context.Context, q *store.Queries, id uint64, uuids []string) (map[string]bool, error) {
	rows, err := q.ForeignLessonSectionUUIDs(ctx, store.ForeignLessonSectionUUIDsParams{Uuids: uuids, LessonID: id})
	out := map[string]bool{}
	for _, u := range rows {
		out[u] = true
	}
	return out, err
}

func (lessonRepo) WriteSections(ctx context.Context, q *store.Queries, id uint64, rows []documents.SectionRow) error {
	return documents.WriteLessonSections(ctx, q, id, rows, false)
}

// lessonCopy is Copy for lessons.
type lessonCopy struct {
	reg  *blocks.Registry
	maps *coursemap.Validator
}

func jsonList(raw json.RawMessage) []any {
	var l []any
	if json.Unmarshal(raw, &l) != nil || l == nil {
		return []any{}
	}
	return l
}

func (c *lessonCopy) FromLive(ctx context.Context, q *store.Queries, doc Doc) (Snapshot, error) {
	r, err := q.LessonByID(ctx, doc.ID)
	if err != nil {
		return nil, notFoundOr(err)
	}
	live, err := q.LessonSectionsForReader(ctx, doc.ID)
	if err != nil {
		return nil, err
	}
	rows := make([]documents.SectionRow, len(live))
	for i, sec := range live {
		if rows[i], err = liveRow(sec.Uuid, sec.Type, sec.Heading, sec.HeadingLevel, sec.Payload, sec.Sources, sec.Issues); err != nil {
			return nil, err
		}
	}
	var arch any
	if raw, err := q.LessonArchitecture(ctx, doc.ID); err == nil {
		if err := json.Unmarshal(raw, &arch); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	return Normalize(Snapshot{
		"chapter_id": r.CourseChapterID, "slug": r.Slug, "title": r.Title, "summary": r.Summary,
		"estimated_minutes": r.EstimatedMinutes, "objectives": jsonList(r.Objectives), "key_takeaways": jsonList(r.KeyTakeaways),
		"resources": jsonList(r.Resources), "sections": SectionsToSnapshot(rows), "architecture": arch,
	})
}

// liveRow reads a stored section back into a row (lessons and posts alike).
func liveRow(uuid, typ string, heading sql.NullString, level uint8, payload, sources, issues json.RawMessage) (documents.SectionRow, error) {
	row := documents.SectionRow{UUID: uuid, Type: typ, HeadingLevel: int(level)}
	if heading.Valid {
		h := heading.String
		row.Heading = &h
	}
	if err := json.Unmarshal(payload, &row.Payload); err != nil {
		return row, err
	}
	if len(sources) > 0 {
		if err := json.Unmarshal(sources, &row.Sources); err != nil {
			return row, err
		}
	}
	if len(issues) > 0 {
		if err := json.Unmarshal(issues, &row.Issues); err != nil {
			return row, err
		}
	}
	return row, nil
}

// field helpers --------------------------------------------------------------------------------

func issueAt(path, code, msg string, params map[string]any) httpx.Issue {
	return httpx.Issue{Path: path, Code: code, Params: params, Message: msg}
}

func requiredIssue(path string) httpx.Issue {
	return issueAt(path, "required", "This field is required.", nil)
}

func typeIssue(path, expected string) httpx.Issue {
	return issueAt(path, "type", "Expected "+expected+".", map[string]any{"expected": expected})
}

// text checks a string of 1..max characters after trimming.
func text(v any, path string, max int, required bool) (string, []httpx.Issue) {
	if v == nil {
		if required {
			return "", []httpx.Issue{requiredIssue(path)}
		}
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", []httpx.Issue{typeIssue(path, "string")}
	}
	s = documents.Trim(s)
	switch {
	case s == "" && required:
		return "", []httpx.Issue{requiredIssue(path)}
	case utf8.RuneCountInString(s) > max:
		return "", []httpx.Issue{issueAt(path, "max_length", fmt.Sprintf("Use at most %d characters.", max), map[string]any{"max": max})}
	}
	return s, nil
}

// whole reads a whole number sent as JSON.
func whole(v any) (int, bool) {
	f, ok := v.(float64)
	if !ok || f != float64(int(f)) {
		return 0, false
	}
	return int(f), true
}

func textList(v any, path string, maxItems, maxLen int) ([]any, []httpx.Issue) {
	if v == nil {
		return nil, []httpx.Issue{requiredIssue(path)}
	}
	list, ok := v.([]any)
	if !ok {
		return nil, []httpx.Issue{typeIssue(path, "array")}
	}
	if len(list) > maxItems {
		return nil, []httpx.Issue{issueAt(path, "max_items", fmt.Sprintf("Use at most %d items.", maxItems), map[string]any{"max": maxItems})}
	}
	var issues []httpx.Issue
	out := make([]any, len(list))
	for i, item := range list {
		s, found := text(item, fmt.Sprintf("%s.%d", path, i), maxLen, true)
		issues = append(issues, found...)
		out[i] = s
	}
	return out, issues
}

// checkSlug checks a slug of a document kind ("lesson" or "post"); taken says whether another
// document of the kind already uses it.
func checkSlug(v any, kind string, taken func(slug string) (bool, error)) (string, []httpx.Issue, error) {
	s, issues := text(v, "slug", MaxSlug, true)
	if len(issues) > 0 {
		return "", issues, nil
	}
	if !slugPattern.MatchString(s) {
		return "", []httpx.Issue{issueAt("slug", "pattern", "Use lowercase letters, numbers and single hyphens.", nil)}, nil
	}
	used, err := taken(s)
	if err != nil {
		return "", nil, err
	}
	if used {
		return "", []httpx.Issue{slugTaken(kind)}, nil
	}
	return s, nil, nil
}

func lessonSlug(ctx context.Context, q *store.Queries, v any, self uint64) (string, []httpx.Issue, error) {
	return checkSlug(v, "lesson", func(s string) (bool, error) {
		return q.LessonSlugTaken(ctx, store.LessonSlugTakenParams{Slug: s, ID: self})
	})
}

// Validate is ARCHITECTURE §6.7 "Validation" for lessons.
func (c *lessonCopy) Validate(ctx context.Context, q *store.Queries, doc Doc, in map[string]any) (Snapshot, []httpx.Issue, error) {
	var issues []httpx.Issue
	add := func(found ...httpx.Issue) { issues = append(issues, found...) }

	chapter, courseID, courseKnown := 0, uint64(0), false
	newIn, inNew := ctx.Value(newChapterKey{}).(uint64)
	switch id, ok := whole(in["chapter_id"]); {
	case inNew && ok && id == 0:
		// A chapter a package has yet to create: the lesson is checked against the course the chapter
		// goes into (0 when that course is new too), never against another course's chapter.
		courseID, courseKnown = newIn, true
	case in["chapter_id"] == nil:
		add(requiredIssue("chapter_id"))
	case !ok || id < 1:
		add(typeIssue("chapter_id", "integer"))
	default:
		course, err := q.ChapterCourse(ctx, uint64(id)) //nolint:gosec // at least 1
		switch {
		case errors.Is(err, sql.ErrNoRows):
			add(issueAt("chapter_id", "unknown_chapter", "This chapter does not exist.", nil))
		case err != nil:
			return nil, nil, err
		default:
			chapter, courseID, courseKnown = id, course, true
		}
	}

	slug := doc.Slug
	if !doc.Published {
		s, found, err := lessonSlug(ctx, q, in["slug"], doc.ID)
		if err != nil {
			return nil, nil, err
		}
		add(found...)
		slug = s
	}
	title, found := text(in["title"], "title", MaxTitle, true)
	add(found...)
	summary, found := text(in["summary"], "summary", MaxSummary, false)
	add(found...)
	minutes := 0
	switch m, ok := whole(in["estimated_minutes"]); {
	case in["estimated_minutes"] == nil:
		add(requiredIssue("estimated_minutes"))
	case !ok:
		add(typeIssue("estimated_minutes", "integer"))
	case m < 1:
		add(issueAt("estimated_minutes", "minimum", "Use 1 or more.", map[string]any{"min": 1}))
	case m > MaxMinutes:
		add(issueAt("estimated_minutes", "maximum", fmt.Sprintf("Use %d or less.", MaxMinutes), map[string]any{"max": MaxMinutes}))
	default:
		minutes = m
	}
	objectives, found := textList(in["objectives"], "objectives", MaxListItems, MaxListText)
	add(found...)
	takeaways, found := textList(in["key_takeaways"], "key_takeaways", MaxListItems, MaxListText)
	add(found...)
	resources, found := resourceList(in["resources"])
	add(found...)

	rows, found, err := Sections(ctx, q, c.reg, lessonRepo{}, doc, in["sections"])
	if err != nil {
		return nil, nil, err
	}
	add(found...)

	// While the blocks are invalid there is no clean list, so check references against the ids sent;
	// otherwise every architecture node would also be reported as pointing nowhere.
	var uuids []string
	if rows != nil {
		for _, r := range rows {
			uuids = append(uuids, r.UUID)
		}
	} else if l, ok := in["sections"].([]any); ok {
		for _, s := range l {
			if m, ok := s.(map[string]any); ok {
				if id, ok := m["id"].(string); ok {
					uuids = append(uuids, strings.ToLower(id))
				}
			}
		}
	}
	arch, found, err := c.maps.Architecture(in["architecture"], uuids, "architecture")
	if err != nil {
		return nil, nil, err
	}
	add(found...)
	if arch != nil && courseKnown {
		if err := dropLinksLeaving(ctx, q, arch, courseID); err != nil {
			return nil, nil, err
		}
	}
	if len(issues) > 0 {
		return nil, issues, nil
	}
	var archValue any
	if arch != nil {
		archValue = arch
	}
	snap, err := Normalize(Snapshot{
		"chapter_id": chapter, "slug": slug, "title": title, "summary": summary, "estimated_minutes": minutes,
		"objectives": objectives, "key_takeaways": takeaways, "resources": resources,
		"sections": SectionsToSnapshot(rows), "architecture": archValue,
	})
	return snap, nil, err
}

func resourceList(v any) ([]any, []httpx.Issue) {
	if v == nil {
		return nil, []httpx.Issue{requiredIssue("resources")}
	}
	list, ok := v.([]any)
	if !ok {
		return nil, []httpx.Issue{typeIssue("resources", "array")}
	}
	if len(list) > MaxListItems {
		return nil, []httpx.Issue{issueAt("resources", "max_items", fmt.Sprintf("Use at most %d items.", MaxListItems), map[string]any{"max": MaxListItems})}
	}
	var issues []httpx.Issue
	out := make([]any, len(list))
	for i, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			issues = append(issues, typeIssue(fmt.Sprintf("resources.%d", i), "object"))
			continue
		}
		label, found := text(m["label"], fmt.Sprintf("resources.%d.label", i), MaxResourceLabel, true)
		issues = append(issues, found...)
		link, found := text(m["url"], fmt.Sprintf("resources.%d.url", i), MaxResourceURL, true)
		issues = append(issues, found...)
		if len(found) == 0 {
			if u, err := url.Parse(link); err != nil || u.Scheme != "https" || u.Host == "" {
				issues = append(issues, issueAt(fmt.Sprintf("resources.%d.url", i), "format", "Links must start with https://.", nil))
			}
		}
		out[i] = map[string]any{"label": label, "url": link}
	}
	return out, issues
}

// dropLinksLeaving removes sub-node links to lessons of another course (a lesson moved to another
// course keeps its architecture, not its old neighbours). Links to unknown or hidden lessons stay:
// readers never see them and the editor lists them as issues.
func dropLinksLeaving(ctx context.Context, q *store.Queries, arch map[string]any, courseID uint64) error {
	nodes, _ := arch["nodes"].([]any)
	var linked []string
	for _, n := range nodes {
		if m, ok := n.(map[string]any); ok {
			if s, ok := m["lesson"].(string); ok && s != "" {
				linked = append(linked, s)
			}
		}
	}
	if len(linked) == 0 {
		return nil
	}
	elsewhere, err := q.SlugsInOtherCourses(ctx, store.SlugsInOtherCoursesParams{Slugs: linked, CourseID: courseID})
	if err != nil {
		return err
	}
	gone := map[string]bool{}
	for _, s := range elsewhere {
		gone[s] = true
	}
	for _, n := range nodes {
		if m, ok := n.(map[string]any); ok {
			if s, ok := m["lesson"].(string); ok && gone[s] {
				delete(m, "lesson")
			}
		}
	}
	return nil
}

// Apply writes a published snapshot to the lesson row and its architecture. A lesson that changed
// chapter joins the end of the new one.
func (c *lessonCopy) Apply(ctx context.Context, q *store.Queries, doc Doc, snap Snapshot, actor uint64) error {
	row, err := q.LessonByID(ctx, doc.ID)
	if err != nil {
		return err
	}
	chapter := uint64(snap["chapter_id"].(float64)) //nolint:forcetypeassert // built by Validate
	position := row.Position
	if chapter != row.CourseChapterID {
		if _, err := q.LockChapter(ctx, chapter); err != nil {
			return err
		}
		max, err := q.MaxLessonPosition(ctx, chapter)
		if err != nil {
			return err
		}
		position = uint16(max + 1) //nolint:gosec // at most a few hundred lessons in a chapter
	}
	marshal := func(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
	if err := q.PublishLessonRow(ctx, store.PublishLessonRowParams{
		CourseChapterID: chapter, Position: position, Slug: snap["slug"].(string), Title: snap["title"].(string), //nolint:forcetypeassert // built by Validate
		Summary: snap["summary"].(string), EstimatedMinutes: uint16(snap["estimated_minutes"].(float64)), //nolint:gosec,forcetypeassert // 1..240
		Objectives: marshal(snap["objectives"]), KeyTakeaways: marshal(snap["key_takeaways"]), Resources: marshal(snap["resources"]),
		UpdatedBy: sql.NullInt64{Int64: int64(actor), Valid: true}, ID: doc.ID, //nolint:gosec // an auto-increment id
	}); err != nil {
		return err
	}
	if snap["architecture"] == nil {
		return q.DeleteArchitecture(ctx, doc.ID)
	}
	return q.UpsertArchitecture(ctx, store.UpsertArchitectureParams{LessonID: doc.ID, Architecture: marshal(snap["architecture"])})
}

func slugTaken(kind string) httpx.Issue {
	return issueAt("slug", "slug_taken", "Another "+kind+" already uses this slug.", nil)
}
