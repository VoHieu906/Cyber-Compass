// Package content is the content platform: block types, block documents (lessons and posts),
// course maps, media and the curriculum import and export. It owns the curriculum tables (domains,
// skills, courses, chapters, lessons, sections, topics, careers, posts, maps, media); catalog,
// careers, roadmap and blog read them.
package content

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"

	"cybercompass/internal/content/authoring"
	"cybercompass/internal/content/blocks"
	"cybercompass/internal/content/coursemap"
	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/importer"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/storage"
)

// Service is the content module's entry point.
type Service struct {
	db       *sql.DB
	blocks   *blocks.Registry
	importer *importer.Importer
	maps     *coursemap.Validator
	disk     storage.Disk
}

// New builds the service. scriptedThreeD is CONTENT_SCRIPTED_3D; disk is where imported images go.
func New(db *sql.DB, scriptedThreeD bool, disk storage.Disk) *Service {
	reg := blocks.New(scriptedThreeD)
	return &Service{db: db, blocks: reg, importer: importer.New(db, reg, disk), maps: coursemap.NewValidator(reg.Schemas()), disk: disk}
}

// Blocks is the block registry (shared validation for every caller that stores sections).
func (s *Service) Blocks() *blocks.Registry { return s.blocks }

// Import loads the curriculum from a content tree (see importer.Importer.Import).
func (s *Service) Import(ctx context.Context, fsys fs.FS, force bool) (*importer.Report, error) {
	return s.importer.Import(ctx, fsys, force)
}

// Outlines are the headings of the lessons in a content tree that use heading levels (D113).
func (s *Service) Outlines(fsys fs.FS) ([]importer.Outline, error) { return s.importer.Outlines(fsys) }

// LessonSectionUUID is the stable UUID of a lesson's section with the given key (D20).
func LessonSectionUUID(lessonSlug, key string) string {
	return documents.LessonSectionUUID(lessonSlug, key)
}

// GraphCheck is the result of content:check-graphs.
type GraphCheck struct {
	Errors   []string
	Warnings []string
}

// CheckMedia lists media rows whose file is missing from the uploads disk and files with no row.
// It changes nothing.
func (s *Service) CheckMedia(ctx context.Context) (*importer.MediaCheck, error) {
	return importer.CheckMedia(ctx, s.db, s.disk)
}

// HashMedia fills the content hash of the media rows that have none (see importer.HashMedia).
func (s *Service) HashMedia(ctx context.Context) (*importer.MediaHashes, error) {
	return importer.HashMedia(ctx, s.db, s.disk)
}

// CheckGraphs validates every stored lesson architecture and course map and lists the map issues
// of each course as warnings. (Rewriting stored maps at a newer format version returns with the first format change:
// version 1 is the only one.)
func (s *Service) CheckGraphs(ctx context.Context) (*GraphCheck, error) {
	q := store.New(s.db)
	out := &GraphCheck{}
	archs, err := q.AllArchitectures(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range archs {
		value, err := decodeJSON(a.Architecture)
		if err != nil {
			return nil, err
		}
		uuids, err := q.LessonSectionUUIDsOf(ctx, a.LessonID)
		if err != nil {
			return nil, err
		}
		_, issues, err := s.maps.Architecture(value, uuids, "lessons."+a.Slug+".architecture")
		if err != nil {
			return nil, err
		}
		for _, i := range issues {
			out.Errors = append(out.Errors, i.Path+": "+i.Message)
		}
	}
	graphs, err := q.AllCourseGraphs(ctx)
	if err != nil {
		return nil, err
	}
	for _, g := range graphs {
		value, err := decodeJSON(g.Graph)
		if err != nil {
			return nil, err
		}
		graph, issues, err := s.maps.CourseGraph(value, nil, "courses."+g.Slug+".graph")
		if err != nil {
			return nil, err
		}
		for _, i := range issues {
			out.Errors = append(out.Errors, i.Path+": "+i.Message)
		}
		if len(issues) > 0 {
			continue
		}
		live, err := q.PublishedLessonSlugsOfCourse(ctx, g.CourseID)
		if err != nil {
			return nil, err
		}
		rows, err := q.ArchitecturesOfCourse(ctx, g.CourseID)
		if err != nil {
			return nil, err
		}
		architectures := map[string]map[string]any{}
		for _, r := range rows {
			v, err := decodeJSON(r.Architecture)
			if err != nil {
				return nil, err
			}
			m, _ := v.(map[string]any)
			architectures[r.Slug] = m
		}
		for _, i := range coursemap.FindIssues(graph, live, architectures) {
			line := fmt.Sprintf("%s: %s %s", g.Slug, i.Type, i.Lesson)
			if i.Detail != "" {
				line += " (" + i.Detail + ")"
			}
			out.Warnings = append(out.Warnings, line)
		}
		suggestions, err := authoring.CourseSuggestions(ctx, s.db, g.CourseID, graph)
		if err != nil {
			return nil, err
		}
		for _, sg := range suggestions {
			out.Warnings = append(out.Warnings, fmt.Sprintf("%s: suggest %s", g.Slug, sg["key"]))
		}
	}
	return out, nil
}
