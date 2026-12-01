package catalog

import "context"

// CourseMaps is what the course page needs from the content module: the course map as learners
// may see it (nil when the course has none).
type CourseMaps interface {
	LearnerMap(ctx context.Context, courseID uint64) (map[string]any, error)
}
