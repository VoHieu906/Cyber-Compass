package packages

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"cybercompass/internal/content/authoring"
	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
)

// The export shapes keep their fields in the order a person (or a chatbot) reads them.
type exportEnvelope struct {
	Format        string         `json:"format"`
	FormatVersion int            `json:"format_version"`
	Kind          string         `json:"kind"`
	Generator     string         `json:"generator"`
	Target        map[string]any `json:"target"`
	Base          map[string]any `json:"base"`
	Document      any            `json:"document,omitempty"`
	Operations    []exportOp     `json:"operations,omitempty"`
	Course        *courseDetails `json:"course,omitempty"`
	Chapters      []chapterItem  `json:"chapters,omitempty"`
	Graph         any            `json:"graph,omitempty"`
	Documents     []courseItem   `json:"documents,omitempty"`
}

// courseDetails and chapterItem are the `course` and `chapters` fields of a course package.
type courseDetails struct {
	Title         string   `json:"title"`
	Summary       string   `json:"summary"`
	Description   string   `json:"description"`
	Domain        string   `json:"domain"`
	Difficulty    int      `json:"difficulty"`
	Objectives    []string `json:"objectives"`
	Skills        []string `json:"skills"`
	Prerequisites []string `json:"prerequisites"`
}

type chapterItem struct {
	Title string `json:"title"`
}

type courseItem struct {
	Chapter  string         `json:"chapter"`
	Document lessonDocument `json:"document"`
}

type labDocument struct {
	Slug             string `json:"slug"`
	Title            any    `json:"title"`
	Summary          any    `json:"summary"`
	Briefing         any    `json:"briefing"`
	Domain           any    `json:"domain"`
	Lesson           any    `json:"lesson"`
	Engine           any    `json:"engine"`
	Difficulty       any    `json:"difficulty"`
	EstimatedMinutes any    `json:"estimated_minutes"`
	Scenario         any    `json:"scenario"`
	Solutions        any    `json:"solutions"`
}

type exportOp struct {
	Op      string        `json:"op"`
	Key     string        `json:"key"`
	UUID    string        `json:"uuid"`
	Section exportSection `json:"section"`
}

type exportSection struct {
	Key     string `json:"key"`
	Type    any    `json:"type"`
	Heading any    `json:"heading"`
	// HeadingLevel is written only for levels 2 and 3 (D113), so older exports read the same.
	HeadingLevel any `json:"heading_level,omitempty"`
	Payload      any `json:"payload"`
	Sources      any `json:"sources,omitempty"`
}

type lessonDocument struct {
	Slug         string          `json:"slug"`
	Title        string          `json:"title"`
	Minutes      any             `json:"minutes"`
	Summary      string          `json:"summary"`
	Objectives   any             `json:"objectives"`
	Takeaways    any             `json:"takeaways"`
	Resources    any             `json:"resources"`
	Sections     []exportSection `json:"sections"`
	Architecture any             `json:"architecture,omitempty"`
}

type postDocument struct {
	Slug     string          `json:"slug"`
	Title    string          `json:"title"`
	Summary  string          `json:"summary"`
	Tags     any             `json:"tags"`
	Cover    any             `json:"cover"`
	Sections []exportSection `json:"sections"`
}

// Exported is a package ready to download.
type Exported struct {
	JSON     []byte
	Filename string
}

// built is an export, assembled.
type built struct {
	env         exportEnvelope
	filename    string
	count       any // "all" or the number of sections named
	fingerprint string
}

// Export writes a lesson (typ "lesson") or post (typ "post") working copy as a package; names, when
// given, are the keys or uuids of the only sections to export, as `replace` operations. It audits
// `<type>.package_exported` in the same transaction.
func (s *Service) Export(ctx context.Context, actor uint64, typ string, id uint64, names []string) (*Exported, error) {
	var out *Exported
	err := authoring.InTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) error {
		b, err := s.build(ctx, q, typ, id, names)
		if err != nil {
			return err
		}
		if out, err = encodeExport(b); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, authoring.Entry{Actor: actor, Action: typ + ".package_exported", SubjectType: typ, SubjectID: id,
			Changes: map[string]any{"sections": b.count, "fingerprint": b.fingerprint}})
	})
	return out, err
}

func encodeExport(b *built) (*Exported, error) {
	raw, err := encodeJSON(b.env)
	return &Exported{JSON: raw, Filename: b.filename}, err
}

