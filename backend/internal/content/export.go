package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/goccy/go-yaml"

	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/yamlx"
)

// Export is a content file written from the database.
type Export struct {
	Path          string // relative to the content directory, e.g. courses/networking-fundamentals.yaml
	YAML          []byte
	Lessons       int
	SkippedDrafts []string // lessons with an unpublished draft: the published version is written
	EmptyChapters []string
}

// ErrNotFound is returned for an unknown course or post slug.
var ErrNotFound = errors.New("not found")

// ExportCourse writes a course's published state as its content file (CONTENT_AUTHORING_GUIDE §4c:
// run it on purpose and review the diff; hand-curated files keep their own layout).
func (s *Service) ExportCourse(ctx context.Context, slug string) (*Export, error) {
	q := store.New(s.db)
	c, err := q.CourseForExport(ctx, slug)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("course %s: %w", slug, ErrNotFound)
	} else if err != nil {
		return nil, err
	}
	out := &Export{Path: "courses/" + slug + ".yaml"}
	skills, err := q.CourseSkillSlugs(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	prereqs, err := q.CoursePrerequisiteSlugs(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	objectives, err := fromJSON(c.Objectives)
	if err != nil {
		return nil, err
	}
	chapterRows, err := q.ChaptersForExport(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	var chapters []any
	for _, ch := range chapterRows {
		lessons, err := q.PublishedLessonsOfChapter(ctx, ch.ID)
		if err != nil {
			return nil, err
		}
		if len(lessons) == 0 {
			out.EmptyChapters = append(out.EmptyChapters, ch.Title) // kept: chapters match by position
		}
		list := []any{}
		for _, l := range lessons {
			if l.HasDraft {
				out.SkippedDrafts = append(out.SkippedDrafts, l.Slug)
			}
			lesson, err := s.exportLesson(ctx, q, l)
			if err != nil {
				return nil, err
			}
			list = append(list, lesson)
			out.Lessons++
		}
		chapters = append(chapters, yaml.MapSlice{{Key: "title", Value: ch.Title}, {Key: "lessons", Value: list}})
	}
	data := yaml.MapSlice{
		{Key: "slug", Value: c.Slug}, {Key: "domain", Value: c.Domain}, {Key: "title", Value: c.Title},
		{Key: "summary", Value: c.Summary}, {Key: "description", Value: c.Description}, {Key: "difficulty", Value: int(c.Difficulty)},
		{Key: "published_at", Value: dateString(c.PublishedAt)}, {Key: "objectives", Value: objectives},
		{Key: "skills", Value: orEmpty(skills)}, {Key: "prerequisites", Value: orEmpty(prereqs)},
	}
	graph, err := q.CourseGraph(ctx, c.ID)
	if err == nil {
		g, err := fromJSON(graph.Graph)
		if err != nil {
			return nil, err
		}
		data = append(data, yaml.MapItem{Key: "graph", Value: g})
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	data = append(data, yaml.MapItem{Key: "chapters", Value: chapters})
	out.YAML, err = withHeader("course", 1, data, "content:export "+slug)
	return out, err
}

func (s *Service) exportLesson(ctx context.Context, q *store.Queries, l store.PublishedLessonsOfChapterRow) (yaml.MapSlice, error) {
	rows, err := q.LessonSectionsForExport(ctx, l.ID)
	if err != nil {
		return nil, err
	}
	sections, keyOf, err := s.exportSections(ctx, q, l.Slug, documents.LessonSectionUUID, sectionRows(rows))
	if err != nil {
		return nil, err
	}
	objectives, err := fromJSON(l.Objectives)
	if err != nil {
		return nil, err
	}
	takeaways, err := fromJSON(l.KeyTakeaways)
	if err != nil {
		return nil, err
	}
	resources, err := fromJSON(l.Resources)
	if err != nil {
		return nil, err
	}
	lesson := yaml.MapSlice{
		{Key: "slug", Value: l.Slug}, {Key: "title", Value: l.Title}, {Key: "minutes", Value: int(l.EstimatedMinutes)},
		{Key: "summary", Value: l.Summary}, {Key: "objectives", Value: objectives}, {Key: "takeaways", Value: takeaways},
		{Key: "resources", Value: resources},
	}
	arch, err := q.ArchitectureOfLesson(ctx, l.ID)
	if err == nil {
		a, err := fromJSON(arch)
		if err != nil {
			return nil, err
		}
		// Sub-nodes name sections by key where the UUID is the derived one, as authors write them.
		if m, ok := a.(yaml.MapSlice); ok {
			for _, item := range m {
				if item.Key != "nodes" {
					continue
				}
				for _, n := range item.Value.([]any) {
					node, _ := n.(yaml.MapSlice)
					for i := range node {
						if node[i].Key == "section" {
							if key, ok := keyOf[fmt.Sprint(node[i].Value)]; ok {
								node[i].Value = key
							}
						}
					}
				}
			}
		}
		lesson = append(lesson, yaml.MapItem{Key: "architecture", Value: a})
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	return append(lesson, yaml.MapItem{Key: "sections", Value: sections}), nil
}

type sectionRow struct {
	UUID, Type       string
	Heading          sql.NullString
	HeadingLevel     uint8
	Payload, Sources json.RawMessage
	Broken           bool // kept broken (D105): a content file cannot hold it
}

func sectionRows(rows []store.LessonSectionsForExportRow) []sectionRow {
	out := make([]sectionRow, len(rows))
	for i, r := range rows {
		out[i] = sectionRow{r.Uuid, r.Type, r.Heading, r.HeadingLevel, r.Payload, r.Sources, r.Broken}
	}
	return out
}

// exportSections writes sections in the file format: `uuid` only when it is not the one derived
// from the section's key, and images named by their content file when they came from one. It also
// returns, for each derived UUID, the section key (for architecture references).
func (s *Service) exportSections(ctx context.Context, q *store.Queries, slug string, uuidFor func(string, string) string, rows []sectionRow) ([]any, map[string]string, error) {
	var broken []string
	for i, r := range rows {
		if r.Broken {
			broken = append(broken, fmt.Sprintf("%d (%s)", i+1, r.Type))
		}
	}
	if len(broken) > 0 { // content:import is strict, so the file would not import back (D105)
		return nil, nil, fmt.Errorf("%s has broken blocks at %s: fix them in the admin first, or export a content package, which keeps them", slug, strings.Join(broken, ", "))
	}
	inputs := make([]documents.KeyInput, len(rows))
	for i, r := range rows {
		var h *string
		if r.Heading.Valid {
			h = &r.Heading.String
		}
		inputs[i] = documents.KeyInput{Type: r.Type, Heading: h}
	}
	keys := documents.SectionKeys(inputs)
	media, err := s.mediaSources(ctx, q, rows)
	if err != nil {
		return nil, nil, err
	}
	keyOf := map[string]string{}
	out := make([]any, len(rows))
	for i, r := range rows {
		payload, err := fromJSON(r.Payload)
		if err != nil {
			return nil, nil, err
		}
		if r.Type == "media" {
			if m, ok := payload.(yaml.MapSlice); ok {
				for j := range m {
					if m[j].Key == "media" {
						if ref, ok := media[fmt.Sprint(m[j].Value)]; ok {
							m[j].Value = ref
						}
					}
				}
			}
		}
		var heading any
		if r.Heading.Valid {
			heading = r.Heading.String
		}
		section := yaml.MapSlice{{Key: "type", Value: r.Type}, {Key: "heading", Value: heading}}
		if level := documents.Deeper(int(r.HeadingLevel)); level != nil {
			section = append(section, yaml.MapItem{Key: "heading_level", Value: level}) // level 1 is left out (D113)
		}
		if r.UUID != uuidFor(slug, keys[i]) {
			section = append(section, yaml.MapItem{Key: "uuid", Value: r.UUID})
		} else {
			keyOf[r.UUID] = keys[i]
		}
		section = append(section, yaml.MapItem{Key: "payload", Value: payload})
		if len(r.Sources) > 0 && string(r.Sources) != "null" {
			sources, err := fromJSON(r.Sources)
			if err != nil {
				return nil, nil, err
			}
			section = append(section, yaml.MapItem{Key: "sources", Value: sources})
		}
		out[i] = section
	}
	return out, keyOf, nil
}

// mediaSources maps the media UUIDs of media blocks to their file references, for images that
// came from a content file (D56).
func (s *Service) mediaSources(ctx context.Context, q *store.Queries, rows []sectionRow, extra ...string) (map[string]yaml.MapSlice, error) {
	var ids []string
	for _, r := range rows {
		if r.Type != "media" {
			continue
		}
		var p struct {
			Media string `json:"media"`
		}
		if json.Unmarshal(r.Payload, &p) == nil && p.Media != "" {
			ids = append(ids, p.Media)
		}
	}
	for _, e := range extra {
		if e != "" {
			ids = append(ids, e)
		}
	}
	out := map[string]yaml.MapSlice{}
	if len(ids) == 0 {
		return out, nil
	}
	media, err := q.MediaByUUIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, m := range media {
		if m.Source.Valid {
			out[m.Uuid] = yaml.MapSlice{{Key: "file", Value: m.Source.String}, {Key: "alt", Value: m.Alt}}
		}
	}
	return out, nil
}

// ExportPost writes a post's published state as its content file.
func (s *Service) ExportPost(ctx context.Context, slug string) (*Export, error) {
	q := store.New(s.db)
	p, err := q.PostForExport(ctx, slug)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("post %s: %w", slug, ErrNotFound)
	} else if err != nil {
		return nil, err
	}
	rows, err := q.PostSectionsForExport(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	list := make([]sectionRow, len(rows))
	for i, r := range rows {
		list[i] = sectionRow{r.Uuid, r.Type, r.Heading, r.HeadingLevel, r.Payload, r.Sources, r.Broken}
	}
	sections, _, err := s.exportSections(ctx, q, p.Slug, documents.PostSectionUUID, list)
	if err != nil {
		return nil, err
	}
	tags, err := fromJSON(p.Tags)
	if err != nil {
		return nil, err
	}
	var cover any
	if p.Cover.Valid {
		cover = p.Cover.String
		refs, err := s.mediaSources(ctx, q, nil, p.Cover.String)
		if err != nil {
			return nil, err
		}
		if ref, ok := refs[p.Cover.String]; ok {
			cover = ref
		}
	}
	data := yaml.MapSlice{
		{Key: "slug", Value: p.Slug}, {Key: "title", Value: p.Title}, {Key: "summary", Value: p.Summary},
		{Key: "tags", Value: tags}, {Key: "published_at", Value: dateString(p.PublishedAt)}, {Key: "cover", Value: cover},
		{Key: "sections", Value: sections},
	}
	out := &Export{Path: "posts/" + slug + ".yaml"}
	if p.HasDraft {
		out.SkippedDrafts = []string{slug}
	}
	out.YAML, err = withHeader("post", 1, data, "content:export "+slug+" --post")
	return out, err
}

func withHeader(schema string, depth int, data yaml.MapSlice, command string) ([]byte, error) {
	body, err := yamlx.Marshal(data)
	if err != nil {
		return nil, err
	}
	prefix := ""
	for range depth + 1 {
		prefix += "../"
	}
	header := "# yaml-language-server: $schema=" + prefix + "contracts/content/" + schema + ".schema.json\n" +
		"# Exported from the database by `cybercompass " + command + "`. Edit freely: content:import reads it back.\n"
	return append([]byte(header), body...), nil
}

func fromJSON(raw json.RawMessage) (any, error) {
	if len(raw) == 0 {
		return []any{}, nil
	}
	return yamlx.FromJSON(raw)
}

func dateString(t sql.NullTime) any {
	if !t.Valid {
		return nil
	}
	return t.Time.UTC().Format("2006-01-02")
}

func orEmpty(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}
