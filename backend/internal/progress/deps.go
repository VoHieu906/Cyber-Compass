package progress

import (
	"context"
	"time"
)

// RoadmapSummary is what the dashboard needs of the active roadmap.
type RoadmapSummary struct {
	Career, CareerSlug string
	CompletionPercent  int
	Next               []OpenLesson
}

// OpenLesson is a lesson to study next, with the roadmap topic it belongs to.
type OpenLesson struct {
	Slug, Title, Topic string
	EstimatedMinutes   int
}

// Roadmap is what progress needs from the roadmap module: nil without an active roadmap.
type Roadmap interface {
	Summary(ctx context.Context, userID uint64, limit int) (*RoadmapSummary, error)
}

// EnrolledCourse is a learner's standing in one enrolled course.
type EnrolledCourse struct {
	Slug, Title, DomainSlug, DomainName string
	EnrolledAt                          time.Time
	CompletedAt                         *time.Time
	Completed, Total, Percent           int
	NextSlug, NextTitle                 string
	NextMinutes                         int
}

// Courses is what progress needs from the catalog: the learner's enrolments, newest first.
type Courses interface {
	Enrolled(ctx context.Context, userID uint64) ([]EnrolledCourse, error)
	// CompletedLessons counts every visible lesson the learner completed, enrolled or not.
	CompletedLessons(ctx context.Context, userID uint64) (int, error)
}

// Once claims a one-off key for a learner (notifications' notification_sends): true the first time.
type Once interface {
	Claim(ctx context.Context, userID uint64, key string) (bool, error)
}

// Publisher raises domain events (platform/events.Bus).
type Publisher interface {
	Publish(ctx context.Context, event any)
}
