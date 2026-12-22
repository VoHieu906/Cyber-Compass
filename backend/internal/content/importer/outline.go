package importer

import (
	"io/fs"

	"cybercompass/internal/content/documents"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/yamlx"
)

// Outline is the headings of one lesson in the content files, in order, with the UUIDs an import gives
// their sections.
type Outline struct {
	Slug     string
	Headings []OutlineHeading
}

// OutlineHeading is one heading (a section with a heading that is not a callout, D113).
type OutlineHeading struct {
	UUID, Text string
	Level      int
}

// Outlines reads the lessons of a content tree that have a heading above level 1. It touches no database.
func (im *Importer) Outlines(fsys fs.FS) ([]Outline, error) {
	c, err := read(fsys, im.blocks.Schemas())
	if err != nil {
		return nil, err
	}
	media := &fileMedia{fsys: fsys, pending: map[string]pendingMedia{}}
	uuids := map[string]string{}
	var out []Outline
	var problems yamlx.Problems
	for ci, course := range c.courses {
		var issues []httpx.Issue
		for chi, ch := range course.Chapters {
			for li, l := range ch.Lessons {
				sections, err := prepareSections(im.blocks, media, l.Slug, l.Sections, at("chapters.%d.lessons.%d.sections", chi, li), documents.LessonSectionUUID, uuids, &issues)
				if err != nil {
					return nil, err
				}
				o, deep := Outline{Slug: l.Slug}, false
				for _, s := range sections {
					if s.Heading == nil || s.Type == "callout" {
						continue
					}
					level := documents.LevelOf(s.HeadingLevel)
					deep = deep || level > 1
					o.Headings = append(o.Headings, OutlineHeading{UUID: s.UUID, Text: *s.Heading, Level: level})
				}
				if deep {
					out = append(out, o)
				}
			}
		}
		problems = append(problems, c.courseFiles[ci].Locate(issues)...)
	}
	if len(problems) > 0 {
		return nil, problems
	}
	return out, nil
}
