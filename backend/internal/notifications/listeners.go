package notifications

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"time"
	_ "time/tzdata" // reminders follow each learner's timezone on a server without zoneinfo

	"cybercompass/internal/notifications/store"
	"cybercompass/internal/platform/queue"
	"cybercompass/internal/shared/events"
)

// The listeners turn events into notifications (ARCHITECTURE §6.5); the composition root
// registers them. Each runs after the action that caused it has committed.

// LessonCompleted tells a learner about their first completion of a lesson.
func (s *Service) LessonCompleted(ctx context.Context, e events.LessonCompleted) error {
	if !e.FirstTime {
		return nil
	}
	l, err := s.q.LessonTitle(ctx, e.LessonID)
	if err != nil {
		return err
	}
	_, err = s.Notify(ctx, e.UserID, LessonCompleted, map[string]any{"lesson": l.Title, "slug": l.Slug}, "/dashboard", "")
	return err
}

// AssessmentSubmitted tells a learner their score.
func (s *Service) AssessmentSubmitted(ctx context.Context, e events.AssessmentSubmitted) error {
	_, err := s.Notify(ctx, e.UserID, AssessmentScore, map[string]any{"score": e.Score, "band": e.Band, "attempt": e.AttemptID},
		fmt.Sprintf("/assessment/attempts/%d/result", e.AttemptID), "")
	return err
}

// MilestoneReached tells a learner about a milestone (progress claimed its key).
func (s *Service) MilestoneReached(ctx context.Context, e events.MilestoneReached) error {
	_, err := s.Notify(ctx, e.UserID, Milestone, e.Params, e.URL, e.Key)
	return err
}

// RecommendJob is the queue kind that tells learners about a new lesson.
const RecommendJob = "notifications.recommend"

type recommendPayload struct {
	LessonIDs []uint64 `json:"lesson_ids"`
	// LessonID is the payload before F30: a job queued by the previous release still runs.
	LessonID uint64 `json:"lesson_id,omitempty"`
}

// AnnounceLessons queues the fan-out for lessons of one course that learners can now see, in the
// transaction that marks them as announced.
func (s *Service) AnnounceLessons(ctx context.Context, tx *sql.Tx, lessonIDs []uint64) error {
	return queue.Enqueue(ctx, tx, RecommendJob, recommendPayload{LessonIDs: lessonIDs})
}

// Recommend is the handler of RecommendJob (ARCHITECTURE §6.5 "New lessons in a course"): one message
// for all the lessons to each learner enrolled in their course or with one of their topics on the
// active roadmap, unless they completed them all.
func (s *Service) Recommend(ctx context.Context, payload json.RawMessage) error {
	var job recommendPayload
	if err := json.Unmarshal(payload, &job); err != nil {
		return fmt.Errorf("%s: payload: %w", RecommendJob, err)
	}
	announced := job.LessonIDs
	if len(announced) == 0 {
		announced = []uint64{job.LessonID}
	}
	lessons, err := s.q.LessonsToRecommend(ctx, announced)
	if err != nil || len(lessons) == 0 { // none is visible any more: nothing to recommend
		return err
	}
	visible := make([]uint64, len(lessons))
	for index, lesson := range lessons {
		visible[index] = lesson.ID
	}
	topicOf := map[uint64]string{}
	onPath, err := s.q.PathLearnersOfLessons(ctx, visible)
	if err != nil {
		return err
	}
	learners, err := s.q.EnrolledInCourse(ctx, lessons[0].CourseID)
	if err != nil {
		return err
	}
	for _, learner := range onPath {
		topicOf[learner.UserID] = text(learner.Topic)
		learners = append(learners, learner.UserID)
	}
	slices.Sort(learners)
	// Lessons may be hidden between two attempts of the job, so the key comes from the payload.
	onceKey := fmt.Sprintf("recommendation:lesson:%d", slices.Min(announced))
	for _, id := range slices.Compact(learners) {
		completed, err := s.q.LessonsCompletedBy(ctx, store.LessonsCompletedByParams{UserID: id, Ids: visible})
		if err != nil {
			return err
		}
		if completed == int64(len(visible)) {
			continue
		}
		params, url := newLessonMessage(lessons, topicOf[id])
		if _, err := s.Notify(ctx, id, Recommendation, params, url, onceKey); err != nil {
			return err
		}
	}
	return nil
}

// newLessonMessage is about the lesson when there is one (topic is the learner's roadmap topic, if
// any), and about the course when there are more.
func newLessonMessage(lessons []store.LessonsToRecommendRow, topic string) (params map[string]any, url string) {
	lesson := lessons[0]
	if len(lessons) > 1 {
		return map[string]any{"kind": "course", "course": lesson.CourseTitle, "slug": lesson.CourseSlug, "count": len(lessons)}, "/courses/" + lesson.CourseSlug
	}
	params = map[string]any{"lesson": lesson.Title, "slug": lesson.Slug, "context": lesson.CourseTitle, "via": "course"}
	if topic != "" {
		params["context"], params["via"] = topic, "roadmap"
	}
	return params, "/learn/" + lesson.Slug
}

// ReminderHour is the local hour at which learners who have not studied are reminded.
const ReminderHour = 18

func location(name string) *time.Location {
	if loc, err := time.LoadLocation(name); err == nil && name != "" && name != "Local" {
		return loc
	}
	return time.UTC
}

// SendReminders is the hourly task: it reminds learners with a learning goal, at 18:00 in their
// own timezone, who have no activity yet that local day (at most one reminder per local day). It
// returns how many were sent.
func (s *Service) SendReminders(ctx context.Context) (int, error) {
	sent, after := 0, uint64(0)
	for {
		batch, err := s.q.ReminderCandidates(ctx, store.ReminderCandidatesParams{ID: after, Limit: 200})
		if err != nil || len(batch) == 0 {
			return sent, err
		}
		for _, c := range batch {
			after = c.ID
			now := s.now().In(location(text(c.Timezone)))
			if now.Hour() != ReminderHour {
				continue
			}
			day := now.Format(time.DateOnly)
			start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).UTC()
			active, err := s.q.ActiveSince(ctx, store.ActiveSinceParams{UserID: c.ID, OccurredAt: start})
			if err != nil {
				return sent, err
			}
			if active > 0 {
				continue
			}
			streak, err := s.streaks.CurrentStreak(ctx, c.ID)
			if err != nil {
				return sent, err
			}
			ok, err := s.Notify(ctx, c.ID, Reminder, map[string]any{"streak": streak}, "/dashboard", "reminder:"+day)
			if err != nil {
				return sent, err
			}
			if ok {
				sent++
			}
		}
	}
}
