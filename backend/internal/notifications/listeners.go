package notifications

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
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
	LessonID uint64 `json:"lesson_id"`
}

// LessonPublished queues the fan-out, so publishing never waits on it.
func (s *Service) LessonPublished(ctx context.Context, e events.LessonPublished) error {
	return queue.Enqueue(ctx, s.db, RecommendJob, recommendPayload{LessonID: e.LessonID})
}

// Recommend is the handler of RecommendJob: it recommends a newly published lesson to learners
// whose active roadmap holds one of its topics and to learners enrolled in its course, unless they
// completed it. Each learner is told once per lesson.
func (s *Service) Recommend(ctx context.Context, payload json.RawMessage) error {
	var p recommendPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return fmt.Errorf("%s: payload: %w", RecommendJob, err)
	}
	l, err := s.q.LessonToRecommend(ctx, p.LessonID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // no longer visible: nothing to recommend
	}
	if err != nil {
		return err
	}
	topicOf := map[uint64]string{}
	onPath, err := s.q.PathLearnersOfLesson(ctx, p.LessonID)
	if err != nil {
		return err
	}
	var users []uint64
	for _, r := range onPath {
		topicOf[r.UserID] = text(r.Topic)
		users = append(users, r.UserID)
	}
	enrolled, err := s.q.EnrolledInCourse(ctx, l.CourseID)
	if err != nil {
		return err
	}
	users = append(users, enrolled...)
	slices.Sort(users)
	for _, id := range slices.Compact(users) {
		done, err := s.q.LessonCompletedBy(ctx, store.LessonCompletedByParams{UserID: id, LessonID: p.LessonID})
		if err != nil {
			return err
		}
		if done > 0 {
			continue
		}
		params := map[string]any{"lesson": l.Title, "slug": l.Slug, "context": l.CourseTitle, "via": "course"}
		if topic, ok := topicOf[id]; ok {
			params["context"], params["via"] = topic, "roadmap"
		}
		if _, err := s.Notify(ctx, id, Recommendation, params, "/learn/"+l.Slug, fmt.Sprintf("recommendation:lesson:%d", p.LessonID)); err != nil {
			return err
		}
	}
	return nil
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
