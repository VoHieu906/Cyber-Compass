package authoring

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"cybercompass/internal/content/coursemap"
	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
)

// The course map admin (ARCHITECTURE §6.8).

// Audit actions of a map change; the history lists exactly these.
const (
	graphSaved    = "course_graph.saved"
	graphRestored = "course_graph.restored"
)

func decodeMap(raw []byte) map[string]any {
	var m map[string]any
	_ = json.Unmarshal(raw, &m) // a stored map that is not an object is no map (check-graphs reports it)
	return m
}

// orNil keeps a nil map from becoming a non-nil `any` (JSON null, not an empty object).
func orNil(m map[string]any) any {
	if m == nil {
		return nil
	}
	return m
}

// graphChanges is the `graph` pair [before, after] of a map audit entry.
func graphChanges(raw []byte) []any {
	var c struct {
		Graph []any `json:"graph"`
	}
	if json.Unmarshal(raw, &c) != nil || len(c.Graph) != 2 {
		return nil
	}
	return c.Graph
}

// suggestSections turns working-copy rows into what the suggestion rules read.
func suggestSections(rows []documents.SectionRow) []coursemap.SuggestSection {
	out := make([]coursemap.SuggestSection, len(rows))
	for i, r := range rows {
		payload, _ := r.Payload.(map[string]any)
		out[i] = coursemap.SuggestSection{UUID: r.UUID, Type: r.Type, Payload: payload}
		if r.Heading != nil {
			out[i].Heading = *r.Heading
		}
	}
	return out
}

// lessonSuggestions are the architecture suggestions of a working copy.
func lessonSuggestions(snap Snapshot, rows []documents.SectionRow) []map[string]any {
	summary, _ := snap["summary"].(string)
	arch, _ := snap["architecture"].(map[string]any)
	return coursemap.ForLesson(summary, suggestSections(rows), arch)
}

// mapLessons is what the issue and suggestion rules read of a course's live lessons.
type mapLessons struct {
	live          []string
	architectures map[string]map[string]any
	suggest       []coursemap.SuggestLesson
}

// loadMapLessons reads every lesson of a course (rows, any status) and the live ones as the rules see them.
func loadMapLessons(ctx context.Context, q *store.Queries, course uint64) ([]store.CourseLessonsForMapRow, mapLessons, error) {
	ml := mapLessons{architectures: map[string]map[string]any{}}
	rows, err := q.CourseLessonsForMap(ctx, course)
	if err != nil {
		return nil, ml, err
	}
	secs, err := q.CourseLiveSections(ctx, course)
	if err != nil {
		return nil, ml, err
	}
	sections := map[string][]coursemap.SuggestSection{}
	for _, sec := range secs {
		cs := coursemap.SuggestSection{UUID: sec.Uuid, Type: sec.Type, Payload: decodeMap(sec.Payload)}
		if sec.Heading.Valid {
			cs.Heading = sec.Heading.String
		}
		sections[sec.Slug] = append(sections[sec.Slug], cs)
	}
	for _, l := range rows {
		if l.Status != store.LessonsStatusPublished {
			continue
		}
		arch := decodeMap(l.Architecture)
		ml.live = append(ml.live, l.Slug)
		ml.architectures[l.Slug] = arch
		ml.suggest = append(ml.suggest, coursemap.SuggestLesson{Slug: l.Slug, Chapter: l.ChapterID, Summary: l.Summary, Architecture: arch, Sections: sections[l.Slug]})
	}
	return rows, ml, nil
}

// CourseSuggestions are the suggestions for a course's map (content:check-graphs uses them too).
func CourseSuggestions(ctx context.Context, db *sql.DB, course uint64, graph map[string]any) ([]map[string]any, error) {
	q := store.New(db)
	head, err := q.CourseHead(ctx, course)
	if err != nil {
		return nil, err
	}
	_, ml, err := loadMapLessons(ctx, q, course)
	if err != nil {
		return nil, err
	}
	return coursemap.Suggest(graph, ml.suggest, head.Summary), nil
}

