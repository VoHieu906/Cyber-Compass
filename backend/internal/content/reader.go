package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"cybercompass/internal/content/store"
)

// LearnerMap is the course map for the public course page, or nil when the course has none. Only
// lessons a learner may see (published) are named: every node, edge, placement and sub-node link
// naming anything else is dropped here, on the server (F3, D57).
func (s *Service) LearnerMap(ctx context.Context, courseID uint64) (map[string]any, error) {
	q := store.New(s.db)
	row, err := q.CourseGraph(ctx, courseID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var graph map[string]any
	if err := json.Unmarshal(row.Graph, &graph); err != nil || graph == nil {
		return nil, nil //nolint:nilerr // a stored map that is not an object is no map (check-graphs reports it)
	}
	lessons, err := q.PublishedLessonsOfCourse(ctx, courseID)
	if err != nil {
		return nil, err
	}
	archRows, err := q.ArchitecturesOfCourse(ctx, courseID)
	if err != nil {
		return nil, err
	}
	archs := map[string]map[string]any{}
	for _, a := range archRows {
		var m map[string]any
		if json.Unmarshal(a.Architecture, &m) == nil && m != nil {
			archs[a.Slug] = m
		}
	}
	visible := map[string]bool{}
	for _, l := range lessons {
		visible[l.Slug] = true
	}
	var placement map[string]any
	if graph["layout"] == "manual" {
		placement, _ = graph["placement"].(map[string]any)
	}
	lanes := graph["lanes"]
	if lanes == nil {
		lanes = []any{}
	}
	out := make([]any, 0, len(lessons))
	for _, l := range lessons {
		arch := archs[l.Slug]
		nodes := []any{}
		for _, n := range asList(arch["nodes"]) {
			node, _ := n.(map[string]any)
			if node == nil {
				continue
			}
			if target, ok := node["lesson"].(string); ok && (target == l.Slug || !visible[target]) {
				cp := make(map[string]any, len(node))
				for k, v := range node {
					if k != "lesson" {
						cp[k] = v
					}
				}
				node = cp
			}
			nodes = append(nodes, node)
		}
		edges := asList(arch["edges"])
		if edges == nil {
			edges = []any{}
		}
		out = append(out, map[string]any{
			"slug": l.Slug, "title": l.Title,
			"placement": placement[l.Slug], // nil when there is none
			"problem":   arch["problem"], "shape": arch["shape"], "rows": arch["rows"], "cols": arch["cols"],
			"nodes": nodes, "edges": edges,
		})
	}
	edges := []any{}
	for _, e := range asList(graph["edges"]) {
		m, _ := e.(map[string]any)
		from, _ := m["from"].(string)
		to, _ := m["to"].(string)
		if visible[from] && visible[to] {
			edges = append(edges, e)
		}
	}
	return map[string]any{
		"problem": graph["problem"], "layout": graph["layout"], "lanes": lanes,
		"lessons": out, "edges": edges,
	}, nil
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

// PostSections is a post's sections in the shape readers get (the lesson reader will share it):
// `id` is the section's stable UUID, `media` blocks gain url, alt, width and height (url null for
// a missing image, so the reader shows nothing rather than a broken one), and with 3D scripts
// switched off the code of a `script-3d` block never leaves the server.
func (s *Service) PostSections(ctx context.Context, postID uint64) ([]map[string]any, error) {
	q := store.New(s.db)
	rows, err := q.PostSectionsForReader(ctx, postID)
	if err != nil {
		return nil, err
	}
	sections := make([]readerRow, len(rows))
	for i, r := range rows {
		sections[i] = readerRow(r)
	}
	return s.forReaders(ctx, q, sections)
}

// LessonSections is a lesson's sections in the same shape as PostSections.
func (s *Service) LessonSections(ctx context.Context, lessonID uint64) ([]map[string]any, error) {
	q := store.New(s.db)
	rows, err := q.LessonSectionsForReader(ctx, lessonID)
	if err != nil {
		return nil, err
	}
	sections := make([]readerRow, len(rows))
	for i, r := range rows {
		sections[i] = readerRow(r)
	}
	return s.forReaders(ctx, q, sections)
}

type readerRow store.PostSectionsForReaderRow

func (s *Service) forReaders(ctx context.Context, q *store.Queries, rows []readerRow) ([]map[string]any, error) {
	var ids []string
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		broken := len(r.Issues) > 0 && string(r.Issues) != "null"
		var payload map[string]any
		if broken || json.Unmarshal(r.Payload, &payload) != nil || payload == nil {
			payload = map[string]any{} // a broken payload follows no schema: readers get none (D105)
		}
		var sources any
		if len(r.Sources) > 0 {
			_ = json.Unmarshal(r.Sources, &sources)
		}
		var heading any
		if r.Heading.Valid {
			heading = r.Heading.String
		}
		if r.Type == "script-3d" && !broken && !s.blocks.ScriptedThreeD() {
			delete(payload, "code")
			payload["disabled"] = true
		}
		if r.Type == "media" && !broken {
			if id, ok := payload["media"].(string); ok && id != "" {
				ids = append(ids, id)
			}
		}
		sec := map[string]any{"id": r.Uuid, "type": r.Type, "heading": heading, "heading_level": int(r.HeadingLevel), "payload": payload, "sources": sources}
		if broken {
			sec["broken"] = true // the reader shows a placeholder; the issues themselves are admin detail (D105)
		}
		out = append(out, sec)
	}
	if len(ids) == 0 {
		return out, nil
	}
	media, err := q.MediaForReader(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := map[string]store.MediaForReaderRow{}
	for _, m := range media {
		byID[m.Uuid] = m
	}
	for _, sec := range out {
		if sec["type"] != "media" || sec["broken"] == true {
			continue
		}
		payload := sec["payload"].(map[string]any)
		id, _ := payload["media"].(string)
		if m, ok := byID[id]; ok {
			payload["url"], payload["alt"], payload["width"], payload["height"] = s.disk.URL(m.Path), m.Alt, m.Width, m.Height
		} else {
			payload["url"], payload["alt"], payload["width"], payload["height"] = nil, "", nil, nil
		}
	}
	return out, nil
}
