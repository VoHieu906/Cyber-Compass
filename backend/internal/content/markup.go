package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"

	"cybercompass/internal/content/inline"
	"cybercompass/internal/content/store"
)

// CheckMarkup lists every line of a lesson or post, live and draft, that the reader shows
// differently from release 1.2.0 (§6.11, D114). The transaction is read-only, so the database
// itself refuses a write.
func (s *Service) CheckMarkup(ctx context.Context, out io.Writer) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // nothing to undo in a read-only transaction
	report := markupReport{out: out, documents: map[string]bool{}}
	if err := report.readLive(ctx, store.New(tx)); err != nil {
		return err
	}
	if err := report.readDrafts(ctx, store.New(tx)); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "%d line(s) in %d document(s) render differently. Nothing was changed.\n", report.lines, len(report.documents))
	return err
}

type markupReport struct {
	out       io.Writer
	lines     int
	documents map[string]bool
}

type snapshotText struct {
	Takeaways []string `json:"key_takeaways"`
	Sections  []struct {
		Type    string `json:"type"`
		Payload any    `json:"payload"`
	} `json:"sections"`
}

func (r *markupReport) readLive(ctx context.Context, queries *store.Queries) error {
	lessons, err := queries.MarkupLessons(ctx)
	if err != nil {
		return err
	}
	for _, lesson := range lessons {
		var takeaways []string
		if err := json.Unmarshal(lesson.KeyTakeaways, &takeaways); err != nil {
			return fmt.Errorf("lesson %s: key_takeaways: %w", lesson.Slug, err)
		}
		r.takeaways("lesson:"+lesson.Slug, "live", takeaways)
	}
	lessonSections, err := queries.MarkupLessonSections(ctx)
	if err != nil {
		return err
	}
	for _, section := range lessonSections {
		if err := r.stored("lesson:"+section.Slug, int(section.Position), section.Type, section.Payload); err != nil {
			return err
		}
	}
	postSections, err := queries.MarkupPostSections(ctx)
	if err != nil {
		return err
	}
	for _, section := range postSections {
		if err := r.stored("post:"+section.Slug, int(section.Position), section.Type, section.Payload); err != nil {
			return err
		}
	}
	return nil
}

func (r *markupReport) readDrafts(ctx context.Context, queries *store.Queries) error {
	lessons, err := queries.MarkupLessonDrafts(ctx)
	if err != nil {
		return err
	}
	for _, lesson := range lessons {
		if err := r.draft("lesson:"+lesson.Slug, lesson.Snapshot); err != nil {
			return err
		}
	}
	posts, err := queries.MarkupPostDrafts(ctx)
	if err != nil {
		return err
	}
	for _, post := range posts {
		if err := r.draft("post:"+post.Slug, post.Snapshot); err != nil {
			return err
		}
	}
	return nil
}

func (r *markupReport) draft(document string, raw json.RawMessage) error {
	var snapshot snapshotText
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return fmt.Errorf("%s: draft: %w", document, err)
	}
	r.takeaways(document, "draft", snapshot.Takeaways)
	for index, section := range snapshot.Sections {
		r.section(document, "draft", index+1, section.Type, section.Payload)
	}
	return nil
}

func (r *markupReport) stored(document string, position int, blockType string, raw json.RawMessage) error {
	var payload any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return fmt.Errorf("%s: section %d: %w", document, position, err)
	}
	r.section(document, "live", position, blockType, payload)
	return nil
}

func (r *markupReport) takeaways(document, where string, takeaways []string) {
	for index, takeaway := range takeaways {
		if change, changed := inline.Compare(takeaway); changed {
			r.add(document, fmt.Sprintf("%s takeaway %d", where, index+1), change)
		}
	}
}

func (r *markupReport) section(document, where string, position int, blockType string, payload any) {
	for _, change := range inline.SectionChanges(blockType, payload) {
		r.add(document, fmt.Sprintf("%s section %d (%s) %s", where, position, blockType, change.Path), change)
	}
}

func (r *markupReport) add(document, place string, change inline.Change) {
	r.lines++
	r.documents[document] = true
	before, after := inline.Excerpt(change)
	fmt.Fprintf(r.out, "%s %s\n    before: %s\n    now:    %s\n", document, place, before, after) //nolint:errcheck // the closing summary line reports a failed writer
}
