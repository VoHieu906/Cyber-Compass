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
	rec := c.uploadWith("/api/v1/admin/content/media", map[string]string{"alt": alt}, "image", pngBytes(t, size))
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

func importZip(t *testing.T, w *world, c *client, zipped []byte) obj {
	t.Helper()
	id := upload(t, c, "reuse.ccpkg.zip", zipped)
	w.drain()
	if transfer := transferOf(t, c, id); transfer["status"] != "ready" || transfer["report"].(obj)["valid"] != true {
		t.Fatalf("%v", transfer)
	}
	if rec := c.do("POST", fmt.Sprintf("%s/%d/apply", trBase, id), obj{}); rec.Code != 202 {
		t.Fatalf("apply: %d %s", rec.Code, rec.Body.String())
	}
	w.drain()
	transfer := transferOf(t, c, id)
	if transfer["status"] != "applied" {
		t.Fatalf("%v", transfer)
	}
	return transfer
}

func TestAnExportedCourseImportsBackWithoutADraftOrANewImage(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	course, _, chapter := newCourse(t, w, admin)
	// Two rows with the same bytes, as imports before F21 left them: each comes back as itself.
	first, _ := uploadImage(t, admin, 90, "The first copy")
	second, _ := uploadImage(t, admin, 90, "The second copy")
	picture := func(id string) obj { return obj{"type": "media", "heading": "Picture", "payload": obj{"media": id}} }
	slug := newSlug()
	lesson := draftLesson(t, admin, chapter, slug)
	if rec := admin.do("PUT", lessonURL(lesson, "/draft"), copyBody(1, chapter, slug, "Pictures", prose("Hello"), picture(first), picture(second))); rec.Code != 200 {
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
	if cover, alt := coverOf("images/renamed.webp", known, "After"); cover != oldest || alt != "After" {
		t.Errorf("cover %s with alt %q, want the oldest row %s with the package's alt", cover, alt, oldest)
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
