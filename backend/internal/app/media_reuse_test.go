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

// importZip checks and applies a package and returns the warnings of its check.
func importZip(t *testing.T, w *world, c *client, zipped []byte) map[string]string {
	t.Helper()
	id := upload(t, c, "reuse.ccpkg.zip", zipped)
	w.drain()
	checked := transferOf(t, c, id)
	if checked["status"] != "ready" || checked["report"].(obj)["valid"] != true {
		t.Fatalf("%v", checked)
	}
	warnings := map[string]string{}
	for _, warning := range list(checked["report"].(obj)["warnings"]) {
		warnings[str(warning.(obj)["code"])] = str(warning.(obj)["message"])
	}
	if rec := c.do("POST", fmt.Sprintf("%s/%d/apply", trBase, id), obj{}); rec.Code != 202 {
		t.Fatalf("apply: %d %s", rec.Code, rec.Body.String())
	}
	w.drain()
	if transfer := transferOf(t, c, id); transfer["status"] != "applied" {
		t.Fatalf("%v", transfer)
	}
	return warnings
}

func TestAnExportedCourseImportsBackWithoutADraftOrANewImage(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	course, _, chapter := newCourse(t, w, admin)
	// Two rows with the same bytes, as imports before F21 left them: each comes back as itself.
	first, _ := uploadImage(t, admin, 90, "The first copy")
	second, _ := uploadImage(t, admin, 90, "The second copy")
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
	warnings := importZip(t, w, admin, admin.do("GET", address, nil).Body.Bytes())
	if warning, changed := warnings["image_alt_changes"]; changed {
		t.Error(warning)
	}

	if got := w.count(`SELECT COUNT(*) FROM lesson_media`); got != rows {
		t.Errorf("%d image rows, were %d", got, rows)
	}
	if drafts := w.count(`SELECT COUNT(*) FROM lesson_drafts WHERE lesson_id = ?`, lesson); drafts != 0 {
		t.Error("an unchanged lesson got a draft")
	}
	if w.count(`SELECT COUNT(*) FROM lesson_media WHERE uuid = ? AND alt = 'The first copy'`, first) != 1 || w.count(`SELECT COUNT(*) FROM lesson_media WHERE uuid = ? AND alt = 'The second copy'`, second) != 1 {
		t.Error("each copy keeps its own alt text")
	}
}

func TestAnImageWithKnownBytesIsReusedUnderAnyName(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	oldest, url := uploadImage(t, admin, 91, "Before")
	uploadImage(t, admin, 91, "A later copy")
	known := storedImage(t, admin, url)
	var warnings map[string]string
	coverOf := func(name string, image []byte, alt string) (cover, storedAlt string) {
		slug := newSlug()
		warnings = importZip(t, w, admin, zipOf(t, map[string][]byte{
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
	if cover, alt := coverOf("images/renamed.webp", known, "After"); cover != oldest || alt != "After" {
		t.Errorf("cover %s with alt %q, want the oldest row %s with the package's alt", cover, alt, oldest)
	}
	if warning := warnings["image_alt_changes"]; !strings.Contains(warning, `from "Before" to "After"`) {
		t.Errorf("the check names the change: %q", warning)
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

// Two pictures of one package with the same bytes and different descriptions stay two images, also the second time.
func TestSameBytesWithTwoAltTextsStayTwoImages(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	_, url := uploadImage(t, admin, 94, "Stored")
	known := storedImage(t, admin, url)
	pictureOf := func(name, alt string) obj {
		return obj{"type": "media", "heading": alt, "payload": obj{"media": obj{"file": name, "alt": alt}}}
	}
	rows := w.count(`SELECT COUNT(*) FROM lesson_media`)
	for range 2 {
		slug := newSlug()
		importZip(t, w, admin, zipOf(t, map[string][]byte{
			"manifest.json": pkgJSON(t, obj{"format": "cybercompass.content", "format_version": 1, "kind": "post", "target": obj{},
				"document": obj{"slug": slug, "title": "Two", "summary": "S", "tags": []any{}, "cover": nil, "sections": []any{pictureOf("a.webp", "Seen from the left"), pictureOf("b.webp", "Seen from the right")}}}),
			"a.webp": known, "b.webp": known,
		}))
		if got := w.count(`SELECT COUNT(*) FROM lesson_media`); got != rows+1 {
			t.Errorf("%d rows, want %d", got, rows+1)
		}
	}
	if w.count(`SELECT COUNT(DISTINCT uuid) FROM lesson_media WHERE alt IN ('Seen from the left', 'Seen from the right')`) != 2 {
		t.Error("each picture keeps its own description")
	}
}
