// Package search is the header search over courses, lessons, careers and blog posts (D36): at most
// five of each, titles that start with the term first, and only what a reader may see.
package search

import (
	"context"
	"database/sql"
	"strings"
	"unicode/utf8"

	"github.com/oapi-codegen/nullable"

	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/like"
	"cybercompass/internal/search/apigen"
	"cybercompass/internal/search/store"
)

const (
	minQuery = 2
	maxQuery = 100
)

// Service is the search use case.
type Service struct{ q *store.Queries }

// New builds the service.
func New(db *sql.DB) *Service { return &Service{q: store.New(db)} }

func ptr(s string) nullable.Nullable[string] { return nullable.NewNullableWithValue(s) }

// Search runs the term (trimmed first, so "  a " is too short rather than a match on everything).
func (s *Service) Search(ctx context.Context, raw string) (apigen.Results, error) {
	term := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(term); n < minQuery || n > maxQuery {
		code, params := "min_length", map[string]any{"min": minQuery}
		if n > maxQuery {
			code, params = "max_length", map[string]any{"max": maxQuery}
		}
		return apigen.Results{}, httpx.Validation(httpx.Issue{Path: "q", Code: code, Params: params, Message: "The search term must be 2 to 100 characters."})
	}
	pattern, prefix := like.Pattern(term), like.Prefix(term)

	courses, err := s.q.SearchCourses(ctx, store.SearchCoursesParams{Pattern: pattern, Prefix: prefix})
	if err != nil {
		return apigen.Results{}, err
	}
	lessons, err := s.q.SearchLessons(ctx, store.SearchLessonsParams{Pattern: pattern, Prefix: prefix})
	if err != nil {
		return apigen.Results{}, err
	}
	careers, err := s.q.SearchCareers(ctx, store.SearchCareersParams{Pattern: pattern, Prefix: prefix})
	if err != nil {
		return apigen.Results{}, err
	}
	posts, err := s.q.SearchPosts(ctx, store.SearchPostsParams{Pattern: pattern, Prefix: prefix})
	if err != nil {
		return apigen.Results{}, err
	}

	out := apigen.Results{
		Query:   term,
		Courses: make([]apigen.CourseHit, len(courses)), Lessons: make([]apigen.LessonHit, len(lessons)),
		Careers: make([]apigen.Hit, len(careers)), Posts: make([]apigen.Hit, len(posts)),
	}
	for i, r := range courses {
		out.Courses[i] = apigen.CourseHit{Slug: r.Slug, Title: r.Title, Summary: ptr(r.Summary), Domain: ptr(r.Domain)}
	}
	for i, r := range lessons {
		out.Lessons[i] = apigen.LessonHit{Slug: r.Slug, Title: r.Title, Summary: ptr(r.Summary), Course: r.Course}
	}
	for i, r := range careers {
		out.Careers[i] = apigen.Hit{Slug: r.Slug, Title: r.Title, Summary: ptr(r.Summary)}
	}
	for i, r := range posts {
		out.Posts[i] = apigen.Hit{Slug: r.Slug, Title: r.Title, Summary: ptr(r.Summary)}
	}
	return out, nil
}
