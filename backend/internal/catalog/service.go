// Package catalog is the public face of the curriculum: knowledge domains, the course list and
// course pages, and the signed-in learner's progress, enrolment and favourites in a course. It
// reads the content module's tables and owns enrollments and course_favorites.
package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/oapi-codegen/nullable"

	"cybercompass/internal/catalog/apigen"
	"cybercompass/internal/catalog/store"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/httpx/apicommon"
	"cybercompass/internal/platform/like"
)

const (
	defaultPerPage = 6
	relatedLimit   = 3
)

// Service is the catalog use cases.
type Service struct {
	db   *sql.DB
	q    *store.Queries
	maps CourseMaps
}

// New builds the service.
func New(db *sql.DB, maps CourseMaps) *Service {
	return &Service{db: db, q: store.New(db), maps: maps}
}

var difficultySlugs = map[uint8]apicommon.Difficulty{1: "beginner", 2: "intermediate", 3: "advanced"}

func difficultySlug(n uint8) apicommon.Difficulty {
	if s, ok := difficultySlugs[n]; ok {
		return s
	}
	return "beginner"
}

func difficultyValue(d apicommon.Difficulty) uint8 {
	for n, s := range difficultySlugs {
		if s == d {
			return n
		}
	}
	return 0
}

func timePtr(t sql.NullTime) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

func strPtr(s sql.NullString) *string {
	if !s.Valid {
		return nil
	}
	return &s.String
}

func summary(slug, title, text, domainSlug, domainName string, difficulty uint8, lessons, minutes int64, thumb sql.NullString, published sql.NullTime) apicommon.CourseSummary {
	return apicommon.CourseSummary{
		Slug: slug, Title: title, Summary: text,
		Domain:      apicommon.DomainRef{Slug: domainSlug, Name: domainName},
		Difficulty:  difficultySlug(difficulty),
		LessonCount: int(lessons), EstimatedMinutes: int(minutes),
		ThumbnailUrl: strPtr(thumb), PublishedAt: timePtr(published),
	}
}

// Domains lists the knowledge domains with their published course counts.
func (s *Service) Domains(ctx context.Context) ([]apigen.Domain, error) {
	rows, err := s.q.ListDomains(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]apigen.Domain, len(rows))
	for i, r := range rows {
		out[i] = apigen.Domain{Slug: r.Slug, Name: r.Name, Description: r.Description, CourseCount: int(r.CourseCount)}
	}
	return out, nil
}

// Courses is one page of the catalog. viewer is the signed-in user's id, or 0 for a guest (who gets
// no is_favorited and, asking for favourites, an empty page).
func (s *Service) Courses(ctx context.Context, p apigen.ListCoursesParams, viewer uint64) ([]apicommon.CourseSummary, apicommon.PageMeta, error) {
	var pattern, domain sql.NullString
	if p.Q != nil {
		if term := strings.TrimSpace(*p.Q); term != "" {
			pattern = sql.NullString{String: like.Pattern(term), Valid: true}
		}
	}
	var difficulty sql.NullInt16
	var onlyFavorites int64
	if f := p.Filter; f != nil {
		if f.Domain != nil && *f.Domain != "" {
			n, err := s.q.DomainExists(ctx, *f.Domain)
			if err != nil {
				return nil, apicommon.PageMeta{}, err
			}
			if n == 0 {
				return nil, apicommon.PageMeta{}, httpx.Validation(httpx.Issue{Path: "filter.domain", Code: "exists", Message: "The selected domain does not exist."})
			}
			domain = sql.NullString{String: *f.Domain, Valid: true}
		}
		if f.Difficulty != nil {
			difficulty = sql.NullInt16{Int16: int16(difficultyValue(*f.Difficulty)), Valid: true}
		}
		if f.Favorited != nil && *f.Favorited {
			onlyFavorites = 1
		}
	}
	sort := "newest"
	if p.Sort != nil {
		sort = string(*p.Sort)
	}
	page, perPage := 1, defaultPerPage
	if p.Page != nil {
		page = *p.Page
	}
	if p.PerPage != nil {
		perPage = *p.PerPage
	}

	total, err := s.q.CountCourses(ctx, store.CountCoursesParams{
		Pattern: pattern, Domain: domain, Difficulty: difficulty, OnlyFavorited: onlyFavorites, ViewerID: viewer,
	})
	if err != nil {
		return nil, apicommon.PageMeta{}, err
	}
	rows, err := s.q.ListCourses(ctx, store.ListCoursesParams{
		ViewerID: viewer, Pattern: pattern, Domain: domain, Difficulty: difficulty, OnlyFavorited: onlyFavorites,
		Sort: sort, Limit: int32(perPage), Offset: int32((page - 1) * perPage), //nolint:gosec // bounded by the spec (per_page <= 50, page is small)
	})
	if err != nil {
		return nil, apicommon.PageMeta{}, err
	}
	out := make([]apicommon.CourseSummary, len(rows))
	for i, r := range rows {
		out[i] = summary(r.Slug, r.Title, r.Summary, r.DomainSlug, r.DomainName, r.Difficulty, r.LessonCount, r.EstimatedMinutes, r.ThumbnailPath, r.PublishedAt)
		if viewer != 0 {
			fav := r.IsFavorited
			out[i].IsFavorited = &fav
		}
	}
	return out, apicommon.PageMeta{Page: page, PerPage: perPage, Total: int(total), LastPage: max(1, (int(total)+perPage-1)/perPage)}, nil
}

