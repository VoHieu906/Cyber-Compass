package authoring

import (
	"context"
	"database/sql"
	"reflect"

	"github.com/google/uuid"

	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/importer"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/imaging"
)

// Upload limits of a media image (ARCHITECTURE §6.7, "Media").
const (
	MediaMaxBytes = 5 << 20
	mediaMinSide  = 64
	mediaMaxSide  = 6000
	altMin        = 3
	altMax        = 250
)

type pendingMediaKey struct{}

type storedBrokenKey struct{}

// WithStored tells validation which broken sections the document already holds (D105): the working
// copy on save and publish, the revision on restore. A section sent back unchanged (same id, type and
// payload) stays broken instead of refusing the save; a changed one must be valid. The client cannot
// mark a section broken itself.
func WithStored(ctx context.Context, snap Snapshot) context.Context {
	broken := map[string]map[string]any{}
	list, _ := snap["sections"].([]any)
	for _, s := range list {
		if m, ok := s.(map[string]any); ok && m["issues"] != nil {
			if id, ok := m["uuid"].(string); ok {
				broken[id] = m
			}
		}
	}
	return context.WithValue(ctx, storedBrokenKey{}, broken)
}

// keptBroken finds the stored broken section a sent one is identical to, and returns the stored payload
// to keep: the editor holds a payload that is not an object as `{}` (editorSections), so that is
// compared the same way and the original, not the editor's `{}`, is what is stored again.
func keptBroken(ctx context.Context, id, typ string, payload any) (any, bool) {
	m, _ := ctx.Value(storedBrokenKey{}).(map[string]map[string]any)
	s, ok := m[id]
	if !ok || s["type"] != typ {
		return nil, false
	}
	seen := s["payload"]
	if _, isMap := seen.(map[string]any); !isMap {
		seen = map[string]any{}
	}
	if !reflect.DeepEqual(seen, payload) {
		return nil, false
	}
	return s["payload"], true
}

// WithImport marks a context in which every section may be kept broken (D105): package import. A
// legacy block that converts is stored converted; any block whose type or payload fails is stored
// exactly as sent, with its issues. Headings, sources and ids still refuse.
func WithImport(ctx context.Context) context.Context {
	return context.WithValue(ctx, importKey{}, true)
}

func importing(ctx context.Context) bool {
	on, _ := ctx.Value(importKey{}).(bool)
	return on
}

type importKey struct{}

// WithPendingMedia tells validation that these media ids will exist when the work in ctx is
// written: a package's image files are stored by the import, after the planner has checked the
// sections that name them.
func WithPendingMedia(ctx context.Context, ids map[string]bool) context.Context {
	return context.WithValue(ctx, pendingMediaKey{}, ids)
}

func pendingMedia(ctx context.Context) map[string]bool {
	m, _ := ctx.Value(pendingMediaKey{}).(map[string]bool)
	return m
}

func mediaView(s *Service, r store.MediaByIDRow) Obj {
	return Obj{
		"id": r.Uuid, "url": s.disk.URL(r.Path), "alt": r.Alt, "width": r.Width, "height": r.Height,
		"size_bytes": r.SizeBytes, "created_at": iso(r.CreatedAt.Time),
	}
}

// ListMedia is one page of uploaded images, newest first (24 a page).
func (s *Service) ListMedia(ctx context.Context, page int) ([]Obj, PageInfo, error) {
	const per = 24
	page = max(page, 1)
	q := store.New(s.db)
	rows, err := q.ListMedia(ctx, store.ListMediaParams{Limit: per, Offset: int32((page - 1) * per)}) //nolint:gosec // a page number
	if err != nil {
		return nil, PageInfo{}, err
	}
	total, err := q.CountMedia(ctx)
	if err != nil {
		return nil, PageInfo{}, err
	}
	out := make([]Obj, len(rows))
	for i, r := range rows {
		out[i] = mediaView(s, store.MediaByIDRow(r))
	}
	return out, PageInfo{Page: page, PerPage: per, Total: int(total), LastPage: max(1, (int(total)+per-1)/per)}, nil
}

