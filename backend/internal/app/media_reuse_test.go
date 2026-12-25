package app

import (
	"fmt"
	"strings"
	"testing"

	"cybercompass/internal/platform/imaging"
)

// The rules are ARCHITECTURE §6.9 "Images" (F21, D123).

func uploadImage(t *testing.T, c *client, size int, alt string) (id, url string) {
	t.Helper()
	return uploadPNG(t, c, pngBytes(t, size), alt)
}

func uploadPNG(t *testing.T, c *client, image []byte, alt string) (id, url string) {
	t.Helper()
	rec := c.uploadWith("/api/v1/admin/content/media", map[string]string{"alt": alt}, "image", image)
	if rec.Code != 201 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	media := data(t, rec)
	return str(media["id"]), str(media["url"])
}

func storedImage(t *testing.T, c *client, url string) []byte {
	t.Helper()
	rec := c.do("GET", strings.TrimPrefix(url, "http://localhost:8000"), nil)
	if rec.Code != 200 {
		t.Fatalf("%s: %d", url, rec.Code)
	}
	return rec.Body.Bytes()
}

// importZip checks and applies a package.
func importZip(t *testing.T, w *world, c *client, zipped []byte) {
	t.Helper()
	id := upload(t, c, "reuse.ccpkg.zip", zipped)
	w.drain()
	checked := transferOf(t, c, id)
	if checked["status"] != "ready" || checked["report"].(obj)["valid"] != true {
		t.Fatalf("%v", checked)
	}
	if rec := c.do("POST", fmt.Sprintf("%s/%d/apply", trBase, id), obj{}); rec.Code != 202 {
		t.Fatalf("apply: %d %s", rec.Code, rec.Body.String())
	}
	w.drain()
	if transfer := transferOf(t, c, id); transfer["status"] != "applied" {
		t.Fatalf("%v", transfer)
	}
}

func TestAnExportedCourseImportsBackWithoutADraftOrANewImage(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	course, _, chapter := newCourse(t, w, admin)
	// Two rows with the same bytes and text, as imports before F21 left them: each comes back as itself.
	first, _ := uploadImage(t, admin, 90, "Two copies")
	second, _ := uploadImage(t, admin, 90, "Two copies")
	// A banner is stored 1600 wide and so lower than an upload may be: its own export must still import.
	banner, _ := uploadPNG(t, admin, pngOf(4000, 100), "A low banner")
	picture := func(id string) obj { return obj{"type": "media", "heading": "Picture", "payload": obj{"media": id}} }
	slug := newSlug()
	lesson := draftLesson(t, admin, chapter, slug)
	if rec := admin.do("PUT", lessonURL(lesson, "/draft"), copyBody(1, chapter, slug, "Pictures", prose("Hello"), picture(first), picture(second), picture(banner))); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if rec := admin.do("POST", lessonURL(lesson, "/publish"), obj{"lock_version": 2}); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	rows := w.count(`SELECT COUNT(*) FROM lesson_media`)

	rec := admin.do("POST", trBase+"/exports", obj{"type": "course", "id": course})
	if rec.Code != 202 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	export := uint64(data(t, rec)["id"].(float64))
	w.drain()
	address := str(data(t, admin.do("GET", fmt.Sprintf("%s/%d/download", trBase, export), nil))["url"])
	importZip(t, w, admin, admin.do("GET", address, nil).Body.Bytes())

	if got := w.count(`SELECT COUNT(*) FROM lesson_media`); got != rows {
		t.Errorf("%d image rows, were %d", got, rows)
	}
	if drafts := w.count(`SELECT COUNT(*) FROM lesson_drafts WHERE lesson_id = ?`, lesson); drafts != 0 {
		t.Error("an unchanged lesson got a draft")
	}
}

