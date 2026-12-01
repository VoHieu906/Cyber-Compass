package roadmap

import (
	"sort"
)

// The rules of ARCHITECTURE §6.2 and §6.3, as pure functions over plain data: no database, no
// clock. The service loads the data and calls them, so the tests read like the document.

// Band edges of the assessment (§6.1) that decide how a score changes a node.
const (
	gapBelow       = 40 // a domain score below this is a gap
	strengthFrom   = 75 // a score from this up is a strength
	reviewMaxLevel = 2  // topics up to this level can be marked for review when their domain is a strength
)

// Topic is what the rules need to know about a topic.
type Topic struct {
	ID          uint64
	Slug, Title string
	Summary     string
	Level       int
	DomainID    uint64
	DomainSlug  string
	DomainName  string
	// Visible is how many lessons a learner can see; a topic with none is left out of every plan.
	Visible       int
	Prerequisites []uint64
}

// Entry is one topic of a career's template: its stage, in the template's order.
type Entry struct {
	TopicID uint64
	Stage   int
}

// Node is a planned roadmap node.
type Node struct {
	TopicID        uint64
	Stage          int
	Position       int
	Recommendation string // required or review
	ReasonKey      string // career, gap, strength or foundation
	ReasonParams   map[string]any
}

// Plan turns a career's template and the learner's domain scores into the ordered nodes of a
// roadmap (§6.2). topics lists every topic ordered by level then id; scores maps a domain slug to
// its score and is nil without an assessment.
func Plan(careerTitle string, template []Entry, topics []Topic, scores map[string]int) []Node {
	byID := map[uint64]Topic{}
	lowest := map[uint64]int{} // domain id -> lowest level among topics a learner can see
	for _, t := range topics {
		byID[t.ID] = t
		if t.Visible == 0 {
			continue
		}
		if l, ok := lowest[t.DomainID]; !ok || t.Level < l {
			lowest[t.DomainID] = t.Level
		}
	}
	placed := map[uint64]bool{}
	stages := map[int][]Node{}
	place := func(t Topic, stage int, recommendation, key string, params map[string]any) {
		if placed[t.ID] || t.Visible == 0 {
			return
		}
		placed[t.ID] = true
		stages[stage] = append(stages[stage], Node{TopicID: t.ID, Stage: stage, Recommendation: recommendation, ReasonKey: key, ReasonParams: params})
	}
	var withPrerequisites func(t Topic, stage int, params map[string]any)
	withPrerequisites = func(t Topic, stage int, params map[string]any) {
		if placed[t.ID] {
			return
		}
		pre := append([]uint64(nil), t.Prerequisites...)
		sort.Slice(pre, func(i, j int) bool { return pre[i] < pre[j] })
		for _, p := range pre {
			if prereq, ok := byID[p]; ok {
				withPrerequisites(prereq, stage, params)
			}
		}
		place(t, stage, "required", "foundation", params)
	}

	for _, e := range template {
		t, ok := byID[e.TopicID]
		if !ok {
			continue
		}
		score, scored := scores[t.DomainSlug]
		switch {
		case scored && score < gapBelow:
			if low, ok := lowest[t.DomainID]; ok && t.Level > low && t.Visible > 0 { // a topic that is left out needs no foundations
				for _, f := range topics {
					if f.DomainID == t.DomainID && f.Level == low && f.Visible > 0 {
						withPrerequisites(f, e.Stage, map[string]any{"topic": t.Title, "domain": t.DomainName})
					}
				}
			}
			place(t, e.Stage, "required", "gap", map[string]any{"domain": t.DomainName, "score": score})
		case scored && score >= strengthFrom && t.Level <= reviewMaxLevel:
			place(t, e.Stage, "review", "strength", map[string]any{"domain": t.DomainName, "score": score})
		default:
			place(t, e.Stage, "required", "career", map[string]any{"career": careerTitle})
		}
	}

	numbers := make([]int, 0, len(stages))
	for stage := range stages {
		numbers = append(numbers, stage)
	}
	sort.Ints(numbers)
	var out []Node
	for _, stage := range numbers {
		for i, n := range stages[stage] {
			n.Position = i + 1
			out = append(out, n)
		}
	}
	return out
}
