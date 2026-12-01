// Package progress owns learning activity (ARCHITECTURE D33, §6.4): the append-only
// learning_activities rows written from the domain events, and the learner's clock. Streaks,
// weekly figures, milestones and the /progress routes arrive in F8 Phase 6.
package progress

import (
	"context"
	"database/sql"
	"time"
	_ "time/tzdata" // the learner's timezone works on a server without zoneinfo (distroless)

	"cybercompass/internal/progress/store"
	"cybercompass/internal/shared/events"
)

// Subject types of activity rows.
const (
	SubjectLesson            = "lesson"
	SubjectExerciseAttempt   = "exercise_attempt"
	SubjectAssessmentAttempt = "assessment_attempt"
)

// Service records activity.
type Service struct{ q *store.Queries }

// New builds the service.
func New(db *sql.DB) *Service { return &Service{q: store.New(db)} }

func (s *Service) record(ctx context.Context, userID uint64, typ store.LearningActivitiesType, subject string, id uint64, seconds int, at time.Time) error {
	return s.q.InsertActivity(ctx, store.InsertActivityParams{
		UserID: userID, Type: typ, SubjectType: subject, SubjectID: id,
		DurationSeconds: uint32(max(0, seconds)), OccurredAt: at.UTC().Truncate(time.Second), //nolint:gosec // capped at 4 hours by learning
	})
}

// LessonStarted records `lesson_started`.
func (s *Service) LessonStarted(ctx context.Context, e events.LessonStarted) error {
	return s.record(ctx, e.UserID, store.LearningActivitiesTypeLessonStarted, SubjectLesson, e.LessonID, 0, e.At)
}

// LessonCompleted records `lesson_completed` the first time and `study_session` after.
func (s *Service) LessonCompleted(ctx context.Context, e events.LessonCompleted) error {
	typ := store.LearningActivitiesTypeStudySession
	if e.FirstTime {
		typ = store.LearningActivitiesTypeLessonCompleted
	}
	return s.record(ctx, e.UserID, typ, SubjectLesson, e.LessonID, e.Seconds, e.At)
}

// ExerciseSubmitted records `exercise_submitted` with the attempt's time.
func (s *Service) ExerciseSubmitted(ctx context.Context, e events.ExerciseSubmitted) error {
	return s.record(ctx, e.UserID, store.LearningActivitiesTypeExerciseSubmitted, SubjectExerciseAttempt, e.AttemptID, e.Seconds, e.At)
}

// Zone is the learner's timezone: the stored IANA name (legacy aliases such as Asia/Saigon
// included), or UTC when it is missing or unknown (§6.4).
func Zone(name string) *time.Location {
	if name == "" || name == "Local" {
		return time.UTC
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

// LocalDate is the learner's calendar date of a moment, as YYYY-MM-DD.
func LocalDate(at time.Time, zone string) string { return at.In(Zone(zone)).Format(time.DateOnly) }

// WeekStart is the Monday that starts the learner's week holding the date (YYYY-MM-DD).
func WeekStart(at time.Time, zone string) string {
	local := at.In(Zone(zone))
	back := (int(local.Weekday()) + 6) % 7 // Monday 0 … Sunday 6
	return local.AddDate(0, 0, -back).Format(time.DateOnly)
}

// AssessmentSubmitted records `assessment_submitted` (no duration).
func (s *Service) AssessmentSubmitted(ctx context.Context, e events.AssessmentSubmitted) error {
	return s.record(ctx, e.UserID, store.LearningActivitiesTypeAssessmentSubmitted, SubjectAssessmentAttempt, e.AttemptID, 0, e.At)
}
