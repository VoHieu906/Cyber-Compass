package packages

import (
	"archive/zip"
	"context"
	"database/sql"
	"errors"
	"io"
	"regexp"

	"cybercompass/internal/content/authoring"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
)

// ZipSummary is what an export bundle holds.
type ZipSummary struct {
	Kind      string `json:"kind"`
	Documents int    `json:"documents"`
	Images    int    `json:"images"`
}

type imageRef struct {
	File string `json:"file"`
	Alt  string `json:"alt"`
}

var uuidShape = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// ExportZip writes a lesson, post or course (typ "course") as a `.ccpkg.zip`: `manifest.json` plus
// every uploaded image its sections (or a post's cover) name under `media/<id>.webp`, the images
// written as `{file, alt}` so the bundle imports on another installation. names, for a lesson or
// post, are the only sections to export. It audits nothing: the request that queued the export did.
func (s *Service) ExportZip(ctx context.Context, w io.Writer, typ string, id uint64, names []string) (ZipSummary, string, error) {
	var sum ZipSummary
	var filename string
	err := authoring.InTx(ctx, s.db, func(q *store.Queries, _ *sql.Tx) error {
		var b *built
		var err error
		if typ == "course" {
			b, _, err = s.buildCourse(ctx, q, id)
		} else {
			b, err = s.build(ctx, q, typ, id, names)
		}
		if err != nil {
			return err
		}
		filename = zipName(b.filename)
		sum.Kind = b.env.Kind
		sum.Documents = 1
		if typ == "course" {
			sum.Documents = len(b.env.Documents)
		}
		holders := b.holders()
		ids := map[string]bool{}
		for _, h := range holders {
			collectUUIDs(*h, ids)
		}
		post, isPost := b.env.Document.(postDocument)
		if isPost {
			collectUUIDs(post.Cover, ids)
		}
		list := make([]string, 0, len(ids))
		for id := range ids {
			list = append(list, id)
		}
		var rows []store.PackageMediaRow
		if len(list) > 0 {
			if rows, err = q.PackageMedia(ctx, list); err != nil {
				return err
			}
		}
		zw := zip.NewWriter(w)
		refs := map[string]imageRef{}
		for _, r := range rows {
			data, err := s.disk.Get(ctx, r.Path)
			if err != nil {
				continue // a missing file stays a plain id: the import then says it does not exist
			}
			name := "media/" + r.Uuid + ".webp"
			f, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
			if err != nil {
				return err
			}
			if _, err := f.Write(data); err != nil {
				return err
			}
			refs[r.Uuid] = imageRef{File: name, Alt: r.Alt}
			sum.Images++
		}
		for _, h := range holders {
			*h = swapImages(*h, refs)
		}
		if isPost {
			post.Cover = swapImages(post.Cover, refs)
			b.env.Document = post
		}
		raw, err := encodeJSON(b.env)
		if err != nil {
			return err
		}
		f, err := zw.Create("manifest.json")
		if err != nil {
			return err
		}
		if _, err := f.Write(raw); err != nil {
			return err
		}
		return zw.Close()
	})
	return sum, filename, err
}

func zipName(jsonName string) string { return jsonName[:len(jsonName)-len(".json")] + ".zip" }

// holders are the places in an export where an image id can be: every section payload and a post's cover.
func (b *built) holders() []*any {
	var out []*any
	add := func(sections []exportSection) {
		for i := range sections {
			out = append(out, &sections[i].Payload)
		}
	}
	switch d := b.env.Document.(type) {
	case lessonDocument:
		add(d.Sections)
	case postDocument:
		add(d.Sections)
	}
	for i := range b.env.Operations {
		out = append(out, &b.env.Operations[i].Section.Payload)
	}
	for i := range b.env.Documents {
		add(b.env.Documents[i].Document.Sections)
	}
	return out
}

func collectUUIDs(v any, into map[string]bool) {
	switch x := v.(type) {
	case string:
		if uuidShape.MatchString(x) {
			into[x] = true
		}
	case []any:
		for _, c := range x {
			collectUUIDs(c, into)
		}
	case map[string]any:
		for _, c := range x {
			collectUUIDs(c, into)
		}
	}
}

func swapImages(v any, refs map[string]imageRef) any {
	switch x := v.(type) {
	case string:
		if r, ok := refs[x]; ok {
			return r
		}
	case []any:
		out := make([]any, len(x))
		for i, c := range x {
			out[i] = swapImages(c, refs)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, c := range x {
			out[k] = swapImages(c, refs)
		}
		return out
	}
	return v
}

// PreflightExport checks that a zip export can be built (the document exists and every named
// section is in it) and names the file; nothing is built or written.
func (s *Service) PreflightExport(ctx context.Context, typ string, id uint64, names []string) (filename string, err error) {
	err = authoring.InTx(ctx, s.db, func(q *store.Queries, _ *sql.Tx) error {
		if typ == "course" {
			slug, err := q.CourseSlugByID(ctx, id)
			if errors.Is(err, sql.ErrNoRows) {
				return httpx.ErrNotFound
			}
			filename = slug + ".ccpkg.zip"
			return err
		}
		b, err := s.build(ctx, q, typ, id, names)
		if err == nil {
			filename = zipName(b.filename)
		}
		return err
	})
	return filename, err
}

// UnreadableReport is the report of a file that is not a package at all (a zip that cannot be opened).
func UnreadableReport(issues []httpx.Issue) *Report {
	r := &Report{}
	r.add(issues...)
	r.finish()
	return r
}

// ExportCourseZip is ExportZip of a course for the command line (the admin's export audits in the
// request that queues it): it audits `course.package_exported` itself.
func (s *Service) ExportCourseZip(ctx context.Context, actor uint64, w io.Writer, id uint64) (ZipSummary, string, error) {
	sum, name, err := s.ExportZip(ctx, w, "course", id, nil)
	if err != nil {
		return sum, name, err
	}
	return sum, name, authoring.InTx(ctx, s.db, func(_ *store.Queries, tx *sql.Tx) error {
		return s.audit.Record(ctx, tx, authoring.Entry{Actor: actor, Action: "course.package_exported", SubjectType: "course", SubjectID: id, Changes: map[string]any{"format": "zip", "lessons": sum.Documents}})
	})
}
