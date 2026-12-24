package packages

import (
	"context"
	"database/sql"
	"fmt"
	"path"
	"strings"

	"cybercompass/internal/content/authoring"
	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/imaging"
	"cybercompass/internal/platform/storage"
)

// An image in a package is `{"file": "media/x.png", "alt": "..."}` where a media block (or a post's
// cover) would name an uploaded image by UUID. Inside a zip the file is the zip's entry; the
// planner checks it with the upload's rules and the import stores it (WebP, 1600 px wide at most)
// under an id derived from the path and the bytes, so importing the same bundle twice stores
// nothing new. An image whose bytes are those of a stored file is that image, under any name (D123).

type pendingImage struct {
	file, alt string
	webp      imaging.WebP
}

type mediaPlan struct {
	bundle  *Bundle // nil in a json file
	pending map[string]pendingImage
	order   []string
	ids     map[string]bool                     // shared with the validation context
	stored  map[string][]store.MediaByHashesRow // content hash → the rows that hold these bytes, oldest first
}

func newMediaPlan(ctx context.Context, q *store.Queries, b *Bundle) (*mediaPlan, error) {
	m := &mediaPlan{bundle: b, pending: map[string]pendingImage{}, ids: map[string]bool{}, stored: map[string][]store.MediaByHashesRow{}}
	if b == nil {
		return m, nil
	}
	var hashes []sql.NullString
	for _, name := range b.ImageNames() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if data, problem := b.Image(name); problem == "" {
			hashes = append(hashes, documents.ContentHash(data))
		}
	}
	if len(hashes) == 0 {
		return m, nil
	}
	rows, err := q.MediaByHashes(ctx, hashes)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		m.stored[row.ContentSha256.String] = append(m.stored[row.ContentSha256.String], row)
	}
	return m, nil
}

// reused is the stored image with these bytes: the one the file is named after, as an export names
// it; else the one this path and these bytes made before; else the oldest. Without the first rule, two
// rows with the same bytes would swap on a round trip. An image this package already names with another
// alt text is not shared, or one picture would lose its description.
func (m *mediaPlan) reused(file string, data []byte, alt string) (store.MediaByHashesRow, bool) {
	rows := m.stored[documents.ContentHash(data).String]
	if len(rows) == 0 {
		return store.MediaByHashesRow{}, false
	}
	choice := rows[0]
	for _, id := range []string{documents.FileMediaUUID(file, data), strings.TrimSuffix(path.Base(file), path.Ext(file))} {
		for _, row := range rows {
			if row.Uuid == id {
				choice = row
			}
		}
	}
	if image, named := m.pending[choice.Uuid]; named && image.file != file && image.alt != alt {
		return store.MediaByHashesRow{}, false
	}
	return choice, true
}

// context lets validation accept the ids this plan will store.
func (m *mediaPlan) context(ctx context.Context) context.Context {
	return authoring.WithPendingMedia(ctx, m.ids)
}

func isReference(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	return m, ok
}

var imageExample = map[string]any{"file": "media/arp-request.png", "alt": "An ARP request broadcast on a local network"}

// resolve checks a reference and returns the media id it will have, or "" after adding issues at `at`.
func (m *mediaPlan) resolve(ref map[string]any, at string, rep *Report) string {
	before := len(rep.all)
	for _, is := range closed(ref, at, []string{"file", "alt"}, "an image reference") {
		rep.add(is)
	}
	file, ok := ref["file"].(string)
	if !ok {
		found := "no file field"
		if v, has := ref["file"]; has {
			found = documents.Describe(v)
		}
		rep.add(documents.Mismatch(at+".file", "required", "An image names its file in the zip.", `{"file": "path/in/the/zip.png", "alt": "what the image shows"}`, found, imageExample))
		return ""
	}
	if m.bundle == nil {
		rep.add(documents.Mismatch(at, "image_needs_zip", "Image files travel in a .ccpkg.zip bundle.", "the id (UUID) of an uploaded image, or an image reference inside a .ccpkg.zip bundle", "an image reference to "+documents.Describe(file)+" in a json file", imageExample))
		return ""
	}
	data, problem := m.bundle.Image(file)
	if problem != "" {
		found := documents.Describe(file) + ": " + problem
		expected := "the path of an image in the zip: " + sampleList(m.bundle.ImageNames())
		code := "file_missing"
		if problem != "missing" {
			code, expected = "file_size", fmt.Sprintf("an image of at most %d MB", maxImageBytes>>20)
		}
		rep.add(documents.Mismatch(at+".file", code, "The zip has no usable image at this path.", expected, found, nil))
		return ""
	}
	alt, _ := ref["alt"].(string)
	stored, known := m.reused(file, data, documents.Trim(alt))
	var webp imaging.WebP
	var issues []httpx.Issue
	if known { // the encoder wrote these bytes, and a stored banner may be lower than an upload may be
		webp.Bytes = data
		alt, issues = authoring.CheckAlt(alt, at+".alt")
	} else {
		webp, alt, issues = authoring.CheckImage(data, alt, at+".file", at+".alt")
	}
	for _, is := range issues {
		rep.add(imageIssue(is, file, data, ref["alt"]))
	}
	if len(rep.all) > before {
		return ""
	}
	id := documents.FileMediaUUID(file, data)
	if known {
		id = stored.Uuid
		if stored.Alt != alt {
			rep.warn(at+".alt", "image_alt_changes", fmt.Sprintf("This image is already stored, and the import changes its alt text everywhere it is used, on published pages too: from %q to %q.", stored.Alt, alt))
		}
	}
	if _, seen := m.pending[id]; !seen {
		m.order = append(m.order, id)
	}
	m.pending[id] = pendingImage{file: file, alt: alt, webp: webp}
	m.ids[id] = true
	return id
}

