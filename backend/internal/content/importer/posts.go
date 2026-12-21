package importer

import (
	"context"
	"database/sql"
	"strings"

	"github.com/google/uuid"

	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/yamlx"
)

type preparedPost struct {
	file     postFile
	title    string
	summary  string
	cover    string // media UUID, or ""
	sections []preparedSection
}

// preparePosts validates every post (ContentImporter::preparePosts); the schema already checked
// slugs, lengths, tags and dates.
func (im *Importer) preparePosts(ctx context.Context, q *store.Queries, c *content, media *fileMedia) ([]preparedPost, error) {
	var problems yamlx.Problems
	seen := map[string]bool{}
	uuids := map[string]string{}
	fileOf := map[string]string{} // post slug -> its file, for problems
	covers := map[string]string{} // media UUID -> file name of the post naming it
	out := make([]preparedPost, len(c.posts))
	for pi, p := range c.posts {
		file := c.postFiles[pi]
		var issues []httpx.Issue
		if seen[p.Slug] {
			issues = append(issues, httpx.Issue{Path: "slug", Code: "duplicate_slug", Message: "Duplicate post slug."})
		}
		seen[p.Slug] = true
		fileOf[p.Slug] = file.Name
		prepared := preparedPost{file: p, title: documents.Trim(p.Title), summary: documents.Trim(p.Summary)}
		if prepared.title == "" {
			issues = append(issues, httpx.Issue{Path: "title", Code: "required", Message: "A title of at most 160 characters is required."})
		}
		if prepared.summary == "" {
			issues = append(issues, httpx.Issue{Path: "summary", Code: "required", Message: "A summary of at most 300 characters is required."})
		}
		switch cover := p.Cover.(type) {
		case map[string]any:
			prepared.cover = media.resolve(cover, "cover", &issues)
		case string:
			if _, err := uuid.Parse(cover); err != nil {
				issues = append(issues, httpx.Issue{Path: "cover", Code: "format", Message: "A media UUID or an image file reference."})
			} else {
				prepared.cover = strings.ToLower(cover)
				covers[prepared.cover] = file.Name
			}
		}
		sections, err := prepareSections(im.blocks, media, p.Slug, p.Sections, "sections", documents.PostSectionUUID, uuids, &issues)
		if err != nil {
			return nil, err
		}
		prepared.sections = sections
		out[pi] = prepared
		problems = append(problems, file.Locate(issues)...)
	}
	// Covers named by UUID must be uploaded media (file references are created on write).
	if len(covers) > 0 {
		ids := make([]string, 0, len(covers))
		for id := range covers {
			ids = append(ids, id)
		}
		rows, err := q.MediaByUUIDs(ctx, ids)
		if err != nil {
			return nil, err
		}
		known := map[string]bool{}
		for _, r := range rows {
			known[r.Uuid] = true
		}
		for id, name := range covers {
			if !known[id] {
				problems = append(problems, yamlx.Problem{File: name, Path: "cover", Code: "unknown_media", Message: "Unknown media " + id + "."})
			}
		}
	}
	if len(uuids) > 0 {
		owners, err := q.PostSectionOwners(ctx, keys(uuids))
		if err != nil {
			return nil, err
		}
		for _, o := range owners {
			if o.Slug != uuids[o.Uuid] {
				problems = append(problems, yamlx.Problem{File: fileOf[uuids[o.Uuid]], Path: "sections", Code: "uuid_taken",
					Message: "Section UUID " + o.Uuid + " belongs to post " + o.Slug + "."})
			}
		}
	}
	if len(problems) > 0 {
		return nil, problems
	}
	return out, nil
}

func writePosts(ctx context.Context, q *store.Queries, posts []preparedPost, force bool, report *Report) error {
	report.Posts = len(posts)
	slugs := make([]string, len(posts))
	for i, p := range posts {
		slugs[i] = p.file.Slug
	}
	existing := map[string]store.PostsBySlugsRow{}
	if len(slugs) > 0 {
		rows, err := q.PostsBySlugs(ctx, slugs)
		if err != nil {
			return err
		}
		for _, r := range rows {
			existing[r.Slug] = r
		}
	}
	for _, p := range posts {
		current, ok := existing[p.file.Slug]
		if ok && !force && (current.UpdatedBy.Valid || current.HasDraft) {
			report.Skipped = append(report.Skipped, p.file.Slug)
			continue
		}
		tags := p.file.Tags
		if tags == nil {
			tags = []string{}
		}
		tagsJSON, err := jsonOf(tags)
		if err != nil {
			return err
		}
		reading := make([]documents.ReadingSection, len(p.sections))
		rows := make([]documents.SectionRow, len(p.sections))
		for i, s := range p.sections {
			reading[i] = documents.ReadingSection{Type: s.Type, Heading: s.Heading, Payload: s.Payload}
			rows[i] = documents.SectionRow{UUID: s.UUID, Type: s.Type, Heading: s.Heading, HeadingLevel: s.HeadingLevel, Payload: s.Payload, Sources: s.Sources}
		}
		published := current.PublishedAt
		if !ok || !published.Valid {
			if published, err = date(p.file.PublishedAt); err != nil {
				return err
			}
		}
		minutes := uint16(documents.ReadingMinutes(reading)) //nolint:gosec // bounded by 150 sections
		cover := sql.NullString{String: p.cover, Valid: p.cover != ""}
		var postID uint64
		if ok {
			postID = current.ID
			err = q.UpdatePost(ctx, store.UpdatePostParams{Title: p.title, Summary: p.summary, Cover: cover, Tags: tagsJSON, EstimatedMinutes: minutes, PublishedAt: published, ID: postID})
		} else {
			var id int64
			id, err = q.InsertPost(ctx, store.InsertPostParams{Slug: p.file.Slug, Title: p.title, Summary: p.summary, Cover: cover, Tags: tagsJSON, EstimatedMinutes: minutes, PublishedAt: published})
			postID = uint64(id) //nolint:gosec // auto-increment ids are positive
		}
		if err != nil {
			return err
		}
		if err := documents.WritePostSections(ctx, q, postID, rows); err != nil {
			return err
		}
		if ok && current.HasDraft { // only reached with --force: the admin's open working copy is stale now
			if err := q.BumpPostDraft(ctx, postID); err != nil {
				return err
			}
		}
		report.PostsWritten++
	}
	removed, err := q.RemovedPosts(ctx, nonEmpty(slugs))
	if err != nil {
		return err
	}
	for _, r := range removed {
		if err := q.ArchivePost(ctx, r.ID); err != nil {
			return err
		}
		report.Archived = append(report.Archived, r.Slug)
	}
	return nil
}

// nonEmpty keeps an IN list valid when there are no posts at all.
func nonEmpty(list []string) []string {
	if len(list) == 0 {
		return []string{""}
	}
	return list
}
