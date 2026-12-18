package content

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"cybercompass/internal/content/blocks"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
)

// UpgradeReport is what content:upgrade-blocks did (or, dry, would do): retired block types
// converted, sections marked broken (kept as they were, D105) and marks cleared on sections that
// validate again. Items list every converted and every broken section.
type UpgradeReport struct {
	DryRun    bool          `json:"dry_run"`
	Converted int           `json:"converted"`
	Broken    int           `json:"broken"`
	Cleared   int           `json:"cleared"`
	Items     []UpgradeItem `json:"items"`
}

// UpgradeItem is one converted or broken section.
type UpgradeItem struct {
	Document string        `json:"document"` // lesson:<slug> or post:<slug>
	Where    string        `json:"where"`    // live, draft or revision <n>
	Position int           `json:"position"` // 1-based
	Type     string        `json:"type"`     // the stored type before the run
	Outcome  string        `json:"outcome"`  // converted or broken
	Issues   []httpx.Issue `json:"issues,omitempty"`
}

const (
	outcomeSame      = ""
	outcomeConverted = "converted"
	outcomeBroken    = "broken"
	outcomeCleared   = "cleared"
)

// upgraded is the new state of one section.
type upgraded struct {
	outcome string
	typ     string
	payload any // the converted payload; nil keeps the stored one
	issues  []httpx.Issue
	write   bool
}

// upgradeSection decides what happens to one stored section. A converted block must validate in
// full, otherwise the original stays, marked broken with why (D105).
func upgradeSection(reg *blocks.Registry, typ string, payload any, stored []httpx.Issue) upgraded {
	newType, newPayload, changed := blocks.Upgrade(typ, payload)
	clean, _, err := reg.ValidateSections([]blocks.Section{{Type: newType, Payload: newPayload, KeepBroken: true}}, "s")
	var issues []httpx.Issue
	switch {
	case err != nil:
		issues = []httpx.Issue{{Path: "payload", Code: "invalid", Message: err.Error()}}
	case len(clean) == 1:
		issues = clean[0].Issues
	}
	switch {
	case len(issues) == 0 && changed:
		return upgraded{outcome: outcomeConverted, typ: newType, payload: clean[0].Payload, write: true}
	case len(issues) == 0 && stored != nil:
		return upgraded{outcome: outcomeCleared, typ: typ, write: true}
	case len(issues) == 0:
		return upgraded{outcome: outcomeSame, typ: typ}
	}
	if changed {
		issues = append([]httpx.Issue{{Path: "type", Code: "conversion_failed", Params: map[string]any{"to": newType},
			Message: fmt.Sprintf("This %s block could not be converted to %s; the issues below are those of the converted block.", typ, newType)}}, issues...)
	}
	return upgraded{outcome: outcomeBroken, typ: typ, issues: issues, write: !sameIssues(stored, issues)}
}

func sameIssues(a, b []httpx.Issue) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}

