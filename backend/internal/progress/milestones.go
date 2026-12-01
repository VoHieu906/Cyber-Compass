package progress

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"cybercompass/internal/progress/store"
	"cybercompass/internal/shared/events"
)

// Milestones (ARCHITECTURE §6.5): each is announced once per learner, by its key.

var (
	roadmapSteps = []int{25, 50, 75, 100}
	streakSteps  = []int{7, 30, 100}
)

// announce raises the milestone; the key is claimed by the notification when it is sent, so a
// milestone that could not be delivered (an error, a suspended account) is tried again.
func (s *Service) announce(ctx context.Context, userID uint64, key string, params map[string]any, url string) {
	s.events.Publish(ctx, events.MilestoneReached{UserID: userID, Key: key, Params: params, URL: url})
}

// lessonMilestones runs after a lesson completion: the course it finished and the roadmap steps.
func (s *Service) lessonMilestones(ctx context.Context, userID, lessonID uint64) error {
	c, err := s.q.CompletedCourseOfLesson(ctx, store.CompletedCourseOfLessonParams{UserID: userID, ID: lessonID})
	switch {
	case err == nil:
		s.announce(ctx, userID, fmt.Sprintf("course:%d", c.ID), map[string]any{"kind": "course", "title": c.Title, "slug": c.Slug}, "/courses/"+c.Slug)
	case !errors.Is(err, sql.ErrNoRows):
		return err
	}
	r, err := s.roadmap.Summary(ctx, userID, 0)
	if err != nil || r == nil {
		return err
	}
	reached := 0
	for _, step := range roadmapSteps {
		if r.CompletionPercent >= step {
			reached = step
		}
	}
	for _, step := range roadmapSteps { // the steps below the highest are used up for good; the highest is claimed on sending
		if step < reached {
			if _, err := s.once.Claim(ctx, userID, fmt.Sprintf("roadmap:%s:%d", r.CareerSlug, step)); err != nil {
				return err
			}
		}
	}
	if reached > 0 {
		s.announce(ctx, userID, fmt.Sprintf("roadmap:%s:%d", r.CareerSlug, reached), map[string]any{"kind": "roadmap", "percent": reached, "title": r.Career}, "/roadmap")
	}
	return nil
}

// streakMilestone runs after any activity: today makes a streak of exactly 7, 30 or 100 days.
func (s *Service) streakMilestone(ctx context.Context, userID uint64) error {
	st, err := s.StreakFor(ctx, userID)
	if err != nil || !st.ActiveToday {
		return err
	}
	for _, n := range streakSteps {
		if st.Current != n {
			continue
		}
		last, _ := time.Parse(time.DateOnly, st.LastActiveOn)
		first := last.AddDate(0, 0, -(n - 1)).Format(time.DateOnly)
		s.announce(ctx, userID, fmt.Sprintf("streak:%d:%s", n, first), map[string]any{"kind": "streak", "days": n}, "/dashboard")
		return nil
	}
	return nil
}