func (s *Service) published(ctx context.Context, slug string) (store.PublishedCourseBySlugRow, error) {
	c, err := s.q.PublishedCourseBySlug(ctx, slug)
	if errors.Is(err, sql.ErrNoRows) {
		return c, httpx.ErrNotFound
	}
	return c, err
}

// Course is the course page: the same for everyone.
func (s *Service) Course(ctx context.Context, slug string) (apigen.CourseDetail, error) {
	c, err := s.published(ctx, slug)
	if err != nil {
		return apigen.CourseDetail{}, err
	}
	var objectives []string
	_ = json.Unmarshal(c.Objectives, &objectives)
	if objectives == nil {
		objectives = []string{}
	}
	skills, err := s.q.CourseSkills(ctx, c.ID)
	if err != nil {
		return apigen.CourseDetail{}, err
	}
	prereqs, err := s.q.CoursePrerequisites(ctx, c.ID)
	if err != nil {
		return apigen.CourseDetail{}, err
	}
	lessons, err := s.q.CourseLessons(ctx, c.ID)
	if err != nil {
		return apigen.CourseDetail{}, err
	}
	related, err := s.related(ctx, c)
	if err != nil {
		return apigen.CourseDetail{}, err
	}
	graph, err := s.maps.LearnerMap(ctx, c.ID)
	if err != nil {
		return apigen.CourseDetail{}, err
	}

	d := apigen.CourseDetail{
		Slug: c.Slug, Title: c.Title, Summary: c.Summary, Description: c.Description, Objectives: objectives,
		Domain:     apicommon.DomainRef{Slug: c.DomainSlug, Name: c.DomainName},
		Difficulty: difficultySlug(c.Difficulty), LessonCount: int(c.LessonCount), EstimatedMinutes: int(c.EstimatedMinutes),
		Skills: make([]apicommon.SkillRef, len(skills)), Prerequisites: make([]apigen.CourseRef, len(prereqs)),
		Chapters: []apigen.Chapter{}, Related: related,
	}
	for i, k := range skills {
		d.Skills[i] = apicommon.SkillRef{Slug: k.Slug, Name: k.Name}
	}
	for i, p := range prereqs {
		d.Prerequisites[i] = apigen.CourseRef{Slug: p.Slug, Title: p.Title}
	}
	// Chapters with no published lessons never appear (the query only returns lessons).
	var chapterID uint64
	for _, l := range lessons {
		if n := len(d.Chapters); n == 0 || l.ChapterID != chapterID {
			chapterID = l.ChapterID
			d.Chapters = append(d.Chapters, apigen.Chapter{Title: l.ChapterTitle, Position: int(l.ChapterPosition), Lessons: []apigen.LessonCard{}})
		}
		ch := &d.Chapters[len(d.Chapters)-1]
		ch.Lessons = append(ch.Lessons, apigen.LessonCard{Slug: l.Slug, Title: l.Title, Summary: l.Summary, EstimatedMinutes: int(l.EstimatedMinutes)})
	}
	if c.ThumbnailPath.Valid {
		d.ThumbnailUrl = nullable.NewNullableWithValue(c.ThumbnailPath.String)
	} else {
		d.ThumbnailUrl.SetNull()
	}
	if c.PublishedAt.Valid {
		d.PublishedAt = nullable.NewNullableWithValue(c.PublishedAt.Time)
	} else {
		d.PublishedAt.SetNull()
	}
	if graph != nil {
		d.Graph = nullable.NewNullableWithValue(graph)
	} else {
		d.Graph.SetNull()
	}
	return d, nil
}