func encodeJSON(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func (s *Service) build(ctx context.Context, q *store.Queries, typ string, id uint64, names []string) (*built, error) {
	wf := s.auth.Lessons()
	if typ == "post" {
		wf = s.auth.Posts()
	}
	doc, err := wf.Repo.Lock(ctx, q, id)
	if err != nil {
		return nil, err
	}
	cur, _, _, err := wf.Current(ctx, q, doc)
	if err != nil {
		return nil, err
	}
	sections, _ := cur["sections"].([]any)
	keys := sectionKeys(sections)
	exp := exportEnvelope{Format: Format, FormatVersion: FormatVersion, Generator: "CyberCompass export, " + time.Now().UTC().Format("2006-01-02"),
		Target: map[string]any{}, Base: map[string]any{typ + "_fingerprint": Fingerprint(sections)}}
	list := make([]exportSection, len(sections))
	for i, sec := range sections {
		m, _ := sec.(map[string]any)
		list[i] = exportSection{Key: keys[i], Type: m["type"], Heading: m["heading"], HeadingLevel: documents.Deeper(documents.LevelOf(m["heading_level"])), Payload: m["payload"], Sources: sourcesOrNil(m["sources"])}
	}
	slug, _ := cur["slug"].(string)
	filename := slug + ".ccpkg.json"
	if typ == "lesson" {
		ch, err := q.ChapterWithCourse(ctx, uint64(cur["chapter_id"].(float64))) //nolint:forcetypeassert // a stored snapshot
		if err != nil {
			return nil, err
		}
		exp.Target = map[string]any{"course": ch.CourseSlug, "chapter": ch.Title}
	}
	count := any("all")
	if names != nil {
		exp.Kind = typ + "-sections"
		if typ == "lesson" {
			exp.Target["lesson"] = slug
		} else {
			exp.Target["post"] = slug
		}
		for _, n := range names {
			i := indexOf(keys, sections, n)
			if i < 0 {
				return nil, httpx.Validation(documents.Mismatch("sections", "unknown_section", "No section has this key or uuid.", "keys or uuids of this "+typ+"'s sections: "+strings.Join(keys, ", "), documents.Describe(n), nil))
			}
			m, _ := sections[i].(map[string]any)
			exp.Operations = append(exp.Operations, exportOp{Op: "replace", Key: keys[i], UUID: stringOf(m["uuid"]), Section: list[i]})
		}
		count = len(names)
		filename = slug + ".sections.ccpkg.json"
	} else if typ == "lesson" {
		exp.Kind = "lesson"
		exp.Document = lessonDocument{Slug: slug, Title: stringOf(cur["title"]), Minutes: cur["estimated_minutes"], Summary: stringOf(cur["summary"]),
			Objectives: cur["objectives"], Takeaways: cur["key_takeaways"], Resources: cur["resources"], Sections: list,
			Architecture: architectureKeys(cur["architecture"], sections, keys)}
	} else {
		exp.Kind = "post"
		exp.Document = postDocument{Slug: slug, Title: stringOf(cur["title"]), Summary: stringOf(cur["summary"]), Tags: cur["tags"], Cover: cur["cover"], Sections: list}
	}
	return &built{env: exp, filename: filename, count: count, fingerprint: Fingerprint(sections)}, nil
}

// buildCourse is every lesson of a course that is not archived, in course order, as a `course` package.
func (s *Service) buildCourse(ctx context.Context, q *store.Queries, id uint64) (*built, string, error) {
	slug, err := q.CourseSlugByID(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", httpx.ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	chapters, err := q.OverviewChapters(ctx, id)
	if err != nil {
		return nil, "", err
	}
	lessons, err := q.OverviewLessons(ctx, id)
	if err != nil {
		return nil, "", err
	}
	exp := exportEnvelope{Format: Format, FormatVersion: FormatVersion, Kind: "course", Generator: "CyberCompass export, " + time.Now().UTC().Format("2006-01-02"),
		Target: map[string]any{"course": slug}, Base: map[string]any{}}
	meta, err := s.auth.CourseViewIn(ctx, q, id)
	if err != nil {
		return nil, "", err
	}
	exp.Course = &courseDetails{Title: stringOf(meta["title"]), Summary: stringOf(meta["summary"]), Description: stringOf(meta["description"]), Domain: stringOf(meta["domain"]),
		Difficulty: meta["difficulty"].(int), Objectives: meta["objectives"].([]string), Skills: meta["skills"].([]string), Prerequisites: meta["prerequisites"].([]string)} //nolint:forcetypeassert // CourseViewIn builds them
	for _, ch := range chapters {
		exp.Chapters = append(exp.Chapters, chapterItem{Title: ch.Title})
	}
	if g, err := q.CourseGraph(ctx, id); err == nil {
		var graph any
		if err := json.Unmarshal(g.Graph, &graph); err != nil {
			return nil, "", err
		}
		exp.Graph = graph
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, "", err
	}
	for _, ch := range chapters {
		for _, l := range lessons {
			if l.CourseChapterID != ch.ID {
				continue
			}
			one, err := s.build(ctx, q, "lesson", l.ID, nil)
			if err != nil {
				return nil, "", err
			}
			exp.Documents = append(exp.Documents, courseItem{Chapter: ch.Title, Document: one.env.Document.(lessonDocument)}) //nolint:forcetypeassert // build wrote a lessonDocument
		}
	}
	return &built{env: exp, filename: slug + ".ccpkg.json", count: len(exp.Documents)}, slug, nil
}

func sourcesOrNil(v any) any {
	if l, ok := v.([]any); ok && len(l) > 0 {
		return l
	}
	return nil
}

func sectionKeys(sections []any) []string {
	in := make([]documents.KeyInput, len(sections))
	for i, sec := range sections {
		m, _ := sec.(map[string]any)
		in[i].Type = stringOf(m["type"])
		if h, ok := m["heading"].(string); ok && h != "" {
			in[i].Heading = &h
		}
	}
	return documents.SectionKeys(in)
}

func indexOf(keys []string, sections []any, name string) int {
	for i, k := range keys {
		if k == name {
			return i
		}
	}
	for i, sec := range sections {
		if m, _ := sec.(map[string]any); strings.EqualFold(stringOf(m["uuid"]), name) {
			return i
		}
	}
	return -1
}

// architectureKeys writes an architecture with its nodes naming sections by key (nil when none).
func architectureKeys(arch any, sections []any, keys []string) any {
	if arch == nil {
		return nil
	}
	raw, err := json.Marshal(arch)
	if err != nil {
		return nil
	}
	var copyOf map[string]any
	if json.Unmarshal(raw, &copyOf) != nil {
		return nil
	}
	byUUID := map[string]string{}
	for i, sec := range sections {
		m, _ := sec.(map[string]any)
		byUUID[stringOf(m["uuid"])] = keys[i]
	}
	nodes, _ := copyOf["nodes"].([]any)
	for _, n := range nodes {
		node, _ := n.(map[string]any)
		if k, ok := byUUID[stringOf(node["section"])]; ok {
			node["section"] = k
		}
	}
	return copyOf
}
