// Package blog is the public reader of the blog: published posts, newest first, with their
// sections. Writing posts belongs to the content module's admin.
package blog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/oapi-codegen/nullable"

	"cybercompass/internal/blog/apigen"
	"cybercompass/internal/blog/store"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/httpx/apicommon"
)

const defaultPerPage = 12

// Service is the blog reader.
type Service struct {
	q        *store.Queries
	sections Sections
	disk     Disk
}

// New builds the service.
func New(db *sql.DB, sections Sections, disk Disk) *Service {
	return &Service{q: store.New(db), sections: sections, disk: disk}
}

type postRow struct {
	slug, title, summary           string
	tags                           json.RawMessage
	minutes                        uint16
	published, updated             sql.NullTime
	author                         sql.NullString
	coverUUID, coverPath, coverAlt sql.NullString
	coverWidth, coverHeight        sql.NullInt16
}

func (s *Service) summary(r postRow) apigen.PostSummary {
	var tags []string
	_ = json.Unmarshal(r.tags, &tags)
	if tags == nil {
		tags = []string{}
	}
	p := apigen.PostSummary{Slug: r.slug, Title: r.title, Summary: r.summary, Tags: tags, EstimatedMinutes: int(r.minutes)}
	p.PublishedAt, p.Author, p.Cover = nullTime(r.published), nullable.Nullable[string]{}, nullable.Nullable[apigen.Cover]{}
	if r.author.Valid {
		p.Author = nullable.NewNullableWithValue(r.author.String)
	} else {
		p.Author.SetNull()
	}
	if r.coverUUID.Valid && r.coverPath.Valid {
		p.Cover = nullable.NewNullableWithValue(apigen.Cover{
			Id: r.coverUUID.String, Url: s.disk.URL(r.coverPath.String), Alt: r.coverAlt.String,
			Width: int(r.coverWidth.Int16), Height: int(r.coverHeight.Int16),
		})
	} else {
		p.Cover.SetNull()
	}
	return p
}

func nullTime(t sql.NullTime) nullable.Nullable[time.Time] {
	var n nullable.Nullable[time.Time]
	if t.Valid {
		return nullable.NewNullableWithValue(t.Time)
	}
	n.SetNull()
	return n
}

// List is one page of published posts, optionally with one tag, and every tag in use.
func (s *Service) List(ctx context.Context, p apigen.ListPostsParams) ([]apigen.PostSummary, apicommon.PageMeta, []string, error) {
	var tag sql.NullString
	if p.Tag != nil && *p.Tag != "" {
		tag = sql.NullString{String: *p.Tag, Valid: true}
	}
	page, perPage := 1, defaultPerPage
	if p.Page != nil {
		page = *p.Page
	}
	if p.PerPage != nil {
		perPage = *p.PerPage
	}
	total, err := s.q.CountPosts(ctx, store.CountPostsParams{Tag: tag})
	if err != nil {
		return nil, apicommon.PageMeta{}, nil, err
	}
	rows, err := s.q.ListPosts(ctx, store.ListPostsParams{Tag: tag, Limit: int32(perPage), Offset: int32((page - 1) * perPage)}) //nolint:gosec // bounded by the spec
	if err != nil {
		return nil, apicommon.PageMeta{}, nil, err
	}
	out := make([]apigen.PostSummary, len(rows))
	for i, r := range rows {
		out[i] = s.summary(postRow{r.Slug, r.Title, r.Summary, r.Tags, r.EstimatedMinutes, r.PublishedAt, r.UpdatedAt, r.Author, nullStr(r.CoverUuid), r.CoverPath, r.CoverAlt, r.CoverWidth, r.CoverHeight})
	}
	tags, err := s.allTags(ctx)
	if err != nil {
		return nil, apicommon.PageMeta{}, nil, err
	}
	return out, apicommon.PageMeta{Page: page, PerPage: perPage, Total: int(total), LastPage: max(1, (int(total)+perPage-1)/perPage)}, tags, nil
}

func nullStr(s sql.NullString) sql.NullString { return s }

func (s *Service) allTags(ctx context.Context) ([]string, error) {
	rows, err := s.q.AllVisibleTags(ctx)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	tags := []string{}
	for _, raw := range rows {
		var t []string
		if json.Unmarshal(raw, &t) != nil {
			continue
		}
		for _, v := range t {
			if !seen[v] {
				seen[v] = true
				tags = append(tags, v)
			}
		}
	}
	slices.Sort(tags)
	return tags, nil
}

// Get is one published post with its sections.
func (s *Service) Get(ctx context.Context, slug string) (apigen.Post, error) {
	r, err := s.q.PostBySlug(ctx, slug)
	if errors.Is(err, sql.ErrNoRows) {
		return apigen.Post{}, httpx.ErrNotFound
	}
	if err != nil {
		return apigen.Post{}, err
	}
	sections, err := s.sections.PostSections(ctx, r.ID)
	if err != nil {
		return apigen.Post{}, err
	}
	sum := s.summary(postRow{r.Slug, r.Title, r.Summary, r.Tags, r.EstimatedMinutes, r.PublishedAt, r.UpdatedAt, r.Author, r.CoverUuid, r.CoverPath, r.CoverAlt, r.CoverWidth, r.CoverHeight})
	return apigen.Post{
		Slug: sum.Slug, Title: sum.Title, Summary: sum.Summary, Tags: sum.Tags, EstimatedMinutes: sum.EstimatedMinutes,
		PublishedAt: sum.PublishedAt, Author: sum.Author, Cover: sum.Cover,
		UpdatedAt: nullTime(r.UpdatedAt), Sections: sections,
	}, nil
}
