package learning

import "context"

// SectionUUIDs derives a lesson section's stable UUID from the lesson slug and the section key
// (the content module's rule, D20); exercise files name sections by key.
type SectionUUIDs func(lessonSlug, key string) string

// Sections is what the reader needs from the content module: a lesson's sections as readers get
// them (images resolved, 3D code withheld when scripts are off).
type Sections interface {
	LessonSections(ctx context.Context, lessonID uint64) ([]map[string]any, error)
}

// Enrollments is what completing a lesson needs from the catalog: stamping the enrolment of a
// finished course once the completion is committed (ARCHITECTURE §6.4).
type Enrollments interface {
	CompleteIfFinished(ctx context.Context, userID, courseID uint64) error
}

// Lab is a lab that practises a lesson.
type Lab struct{ Slug, Title string }

// PracticeLabs lists the offered labs of a lesson (the labs module, F8 Phase 8).
type PracticeLabs func(ctx context.Context, lessonID uint64) ([]Lab, error)

// Publisher raises domain events after a commit (platform/events.Bus).
type Publisher interface {
	Publish(ctx context.Context, event any)
}