// CourseGraph is the course map panel of a course.
func (s *Service) CourseGraph(ctx context.Context, id uint64) (Obj, error) {
	q := store.New(s.db)
	course, err := q.CourseHead(ctx, id)
	if err != nil {
		return nil, notFoundOr(err)
	}
	var graph map[string]any
	lock, owned := uint32(0), false
	switch row, err := q.CourseGraph(ctx, id); {
	case err == nil:
		graph, lock, owned = decodeMap(row.Graph), row.LockVersion, row.UpdatedBy.Valid
	case !errors.Is(err, sql.ErrNoRows):
		return nil, err
	}
	rows, ml, err := loadMapLessons(ctx, q, id)
	if err != nil {
		return nil, err
	}
	lessons := []Obj{}
	for _, l := range rows {
		arch := decodeMap(l.Architecture)
		var problem, shape any
		if arch != nil {
			problem, shape = arch["problem"], arch["shape"]
		}
		lessons = append(lessons, Obj{"id": l.ID, "slug": l.Slug, "title": l.Title, "status": string(l.Status), "problem": problem, "shape": shape, "architecture": orNil(arch)})
	}
	issues := []Obj{}
	for _, i := range coursemap.FindIssues(graph, ml.live, ml.architectures) {
		item := Obj{"type": i.Type, "lesson": i.Lesson}
		if i.Detail != "" {
			item["detail"] = i.Detail
		}
		issues = append(issues, item)
	}
	entries, err := q.CourseGraphHistory(ctx, sql.NullInt64{Int64: int64(id), Valid: true}) //nolint:gosec // an auto-increment id
	if err != nil {
		return nil, err
	}
	history := make([]Obj, len(entries))
	for i, e := range entries {
		var actor any
		if e.Actor != "" {
			actor = e.Actor
		}
		pair := graphChanges(e.Changes)
		history[i] = Obj{"id": e.ID, "action": e.Action, "at": iso(e.CreatedAt), "actor": actor, "has_before": pair != nil && pair[0] != nil}
	}
	return Obj{
		"course": Obj{"id": course.ID, "slug": course.Slug, "title": course.Title},
		"graph":  orNil(graph), "lock_version": lock, "owned_by_admin": owned,
		"lessons": lessons, "issues": issues, "suggestions": coursemap.Suggest(graph, ml.suggest, course.Summary), "history": history,
	}, nil
}

// SaveCourseGraph saves a map live: validated (422 keyed by `graph.…`), the lock checked (409),
// audited with the whole map before and after, and admin-owned from now on.
func (s *Service) SaveCourseGraph(ctx context.Context, actor, course uint64, input any, lock uint32) error {
	return s.saveGraph(ctx, actor, course, input, lock, graphSaved, nil)
}

func (s *Service) saveGraph(ctx context.Context, actor, course uint64, input any, lock uint32, action string, extra Obj) error {
	return InTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) error {
		if _, err := q.LockCourse(ctx, course); err != nil {
			return notFoundOr(err)
		}
		// Lessons are deliberately not checked: one that is gone later must never block a save.
		graph, issues, err := s.maps.CourseGraph(input, nil, "graph")
		if err != nil {
			return err
		}
		if len(issues) > 0 {
			return httpx.Validation(issues...)
		}
		current, err := q.CourseGraphForUpdate(ctx, course)
		exists := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if current.LockVersion != lock { // no map: lock 0
			return conflict("course map")
		}
		raw, err := json.Marshal(graph)
		if err != nil {
			return err
		}
		by := sql.NullInt64{Int64: int64(actor), Valid: true} //nolint:gosec // an auto-increment id
		if exists {
			err = q.UpdateCourseGraphByAdmin(ctx, store.UpdateCourseGraphByAdminParams{Graph: raw, UpdatedBy: by, CourseID: course})
		} else {
			err = q.InsertCourseGraphByAdmin(ctx, store.InsertCourseGraphByAdminParams{CourseID: course, Graph: raw, UpdatedBy: by})
		}
		if err != nil {
			return err
		}
		changes := Obj{"graph": []any{orNil(decodeMap(current.Graph)), graph}}
		for k, v := range extra {
			changes[k] = v
		}
		return record(ctx, s.audit, tx, actor, action, "course", course, changes)
	})
}

// RestoreCourseGraph puts back the map as it was before or after an audited map change of this
// course, through the same save.
func (s *Service) RestoreCourseGraph(ctx context.Context, actor, course, entry uint64, side string, lock uint32) error {
	q := store.New(s.db)
	if _, err := q.CourseHead(ctx, course); err != nil {
		return notFoundOr(err)
	}
	if side != "before" && side != "after" {
		return httpx.Validation(httpx.Issue{Path: "side", Code: "enum", Message: "Choose before or after."})
	}
	var graph any
	e, err := q.CourseGraphEntry(ctx, entry)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return err
	case slices.Contains([]string{graphSaved, graphRestored}, e.Action) && e.SubjectType == "course" && e.SubjectID.Int64 == int64(course): //nolint:gosec // an auto-increment id
		if pair := graphChanges(e.Changes); pair != nil {
			graph = pair[1]
			if side == "before" {
				graph = pair[0]
			}
		}
	}
	if graph == nil {
		return httpx.Validation(httpx.Issue{Path: "entry", Code: "no_map", Message: "This change has no course map to restore."})
	}
	return s.saveGraph(ctx, actor, course, graph, lock, graphRestored, Obj{"restored_from": entry, "side": side})
}
