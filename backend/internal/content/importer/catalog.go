package importer

import (
	"context"

	"cybercompass/internal/content/store"
)

func writeDomains(ctx context.Context, q *store.Queries, f domainsFile) error {
	for i, d := range f.Domains {
		if err := q.UpsertDomain(ctx, store.UpsertDomainParams{Slug: d.Slug, Name: d.Name, Description: d.Description, Position: uint16(i)}); err != nil { //nolint:gosec // a handful of domains
			return err
		}
	}
	ids, err := idsBySlug(q.DomainIDs(ctx))
	if err != nil {
		return err
	}
	for _, d := range f.Domains {
		for _, s := range d.Skills {
			if err := q.UpsertSkill(ctx, store.UpsertSkillParams{DomainID: ids[d.Slug], Slug: s.Slug, Name: s.Name}); err != nil {
				return err
			}
		}
	}
	return nil
}

// writeTopics syncs topic links for seed-owned lessons only: links to lessons created or edited
// in the admin are left alone (D19).
func writeTopics(ctx context.Context, q *store.Queries, f topicsFile) error {
	domains, err := idsBySlug(q.DomainIDs(ctx))
	if err != nil {
		return err
	}
	owners, err := q.LessonOwners(ctx)
	if err != nil {
		return err
	}
	lessonID := map[string]uint64{}
	seedOwned := map[uint64]bool{}
	for _, l := range owners {
		lessonID[l.Slug] = l.ID
		if !l.CreatedBy.Valid && !l.UpdatedBy.Valid {
			seedOwned[l.ID] = true
		}
	}
	for _, t := range f.Topics {
		if err := q.UpsertTopic(ctx, store.UpsertTopicParams{DomainID: domains[t.Domain], Slug: t.Slug, Title: t.Title, Summary: t.Summary, Level: uint8(t.Level)}); err != nil { //nolint:gosec // 1 to 3
			return err
		}
	}
	topics, err := idsBySlug(q.TopicIDs(ctx))
	if err != nil {
		return err
	}
	for _, t := range f.Topics {
		topicID := topics[t.Slug]
		wanted := map[uint64]bool{}
		for i, slug := range t.Lessons {
			id := lessonID[slug]
			wanted[id] = true
			if err := q.UpsertTopicLesson(ctx, store.UpsertTopicLessonParams{TopicID: topicID, LessonID: id, Position: uint16(i + 1)}); err != nil { //nolint:gosec // few lessons
				return err
			}
		}
		current, err := q.TopicLessonIDs(ctx, topicID)
		if err != nil {
			return err
		}
		for _, id := range current {
			if seedOwned[id] && !wanted[id] {
				if err := q.DeleteTopicLesson(ctx, store.DeleteTopicLessonParams{TopicID: topicID, LessonID: id}); err != nil {
					return err
				}
			}
		}
	}
	for _, t := range f.Topics {
		if err := q.DeleteTopicPrerequisites(ctx, topics[t.Slug]); err != nil {
			return err
		}
		for _, r := range uniq(t.Requires) {
			if err := q.InsertTopicPrerequisite(ctx, store.InsertTopicPrerequisiteParams{TopicID: topics[t.Slug], PrerequisiteTopicID: topics[r]}); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeCareers(ctx context.Context, q *store.Queries, f careersFile) error {
	domains, err := idsBySlug(q.DomainIDs(ctx))
	if err != nil {
		return err
	}
	skills, err := idsBySlug(q.SkillIDs(ctx))
	if err != nil {
		return err
	}
	topics, err := idsBySlug(q.TopicIDs(ctx))
	if err != nil {
		return err
	}
	for i, c := range f.Careers {
		responsibilities, err := jsonOf(c.Responsibilities)
		if err != nil {
			return err
		}
		if err := q.UpsertCareer(ctx, store.UpsertCareerParams{
			Slug: c.Slug, Title: c.Title, Summary: c.Summary, Description: c.Description, Responsibilities: responsibilities, Position: uint16(i), //nolint:gosec // a handful of careers
		}); err != nil {
			return err
		}
		id, err := q.CareerIDBySlug(ctx, c.Slug)
		if err != nil {
			return err
		}
		if err := q.DeleteCareerDomains(ctx, id); err != nil {
			return err
		}
		levels := map[string]int{}
		var order []string
		for _, d := range c.Domains {
			if _, seen := levels[d.Domain]; !seen {
				order = append(order, d.Domain)
			}
			levels[d.Domain] = d.Level
		}
		for _, d := range order {
			if err := q.InsertCareerDomain(ctx, store.InsertCareerDomainParams{CareerID: id, DomainID: domains[d], RequiredLevel: uint8(levels[d])}); err != nil { //nolint:gosec // 1 to 3
				return err
			}
		}
		if err := q.DeleteCareerSkills(ctx, id); err != nil {
			return err
		}
		for _, s := range uniq(c.Skills) {
			if err := q.InsertCareerSkill(ctx, store.InsertCareerSkillParams{CareerID: id, SkillID: skills[s]}); err != nil {
				return err
			}
		}
		if err := q.DeleteCareerTopics(ctx, id); err != nil {
			return err
		}
		// A topic listed twice keeps its last place, as an array keyed by topic id did.
		type place struct{ stage, position int }
		places := map[string]place{}
		var topicOrder []string
		for si, stage := range c.Stages {
			for ti, t := range stage {
				if _, seen := places[t]; !seen {
					topicOrder = append(topicOrder, t)
				}
				places[t] = place{si + 1, ti + 1}
			}
		}
		for _, t := range topicOrder {
			p := places[t]
			if err := q.InsertCareerTopic(ctx, store.InsertCareerTopicParams{CareerID: id, TopicID: topics[t], Stage: uint8(p.stage), Position: uint16(p.position)}); err != nil { //nolint:gosec // small
				return err
			}
		}
	}
	return nil
}
