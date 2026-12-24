package importer

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"cybercompass/internal/content/blocks"
	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/imaging"
	"cybercompass/internal/platform/storage"
)

// MaxMediaWidth is the widest stored image; wider ones are scaled down (StoreLessonMedia).
const MaxMediaWidth = 1600

// WebPQuality is the WebP quality every stored image is encoded at.
const WebPQuality = 82

var mediaExtensions = []string{"png", "jpg", "jpeg", "webp", "gif"}

type pendingMedia struct {
	path, alt string
	data      []byte
}

// fileMedia resolves images named by content files (D56) to media UUIDs, then stores the new ones.
type fileMedia struct {
	fsys    fs.FS
	pending map[string]pendingMedia
	order   []string
	// restored counts the images written again because their file was missing.
	restored int
}

// resolve checks a `{file, alt}` reference and returns its media UUID, or adds an issue at path.
func (m *fileMedia) resolve(ref map[string]any, at string, issues *[]httpx.Issue) string {
	file, _ := ref["file"].(string)
	alt := documents.Trim(fmt.Sprint(orEmpty(ref["alt"])))
	if file == "" || !fs.ValidPath(file) {
		*issues = append(*issues, httpx.Issue{Path: at, Code: "file_not_found", Message: "Image file not found under backend/content: " + file})
		return ""
	}
	data, err := fs.ReadFile(m.fsys, file)
	if err != nil {
		*issues = append(*issues, httpx.Issue{Path: at, Code: "file_not_found", Message: "Image file not found under backend/content: " + file})
		return ""
	}
	if !slices.Contains(mediaExtensions, strings.ToLower(strings.TrimPrefix(path.Ext(file), "."))) {
		*issues = append(*issues, httpx.Issue{Path: at, Code: "image_type", Message: "Images must be PNG, JPEG, WebP or GIF (SVG is rejected like uploads): " + file})
		return ""
	}
	if alt == "" || utf8.RuneCountInString(alt) > 250 {
		*issues = append(*issues, httpx.Issue{Path: at, Code: "alt_text", Message: "Every image needs alt text of at most 250 characters."})
		return ""
	}
	id := documents.FileMediaUUID(file, data)
	if _, seen := m.pending[id]; !seen {
		m.order = append(m.order, id)
	}
	m.pending[id] = pendingMedia{path: file, alt: alt, data: data}
	return id
}

func orEmpty(v any) any {
	if v == nil {
		return ""
	}
	return v
}

// store creates the media rows that do not exist yet (WebP on the uploads disk) and updates the
// alt text of the ones that do: the alt text lives with the image.
// shortcut: files are written inside the import transaction, so an import that fails later
// leaves its new images on the disk ; their names derive from path and bytes, so
// a retry reuses them. Clean up orphans if failed imports with new images become common.
func (m *fileMedia) store(ctx context.Context, q *store.Queries, disk storage.Disk) error {
	if len(m.order) == 0 {
		return nil
	}
	rows, err := q.MediaByUUIDs(ctx, m.order)
	if err != nil {
		return err
	}
	existing := map[string]store.MediaByUUIDsRow{}
	for _, r := range rows {
		existing[r.Uuid] = r
	}
	for _, id := range m.order {
		img := m.pending[id]
		if row, ok := existing[id]; ok {
			if row.Alt != img.alt {
				if err := q.UpdateMediaAlt(ctx, store.UpdateMediaAltParams{Alt: img.alt, Uuid: id}); err != nil {
					return err
				}
			}
			// A row whose file is gone (a wiped or replaced disk) is repaired from the content file.
			// The id derives from the path and the bytes, so the source is the one the row was made from.
			present, err := disk.Exists(ctx, row.Path)
			if err != nil {
				return err
			}
			if !present {
				webp, err := imaging.ToWebP(img.data, MaxMediaWidth, WebPQuality)
				if err != nil {
					return fmt.Errorf("%s: %w", img.path, err)
				}
				if uint32(len(webp.Bytes)) != row.SizeBytes || uint16(webp.Width) != row.Width || uint16(webp.Height) != row.Height { //nolint:gosec // bounded by MaxMediaWidth
					return fmt.Errorf("%s: the image no longer converts to what %s recorded", img.path, row.Path)
				}
				if err := disk.Put(ctx, row.Path, webp.Bytes, "image/webp"); err != nil {
					return err
				}
				if err := q.SetMediaHash(ctx, store.SetMediaHashParams{ContentSha256: documents.ContentHash(webp.Bytes), Uuid: id}); err != nil {
					return err
				}
				m.restored++
			}
			continue
		}
		webp, err := imaging.ToWebP(img.data, MaxMediaWidth, WebPQuality)
		if err != nil {
			return fmt.Errorf("%s: %w", img.path, err)
		}
		name := "lesson-media/" + id + ".webp"
		if err := disk.Put(ctx, name, webp.Bytes, "image/webp"); err != nil {
			return err
		}
		if err := q.InsertMedia(ctx, store.InsertMediaParams{
			Uuid: id, Path: name, Source: nullString(img.path), Alt: img.alt,
			Width: uint16(webp.Width), Height: uint16(webp.Height), SizeBytes: uint32(len(webp.Bytes)), ContentSha256: documents.ContentHash(webp.Bytes), //nolint:gosec // bounded by MaxMediaWidth and the upload limits
		}); err != nil {
			_ = disk.Delete(ctx, name)
			return err
		}
	}
	m.pending, m.order = map[string]pendingMedia{}, nil
	return nil
}

