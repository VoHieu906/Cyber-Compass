package documents

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
)

// SectionRow is a validated section ready to store.
type SectionRow struct {
	UUID    string
	Type    string
	Heading *string
	// HeadingLevel is 1, 2 or 3 (D113); 0 reads as 1.
	HeadingLevel int
	Payload      any
	Sources      any
	// Issues mark a broken section kept as it was (D105); nil for a valid one.
	Issues []httpx.Issue
}

// WriteLessonSections replaces a lesson's live sections with rows, in order. Sections are upserted
// by UUID, never deleted and recreated, so references to them survive reordering (D20). A section
// an active exercise question points at is never removed: the write is refused (409, D30).
func WriteLessonSections(ctx context.Context, q *store.Queries, lessonID uint64, rows []SectionRow, isNew bool) error {
	if !isNew {
		if err := refuseRemovingReferenced(ctx, q, lessonID, rows); err != nil {
			return err
		}
	}
	if err := q.ParkLessonSections(ctx, lessonID); err != nil {
		return err
	}
	keep := map[string]bool{}
	for i, r := range rows {
		keep[r.UUID] = true
		payload, sources, issues, err := encode(r)
		if err != nil {
			return err
		}
		id, err := q.LessonSectionIDByUUID(ctx, r.UUID)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			err = q.InsertLessonSection(ctx, store.InsertLessonSectionParams{
				Uuid: r.UUID, LessonID: lessonID, Position: uint16(i + 1), Type: r.Type, //nolint:gosec // at most 150 sections
				Heading: nullHeading(r.Heading), HeadingLevel: level8(r.HeadingLevel), Payload: payload, Sources: sources, Issues: issues,
			})
		case err == nil:
			err = q.UpdateLessonSection(ctx, store.UpdateLessonSectionParams{
				LessonID: lessonID, Position: uint16(i + 1), Type: r.Type, //nolint:gosec // see above
				Heading: nullHeading(r.Heading), HeadingLevel: level8(r.HeadingLevel), Payload: payload, Sources: sources, Issues: issues, ID: id,
			})
		}
		if err != nil {
			return err
		}
	}
	current, err := q.LessonSectionUUIDs(ctx, lessonID)
	if err != nil {
		return err
	}
	for _, u := range current {
		if !keep[u] {
			if err := q.DeleteLessonSection(ctx, store.DeleteLessonSectionParams{LessonID: lessonID, Uuid: u}); err != nil {
				return err
			}
		}
	}
	return nil
}

// WritePostSections is WriteLessonSections for a post (no exercise references).
func WritePostSections(ctx context.Context, q *store.Queries, postID uint64, rows []SectionRow) error {
	if err := q.ParkPostSections(ctx, postID); err != nil {
		return err
	}
	keep := map[string]bool{}
	for i, r := range rows {
		keep[r.UUID] = true
		payload, sources, issues, err := encode(r)
		if err != nil {
			return err
		}
		id, err := q.PostSectionIDByUUID(ctx, r.UUID)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			err = q.InsertPostSection(ctx, store.InsertPostSectionParams{
				Uuid: r.UUID, PostID: postID, Position: uint16(i + 1), Type: r.Type, //nolint:gosec // at most 150 sections
				Heading: nullHeading(r.Heading), HeadingLevel: level8(r.HeadingLevel), Payload: payload, Sources: sources, Issues: issues,
			})
		case err == nil:
			err = q.UpdatePostSection(ctx, store.UpdatePostSectionParams{
				PostID: postID, Position: uint16(i + 1), Type: r.Type, //nolint:gosec // see above
				Heading: nullHeading(r.Heading), HeadingLevel: level8(r.HeadingLevel), Payload: payload, Sources: sources, Issues: issues, ID: id,
			})
		}
		if err != nil {
			return err
		}
	}
	current, err := q.PostSectionUUIDs(ctx, postID)
	if err != nil {
		return err
	}
	for _, u := range current {
		if !keep[u] {
			if err := q.DeletePostSection(ctx, store.DeletePostSectionParams{PostID: postID, Uuid: u}); err != nil {
				return err
			}
		}
	}
	return nil
}

func refuseRemovingReferenced(ctx context.Context, q *store.Queries, lessonID uint64, rows []SectionRow) error {
	refs, err := q.ReferencedLessonSections(ctx, lessonID)
	if err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, r := range rows {
		keep[r.UUID] = true
	}
	var order []string
	byUUID := map[string][]string{}
	headings := map[string]string{}
	for _, r := range refs {
		if keep[r.Uuid] {
			continue
		}
		if _, seen := byUUID[r.Uuid]; !seen {
			order = append(order, r.Uuid)
		}
		byUUID[r.Uuid] = append(byUUID[r.Uuid], r.Key)
		headings[r.Uuid] = r.Uuid
		if r.Heading.Valid {
			headings[r.Uuid] = r.Heading.String
		}
	}
	if len(order) == 0 {
		return nil
	}
	parts := make([]string, len(order))
	for i, u := range order {
		parts[i] = fmt.Sprintf("%q (%s)", headings[u], strings.Join(byUUID[u], ", "))
	}
	return httpx.NewProblem(http.StatusConflict).WithCode("section_referenced",
		"These sections teach exercise questions and cannot be removed: "+strings.Join(parts, "; ")+". Change the exercise first.")
}

func encode(r SectionRow) (payload, sources, issues []byte, err error) {
	if payload, err = marshal(r.Payload); err != nil {
		return nil, nil, nil, err
	}
	if r.Sources != nil {
		if sources, err = marshal(r.Sources); err != nil {
			return nil, nil, nil, err
		}
	}
	if len(r.Issues) > 0 {
		if issues, err = marshal(r.Issues); err != nil {
			return nil, nil, nil, err
		}
	}
	return payload, sources, issues, nil
}

func marshal(v any) ([]byte, error) {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return []byte(strings.TrimRight(b.String(), "\n")), nil
}

func nullHeading(h *string) sql.NullString {
	if h == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *h, Valid: true}
}

func level8(level int) uint8 {
	return uint8(LevelOf(level)) //nolint:gosec // LevelOf gives 1 to 3
}
