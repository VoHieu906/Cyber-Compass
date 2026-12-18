package authoring

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"

	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/like"
)

// PostListParams is the post list query.
type PostListParams struct {
	Q             string
	Status        string
	HasDraft      *bool
	Broken        bool // only those with a block kept although it no longer validates (D105)
	Page, PerPage int
}

// ListPosts is the admin post list: every status, last edited first.
func (s *Service) ListPosts(ctx context.Context, p PostListParams) ([]Obj, PageInfo, error) {
	per := min(max(p.PerPage, 0), maxPerPage)
	if per < 1 {
		per = lessonsPerPage
	}
	page := max(p.Page, 1)
	hasDraft := -1
	if p.HasDraft != nil {
		hasDraft = 0
		if *p.HasDraft {
			hasDraft = 1
		}
	}
	term := strings.TrimSpace(p.Q)
	pattern := ""
	if term != "" {
		pattern = like.Pattern(term)
	}
	q := store.New(s.db)
	rows, err := q.ListAdminPosts(ctx, store.ListAdminPostsParams{
		Q: term, Pattern: pattern, Status: p.Status, HasDraft: hasDraft, Broken: boolInt(p.Broken), Limit: int32(per), Offset: int32((page - 1) * per), //nolint:gosec // bounded by maxPerPage and the page count
	})
	if err != nil {
		return nil, PageInfo{}, err
	}
	total, err := q.CountAdminPosts(ctx, store.CountAdminPostsParams{Q: term, Pattern: pattern, Status: p.Status, HasDraft: hasDraft, Broken: boolInt(p.Broken)})
	if err != nil {
		return nil, PageInfo{}, err
	}
	out := make([]Obj, len(rows))
	for i, r := range rows {
		title, tags := r.Title, jsonList(r.Tags)
		if t := draftTitle(r.DraftTitle); t != "" {
			title = t
		}
		if raw := draftTitle(r.DraftTags); raw != "" {
			tags = jsonList(json.RawMessage(raw))
		}
		editedAt, editor := nullTime(sql.NullTime{Time: r.UpdatedAt.Time, Valid: r.UpdatedAt.Valid}), r.LiveEditor
		if r.DraftUpdatedAt.Valid {
			editedAt, editor = iso(r.DraftUpdatedAt.Time), r.DraftEditor
		}
		var by any
		if editor != "" {
			by = editor
		}
		total, _, live := s.blockCounts(r.DraftUpdatedAt.Valid, r.DraftTypes, r.LiveTypes)
		out[i] = Obj{
			"id": r.ID, "slug": r.Slug, "title": title, "status": r.Status, "has_unpublished_changes": r.DraftUpdatedAt.Valid,
			"tags": tags, "section_count": total, "broken_count": r.BrokenCount, "live": live, "published_at": nullTime(r.PublishedAt),
			"last_edited_at": editedAt, "last_edited_by": by,
		}
	}
	return out, PageInfo{Page: page, PerPage: per, Total: int(total), LastPage: max(1, (int(total)+per-1)/per)}, nil
}

// Post is the editor's view of a post (GET /posts/{id} and every answer that changes it): the
// shape of a lesson's, with the cover resolved.
func (s *Service) Post(ctx context.Context, id uint64) (Obj, error) {
	q := store.New(s.db)
	row, err := q.PostByID(ctx, id)
	if err != nil {
		return nil, notFoundOr(err)
	}
	doc := Doc{ID: id, Slug: row.Slug, Status: row.Status, Published: row.PublishedAt.Valid}
	snap, lock, hasDraft, err := s.posts.Current(ctx, q, doc)
	if err != nil {
		return nil, err
	}
	preview, err := s.preview.Preview(ctx, SnapshotSections(snap))
	if err != nil {
		return nil, err
	}
	var draft any
	if hasDraft {
		d, err := q.PostDraft(ctx, id)
		if err != nil {
			return nil, err
		}
		var by any
		if d.Editor != "" {
			by = d.Editor
		}
		draft = Obj{"updated_at": nullTime(d.UpdatedAt), "updated_by": by}
	}
	var cover any
	if c, ok := snap["cover"].(string); ok {
		media, err := q.MediaForReader(ctx, []string{c})
		if err != nil {
			return nil, err
		}
		if len(media) > 0 {
			m := media[0]
			cover = Obj{"id": m.Uuid, "url": s.disk.URL(m.Path), "alt": m.Alt, "width": m.Width, "height": m.Height}
		}
	}
	working := Obj{}
	for k, v := range snap {
		working[k] = v
	}
	working["sections"] = editorSections(snap)
	return Obj{
		"id": id, "slug": row.Slug, "status": row.Status, "published_at": nullTime(row.PublishedAt),
		"slug_editable": !row.PublishedAt.Valid, "has_unpublished_changes": hasDraft, "lock_version": lock, "draft": draft,
		"can_delete": !row.PublishedAt.Valid, "cover": cover, "working_copy": working, "preview_sections": preview,
	}, nil
}

