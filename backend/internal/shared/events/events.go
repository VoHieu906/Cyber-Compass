// Package events holds the payloads of the domain events (ARCHITECTURE D33): data only, no
// logic, the standard library only. Publishers and listeners import it; the composition root
// registers the listeners on platform/events.
package events

import "time"

// LessonStarted: a learner started a lesson for the first time.
type LessonStarted struct {
	UserID, LessonID uint64
	At               time.Time
}

// LessonCompleted: a learner completed a lesson. Seconds is the study time counted by this call
// (0 when a passing exercise attempt completed it: the attempt records its own time). FirstTime
// is false for a repeat completion.
type LessonCompleted struct {
	UserID, LessonID uint64
	Seconds          int
	FirstTime        bool
	At               time.Time
}

// ExerciseSubmitted: a learner submitted an exercise attempt.
type ExerciseSubmitted struct {
	UserID, AttemptID, LessonID uint64
	Seconds                     int
	Passed                      bool
	At                          time.Time
}

// LabCompleted: a learner completed a lab for the first time (never again after a restart).
type LabCompleted struct {
	UserID, LabID, AttemptID uint64
	At                       time.Time
}

// AssessmentSubmitted: a learner submitted an assessment attempt.
type AssessmentSubmitted struct {
	UserID, AttemptID uint64
	Score             int    // the overall score, a whole percent
	Band              string // gap, developing or strength
	At                time.Time
}

// MilestoneReached: a learner reached a milestone (ARCHITECTURE §6.5). Params are what the
// notification shows (`kind` is course, roadmap or streak); URL is a path in the web app.
type MilestoneReached struct {
	UserID uint64
	Key    string // the one-off key; notifications claims it when it sends
	Params map[string]any
	URL    string
}

// LessonPublished: a lesson was published for the first time. Nothing in Go raises it before the
// authoring phase (F8 Phase 10); notifications already react to it.
type LessonPublished struct{ LessonID uint64 }