func readIssues(raw json.RawMessage) []httpx.Issue {
	var out []httpx.Issue
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

// UpgradeBlocks runs the upgrade over every live section, draft and revision of lessons and posts, in
// one transaction (rolled back when dry). Idempotent: a second run converts nothing and writes nothing.
func (s *Service) UpgradeBlocks(ctx context.Context, dryRun bool) (UpgradeReport, error) {
	report := UpgradeReport{DryRun: dryRun, Items: []UpgradeItem{}}
	reg := blocks.New(true) // the contract, not this server's 3D switch, decides what is broken
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return report, err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	q := store.New(tx)

	note := func(doc, where string, pos int, typ string, u upgraded) {
		switch u.outcome {
		case outcomeConverted:
			report.Converted++
		case outcomeBroken:
			report.Broken++
		case outcomeCleared:
			report.Cleared++
			return
		default:
			return
		}
		report.Items = append(report.Items, UpgradeItem{Document: doc, Where: where, Position: pos, Type: typ, Outcome: u.outcome, Issues: u.issues})
	}

	type live struct {
		id              uint64
		doc             string
		pos             int
		typ             string
		payload, issues json.RawMessage
		set             func(store.SetLessonSectionBlockParams) error
	}
	var rows []live
	lessons, err := q.UpgradeLessonSections(ctx)
	if err != nil {
		return report, err
	}
	for _, r := range lessons {
		rows = append(rows, live{r.ID, "lesson:" + r.Slug, int(r.Position), r.Type, r.Payload, r.Issues, func(p store.SetLessonSectionBlockParams) error { return q.SetLessonSectionBlock(ctx, p) }})
	}
	posts, err := q.UpgradePostSections(ctx)
	if err != nil {
		return report, err
	}
	for _, r := range posts {
		rows = append(rows, live{r.ID, "post:" + r.Slug, int(r.Position), r.Type, r.Payload, r.Issues, func(p store.SetLessonSectionBlockParams) error {
			return q.SetPostSectionBlock(ctx, store.SetPostSectionBlockParams(p))
		}})
	}
	for _, r := range rows {
		var payload any
		_ = json.Unmarshal(r.payload, &payload)
		u := upgradeSection(reg, r.typ, payload, readIssues(r.issues))
		note(r.doc, "live", r.pos, r.typ, u)
		if !u.write {
			continue
		}
		p := store.SetLessonSectionBlockParams{Type: u.typ, Payload: r.payload, ID: r.id}
		if u.payload != nil {
			if p.Payload, err = json.Marshal(u.payload); err != nil {
				return report, err
			}
		}
		if len(u.issues) > 0 {
			if p.Issues, err = json.Marshal(u.issues); err != nil {
				return report, err
			}
		}
		if err := r.set(p); err != nil {
			return report, err
		}
	}

	type snap struct {
		doc, where string
		raw        json.RawMessage
		set        func([]byte) error
	}
	var snaps []snap
	ld, err := q.UpgradeLessonDrafts(ctx)
	if err != nil {
		return report, err
	}
	for _, r := range ld {
		snaps = append(snaps, snap{"lesson:" + r.Slug, "draft", r.Snapshot, func(b []byte) error {
			return q.SetLessonDraftSnapshot(ctx, store.SetLessonDraftSnapshotParams{Snapshot: b, LessonID: r.LessonID})
		}})
	}
	pd, err := q.UpgradePostDrafts(ctx)
	if err != nil {
		return report, err
	}
	for _, r := range pd {
		snaps = append(snaps, snap{"post:" + r.Slug, "draft", r.Snapshot, func(b []byte) error {
			return q.SetPostDraftSnapshot(ctx, store.SetPostDraftSnapshotParams{Snapshot: b, PostID: r.PostID})
		}})
	}
	lr, err := q.UpgradeLessonRevisions(ctx)
	if err != nil {
		return report, err
	}
	for _, r := range lr {
		snaps = append(snaps, snap{"lesson:" + r.Slug, fmt.Sprintf("revision %d", r.Version), r.Snapshot, func(b []byte) error {
			return q.SetLessonRevisionSnapshot(ctx, store.SetLessonRevisionSnapshotParams{Snapshot: b, ID: r.ID})
		}})
	}
	pr, err := q.UpgradePostRevisions(ctx)
	if err != nil {
		return report, err
	}
	for _, r := range pr {
		snaps = append(snaps, snap{"post:" + r.Slug, fmt.Sprintf("revision %d", r.Version), r.Snapshot, func(b []byte) error {
			return q.SetPostRevisionSnapshot(ctx, store.SetPostRevisionSnapshotParams{Snapshot: b, ID: r.ID})
		}})
	}
	for _, sn := range snaps {
		var doc map[string]any
		if err := json.Unmarshal(sn.raw, &doc); err != nil {
			return report, fmt.Errorf("%s %s: %w", sn.doc, sn.where, err)
		}
		sections, _ := doc["sections"].([]any)
		dirty := false
		for i, x := range sections {
			sec, ok := x.(map[string]any)
			if !ok {
				continue
			}
			typ, _ := sec["type"].(string)
			raw, _ := json.Marshal(sec["issues"])
			u := upgradeSection(reg, typ, sec["payload"], readIssues(raw))
			note(sn.doc, sn.where, i+1, typ, u)
			if !u.write {
				continue
			}
			dirty = true
			sec["type"] = u.typ
			if u.payload != nil {
				sec["payload"] = u.payload
			}
			if len(u.issues) > 0 {
				sec["issues"] = u.issues
			} else {
				delete(sec, "issues")
			}
		}
		if !dirty {
			continue
		}
		b, err := json.Marshal(doc)
		if err != nil {
			return report, err
		}
		if err := sn.set(b); err != nil {
			return report, err
		}
	}
	if dryRun {
		return report, nil
	}
	return report, tx.Commit()
}