// related suggests courses next to c, most relevant first: prerequisites, then courses that build
// on it, then the same domain, then the same difficulty (newest first).
func (s *Service) related(ctx context.Context, c store.PublishedCourseBySlugRow) ([]apicommon.CourseSummary, error) {
	rows, err := s.q.RelatedCandidates(ctx, store.RelatedCandidatesParams{CourseID: c.ID, DomainID: c.DomainID, Difficulty: c.Difficulty})
	if err != nil {
		return nil, err
	}
	var picked []store.RelatedCandidatesRow
	has := func(id uint64) bool {
		return slices.ContainsFunc(picked, func(r store.RelatedCandidatesRow) bool { return r.ID == id })
	}
	for _, r := range rows {
		if r.IsPrerequisite {
			picked = append(picked, r)
		}
	}
	for _, r := range rows {
		if r.IsDependent && !has(r.ID) { // Eloquent's merge keeps one of each course
			picked = append(picked, r)
		}
	}
	if len(picked) < relatedLimit {
		for _, r := range rows {
			if r.SameDomain && !has(r.ID) {
				picked = append(picked, r)
			}
		}
	}
	if len(picked) < relatedLimit {
		var rest []store.RelatedCandidatesRow
		for _, r := range rows {
			if r.SameDifficulty && !has(r.ID) {
				rest = append(rest, r)
			}
		}
		slices.SortStableFunc(rest, func(a, b store.RelatedCandidatesRow) int { return b.PublishedAt.Time.Compare(a.PublishedAt.Time) })
		picked = append(picked, rest[:min(len(rest), relatedLimit-len(picked))]...)
	}
	out := []apicommon.CourseSummary{}
	seen := map[uint64]bool{}
	for _, r := range picked {
		if seen[r.ID] || len(out) == relatedLimit {
			continue
		}
		seen[r.ID] = true
		out = append(out, summary(r.Slug, r.Title, r.Summary, r.DomainSlug, r.DomainName, r.Difficulty, r.LessonCount, r.EstimatedMinutes, r.ThumbnailPath, r.PublishedAt))
	}
	return out, nil
}

// SuggestedCourse is a published course with what a career's page sorts it by.
type SuggestedCourse struct {
	Course     apicommon.CourseSummary
	DomainID   uint64
	Difficulty uint8
}

// InDomains lists the published courses of the given domains (careers suggests them).
func (s *Service) InDomains(ctx context.Context, domainIDs []uint64) ([]SuggestedCourse, error) {
	if len(domainIDs) == 0 {
		return nil, nil
	}
	rows, err := s.q.SuggestedCourses(ctx, domainIDs)
	if err != nil {
		return nil, err
	}
	out := make([]SuggestedCourse, len(rows))
	for i, r := range rows {
		out[i] = SuggestedCourse{
			Course:   summary(r.Slug, r.Title, r.Summary, r.DomainSlug, r.DomainName, r.Difficulty, r.LessonCount, r.EstimatedMinutes, r.ThumbnailPath, r.PublishedAt),
			DomainID: r.DomainID, Difficulty: r.Difficulty,
		}
	}
	return out, nil
}

// Progress is a learner's state in one course, derived on read from lesson_progress.
func (s *Service) Progress(ctx context.Context, userID uint64, slug string) (apigen.CourseProgress, error) {
	c, err := s.published(ctx, slug)
	if err != nil {
		return apigen.CourseProgress{}, err
	}
	return s.progress(ctx, userID, c.ID)
}

func (s *Service) progress(ctx context.Context, userID, courseID uint64) (apigen.CourseProgress, error) {
	lessons, err := s.q.CourseLessons(ctx, courseID)
	if err != nil {
		return apigen.CourseProgress{}, err
	}
	rows, err := s.q.LessonStatuses(ctx, store.LessonStatusesParams{UserID: userID, CourseID: courseID})
	if err != nil {
		return apigen.CourseProgress{}, err
	}
	status := map[uint64]string{}
	for _, r := range rows {
		status[r.LessonID] = string(r.Status)
	}
	p := apigen.CourseProgress{Lessons: map[string]apigen.LessonStatus{}, TotalLessons: len(lessons)}
	var next *apigen.LessonRef
	for _, l := range lessons {
		st := "not_started"
		if v, ok := status[l.LessonID]; ok {
			st = v
		}
		p.Lessons[l.Slug] = apigen.LessonStatus(st)
		if st == "completed" {
			p.CompletedLessons++
		} else if next == nil {
			next = &apigen.LessonRef{Slug: l.Slug, Title: l.Title}
		}
	}
	if p.TotalLessons > 0 {
		p.Percent = p.CompletedLessons * 100 / p.TotalLessons
	}
	if next != nil {
		p.NextLesson = nullable.NewNullableWithValue(*next)
	} else {
		p.NextLesson.SetNull()
	}
	p.EnrolledAt.SetNull()
	p.CompletedAt.SetNull()
	e, err := s.q.EnrollmentOf(ctx, store.EnrollmentOfParams{UserID: userID, CourseID: courseID})
	switch {
	case err == nil:
		p.Enrolled = true
		p.EnrolledAt = nullable.NewNullableWithValue(e.EnrolledAt)
		if e.CompletedAt.Valid {
			p.CompletedAt = nullable.NewNullableWithValue(e.CompletedAt.Time)
		}
	case !errors.Is(err, sql.ErrNoRows):
		return p, err
	}
	fav, err := s.q.IsFavorite(ctx, store.IsFavoriteParams{UserID: userID, CourseID: courseID})
	p.Favorited = fav > 0
	return p, err
}

