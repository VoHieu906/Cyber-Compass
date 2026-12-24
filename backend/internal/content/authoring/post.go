package authoring

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"cybercompass/internal/content/blocks"
	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
)

// Limits of a post (ARCHITECTURE §6.7, "Posts differ in").
const (
	MaxPostSections = 150
	MaxPostTags     = 8
	MaxTagLength    = 30
)

// postRepo is Repo over the post tables.
type postRepo struct{}

func (postRepo) Name() string     { return "post" }
func (postRepo) MaxSections() int { return MaxPostSections }

func (postRepo) Lock(ctx context.Context, q *store.Queries, id uint64) (Doc, error) {
	r, err := q.LockPost(ctx, id)
	if err != nil {
		return Doc{}, notFoundOr(err)
	}
	return Doc{ID: r.ID, Slug: r.Slug, Status: r.Status, Published: r.PublishedAt.Valid}, nil
}

func (postRepo) Draft(ctx context.Context, q *store.Queries, id uint64) (*Draft, error) {
	r, err := q.PostDraftForUpdate(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var snap Snapshot
	if err := json.Unmarshal(r.Snapshot, &snap); err != nil {
		return nil, err
	}
	return &Draft{Snapshot: snap, Lock: r.LockVersion}, nil
}

func (postRepo) SaveDraft(ctx context.Context, q *store.Queries, id uint64, exists bool, snap Snapshot, actor uint64) error {
	raw, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	by := sql.NullInt64{Int64: int64(actor), Valid: true} //nolint:gosec // an auto-increment id
	if exists {
		return q.UpdatePostDraft(ctx, store.UpdatePostDraftParams{Snapshot: raw, UpdatedBy: by, PostID: id})
	}
	return q.InsertPostDraft(ctx, store.InsertPostDraftParams{PostID: id, Snapshot: raw, UpdatedBy: by})
}

func (postRepo) DeleteDraft(ctx context.Context, q *store.Queries, id uint64) error {
	return q.DeletePostDraft(ctx, id)
}

func (postRepo) LastVersion(ctx context.Context, q *store.Queries, id uint64) (int, error) {
	v, err := q.LastPostRevision(ctx, id)
	return int(v), err
}

func (postRepo) AddRevision(ctx context.Context, q *store.Queries, id uint64, version int, snap Snapshot, note *string, actor uint64) error {
	raw, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	n := sql.NullString{}
	if note != nil {
		n = sql.NullString{String: *note, Valid: true}
	}
	return q.InsertPostRevision(ctx, store.InsertPostRevisionParams{
		PostID: id, Version: uint32(version), Snapshot: raw, Note: n, //nolint:gosec // the next version
		CreatedBy: sql.NullInt64{Int64: int64(actor), Valid: true}, //nolint:gosec // an auto-increment id
	})
}

func (postRepo) Revision(ctx context.Context, q *store.Queries, id uint64, version int) (Snapshot, error) {
	if version < 1 {
		return nil, httpx.ErrNotFound
	}
	raw, err := q.PostRevisionSnapshot(ctx, store.PostRevisionSnapshotParams{PostID: id, Version: uint32(version)}) //nolint:gosec // checked above
	if err != nil {
		return nil, notFoundOr(err)
	}
	var snap Snapshot
	return snap, json.Unmarshal(raw, &snap)
}

func (postRepo) ForeignSections(ctx context.Context, q *store.Queries, id uint64, uuids []string) (map[string]bool, error) {
	rows, err := q.ForeignPostSectionUUIDs(ctx, store.ForeignPostSectionUUIDsParams{Uuids: uuids, PostID: id})
	out := map[string]bool{}
	for _, u := range rows {
		out[u] = true
	}
	return out, err
}

func (postRepo) WriteSections(ctx context.Context, q *store.Queries, id uint64, rows []documents.SectionRow) error {
	return documents.WritePostSections(ctx, q, id, rows)
}

// postCopy is Copy for posts.
type postCopy struct{ reg *blocks.Registry }

func (c *postCopy) FromLive(ctx context.Context, q *store.Queries, doc Doc) (Snapshot, error) {
	r, err := q.PostByID(ctx, doc.ID)
	if err != nil {
		return nil, notFoundOr(err)
	}
	live, err := q.PostSectionsForReader(ctx, doc.ID)
	if err != nil {
		return nil, err
	}
	rows := make([]documents.SectionRow, len(live))
	for i, sec := range live {
		if rows[i], err = liveRow(sec.Uuid, sec.Type, sec.Heading, sec.HeadingLevel, sec.Payload, sec.Sources, sec.Issues); err != nil {
			return nil, err
		}
	}
	var cover any
	if r.Cover.Valid {
		cover = r.Cover.String
	}
	return Normalize(Snapshot{
		"slug": r.Slug, "title": r.Title, "summary": r.Summary, "cover": cover, "tags": jsonList(r.Tags),
		"estimated_minutes": r.EstimatedMinutes, "sections": SectionsToSnapshot(rows),
	})
}

func postSlug(ctx context.Context, q *store.Queries, v any, self uint64) (string, []httpx.Issue, error) {
	return checkSlug(v, "post", func(s string) (bool, error) {
		return q.PostSlugTaken(ctx, store.PostSlugTakenParams{Slug: s, ID: self})
	})
}

// Validate is ARCHITECTURE §6.7 "Validation" for posts: `estimated_minutes` is computed from the
// sections, whatever was sent.
func (c *postCopy) Validate(ctx context.Context, q *store.Queries, doc Doc, in map[string]any) (Snapshot, []httpx.Issue, error) {
	var issues []httpx.Issue
	add := func(found ...httpx.Issue) { issues = append(issues, found...) }

	slug := doc.Slug
	if !doc.Published {
		s, found, err := postSlug(ctx, q, in["slug"], doc.ID)
		if err != nil {
			return nil, nil, err
		}
		add(found...)
		slug = s
	}
	title, found := text(in["title"], "title", MaxTitle, true)
	add(found...)
	summary, found := text(in["summary"], "summary", MaxSummary, false)
	add(found...)
	cover, found, err := c.cover(ctx, q, in["cover"])
	if err != nil {
		return nil, nil, err
	}
	add(found...)
	tags, found := tagList(in["tags"])
	add(found...)
	rows, found, err := Sections(ctx, q, c.reg, postRepo{}, doc, in["sections"])
	if err != nil {
		return nil, nil, err
	}
	add(found...)
	if len(issues) > 0 {
		return nil, issues, nil
	}
	reading := make([]documents.ReadingSection, len(rows))
	for i, r := range rows {
		reading[i] = documents.ReadingSection{Type: r.Type, Heading: r.Heading, Payload: r.Payload}
	}
	var coverValue any
	if cover != "" {
		coverValue = cover
	}
	snap, err := Normalize(Snapshot{
		"slug": slug, "title": title, "summary": summary, "cover": coverValue, "tags": tags,
		"estimated_minutes": documents.ReadingMinutes(reading), "sections": SectionsToSnapshot(rows),
	})
	return snap, nil, err
}

// cover: null, or the id of an uploaded media (lowercased).
func (c *postCopy) cover(ctx context.Context, q *store.Queries, v any) (string, []httpx.Issue, error) {
	if v == nil {
		return "", nil, nil
	}
	s, ok := v.(string)
	if !ok {
		return "", []httpx.Issue{typeIssue("cover", "string")}, nil
	}
	if _, err := uuid.Parse(s); err != nil || len(s) != 36 {
		return "", []httpx.Issue{issueAt("cover", "format", "The cover must be the id of an uploaded image.", nil)}, nil //nolint:nilerr // a bad id is a validation issue, not a failure
	}
	s = strings.ToLower(s)
	rows, err := q.MediaByUUIDs(ctx, []string{s})
	if err != nil {
		return "", nil, err
	}
	if len(rows) == 0 && !pendingMedia(ctx)[s] {
		return "", []httpx.Issue{issueAt("cover", "missing_media", "This image does not exist. Upload it again.", nil)}, nil
	}
	return s, nil, nil
}

// tagList: a list (present, maybe empty) of at most 8 distinct lowercase slugs of at most 30 characters.
func tagList(v any) ([]any, []httpx.Issue) {
	if v == nil {
		return nil, []httpx.Issue{requiredIssue("tags")}
	}
	list, ok := v.([]any)
	if !ok {
		return nil, []httpx.Issue{typeIssue("tags", "array")}
	}
	if len(list) > MaxPostTags {
		return nil, []httpx.Issue{issueAt("tags", "max_items", fmt.Sprintf("Use at most %d tags.", MaxPostTags), map[string]any{"max": MaxPostTags})}
	}
	var issues []httpx.Issue
	out := make([]any, len(list))
	seen := map[string]bool{}
	for i, item := range list {
		path := fmt.Sprintf("tags.%d", i)
		s, found := text(item, path, MaxTagLength, true)
		if len(found) == 0 {
			switch {
			case !slugPattern.MatchString(s):
				found = []httpx.Issue{issueAt(path, "pattern", "Use lowercase letters, numbers and single hyphens.", nil)}
			case seen[s]:
				found = []httpx.Issue{issueAt(path, "duplicate", "Each tag can appear only once.", nil)}
			}
		}
		issues = append(issues, found...)
		seen[s] = true
		out[i] = s
	}
	return out, issues
}

// Apply writes a published snapshot to the post row.
func (c *postCopy) Apply(ctx context.Context, q *store.Queries, doc Doc, snap Snapshot, actor uint64) error {
	tags, err := json.Marshal(snap["tags"])
	if err != nil {
		return err
	}
	cover := sql.NullString{}
	if s, ok := snap["cover"].(string); ok {
		cover = sql.NullString{String: s, Valid: true}
	}
	return q.PublishPostRow(ctx, store.PublishPostRowParams{
		Slug: snap["slug"].(string), Title: snap["title"].(string), Summary: snap["summary"].(string), //nolint:forcetypeassert // built by Validate
		Cover: cover, Tags: tags, EstimatedMinutes: uint16(snap["estimated_minutes"].(float64)), //nolint:gosec,forcetypeassert // bounded by 150 sections
		UpdatedBy: sql.NullInt64{Int64: int64(actor), Valid: true}, ID: doc.ID, //nolint:gosec // an auto-increment id
	})
}