// CheckImage applies the media rules to an image and its alt text (ARCHITECTURE §6.7 "Media"): at
// most 5 MB, JPEG, PNG or WebP, 64 to 6000 px a side, alt text of 3 to 250 characters. It returns
// the WebP (at most 1600 px wide) and every problem together, at imagePath and altPath; the
// upload, a package's image files and the YAML importer's refusals say the same thing.
func CheckImage(data []byte, alt, imagePath, altPath string) (imaging.WebP, string, []httpx.Issue) {
	var issues []httpx.Issue
	alt = trimmedAlt(alt, altPath, &issues)
	var webp imaging.WebP
	at := func(code, lead string, params map[string]any) {
		is := issueAt(imagePath, code, lead, params)
		issues = append(issues, is)
	}
	switch {
	case data == nil:
		issues = append(issues, requiredIssue(imagePath))
	case len(data) > MediaMaxBytes:
		at("max_size", "The image is too large.", map[string]any{"max_kb": MediaMaxBytes >> 10})
	default:
		format, w, h, err := imaging.Inspect(data)
		switch {
		case err != nil || (format != "jpeg" && format != "png" && format != "webp"):
			at("image", "Use a JPEG, PNG or WebP image.", map[string]any{"types": "jpg, png, webp"})
		case w < mediaMinSide || h < mediaMinSide || w > mediaMaxSide || h > mediaMaxSide:
			at("image_dimensions", "Use a JPEG, PNG or WebP image.", map[string]any{"min": mediaMinSide, "max": mediaMaxSide})
		default:
			if webp, err = imaging.ToWebP(data, importer.MaxMediaWidth, importer.WebPQuality); err != nil {
				at("image", "Use a JPEG, PNG or WebP image.", map[string]any{"types": "jpg, png, webp"})
			}
		}
	}
	return webp, alt, issues
}

// UploadMedia stores an image: only the pixels survive (decoded and re-encoded as WebP, at most
// 1600 px wide) under a random name. data is nil when no file came with the request. Every
// problem is reported together, keyed `image` and `alt`.
func (s *Service) UploadMedia(ctx context.Context, actor uint64, data []byte, alt string) (Obj, error) {
	webp, alt, issues := CheckImage(data, alt, "image", "alt")
	if len(issues) > 0 {
		return nil, httpx.Validation(issues...)
	}
	id := uuid.NewString()
	name := "lesson-media/" + id + ".webp"
	if err := s.disk.Put(ctx, name, webp.Bytes, "image/webp"); err != nil {
		return nil, err
	}
	var last uint64
	err := InTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) error {
		n, err := q.InsertUploadedMedia(ctx, store.InsertUploadedMediaParams{
			Uuid: id, Path: name, Alt: alt, Width: uint16(webp.Width), Height: uint16(webp.Height), //nolint:gosec // at most 1600 by 6000
			SizeBytes: uint32(len(webp.Bytes)), ContentSha256: documents.ContentHash(webp.Bytes), UploadedBy: sql.NullInt64{Int64: int64(actor), Valid: true}, //nolint:gosec // under 5 MB; an auto-increment id
		})
		if err != nil {
			return err
		}
		last = uint64(n) //nolint:gosec // an auto-increment id
		return record(ctx, s.audit, tx, actor, "media.uploaded", "media", last, Obj{"alt": alt})
	})
	if err != nil {
		_ = s.disk.Delete(context.WithoutCancel(ctx), name) // do not leave an orphan
		return nil, err
	}
	row, err := store.New(s.db).MediaByID(ctx, last)
	if err != nil {
		return nil, err
	}
	return mediaView(s, row), nil
}

// CheckAlt applies the alt text rule alone, for an image that is already stored.
func CheckAlt(alt, path string) (string, []httpx.Issue) {
	var issues []httpx.Issue
	alt = trimmedAlt(alt, path, &issues)
	return alt, issues
}

// trimmedAlt checks the alt text (3 to 250 characters after trimming) and returns it trimmed.
func trimmedAlt(alt, path string, issues *[]httpx.Issue) string {
	s, found := text(alt, path, altMax, true)
	if len(found) == 0 && len([]rune(s)) < altMin {
		found = []httpx.Issue{issueAt(path, "min_length", "Describe the image in at least 3 characters.", map[string]any{"min": altMin})}
	}
	*issues = append(*issues, found...)
	return s
}