func TestAnImageWithKnownBytesIsReusedUnderAnyName(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	oldest, url := uploadImage(t, admin, 91, "Before")
	uploadImage(t, admin, 91, "Before")
	known := storedImage(t, admin, url)
	coverOf := func(name string, image []byte, alt string) (cover, storedAlt string) {
		slug := newSlug()
		importZip(t, w, admin, zipOf(t, map[string][]byte{
			"manifest.json": pkgJSON(t, obj{"format": "cybercompass.content", "format_version": 1, "kind": "post", "target": obj{},
				"document": obj{"slug": slug, "title": "Cover", "summary": "S", "tags": []any{}, "cover": obj{"file": name, "alt": alt}, "sections": []any{prose("Text")}}}),
			name: image,
		}))
		var post uint64
		if err := w.db.QueryRow(`SELECT id FROM posts WHERE slug = ?`, slug).Scan(&post); err != nil {
			t.Fatal(err)
		}
		if err := w.db.QueryRow(`SELECT m.uuid, m.alt FROM post_drafts d JOIN lesson_media m ON m.uuid = JSON_UNQUOTE(JSON_EXTRACT(d.snapshot, '$.cover')) WHERE d.post_id = ?`, post).Scan(&cover, &storedAlt); err != nil {
			t.Fatal(err)
		}
		return cover, storedAlt
	}

	rows := w.count(`SELECT COUNT(*) FROM lesson_media`)
	if cover, _ := coverOf("images/renamed.webp", known, "Before"); cover != oldest {
		t.Errorf("cover %s, want the oldest row %s", cover, oldest)
	}
	if got := w.count(`SELECT COUNT(*) FROM lesson_media`); got != rows {
		t.Errorf("%d rows, were %d", got, rows)
	}

	other, err := imaging.ToWebP(pngBytes(t, 92), 1600, 82)
	if err != nil {
		t.Fatal(err)
	}
	if cover, _ := coverOf("images/renamed.webp", other.Bytes, "Other"); cover == oldest {
		t.Error("changed bytes are a new image")
	}
	if got := w.count(`SELECT COUNT(*) FROM lesson_media`); got != rows+1 {
		t.Errorf("%d rows, want %d", got, rows+1)
	}
	if without := w.count(`SELECT COUNT(*) FROM lesson_media WHERE content_sha256 IS NULL`); without != 0 {
		t.Errorf("%d images were stored without a hash", without)
	}
}

