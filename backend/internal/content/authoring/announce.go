package authoring

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	"cybercompass/internal/content/store"
)

const announceTimeout = 10 * time.Second

// announceIn marks the lessons of a course that learners can see and were not told about, and queues
// one message for them (ARCHITECTURE §6.5). The caller holds the course row's lock, so two publish
// actions never announce the same lesson.
func (s *Service) announceIn(ctx context.Context, q *store.Queries, tx *sql.Tx, course uint64) (int, error) {
	lessons, err := q.UnannouncedLessons(ctx, course)
	if err != nil || len(lessons) == 0 {
		return 0, err
	}
	if err := q.MarkLessonsAnnounced(ctx, lessons); err != nil {
		return 0, err
	}
	return len(lessons), s.announcer.AnnounceLessons(ctx, tx, lessons)
}

// announceCoursesOf announces what is new in every course the published lessons are in. The lessons
// are already live, so a failure is logged: they stay unannounced for the next publish action.
func (s *Service) announceCoursesOf(ctx context.Context, published []uint64) {
	if len(published) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), announceTimeout)
	defer cancel()
	courses, err := store.New(s.db).CoursesOfLessons(ctx, published)
	if err != nil {
		slog.ErrorContext(ctx, "new lessons were not announced", "lessons", published, "error", err)
		return
	}
	for _, course := range courses {
		err := inPublishTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) error {
			if _, err := q.LockCourseRow(ctx, course); err != nil {
				return err
			}
			_, err := s.announceIn(ctx, q, tx, course)
			return err
		})
		if err != nil {
			slog.ErrorContext(ctx, "new lessons were not announced", "course", course, "error", err)
		}
	}
}
