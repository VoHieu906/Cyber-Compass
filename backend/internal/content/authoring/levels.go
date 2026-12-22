package authoring

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
)

// Heading levels of admin-owned lessons, taken from the content files (content:apply-heading-levels;
// the rules are ARCHITECTURE §6.7 "Heading levels of admin-owned lessons").

// OutlineHeading is one heading of a lesson in the content files.
type OutlineHeading struct {
	UUID, Text string
	Level      int
}

// LevelSet is one heading whose level changes from 1.
type LevelSet struct {
	Text  string
	Level int
}

// LevelSkip is one heading left as it is, and why.
type LevelSkip struct{ Text, Reason string }

// LevelResult is what ApplyLevels did (or, dry, would do) to one lesson.
type LevelResult struct {
	Set       []LevelSet
	Skipped   []LevelSkip
	LeftAlone string // why the whole lesson was not written; "" otherwise
	Version   int    // the revision published; 0 when nothing was
}

const levelsNote = "Heading levels from the content files (content:apply-heading-levels)"

// planLevels decides the level of every heading of a snapshot. The returned map holds only the
// sections to change, by UUID.
func planLevels(sections []any, want []OutlineHeading) (map[string]int, LevelResult) {
	type target struct {
		OutlineHeading
		parent string
		seen   bool
	}
	texts := map[string]string{"": "the top of the lesson"}
	targets := map[string]*target{}
	var open [documents.MaxHeadingLevel + 1]string // open[n]: the heading of level n in force; open[0] is the top
	for _, h := range want {
		targets[h.UUID] = &target{OutlineHeading: h, parent: open[h.Level-1]}
		texts[h.UUID] = fmt.Sprintf("%q", h.Text)
		open[h.Level] = h.UUID
	}

	set := map[string]int{}
	var res LevelResult
	skip := func(text, format string, args ...any) {
		res.Skipped = append(res.Skipped, LevelSkip{text, fmt.Sprintf(format, args...)})
	}
	open = [documents.MaxHeadingLevel + 1]string{}
	// loses is a heading now under sections[i] that would leave it at the new level, though the content
	// file does not say so (its own level was chosen in the admin).
	loses := func(i, level int) string {
		for _, x := range sections[i+1:] {
			m, _ := x.(map[string]any)
			text, _ := m["heading"].(string)
			if text == "" || m["type"] == "callout" {
				continue
			}
			l := documents.LevelOf(m["heading_level"])
			if l == 1 {
				return ""
			}
			id, _ := m["uuid"].(string)
			if t := targets[id]; l <= level && (t == nil || t.Text != text || t.Level != l) {
				return text
			}
		}
		return ""
	}
	previous := 0
	for i, x := range sections {
		m, _ := x.(map[string]any)
		id, _ := m["uuid"].(string)
		text, _ := m["heading"].(string)
		t := targets[id]
		if t != nil {
			t.seen = true
		}
		if text == "" || m["type"] == "callout" { // not a heading (D113)
			if t != nil {
				skip(t.Text, "it is no longer a heading on this site")
			}
			continue
		}
		level := documents.LevelOf(m["heading_level"])
		switch {
		case t == nil:
			skip(text, "not in the content file (added on this site)")
		case text != t.Text:
			skip(text, "the text differs: the content file says %q", t.Text)
		case level == t.Level:
		case level != 1:
			skip(text, "it already has level %d here, the content file says %d", level, t.Level)
		case t.Level > previous+1 || open[t.Level-1] != t.parent:
			skip(text, "level %d would not put it under %s, as in the content file", t.Level, texts[t.parent])
		case loses(i, t.Level) != "":
			skip(text, "level %d would move %q, whose level was chosen on this site, out from under it", t.Level, loses(i, t.Level))
		default:
			level = t.Level
			set[id] = level
			res.Set = append(res.Set, LevelSet{text, level})
		}
		previous, open[level] = level, id
		clear(open[level+1:])
	}
	for _, h := range want {
		if !targets[h.UUID].seen {
			skip(h.Text, "the section is not in this site's lesson")
		}
	}
	return set, res
}

var errDryRun = errors.New("dry run")

// ApplyLevels sets the levels of the content file on one published, admin-owned lesson and publishes
// it as the admin would. dryRun runs all of it and rolls it back.
func (s *Service) ApplyLevels(ctx context.Context, actor uint64, slug string, want []OutlineHeading, dryRun bool) (LevelResult, error) {
	var res LevelResult
	w := s.lessons
	// Outside the transaction: the lock must be its first read, or everything after it would be read as
	// it was before a publish that finished while this waited for the lock.
	found, err := store.New(w.DB).LessonBySlug(ctx, slug)
	if errors.Is(err, sql.ErrNoRows) {
		res.LeftAlone = "no lesson has this slug"
		return res, nil
	}
	if err != nil {
		return res, err
	}
	err = InTx(ctx, w.DB, func(q *store.Queries, tx *sql.Tx) error {
		doc, err := w.Repo.Lock(ctx, q, found.ID)
		if err != nil {
			return err
		}
		draft, err := w.Repo.Draft(ctx, q, doc.ID)
		if err != nil {
			return err
		}
		live, err := w.Copy.FromLive(ctx, q, doc)
		if err != nil {
			return err
		}
		sections, _ := live["sections"].([]any)
		var set map[string]int
		set, res = planLevels(sections, want)
		if len(set) == 0 {
			return nil
		}
		switch row, err := q.LessonByID(ctx, doc.ID); {
		case err != nil:
			return err
		case doc.Status != string(store.LessonsStatusPublished):
			res.LeftAlone = "it is not published (" + doc.Status + ")"
		case draft != nil:
			res.LeftAlone = "it has unpublished changes: publish or discard them, then run this again"
		case !row.UpdatedBy.Valid:
			res.LeftAlone = "it was never edited in the admin: content:import sets its levels"
		}
		if res.LeftAlone != "" {
			return nil
		}
		for _, x := range sections {
			m, _ := x.(map[string]any)
			if level, ok := set[m["uuid"].(string)]; ok { //nolint:forcetypeassert // from a stored row
				m["heading_level"] = float64(level) // JSON-native, like the rest of a snapshot
			}
		}
		// Validating may normalize what was stored under older rules: then publishing would change more than levels.
		snap, issues, err := w.Copy.Validate(WithStored(ctx, live), q, doc, ToInput(live))
		if err != nil {
			return err
		}
		if issues = append(issues, Publishable(live)...); len(issues) > 0 {
			res.LeftAlone = "it cannot be published again: " + issueLine(issues)
			return nil
		}
		if c := Compare(live, snap); len(c.Fields) > 0 || !reflect.DeepEqual(live["sections"], snap["sections"]) {
			res.LeftAlone = "publishing it again would change more than heading levels: open and publish it in the admin, then run this again"
			return nil
		}
		note := levelsNote
		if err := w.publishIn(ctx, q, tx, actor, doc, false, live, &note); err != nil {
			return err
		}
		if res.Version, err = w.Repo.LastVersion(ctx, q, doc.ID); err != nil {
			return err
		}
		if dryRun {
			return errDryRun
		}
		return nil
	})
	if errors.Is(err, errDryRun) {
		err = nil
	}
	return res, err
}

func issueLine(issues []httpx.Issue) string {
	parts := make([]string, len(issues))
	for i, is := range issues {
		parts[i] = is.Path + ": " + is.Message
	}
	return strings.Join(parts, "; ")
}
