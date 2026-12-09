package assessment

import (
	"context"
	"encoding/json"

	"cybercompass/internal/assessment/scoring"
	"cybercompass/internal/assessment/store"
)

// What a submitted attempt keeps (ARCHITECTURE §6.1, "The snapshot"): its per-domain figures and
// its review, written once when it is submitted. Past results, the history and the roadmap read
// these, never the questions as they are now.

type domainSnap struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Earned   int    `json:"earned"`
	Possible int    `json:"possible"`
	Correct  int    `json:"correct"`
	Answered int    `json:"answered"`
	Total    int    `json:"total"`
	Score    int    `json:"score"`
	Band     string `json:"band"`
}

func (d domainSnap) tally() scoring.Tally {
	return scoring.Tally{Earned: d.Earned, Possible: d.Possible, Correct: d.Correct, Answered: d.Answered, Total: d.Total}
}

type optionSnap struct {
	ID    uint64 `json:"id"`
	Label string `json:"label"`
}

type reviewSnap struct {
	QuestionID   uint64      `json:"question_id"`
	Position     int         `json:"position"`
	Domain       string      `json:"domain"`
	Difficulty   int         `json:"difficulty"`
	Prompt       string      `json:"prompt"`
	Code         *string     `json:"code"`
	CodeLanguage *string     `json:"code_language,omitempty"` // absent in snapshots made before F15
	IsCorrect    bool        `json:"is_correct"`
	Your         *optionSnap `json:"your_option"`
	Correct      *optionSnap `json:"correct_option"` // only for wrong or unanswered questions (D26)
	Explanation  *string     `json:"explanation"`    // likewise
}

// build reads the attempt's questions as they are now and returns what to keep. Only Submit calls
// it (and the backfill below, for attempts submitted before snapshots existed).
func build(ctx context.Context, q *store.Queries, id uint64) ([]domainSnap, []reviewSnap, error) {
	tally, err := q.ScoreTally(ctx, []uint64{id})
	if err != nil {
		return nil, nil, err
	}
	domains := make([]domainSnap, len(tally))
	for i, r := range tally {
		t := rowTally(r)
		score := t.Score()
		domains[i] = domainSnap{Slug: r.DomainSlug, Name: r.DomainName, Earned: t.Earned, Possible: t.Possible, Correct: t.Correct, Answered: t.Answered, Total: t.Total, Score: score, Band: scoring.Band(score)}
	}
	rows, err := q.ReviewRows(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	keys, err := q.CorrectOptions(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	key := map[uint64]store.CorrectOptionsRow{}
	for _, k := range keys {
		key[k.QuestionID] = k
	}
	review := make([]reviewSnap, len(rows))
	for i, r := range rows {
		item := reviewSnap{QuestionID: r.QuestionID, Position: int(r.Position), Domain: r.DomainSlug, Difficulty: int(r.Difficulty), Prompt: r.Prompt, IsCorrect: r.IsCorrect}
		if r.Code.Valid {
			item.Code = &r.Code.String
		}
		if r.CodeLanguage.Valid {
			item.CodeLanguage = &r.CodeLanguage.String
		}
		if r.AssessmentOptionID.Valid {
			item.Your = &optionSnap{ID: uint64(r.AssessmentOptionID.Int64), Label: r.ChosenLabel.String} //nolint:gosec // an auto-increment id
		}
		if !r.IsCorrect { // D26: the key only for wrong or unanswered questions
			if k, ok := key[r.QuestionID]; ok {
				item.Correct = &optionSnap{ID: k.ID, Label: k.Label}
			}
			item.Explanation = &r.Explanation
		}
		review[i] = item
	}
	return domains, review, nil
}

func (s *Service) save(ctx context.Context, q *store.Queries, id uint64, domains []domainSnap, review []reviewSnap) error {
	d, err := json.Marshal(domains)
	if err != nil {
		return err
	}
	r, err := json.Marshal(review)
	if err != nil {
		return err
	}
	return q.SaveSnapshot(ctx, store.SaveSnapshotParams{DomainSnapshot: d, ReviewSnapshot: r, ID: id})
}

// snapshot is a submitted attempt's kept figures and review. An attempt submitted before snapshots
// existed has none: it is built once from the questions as they are then and kept from there on.
func (s *Service) snapshot(ctx context.Context, q *store.Queries, id uint64) ([]domainSnap, []reviewSnap, error) {
	row, err := q.Snapshot(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	var domains []domainSnap
	var review []reviewSnap
	if err := json.Unmarshal(row.Domains, &domains); err != nil {
		return nil, nil, err
	}
	if err := json.Unmarshal(row.Review, &review); err != nil {
		return nil, nil, err
	}
	if domains != nil {
		return domains, review, nil
	}
	if domains, review, err = build(ctx, q, id); err != nil {
		return nil, nil, err
	}
	return domains, review, s.save(ctx, q, id, domains, review)
}

// domainSnaps is snapshot's domains for several attempts.
func (s *Service) domainSnaps(ctx context.Context, ids []uint64) (map[uint64][]domainSnap, error) {
	rows, err := s.q.DomainSnapshots(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := map[uint64][]domainSnap{}
	for _, r := range rows {
		var d []domainSnap
		if err := json.Unmarshal(r.Domains, &d); err != nil {
			return nil, err
		}
		if d == nil {
			if d, _, err = s.snapshot(ctx, s.q, r.ID); err != nil {
				return nil, err
			}
		}
		out[r.ID] = d
	}
	return out, nil
}