// placeholderMedia stands in for an image that could not be resolved, so validation does not add a
// second problem to the one already reported (the package is invalid, so it is never imported).
const placeholderMedia = "00000000-0000-4000-8000-000000000000"

// resolveOr is resolve with the placeholder for an image that failed.
func (m *mediaPlan) resolveOr(ref map[string]any, at string, rep *Report) string {
	if id := m.resolve(ref, at, rep); id != "" {
		return id
	}
	m.ids[placeholderMedia] = true
	return placeholderMedia
}

// payload is a section's payload with its image reference, if any, replaced by the media id.
func (m *mediaPlan) payload(e entry, rep *Report) any {
	p, ok := e.section["payload"].(map[string]any)
	if !ok || e.origin == "" || e.section["type"] != "media" {
		return e.section["payload"]
	}
	ref, isRef := isReference(p["media"])
	if !isRef {
		return p
	}
	out := make(map[string]any, len(p))
	for k, v := range p {
		out[k] = v
	}
	out["media"] = m.resolveOr(ref, e.origin+".payload.media", rep)
	return out
}

func sampleList(names []string) string {
	if len(names) == 0 {
		return "none (the zip holds no image)"
	}
	if len(names) > 8 {
		names = append(names[:8:8], fmt.Sprintf("... %d more", len(names)-8))
	}
	return strings.Join(names, ", ")
}

// imageIssue words an upload rule's refusal with what was expected and found, for the package.
func imageIssue(is httpx.Issue, file string, data []byte, alt any) httpx.Issue {
	altPath := strings.HasSuffix(is.Path, ".alt")
	var expected, found string
	switch is.Code {
	case "max_size":
		expected, found = fmt.Sprintf("an image of at most %d MB", maxImageBytes>>20), fmt.Sprintf("%s is %.1f MB", documents.Describe(file), float64(len(data))/(1<<20))
	case "image_dimensions":
		_, w, h, _ := imaging.Inspect(data)
		expected, found = "an image of 64 to 6000 pixels on each side", fmt.Sprintf("%s is %d x %d pixels", documents.Describe(file), w, h)
	case "image":
		format, _, _, err := imaging.Inspect(data)
		expected, found = "a JPEG, PNG or WebP image", fmt.Sprintf("%s is not one (%s)", documents.Describe(file), orText(format, err))
	default: // the alt text
		expected, found = "alt text of 3 to 250 characters describing the image", documents.Describe(alt)
		if !altPath {
			expected, found = "a valid image", is.Message
		}
	}
	return documents.Mismatch(is.Path, is.Code, "", expected, found, imageExample)
}

func orText(format string, err error) string {
	if err != nil {
		return "not an image the platform can read"
	}
	return "a " + format + " image"
}

// store writes the images that are not in the library yet and keeps the alt text of the ones that
// are current. It returns the disk names it wrote so a failed import can remove them.
func (m *mediaPlan) store(ctx context.Context, q *store.Queries, disk storage.Disk, actor uint64) (written []string, err error) {
	if len(m.order) == 0 {
		return nil, nil
	}
	rows, err := q.MediaByUUIDs(ctx, m.order)
	if err != nil {
		return nil, err
	}
	have := map[string]store.MediaByUUIDsRow{}
	for _, r := range rows {
		have[r.Uuid] = r
	}
	for _, id := range m.order {
		img := m.pending[id]
		if row, ok := have[id]; ok {
			if row.Alt != img.alt {
				if err := q.UpdateMediaAlt(ctx, store.UpdateMediaAltParams{Alt: img.alt, Uuid: id}); err != nil {
					return written, err
				}
			}
			// A row whose file is gone is repaired from the package's image.
			if present, err := disk.Exists(ctx, row.Path); err != nil {
				return written, err
			} else if !present {
				if err := disk.Put(ctx, row.Path, img.webp.Bytes, "image/webp"); err != nil {
					return written, err
				}
				if err := q.SetMediaHash(ctx, store.SetMediaHashParams{ContentSha256: documents.ContentHash(img.webp.Bytes), Uuid: id}); err != nil {
					return written, err
				}
			}
			continue
		}
		name := "lesson-media/" + id + ".webp"
		if err := disk.Put(ctx, name, img.webp.Bytes, "image/webp"); err != nil {
			return written, err
		}
		written = append(written, name)
		if err := q.InsertPackageMedia(ctx, store.InsertPackageMediaParams{
			Uuid: id, Path: name, Source: nullString(img.file), Alt: img.alt, Width: uint16(img.webp.Width), Height: uint16(img.webp.Height), //nolint:gosec // at most 1600 by 6000
			SizeBytes: uint32(len(img.webp.Bytes)), ContentSha256: documents.ContentHash(img.webp.Bytes), UploadedBy: nullInt(actor), //nolint:gosec // under 5 MB
		}); err != nil {
			return written, err
		}
	}
	return written, nil
}

func nullString(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

func nullInt(v uint64) sql.NullInt64 { return sql.NullInt64{Int64: int64(v), Valid: true} } //nolint:gosec // an auto-increment id