// Enroll enrols the learner. It is idempotent: enrolling twice keeps the first date, and created
// says whether this call enrolled.
func (s *Service) Enroll(ctx context.Context, userID uint64, slug string) (p apigen.CourseProgress, created bool, err error) {
	c, err := s.published(ctx, slug)
	if err != nil {
		return p, false, err
	}
	n, err := s.q.InsertEnrollment(ctx, store.InsertEnrollmentParams{UserID: userID, CourseID: c.ID})
	if err != nil {
		return p, false, err
	}
	p, err = s.progress(ctx, userID, c.ID)
	return p, n == 1, err
}

// SetFavorite adds or removes a favourite. Both are idempotent.
func (s *Service) SetFavorite(ctx context.Context, userID uint64, slug string, favorite bool) error {
	c, err := s.published(ctx, slug)
	if err != nil {
		return err
	}
	if favorite {
		return s.q.InsertFavorite(ctx, store.InsertFavoriteParams{UserID: userID, CourseID: c.ID})
	}
	return s.q.DeleteFavorite(ctx, store.DeleteFavoriteParams{UserID: userID, CourseID: c.ID})
}

// CompleteIfFinished stamps the learner's enrolment in the course as completed, once, when every
// published lesson of it is completed. Learning calls it after each committed completion
// (ARCHITECTURE §6.4); one statement, so two completions at once both see each other.
func (s *Service) CompleteIfFinished(ctx context.Context, userID, courseID uint64) error {
	return s.q.CompleteEnrollmentIfFinished(ctx, store.CompleteEnrollmentIfFinishedParams{UserID: userID, CourseID: courseID})
}

// EnrolledCourse is a learner's standing in one enrolled course (ARCHITECTURE §6.5).
type EnrolledCourse struct {
	Slug, Title, DomainSlug, DomainName string
	EnrolledAt                          time.Time
	CompletedAt                         *time.Time
	Completed, Total, Percent           int
	NextSlug, NextTitle                 string // the first lesson not completed; empty when none
	NextMinutes                         int
}

// Enrolled lists the learner's enrolments in published courses, newest first, with their lesson
// counts (percent rounds down) and next lesson.
func (s *Service) Enrolled(ctx context.Context, userID uint64) ([]EnrolledCourse, error) {
	rows, err := s.q.EnrollmentsOfLearner(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]EnrolledCourse, 0, len(rows))
	for _, r := range rows {
		lessons, err := s.q.CourseLessons(ctx, r.ID)
		if err != nil {
			return nil, err
		}
		statuses, err := s.q.LessonStatuses(ctx, store.LessonStatusesParams{UserID: userID, CourseID: r.ID})
		if err != nil {
			return nil, err
		}
		done := map[uint64]bool{}
		for _, st := range statuses {
			done[st.LessonID] = st.Status == "completed"
		}
		c := EnrolledCourse{Slug: r.Slug, Title: r.Title, DomainSlug: r.DomainSlug, DomainName: r.DomainName, EnrolledAt: r.EnrolledAt, CompletedAt: timePtr(r.CompletedAt), Total: len(lessons)}
		for _, l := range lessons {
			switch {
			case done[l.LessonID]:
				c.Completed++
			case c.NextSlug == "":
				c.NextSlug, c.NextTitle, c.NextMinutes = l.Slug, l.Title, int(l.EstimatedMinutes)
			}
		}
		if c.Total > 0 {
			c.Percent = c.Completed * 100 / c.Total
		}
		out = append(out, c)
	}
	return out, nil
}

// CompletedLessons counts the visible lessons the learner completed, in any course: completing a
// lesson does not need an enrolment (ARCHITECTURE §6.4).
func (s *Service) CompletedLessons(ctx context.Context, userID uint64) (int, error) {
	n, err := s.q.CountCompletedLessons(ctx, userID)
	return int(n), err
}
