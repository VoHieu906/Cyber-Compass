package roadmap

import (
	"context"
	"sort"

	"github.com/oapi-codegen/nullable"

	"cybercompass/internal/roadmap/apigen"
)

// KnowledgeMap is every topic with a lesson the learner can study, by domain, level and id, with
// the learner's status, plus each domain's latest assessment score and completion (§6.3). It
// needs no career goal. On the map a topic is available once every prerequisite on the map is
// completed: there is no plan, so "review" opens nothing.
func (s *Service) KnowledgeMap(ctx context.Context, userID uint64) (apigen.Map, error) {
	all, err := s.topics(ctx)
	if err != nil {
		return apigen.Map{}, err
	}
	domains, err := s.q.AllDomains(ctx)
	if err != nil {
		return apigen.Map{}, err
	}
	position := map[uint64]int{}
	for i, d := range domains {
		position[d.ID] = i
	}
	var topics []Topic
	onMap := map[uint64]bool{}
	for _, t := range all {
		if t.Visible > 0 {
			topics = append(topics, t)
			onMap[t.ID] = true
		}
	}
	sort.SliceStable(topics, func(i, j int) bool {
		a, b := topics[i], topics[j]
		if position[a.DomainID] != position[b.DomainID] {
			return position[a.DomainID] < position[b.DomainID]
		}
		if a.Level != b.Level {
			return a.Level < b.Level
		}
		return a.ID < b.ID
	})
	lessons, err := s.learnerLessons(ctx, userID)
	if err != nil {
		return apigen.Map{}, err
	}
	progress := map[uint64]Progress{}
	slugOf := map[uint64]string{}
	for _, t := range topics {
		progress[t.ID] = TopicProgress(lessons[t.ID])
		slugOf[t.ID] = t.Slug
	}
	active, err := s.q.ActivePathTopics(ctx, userID)
	if err != nil {
		return apigen.Map{}, err
	}
	inPath := map[uint64]bool{}
	for _, id := range active {
		inPath[id] = true
	}

	out := apigen.Map{Topics: make([]apigen.MapTopic, 0, len(topics)), Edges: []apigen.Edge{}}
	for _, t := range topics {
		var requires []string
		met := true
		for _, pre := range t.Prerequisites {
			if onMap[pre] {
				requires = append(requires, slugOf[pre])
				met = met && progress[pre].Completed
			}
		}
		sort.Strings(requires)
		p := progress[t.ID]
		out.Topics = append(out.Topics, apigen.MapTopic{
			Slug: t.Slug, Title: t.Title, Summary: t.Summary, Level: t.Level, Domain: t.DomainSlug,
			Status: apigen.TopicStatus(Status(p, met)), Percent: p.Percent, InPath: inPath[t.ID], Requires: orEmpty(requires), Lessons: lessonViews(p.Lessons),
		})
		for _, from := range requires {
			out.Edges = append(out.Edges, apigen.Edge{From: from, To: t.Slug})
		}
	}

	latest, err := s.scores.LatestScores(ctx, userID)
	if err != nil {
		return out, err
	}
	for _, d := range domains {
		seen := map[string]bool{}
		done, total := 0, 0
		for _, t := range topics {
			if t.DomainID != d.ID {
				continue
			}
			for _, l := range progress[t.ID].Required {
				if seen[l.Slug] {
					continue
				}
				seen[l.Slug] = true
				total++
				if l.Status == "completed" {
					done++
				}
			}
		}
		row := apigen.MapDomain{Slug: d.Slug, Name: d.Name, Completion: apigen.Completion{Completed: done, Total: total, Percent: percent(done, total)}}
		row.Score.SetNull()
		row.Band.SetNull()
		if latest != nil {
			if sc, ok := latest.Domains[d.Slug]; ok {
				row.Score = nullable.NewNullableWithValue(sc.Score)
				row.Band = nullable.NewNullableWithValue(apigen.MapDomainBand(sc.Band))
			}
		}
		out.Domains = append(out.Domains, row)
	}
	return out, nil
}
