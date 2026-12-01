package careers

import (
	"context"

	"cybercompass/internal/platform/httpx/apicommon"
)

// SuggestedCourse is a published course with what the career page sorts it by.
type SuggestedCourse struct {
	Course     apicommon.CourseSummary
	DomainID   uint64
	Difficulty uint8
}

// Courses is what careers needs from the catalog: the published courses of some domains. The
// course card (lesson counts, minutes) has one builder, the catalog's.
type Courses interface {
	InDomains(ctx context.Context, domainIDs []uint64) ([]SuggestedCourse, error)
}
