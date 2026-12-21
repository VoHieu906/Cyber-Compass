package authoring

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"cybercompass/internal/content/blocks"
	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
)

// Sections validates the `sections` of a request-shaped input for any document type: the list
// size, every block through the registry, the ids and the images. Issue paths are keyed like the
// body (`sections.3.payload.items.0`). Sections without an id get a new random UUID.
func Sections(ctx context.Context, q *store.Queries, reg *blocks.Registry, repo Repo, doc Doc, raw any) ([]documents.SectionRow, []httpx.Issue, error) {
	list, ok := raw.([]any)
	if !ok {
		code, msg := "required", "This field is required."
		if raw != nil {
			code, msg = "type", "Expected a list."
		}
		return nil, []httpx.Issue{{Path: "sections", Code: code, Message: msg}}, nil
	}
	if len(list) > repo.MaxSections() {
		return nil, []httpx.Issue{{Path: "sections", Code: "max_items", Params: map[string]any{"max": repo.MaxSections()},
			Message: fmt.Sprintf("Use at most %d sections.", repo.MaxSections())}}, nil
	}
	var issues []httpx.Issue
	input := make([]blocks.Section, len(list))
	ids := make([]string, len(list))
	valid := true
	for i, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			issues = append(issues, httpx.Issue{Path: fmt.Sprintf("sections.%d", i), Code: "type", Params: map[string]any{"expected": "object"}, Message: "Expected an object."})
			valid = false
			continue
		}
		typ, _ := m["type"].(string)
		input[i] = blocks.Section{Type: typ, Heading: m["heading"], HeadingLevel: m["heading_level"], Payload: m["payload"], Sources: m["sources"]}
		switch id := m["id"].(type) {
		case nil:
		case string:
			if _, err := uuid.Parse(id); err != nil {
				issues = append(issues, httpx.Issue{Path: fmt.Sprintf("sections.%d.id", i), Code: "format", Message: "The section id must be a UUID."})
			} else {
				ids[i] = strings.ToLower(id)
			}
		default:
			issues = append(issues, httpx.Issue{Path: fmt.Sprintf("sections.%d.id", i), Code: "format", Message: "The section id must be a UUID."})
		}
	}
	if !valid {
		return nil, issues, nil
	}
	for i := range input {
		if ids[i] == "" {
			continue
		}
		if stored, ok := keptBroken(ctx, ids[i], input[i].Type, input[i].Payload); ok {
			input[i].Payload, input[i].KeepBroken = stored, true
		}
	}
	// Legacy blocks that did not convert, and why. An import converts what it can and keeps the rest;
	// the editor only carries a stored broken one over, and must keep its conversion_failed reason
	// rather than the bare "unknown type" a plain validation would give (D105).
	failed := map[int][]httpx.Issue{}
	importing := importing(ctx)
	for i := range input {
		if !importing && !input[i].KeepBroken {
			continue
		}
		typ, payload, why, changed, err := reg.UpgradeSection(input[i].Type, input[i].Payload)
		if err != nil {
			return nil, nil, err
		}
		switch {
		case changed && importing:
			input[i].Type, input[i].Payload = typ, payload
		case !changed && len(why) > 0 && why[0].Code == "conversion_failed":
			failed[i] = why
		}
		input[i].KeepBroken = true
	}
	clean, found, err := reg.ValidateSections(input, "sections")
	if err != nil {
		return nil, nil, err
	}
	issues = append(issues, found...)
	for i, why := range failed {
		if clean != nil {
			clean[i].Issues = why
		}
	}

	idIssues, err := checkIDs(ctx, q, repo, doc, ids)
	if err != nil {
		return nil, nil, err
	}
	issues = append(issues, idIssues...)
	if clean != nil {
		mediaIssues, err := checkMedia(ctx, q, clean)
		if err != nil {
			return nil, nil, err
		}
		issues = append(issues, mediaIssues...)
	}
	if len(issues) > 0 {
		return nil, issues, nil
	}
	rows := make([]documents.SectionRow, len(clean))
	for i, c := range clean {
		id := ids[i]
		if id == "" {
			id = uuid.NewString()
		}
		rows[i] = documents.SectionRow{UUID: id, Type: c.Type, Heading: c.Heading, HeadingLevel: c.HeadingLevel, Payload: c.Payload, Sources: c.Sources, Issues: c.Issues}
	}
	return rows, nil, nil
}

// checkIDs: an id appears once, and is not a section live in another document of the type.
func checkIDs(ctx context.Context, q *store.Queries, repo Repo, doc Doc, ids []string) ([]httpx.Issue, error) {
	var named []string
	for _, id := range ids {
		if id != "" {
			named = append(named, id)
		}
	}
	if len(named) == 0 {
		return nil, nil
	}
	foreign, err := repo.ForeignSections(ctx, q, doc.ID, named)
	if err != nil {
		return nil, err
	}
	var issues []httpx.Issue
	seen := map[string]bool{}
	for i, id := range ids {
		switch {
		case id == "":
		case seen[id]:
			issues = append(issues, httpx.Issue{Path: fmt.Sprintf("sections.%d.id", i), Code: "duplicate_id", Message: "Each section id can appear only once."})
		case foreign[id]:
			issues = append(issues, httpx.Issue{Path: fmt.Sprintf("sections.%d.id", i), Code: "foreign_section",
				Message: "This section belongs to another " + repo.Name() + "."})
		}
		if id != "" {
			seen[id] = true
		}
	}
	return issues, nil
}

// checkMedia: every image a media block names must be an uploaded media.
func checkMedia(ctx context.Context, q *store.Queries, clean []blocks.Clean) ([]httpx.Issue, error) {
	wanted := map[int]string{}
	var all []string
	for i, c := range clean {
		if c.Type != "media" || c.Issues != nil { // a broken block is kept as it was, missing image and all

			continue
		}
		if p, ok := c.Payload.(map[string]any); ok {
			if id, ok := p["media"].(string); ok {
				wanted[i] = id
				all = append(all, id)
			}
		}
	}
	if len(all) == 0 {
		return nil, nil
	}
	rows, err := q.MediaByUUIDs(ctx, all)
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	for _, r := range rows {
		have[r.Uuid] = true
	}
	for id := range pendingMedia(ctx) {
		have[id] = true
	}
	var issues []httpx.Issue
	for i := range clean {
		if id, ok := wanted[i]; ok && !have[id] {
			issues = append(issues, httpx.Issue{Path: fmt.Sprintf("sections.%d.payload.media", i), Code: "missing_media", Message: "This image does not exist. Upload it again."})
		}
	}
	return issues, nil
}
