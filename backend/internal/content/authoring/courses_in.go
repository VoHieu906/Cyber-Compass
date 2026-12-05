package authoring

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
)

// What a content package needs of course structure, inside its transaction (D67: a package writes
// through the same code as the admin, so the rules and the audit entries are the same).

// CreateChapterIn adds a chapter at the end of a course and audits `chapter.created`.
func (s *Service) CreateChapterIn(ctx context.Context, q *store.Queries, tx *sql.Tx, actor, course uint64, title string) (uint64, error) {
	title, issues := chapterTitle(title)
	if len(issues) > 0 {
		return 0, httpx.Validation(issues...)
	}
	if _, err := q.LockCourse(ctx, course); err != nil {
		return 0, notFoundOr(err)
	}
	max, err := q.MaxChapterPosition(ctx, course)
	if err != nil {
		return 0, err
	}
	last, err := q.InsertChapter(ctx, store.InsertChapterParams{CourseID: course, Title: title, Position: uint16(max + 1)}) //nolint:gosec // a few chapters
	if err != nil {
		return 0, err
	}
	id := uint64(last) //nolint:gosec // an auto-increment id
	return id, record(ctx, s.audit, tx, actor, "chapter.created", "chapter", id, Obj{"title": title, "course_id": course})
}

// CheckCourseGraph validates a course map against the lessons it may name (the map's own schema,
// budgets and references) and returns it cleaned. Issue paths start with path.
func (s *Service) CheckCourseGraph(input any, lessons []string, path string) (map[string]any, []httpx.Issue, error) {
	return s.maps.CourseGraph(input, lessons, path)
}

// SaveCourseGraphIn writes a checked course map inside the caller's transaction, owned by the actor
// (D58), and audits `course_graph.saved` with extra (a package marks its source) so the map's history
// and restore keep working. It takes the lock itself: the caller has already decided that the map
// may be replaced.
func (s *Service) SaveCourseGraphIn(ctx context.Context, q *store.Queries, tx *sql.Tx, actor, course uint64, graph map[string]any, extra Obj) error {
	current, err := q.CourseGraphForUpdate(ctx, course)
	exists := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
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
	return record(ctx, s.audit, tx, actor, graphSaved, "course", course, changes)
}

type newChapterKey struct{}

// WithNewChapter marks a context in which a lesson may name chapter 0: a chapter a package creates
// in the course with this id (0 for a course the package creates too). The lesson is validated
// against that course, so no other course's chapter stands in for it.
func WithNewChapter(ctx context.Context, courseID uint64) context.Context {
	return context.WithValue(ctx, newChapterKey{}, courseID)
}