func TestAReusedImageWhoseFileIsGoneIsWrittenBackAsItWas(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	id, url := uploadImage(t, admin, 93, "Lost file")
	known := storedImage(t, admin, url)
	disk, err := w.app.Disk(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := disk.Delete(t.Context(), "lesson-media/"+id+".webp"); err != nil {
		t.Fatal(err)
	}
	importZip(t, w, admin, zipOf(t, map[string][]byte{
		"manifest.json": pkgJSON(t, obj{"format": "cybercompass.content", "format_version": 1, "kind": "post", "target": obj{},
			"document": obj{"slug": newSlug(), "title": "Cover", "summary": "S", "tags": []any{}, "cover": obj{"file": "a.webp", "alt": "Lost file"}, "sections": []any{prose("Text")}}}),
		"a.webp": known,
	}))
	if string(storedImage(t, admin, url)) != string(known) {
		t.Error("the file is back with the same bytes")
	}
}

// An import never rewrites the description of a stored image, which published pages may use: another
// description makes another image, once, whether the bytes are a stored file's or an image to convert.
func TestAnotherAltTextIsAnotherImage(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	_, url := uploadImage(t, admin, 94, "Stored")
	known, png := storedImage(t, admin, url), pngBytes(t, 95)
	pictureOf := func(name, alt string) obj {
		return obj{"type": "media", "heading": alt, "payload": obj{"media": obj{"file": name, "alt": alt}}}
	}
	rows := w.count(`SELECT COUNT(*) FROM lesson_media`)
	for range 2 {
		slug := newSlug()
		importZip(t, w, admin, zipOf(t, map[string][]byte{
			"manifest.json": pkgJSON(t, obj{"format": "cybercompass.content", "format_version": 1, "kind": "post", "target": obj{},
				"document": obj{"slug": slug, "title": "Two", "summary": "S", "tags": []any{}, "cover": nil, "sections": []any{pictureOf("a.webp", "Seen from the left"), pictureOf("b.webp", "Seen from the right"), pictureOf("c.png", "A new one"), pictureOf("c.png", "Told otherwise")}}}),
			"a.webp": known, "b.webp": known, "c.png": png,
		}))
		if got := w.count(`SELECT COUNT(*) FROM lesson_media`); got != rows+4 {
			t.Errorf("%d rows, want %d", got, rows+4)
		}
	}
	if w.count(`SELECT COUNT(DISTINCT alt) FROM lesson_media WHERE alt IN ('Stored', 'Seen from the left', 'Seen from the right', 'A new one', 'Told otherwise')`) != 5 {
		t.Error("each picture keeps its own description")
	}
}

// A stored file that comes back with another description is stored as it is: it is not put through the
// upload's size rules, nor encoded again, so the next package recognises it too.
func TestAKnownFileWithAnotherAltTextKeepsItsBytes(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	_, url := uploadPNG(t, admin, pngOf(4000, 100), "Low banner")
	known := storedImage(t, admin, url)
	rows := w.count(`SELECT COUNT(*) FROM lesson_media`)
	for _, name := range []string{"a.webp", "b.webp"} {
		importZip(t, w, admin, zipOf(t, map[string][]byte{
			"manifest.json": pkgJSON(t, obj{"format": "cybercompass.content", "format_version": 1, "kind": "post", "target": obj{},
				"document": obj{"slug": newSlug(), "title": "Cover", "summary": "S", "tags": []any{}, "cover": obj{"file": name, "alt": "Told again"}, "sections": []any{prose("Text")}}}),
			name: known,
		}))
		if got := w.count(`SELECT COUNT(*) FROM lesson_media`); got != rows+1 {
			t.Errorf("%s: %d rows, want %d", name, got, rows+1)
		}
	}
	if same := w.count(`SELECT COUNT(*) FROM lesson_media one JOIN lesson_media other USING (content_sha256, width, height, size_bytes) WHERE one.alt = 'Low banner' AND other.alt = 'Told again'`); same != 1 {
		t.Error("the second image is the same file, described otherwise")
	}
}

// One file under two names in a zip is two images; the next import of that zip finds each of them again.
func TestTwoNamesOfOneFileKeepTheirImagesOnTheNextImport(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	_, url := uploadImage(t, admin, 96, "Before")
	known := storedImage(t, admin, url)
	pictureOf := func(name string) obj {
		return obj{"type": "media", "heading": name, "payload": obj{"media": obj{"file": name, "alt": "Same words"}}}
	}
	var pictures [2]string
	for index := range pictures {
		slug := newSlug()
		importZip(t, w, admin, zipOf(t, map[string][]byte{
			"manifest.json": pkgJSON(t, obj{"format": "cybercompass.content", "format_version": 1, "kind": "post", "target": obj{},
				"document": obj{"slug": slug, "title": "Two", "summary": "S", "tags": []any{}, "cover": nil, "sections": []any{pictureOf("a.webp"), pictureOf("b.webp")}}}),
			"a.webp": known, "b.webp": known,
		}))
		if err := w.db.QueryRow(`SELECT JSON_EXTRACT(d.snapshot, '$.sections[*].payload.media') FROM post_drafts d JOIN posts p ON p.id = d.post_id WHERE p.slug = ?`, slug).Scan(&pictures[index]); err != nil {
			t.Fatal(err)
		}
	}
	if pictures[0] != pictures[1] {
		t.Errorf("the images were %s, then %s", pictures[0], pictures[1])
	}
}

// A corrected alt text in a later zip, for a file that had to be converted: the first image keeps its
// text, which published pages may show, and the new draft gets an image of its own.
func TestACorrectedAltTextInALaterZipIsANewImage(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	png := pngBytes(t, 97)
	rows := w.count(`SELECT COUNT(*) FROM lesson_media`)
	for index, alt := range []string{"The first words", "Better words"} {
		slug := newSlug()
		importZip(t, w, admin, zipOf(t, map[string][]byte{
			"manifest.json": pkgJSON(t, obj{"format": "cybercompass.content", "format_version": 1, "kind": "post", "target": obj{},
				"document": obj{"slug": slug, "title": "Cover", "summary": "S", "tags": []any{}, "cover": obj{"file": "a.png", "alt": alt}, "sections": []any{prose("Text")}}}),
			"a.png": png,
		}))
		if got := w.count(`SELECT COUNT(*) FROM lesson_media`); got != rows+index+1 {
			t.Errorf("%q: %d rows, want %d", alt, got, rows+index+1)
		}
		if w.count(`SELECT COUNT(*) FROM post_drafts d JOIN posts p ON p.id = d.post_id JOIN lesson_media m ON m.uuid = JSON_UNQUOTE(JSON_EXTRACT(d.snapshot, '$.cover')) WHERE p.slug = ? AND m.alt = ?`, slug, alt) != 1 {
			t.Errorf("the draft does not show the image described as %q", alt)
		}
	}
	if w.count(`SELECT COUNT(*) FROM lesson_media WHERE alt = 'The first words'`) != 1 {
		t.Error("the first image lost its text")
	}
}
