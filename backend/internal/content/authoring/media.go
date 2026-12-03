package authoring

import (
	"context"
	"database/sql"

	"github.com/google/uuid"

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

// UploadMedia stores an image: only the pixels survive (decoded and re-encoded as WebP, at most
// 1600 px wide) under a random name. data is nil when no file came with the request. Every
// problem is reported together, keyed `image` and `alt`.
func (s *Service) UploadMedia(ctx context.Context, actor uint64, data []byte, alt string) (Obj, error) {
	var issues []httpx.Issue
	alt = trimmedAlt(alt, &issues)
	var webp imaging.WebP
	switch {
	case data == nil:
		issues = append(issues, requiredIssue("image"))
	case len(data) > MediaMaxBytes:
		issues = append(issues, issueAt("image", "max_size", "The image is too large.", map[string]any{"max_kb": MediaMaxBytes >> 10}))
	default:
		format, w, h, err := imaging.Inspect(data)
		bad := func(code string, params map[string]any) {
			issues = append(issues, issueAt("image", code, "Use a JPEG, PNG or WebP image.", params))
		}
		switch {
		case err != nil || (format != "jpeg" && format != "png" && format != "webp"):
			bad("image", map[string]any{"types": "jpg, png, webp"})
		case w < mediaMinSide || h < mediaMinSide || w > mediaMaxSide || h > mediaMaxSide:
			bad("image_dimensions", map[string]any{"min": mediaMinSide, "max": mediaMaxSide})
		default:
			if webp, err = imaging.ToWebP(data, importer.MaxMediaWidth, importer.WebPQuality); err != nil {
				bad("image", map[string]any{"types": "jpg, png, webp"})
			}
		}
	}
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
			SizeBytes: uint32(len(webp.Bytes)), UploadedBy: sql.NullInt64{Int64: int64(actor), Valid: true}, //nolint:gosec // under 5 MB; an auto-increment id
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

// trimmedAlt checks the alt text (3 to 250 characters after trimming) and returns it trimmed.
func trimmedAlt(alt string, issues *[]httpx.Issue) string {
	s, found := text(alt, "alt", altMax, true)
	if len(found) == 0 && len([]rune(s)) < altMin {
		found = []httpx.Issue{issueAt("alt", "min_length", "Describe the image in at least 3 characters.", map[string]any{"min": altMin})}
	}
	*issues = append(*issues, found...)
	return s
}