// CreatePost adds a draft post: invisible to readers until it is published.
func (s *Service) CreatePost(ctx context.Context, actor uint64, title, slug string) (uint64, error) {
	var id uint64
	err := InTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) (err error) {
		id, err = s.CreatePostIn(ctx, q, tx, actor, title, slug)
		return err
	})
	return id, err
}

// CreatePostIn is CreatePost inside the caller's transaction (q is bound to tx).
func (s *Service) CreatePostIn(ctx context.Context, q *store.Queries, tx *sql.Tx, actor uint64, title, slug string) (uint64, error) {
	t, issues := text(title, "title", 160, true)
	sl, found, err := postSlug(ctx, q, slug, 0)
	if err != nil {
		return 0, err
	}
	if issues = append(issues, found...); len(issues) > 0 {
		return 0, httpx.Validation(issues...)
	}
	by := sql.NullInt64{Int64: int64(actor), Valid: true} //nolint:gosec // an auto-increment id
	last, err := q.InsertAuthoredPost(ctx, store.InsertAuthoredPostParams{Slug: sl, Title: t, CreatedBy: by, UpdatedBy: by})
	if err != nil {
		return 0, err
	}
	id := uint64(last) //nolint:gosec // an auto-increment id
	snap, err := s.posts.Copy.FromLive(ctx, q, Doc{ID: id})
	if err != nil {
		return 0, err
	}
	if err := s.posts.Repo.SaveDraft(ctx, q, id, false, snap, actor); err != nil {
		return 0, err
	}
	return id, record(ctx, s.audit, tx, actor, "post.created", "post", id, Obj{"slug": sl})
}

// PublishPost makes the post's working copy live and writes the next revision. Posts raise no event.
func (s *Service) PublishPost(ctx context.Context, actor, id uint64, lock uint32, note string) error {
	_, err := s.posts.Publish(ctx, actor, id, lock, noteOf(note))
	return err
}

// setPostStatus moves a post between published and archived; from is the status it must have.
func (s *Service) setPostStatus(ctx context.Context, actor, id uint64, from, to, action, code, msg string) error {
	return InTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) error {
		doc, err := s.posts.Repo.Lock(ctx, q, id)
		if err != nil {
			return err
		}
		if doc.Status != from {
			return httpx.Validation(httpx.Issue{Path: "post", Code: code, Message: msg})
		}
		if err := q.SetPostStatus(ctx, store.SetPostStatusParams{Status: to, UpdatedBy: sql.NullInt64{Int64: int64(actor), Valid: true}, ID: id}); err != nil { //nolint:gosec // an auto-increment id
			return err
		}
		return record(ctx, s.audit, tx, actor, action, "post", id, Obj{"status": []any{from, to}})
	})
}

// ArchivePost hides a published post from readers.
func (s *Service) ArchivePost(ctx context.Context, actor, id uint64) error {
	return s.setPostStatus(ctx, actor, id, "published", "archived", "post.archived", "not_published", "Only a published post can be archived.")
}

// UnarchivePost shows an archived post again: its last published version comes back.
func (s *Service) UnarchivePost(ctx context.Context, actor, id uint64) error {
	return s.setPostStatus(ctx, actor, id, "archived", "published", "post.unarchived", "not_archived", "Only an archived post can be brought back.")
}

// DeletePost removes a post that was never published; anything else is a 409.
func (s *Service) DeletePost(ctx context.Context, actor, id uint64) error {
	return InTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) error {
		doc, err := s.posts.Repo.Lock(ctx, q, id)
		if err != nil {
			return err
		}
		if doc.Published {
			return httpx.NewProblem(http.StatusConflict).WithCode("conflict", "This post has been published. Archive it instead.")
		}
		row, err := q.PostByID(ctx, id)
		if err != nil {
			return err
		}
		if err := record(ctx, s.audit, tx, actor, "post.deleted", "post", id, Obj{"slug": row.Slug, "title": row.Title}); err != nil {
			return err
		}
		return q.DeletePost(ctx, id)
	})
}

// PostRevisions lists the published versions of a post, newest first, with what each changed.
func (s *Service) PostRevisions(ctx context.Context, id uint64) ([]Obj, error) {
	q := store.New(s.db)
	if _, err := q.PostByID(ctx, id); err != nil {
		return nil, notFoundOr(err)
	}
	rows, err := q.PostRevisions(ctx, id)
	if err != nil {
		return nil, err
	}
	revs := make([]revision, len(rows))
	for i, r := range rows {
		revs[i] = revision{r.Version, r.Snapshot, r.Note, r.CreatedAt, r.Author}
	}
	return revisionViews(revs)
}
