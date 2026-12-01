// Package careers serves the public career paths: what a role does and needs, suggested courses,
// and the roadmap template (topics in stages with what each requires). It only reads the content
// module's tables.
package careers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"cybercompass/internal/careers/apigen"
	"cybercompass/internal/careers/store"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/httpx/apicommon"
)

// Service is the careers use cases.
type Service struct {
	q       *store.Queries
	courses Courses
}

// New builds the service.
func New(db *sql.DB, courses Courses) *Service { return &Service{q: store.New(db), courses: courses} }

// List returns the published careers in curriculum order.
func (s *Service) List(ctx context.Context) ([]apigen.CareerSummary, error) {
	rows, err := s.q.ListCareers(ctx)
	if err != nil {
		return nil, err
	}
	domains, err := s.q.CareerDomainsOfPublished(ctx)
	if err != nil {
		return nil, err
	}
	byCareer := map[uint64][]apigen.CareerDomain{}
	for _, d := range domains {
		byCareer[d.CareerID] = append(byCareer[d.CareerID], apigen.CareerDomain{Slug: d.Slug, Name: d.Name, RequiredLevel: apigen.CareerDomainRequiredLevel(d.RequiredLevel)})
	}
	out := make([]apigen.CareerSummary, len(rows))
	for i, r := range rows {
		out[i] = apigen.CareerSummary{Slug: r.Slug, Title: r.Title, Summary: r.Summary, TopicCount: int(r.TopicCount), Domains: orEmpty(byCareer[r.ID])}
	}
	return out, nil
}

func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// Get returns one published career.
func (s *Service) Get(ctx context.Context, slug string) (apigen.CareerDetail, error) {
	c, err := s.q.PublishedCareerBySlug(ctx, slug)
	if errors.Is(err, sql.ErrNoRows) {
		return apigen.CareerDetail{}, httpx.ErrNotFound
	}
	if err != nil {
		return apigen.CareerDetail{}, err
	}
	var responsibilities []string
	_ = json.Unmarshal(c.Responsibilities, &responsibilities)

	all, err := s.q.CareerDomainsOfPublished(ctx)
	if err != nil {
		return apigen.CareerDetail{}, err
	}
	var domains []apigen.CareerDomain
	level := map[uint64]int{}
	var domainIDs []uint64
	for _, d := range all {
		if d.CareerID == c.ID {
			domains = append(domains, apigen.CareerDomain{Slug: d.Slug, Name: d.Name, RequiredLevel: apigen.CareerDomainRequiredLevel(d.RequiredLevel)})
			level[d.DomainID] = int(d.RequiredLevel)
			domainIDs = append(domainIDs, d.DomainID)
		}
	}
	skills, err := s.q.CareerSkills(ctx, c.ID)
	if err != nil {
		return apigen.CareerDetail{}, err
	}
	stages, err := s.roadmap(ctx, c.ID)
	if err != nil {
		return apigen.CareerDetail{}, err
	}
	suggested, err := s.courses.InDomains(ctx, domainIDs)
	if err != nil {
		return apigen.CareerDetail{}, err
	}
	// The most important domains first, then the easier courses.
	slices.SortStableFunc(suggested, func(a, b SuggestedCourse) int {
		if d := level[b.DomainID] - level[a.DomainID]; d != 0 {
			return d
		}
		return int(a.Difficulty) - int(b.Difficulty)
	})
	cards := make([]apicommon.CourseSummary, len(suggested))
	for i, sc := range suggested {
		cards[i] = sc.Course
	}

	d := apigen.CareerDetail{
		Slug: c.Slug, Title: c.Title, Summary: c.Summary, Description: c.Description,
		TopicCount: int(c.TopicCount), Domains: orEmpty(domains), Responsibilities: orEmpty(responsibilities),
		Skills: make([]apicommon.SkillRef, len(skills)), SuggestedCourses: cards,
	}
	for i, k := range skills {
		d.Skills[i] = apicommon.SkillRef{Slug: k.Slug, Name: k.Name}
	}
	d.Roadmap.Stages = stages
	return d, nil
}

func (s *Service) roadmap(ctx context.Context, careerID uint64) ([]apigen.RoadmapStage, error) {
	topics, err := s.q.CareerTopics(ctx, careerID)
	if err != nil {
		return nil, err
	}
	reqs, err := s.q.TopicRequirements(ctx, careerID)
	if err != nil {
		return nil, err
	}
	requires := map[uint64][]string{}
	for _, r := range reqs {
		requires[r.TopicID] = append(requires[r.TopicID], r.Slug)
	}
	stages := []apigen.RoadmapStage{}
	for _, t := range topics {
		if n := len(stages); n == 0 || stages[n-1].Stage != int(t.Stage) {
			stages = append(stages, apigen.RoadmapStage{Stage: int(t.Stage), Topics: []apigen.RoadmapTopic{}})
		}
		st := &stages[len(stages)-1]
		st.Topics = append(st.Topics, apigen.RoadmapTopic{
			Slug: t.Slug, Title: t.Title, Summary: t.Summary,
			Domain:      apicommon.DomainRef{Slug: t.DomainSlug, Name: t.DomainName},
			LessonCount: int(t.LessonCount), Requires: orEmpty(requires[t.ID]),
		})
	}
	return stages, nil
}