// preparedSection is a validated section with its stable UUID.
type preparedSection struct {
	blocks.Clean
	UUID string
}

// prepareSections validates one document's sections (a lesson's or a post's) and gives each its
// UUID: pinned in the file, or derived from the document slug and the section key. Image
// references in media blocks become media UUIDs. at is the path of the sections list in the file.
// seen tracks every UUID of the import, so one UUID never names two sections.
func prepareSections(reg *blocks.Registry, media *fileMedia, slug string, raw []sectionFile, at string,
	uuidFor func(slug, key string) string, seen map[string]string, issues *[]httpx.Issue,
) ([]preparedSection, error) {
	input := make([]blocks.Section, len(raw))
	for i, s := range raw {
		payload := s.Payload
		if p, ok := payload.(map[string]any); ok && s.Type == "media" {
			if ref, ok := p["media"].(map[string]any); ok {
				p["media"] = media.resolve(ref, fmt.Sprintf("%s.%d.payload.media", at, i), issues)
			}
		}
		input[i] = blocks.Section{Type: s.Type, Heading: s.Heading, HeadingLevel: s.HeadingLevel, Payload: payload, Sources: s.Sources}
	}
	clean, found, err := reg.ValidateSections(input, at)
	if err != nil {
		return nil, err
	}
	if len(found) > 0 {
		*issues = append(*issues, found...)
		return nil, nil
	}
	keyInput := make([]documents.KeyInput, len(clean))
	for i, c := range clean {
		keyInput[i] = documents.KeyInput{Key: raw[i].Key, Type: c.Type, Heading: c.Heading}
	}
	keys := documents.SectionKeys(keyInput)
	out := make([]preparedSection, len(clean))
	for i, c := range clean {
		id := strings.ToLower(raw[i].UUID)
		if raw[i].UUID != "" {
			if _, err := uuid.Parse(raw[i].UUID); err != nil {
				*issues = append(*issues, httpx.Issue{Path: fmt.Sprintf("%s.%d.uuid", at, i), Code: "format", Message: "Must be a UUID."})
			}
		} else {
			id = uuidFor(slug, keys[i])
		}
		if owner, dup := seen[id]; dup {
			*issues = append(*issues, httpx.Issue{Path: fmt.Sprintf("%s.%d.uuid", at, i), Code: "duplicate_uuid", Message: fmt.Sprintf("Duplicate section UUID (also in %s).", owner)})
		}
		seen[id] = slug
		out[i] = preparedSection{Clean: c, UUID: id}
	}
	return out, nil
}
