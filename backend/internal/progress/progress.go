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
	SubjectLab               = "lab"
	SubjectExerciseAttempt   = "exercise_attempt"
	SubjectAssessmentAttempt = "assessment_attempt"
)

// Service records activity, reports the learner's figures and detects milestones.
type Service struct {
	q       *store.Queries
	roadmap Roadmap
	courses Courses
	once    Once
	events  Publisher
	now     func() time.Time
}

// New builds the service.
func New(db *sql.DB, roadmap Roadmap, courses Courses, once Once, events Publisher) *Service {
	return &Service{q: store.New(db), roadmap: roadmap, courses: courses, once: once, events: events, now: time.Now}
}

func (s *Service) record(ctx context.Context, userID uint64, typ store.LearningActivitiesType, subject string, id uint64, seconds int, at time.Time) error {
	return s.q.InsertActivity(ctx, store.InsertActivityParams{
		UserID: userID, Type: typ, SubjectType: subject, SubjectID: id,
		DurationSeconds: uint32(max(0, seconds)), OccurredAt: at.UTC().Truncate(time.Second), //nolint:gosec // capped at 4 hours by learning
	})
}

// LessonStarted records `lesson_started`.
func (s *Service) LessonStarted(ctx context.Context, e events.LessonStarted) error {
	if err := s.record(ctx, e.UserID, store.LearningActivitiesTypeLessonStarted, SubjectLesson, e.LessonID, 0, e.At); err != nil {
		return err
	}
	return s.streakMilestone(ctx, e.UserID)
}

// LessonCompleted records `lesson_completed` the first time and `study_session` after.
func (s *Service) LessonCompleted(ctx context.Context, e events.LessonCompleted) error {
	typ := store.LearningActivitiesTypeStudySession
	if e.FirstTime {
		typ = store.LearningActivitiesTypeLessonCompleted
	}
	if err := s.record(ctx, e.UserID, typ, SubjectLesson, e.LessonID, e.Seconds, e.At); err != nil {
		return err
	}
	if err := s.lessonMilestones(ctx, e.UserID, e.LessonID); err != nil {
		return err
	}
	return s.streakMilestone(ctx, e.UserID)
}

// ExerciseSubmitted records `exercise_submitted` with the attempt's time.
func (s *Service) ExerciseSubmitted(ctx context.Context, e events.ExerciseSubmitted) error {
	if err := s.record(ctx, e.UserID, store.LearningActivitiesTypeExerciseSubmitted, SubjectExerciseAttempt, e.AttemptID, e.Seconds, e.At); err != nil {
		return err
	}
	return s.streakMilestone(ctx, e.UserID)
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

// LabCompleted records `lab_completed` (no duration: lab time is not measured, D33).
func (s *Service) LabCompleted(ctx context.Context, e events.LabCompleted) error {
	if err := s.record(ctx, e.UserID, store.LearningActivitiesTypeLabCompleted, SubjectLab, e.LabID, 0, e.At); err != nil {
		return err
	}
	return s.streakMilestone(ctx, e.UserID)
}

// AssessmentSubmitted records `assessment_submitted` (no duration).
func (s *Service) AssessmentSubmitted(ctx context.Context, e events.AssessmentSubmitted) error {
	if err := s.record(ctx, e.UserID, store.LearningActivitiesTypeAssessmentSubmitted, SubjectAssessmentAttempt, e.AttemptID, 0, e.At); err != nil {
		return err
	}
	return s.streakMilestone(ctx, e.UserID)
}
