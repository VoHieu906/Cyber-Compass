package app

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/image/webp"
)

// Posts and media: ARCHITECTURE §6.7 ("Posts differ in", "Media").

func postURL(id uint64, rest string) string {
	return fmt.Sprintf("/api/v1/admin/content/posts/%d%s", id, rest)
}

// postBody is a valid working copy of a post.
func postBody(lock any, slug, title string, cover any, tags []any, sections ...obj) obj {
	list := []any{}
	for _, s := range sections {
		list = append(list, s)
	}
	return obj{"lock_version": lock, "slug": slug, "title": title, "summary": "A summary.", "cover": cover, "tags": tags, "sections": list}
}

func draftPost(t *testing.T, c *client, slug string) uint64 {
	t.Helper()
	rec := c.do("POST", "/api/v1/admin/content/posts", obj{"title": "A new post", "slug": slug})
	if rec.Code != 201 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	return uint64(data(t, rec)["id"].(float64))
}

// publishedPost creates and publishes a one-section post and returns its id.
func publishedPost(t *testing.T, c *client, slug string) uint64 {
	t.Helper()
	id := draftPost(t, c, slug)
	if rec := c.do("PUT", postURL(id, "/draft"), postBody(1, slug, "Post "+slug, nil, []any{}, prose("Hello"))); rec.Code != 200 {
		t.Fatalf("save: %d %s", rec.Code, rec.Body.String())
	}
	if rec := c.do("POST", postURL(id, "/publish"), obj{"lock_version": 2}); rec.Code != 200 {
		t.Fatalf("publish: %d %s", rec.Code, rec.Body.String())
	}
	return id
}

func uploadMedia(t *testing.T, c *client, alt string) string {
	t.Helper()
	rec := c.uploadWith("/api/v1/admin/content/media", map[string]string{"alt": alt}, "image", pngOf(200, 100))
	if rec.Code != 201 {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	return str(data(t, rec)["id"])
}

// uploadWith is upload with extra text fields (an empty field sends no file).
func (c *client) uploadWith(path string, fields map[string]string, field string, file []byte) *httptest.ResponseRecorder {
	c.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	if field != "" {
		part, _ := mw.CreateFormFile(field, "f")
		_, _ = part.Write(file)
	}
	_ = mw.Close()
	req := httptest.NewRequest("POST", "http://localhost:8000"+path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.RemoteAddr = c.ip + ":4000"
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	return rec
}

func TestPostAndMediaRoutesAreForAdminsOnly(t *testing.T) {
	w := authoringWorld(t)
	guest := newClient(t, w.h)
	learner, _ := signedIn(t, w)
	body := obj{"lock_version": 0, "title": "x", "slug": "x"}
	for _, r := range [][2]string{
		{"GET", "/posts"}, {"POST", "/posts"}, {"GET", "/posts/1"}, {"PUT", "/posts/1/draft"}, {"DELETE", "/posts/1/draft"},
		{"POST", "/posts/1/publish"}, {"POST", "/posts/1/archive"}, {"POST", "/posts/1/unarchive"}, {"DELETE", "/posts/1"},
		{"GET", "/posts/1/revisions"}, {"POST", "/posts/1/revisions/1/restore"}, {"GET", "/media"},
	} {
		path := "/api/v1/admin/content" + r[1]
		if rec := guest.do(r[0], path, body); rec.Code != 401 {
			t.Errorf("guest %s %s: %d", r[0], path, rec.Code)
		}
		if rec := learner.do(r[0], path, body); rec.Code != 403 {
			t.Errorf("learner %s %s: %d", r[0], path, rec.Code)
		}
	}
	if rec := guest.uploadWith("/api/v1/admin/content/media", map[string]string{"alt": "A picture"}, "image", pngOf(100, 100)); rec.Code != 401 {
		t.Errorf("guest upload: %d", rec.Code)
	}
	if rec := learner.uploadWith("/api/v1/admin/content/media", map[string]string{"alt": "A picture"}, "image", pngOf(100, 100)); rec.Code != 403 {
		t.Errorf("learner upload: %d", rec.Code)
	}
	admin, _ := adminOf(t, w)
	if code, _ := get(t, admin, "/api/v1/admin/content/posts/999999"); code != 404 {
		t.Errorf("unknown post: %d", code)
	}
}

func TestCreatingAPostMakesAnInvisibleDraft(t *testing.T) {
	w := authoringWorld(t)
	admin, adminID := adminOf(t, w)
	reader := newClient(t, w.h)
	slug := newSlug()

	rec := admin.do("POST", "/api/v1/admin/content/posts", obj{"title": "  Padded  ", "slug": slug})
	if rec.Code != 201 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	d := data(t, rec)
	id := uint64(d["id"].(float64))
	if d["status"] != "draft" || d["lock_version"].(float64) != 1 || d["slug_editable"] != true || d["has_unpublished_changes"] != true || d["can_delete"] != true || d["cover"] != nil {
		t.Errorf("a new post: %v", d)
	}
	if wc := d["working_copy"].(obj); wc["title"] != "Padded" || wc["estimated_minutes"].(float64) != 1 || wc["summary"] != "" || len(list(wc["tags"])) != 0 {
		t.Errorf("working copy: %v", wc)
	}
	if auditCount(t, w, "post.created", id) != 1 {
		t.Error("post.created is audited once")
	}
	if code, _ := get(t, reader, "/api/v1/posts/"+slug); code != 404 {
		t.Errorf("readers never see a draft post: %d", code)
	}
	var created, updated uint64
	if err := w.db.QueryRow(`SELECT created_by, updated_by FROM posts WHERE id = ?`, id).Scan(&created, &updated); err != nil || created != adminID || updated != adminID {
		t.Errorf("admin-owned: %d %d %v", created, updated, err)
	}

	before := w.count(`SELECT COUNT(*) FROM admin_audit_logs WHERE action = 'post.created'`)
	rec = admin.do("POST", "/api/v1/admin/content/posts", obj{"title": " ", "slug": slug})
	if got := issueCodes(t, rec); rec.Code != 422 || got["slug"] != "slug_taken" || got["title"] != "required" {
		t.Errorf("%d %v", rec.Code, got)
	}
	rec = admin.do("POST", "/api/v1/admin/content/posts", obj{"title": "T", "slug": "Not A Slug"})
	if got := issueCodes(t, rec); rec.Code != 422 || got["slug"] != "pattern" {
		t.Errorf("%d %v", rec.Code, got)
	}
	if w.count(`SELECT COUNT(*) FROM admin_audit_logs WHERE action = 'post.created'`) != before {
		t.Error("a refused create is not audited")
	}
}

func TestSavingAPostDraftValidatesByBodyPath(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	slug := newSlug()
	id := draftPost(t, c, slug)
	other := publishedPost(t, c, newSlug())
	var foreign string
	if err := w.db.QueryRow(`SELECT uuid FROM post_sections WHERE post_id = ?`, other).Scan(&foreign); err != nil {
		t.Fatal(err)
	}

	tooMany := []any{"a", "b", "c", "d", "e", "f", "g", "h", "i"}
	rec := c.do("PUT", postURL(id, "/draft"), postBody(1, slug, "", "11111111-1111-4111-8111-111111111111", tooMany, prose("ok")))
	if got := issueCodes(t, rec); rec.Code != 422 || got["title"] != "required" || got["cover"] != "missing_media" || got["tags"] != "max_items" {
		t.Errorf("%d %v", rec.Code, got)
	}
	bad := postBody(1, "Bad Slug", "T", "not-a-uuid", []any{"Fine", "ok", "ok", strings.Repeat("x", 31), 7, " "},
		obj{"type": "prose", "payload": obj{}}, obj{"id": foreign, "type": "prose", "payload": obj{"text": "x"}})
	bad["summary"] = strings.Repeat("s", 301)
	rec = c.do("PUT", postURL(id, "/draft"), bad)
	got := issueCodes(t, rec)
	for path, code := range map[string]string{
		"slug": "pattern", "summary": "max_length", "cover": "format", "tags.0": "pattern", "tags.2": "duplicate",
		"tags.3": "max_length", "tags.4": "type", "tags.5": "required", "sections.0.payload.text": "required", "sections.1.id": "foreign_section",
	} {
		if got[path] != code {
			t.Errorf("%s: want %s, got %q (all %v)", path, code, got[path], got)
		}
	}
	tooLong := make([]obj, 151)
	for i := range tooLong {
		tooLong[i] = prose("x")
	}
	rec = c.do("PUT", postURL(id, "/draft"), postBody(1, slug, "T", nil, []any{}, tooLong...))
	if got := issueCodes(t, rec); rec.Code != 422 || got["sections"] != "max_items" {
		t.Errorf("151 sections: %d %v", rec.Code, got)
	}
	rec = c.do("PUT", postURL(id, "/draft"), obj{"lock_version": 1, "slug": slug, "title": "T", "sections": []any{}})
	if got := issueCodes(t, rec); rec.Code != 422 || got["tags"] != "required" {
		t.Errorf("missing tags: %d %v", rec.Code, got)
	}
	if n := w.count(`SELECT COUNT(*) FROM admin_audit_logs WHERE subject_type = 'post' AND subject_id = ? AND action <> 'post.created'`, id); n != 0 {
		t.Errorf("refusals audit nothing: %d", n)
	}

	// A good save: the reading time is computed, a sent value ignored; saves are not audited.
	body := postBody(1, slug, "Fine", nil, []any{"security", "web-apps"}, prose("One two three"))
	body["estimated_minutes"] = 99
	rec = c.do("PUT", postURL(id, "/draft"), body)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	d := data(t, rec)
	if wc := d["working_copy"].(obj); wc["estimated_minutes"].(float64) != 1 || d["lock_version"].(float64) != 2 || len(list(wc["tags"])) != 2 {
		t.Errorf("computed minutes, lock bumped: %v", d)
	}
	if n := w.count(`SELECT COUNT(*) FROM admin_audit_logs WHERE subject_type = 'post' AND subject_id = ? AND action <> 'post.created'`, id); n != 0 {
		t.Errorf("a draft save is not audited: %d", n)
	}
	// A long text raises the computed reading time.
	long := strings.TrimSpace(strings.Repeat("word ", 700))
	rec = c.do("PUT", postURL(id, "/draft"), postBody(2, slug, "Fine", nil, []any{}, prose(long)))
	if rec.Code != 200 || data(t, rec)["working_copy"].(obj)["estimated_minutes"].(float64) != 4 {
		t.Errorf("700 words are 4 minutes: %d %s", rec.Code, rec.Body.String())
	}
	// A stale lock is 409 and changes nothing.
	rec = c.do("PUT", postURL(id, "/draft"), postBody(1, slug, "Stale", nil, []any{}, prose("x")))
	if rec.Code != 409 {
		t.Errorf("stale lock: %d", rec.Code)
	}
	if _, body := get(t, c, postURL(id, "")); data2(body)["working_copy"].(obj)["title"] != "Fine" {
		t.Error("a stale save changed the draft")
	}
}

func data2(body obj) obj { return body["data"].(obj) }

func TestPostCoverMustBeAnUploadedImage(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	slug := newSlug()
	id := draftPost(t, c, slug)
	media := uploadMedia(t, c, "A cover picture")
	rec := c.do("PUT", postURL(id, "/draft"), postBody(1, slug, "Covered", strings.ToUpper(media), []any{}, prose("x")))
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	d := data(t, rec)
	cover, _ := d["cover"].(obj)
	if cover == nil || cover["id"] != media || cover["alt"] != "A cover picture" || cover["width"].(float64) != 200 || !strings.HasSuffix(str(cover["url"]), ".webp") {
		t.Errorf("a resolved cover (the id is stored lowercase): %v", d["cover"])
	}
	if d["working_copy"].(obj)["cover"] != media {
		t.Errorf("working copy cover: %v", d["working_copy"])
	}
	if rec := c.do("POST", postURL(id, "/publish"), obj{"lock_version": 2}); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	reader := newClient(t, w.h)
	_, body := get(t, reader, "/api/v1/posts/"+slug)
	if c, _ := data2(body)["cover"].(obj); c == nil || c["id"] != media {
		t.Errorf("the reader shows the cover: %v", body)
	}
	rec = c.do("PUT", postURL(id, "/draft"), postBody(0, slug, "Covered", nil, []any{}, prose("x")))
	if rec.Code != 200 || data(t, rec)["cover"] != nil {
		t.Errorf("null removes the cover: %d %s", rec.Code, rec.Body.String())
	}
}

func TestPostPublishArchiveUnarchiveAndRevisions(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	reader := newClient(t, w.h)
	slug := newSlug()
	id := draftPost(t, c, slug)

	// Preconditions: a summary and a section.
	rec := c.do("PUT", postURL(id, "/draft"), obj{"lock_version": 1, "slug": slug, "title": "Empty", "summary": "", "tags": []any{}, "sections": []any{}})
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	rec = c.do("POST", postURL(id, "/publish"), obj{"lock_version": 2})
	if got := issueCodes(t, rec); rec.Code != 422 || got["summary"] != "required" || got["sections"] != "min_items" {
		t.Errorf("%d %v", rec.Code, got)
	}
	if rec := c.do("POST", postURL(id, "/publish"), obj{"lock_version": 1}); rec.Code != 409 {
		t.Errorf("stale publish: %d", rec.Code)
	}
	if rec := c.do("DELETE", postURL(id, "/draft"), nil); rec.Code != 422 || issueCodes(t, rec)["post"] != "never_published" {
		t.Errorf("discarding a never-published post: %d %s", rec.Code, rec.Body.String())
	}
	if rec := c.do("POST", postURL(id, "/archive"), nil); rec.Code != 422 || issueCodes(t, rec)["post"] != "not_published" {
		t.Errorf("archive a draft: %d", rec.Code)
	}
	if rec := c.do("POST", postURL(id, "/unarchive"), nil); rec.Code != 422 || issueCodes(t, rec)["post"] != "not_archived" {
		t.Errorf("unarchive a draft: %d", rec.Code)
	}
	if auditCount(t, w, "post.published", id) != 0 {
		t.Error("refusals are not audited")
	}

	// Publish version 1: readers see it, the slug is fixed afterwards.
	if rec := c.do("PUT", postURL(id, "/draft"), postBody(2, slug, "First", nil, []any{"intro"}, prose("Hello"))); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	rec = c.do("POST", postURL(id, "/publish"), obj{"lock_version": 3, "note": "  first cut  "})
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	d := data(t, rec)
	if d["status"] != "published" || d["lock_version"].(float64) != 0 || d["has_unpublished_changes"] != false || d["can_delete"] != false || d["slug_editable"] != false {
		t.Errorf("published: %v", d)
	}
	if code, body := get(t, reader, "/api/v1/posts/"+slug); code != 200 || data2(body)["title"] != "First" {
		t.Errorf("reader: %d", code)
	}
	if auditCount(t, w, "post.published", id) != 1 {
		t.Error("post.published once")
	}
	if rec := c.do("PUT", postURL(id, "/draft"), postBody(0, "other-slug", "Second", nil, []any{"intro"}, prose("Hello again"))); rec.Code != 200 || data(t, rec)["slug"] != slug || data(t, rec)["working_copy"].(obj)["slug"] != slug {
		t.Errorf("the live slug is kept: %d %s", rec.Code, rec.Body.String())
	}

	// A draft over a published post: readers still see the live version; discard drops it.
	if _, body := get(t, reader, "/api/v1/posts/"+slug); data2(body)["title"] != "First" {
		t.Error("a draft is invisible to readers")
	}
	if rec := c.do("DELETE", postURL(id, "/draft"), nil); rec.Code != 200 || data(t, rec)["has_unpublished_changes"] != false {
		t.Errorf("discard: %d %s", rec.Code, rec.Body.String())
	}
	if rec := c.do("DELETE", postURL(id, "/draft"), nil); rec.Code != 200 {
		t.Errorf("discarding nothing: %d", rec.Code)
	}
	if auditCount(t, w, "post.draft_discarded", id) != 1 {
		t.Error("post.draft_discarded once; discarding nothing writes nothing")
	}

	// Publish version 2.
	if rec := c.do("PUT", postURL(id, "/draft"), postBody(0, slug, "Second", nil, []any{"intro"}, prose("Hello again"), prose("More"))); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if rec := c.do("POST", postURL(id, "/publish"), obj{"lock_version": 1}); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	_, body := get(t, c, postURL(id, "/revisions"))
	revs := list(body["data"])
	if len(revs) != 2 || revs[0].(obj)["version"].(float64) != 2 || revs[1].(obj)["note"] != "first cut" || revs[1].(obj)["changes"].(obj)["initial"] != true {
		t.Fatalf("revisions: %v", body)
	}
	ch := revs[0].(obj)["changes"].(obj)
	if revs[0].(obj)["section_count"].(float64) != 2 || ch["initial"] != false || fmt.Sprint(ch["fields"]) != "[title]" {
		t.Errorf("changes: %v", ch)
	}

	// Restore version 1 into the draft only.
	if rec := c.do("POST", postURL(id, "/revisions/1/restore"), obj{"lock_version": 5}); rec.Code != 409 {
		t.Errorf("stale restore: %d", rec.Code)
	}
	if rec := c.do("POST", postURL(id, "/revisions/9/restore"), obj{"lock_version": 0}); rec.Code != 404 {
		t.Errorf("unknown version: %d", rec.Code)
	}
	rec = c.do("POST", postURL(id, "/revisions/1/restore"), obj{"lock_version": 0})
	if rec.Code != 200 || data(t, rec)["working_copy"].(obj)["title"] != "First" || data(t, rec)["lock_version"].(float64) != 1 {
		t.Fatalf("restore: %d %s", rec.Code, rec.Body.String())
	}
	if _, body := get(t, reader, "/api/v1/posts/"+slug); data2(body)["title"] != "Second" {
		t.Error("restoring changes the draft, not the live post")
	}
	if auditCount(t, w, "post.revision_restored", id) != 1 {
		t.Error("post.revision_restored once")
	}

	// Archive hides it everywhere readers look; unarchive brings the last published version back.
	rec = c.do("POST", postURL(id, "/archive"), nil)
	if rec.Code != 200 || data(t, rec)["status"] != "archived" {
		t.Fatalf("archive: %d %s", rec.Code, rec.Body.String())
	}
	if code, _ := get(t, reader, "/api/v1/posts/"+slug); code != 404 {
		t.Errorf("an archived post is 404 for readers: %d", code)
	}
	_, listed := get(t, reader, "/api/v1/posts?per_page=30")
	for _, p := range list(listed["data"]) {
		if p.(obj)["slug"] == slug {
			t.Error("an archived post is not in the public list")
		}
	}
	if rec := c.do("POST", postURL(id, "/archive"), nil); rec.Code != 422 || issueCodes(t, rec)["post"] != "not_published" {
		t.Errorf("archive twice: %d", rec.Code)
	}
	if rec := c.do("DELETE", postURL(id, ""), nil); rec.Code != 409 {
		t.Errorf("a published post is archived, never deleted: %d", rec.Code)
	}
	rec = c.do("POST", postURL(id, "/unarchive"), nil)
	if rec.Code != 200 || data(t, rec)["status"] != "published" {
		t.Fatalf("unarchive: %d %s", rec.Code, rec.Body.String())
	}
	if code, body := get(t, reader, "/api/v1/posts/"+slug); code != 200 || data2(body)["title"] != "Second" {
		t.Errorf("the last published version comes back: %d", code)
	}
	if rec := c.do("POST", postURL(id, "/unarchive"), nil); rec.Code != 422 || issueCodes(t, rec)["post"] != "not_archived" {
		t.Errorf("unarchive twice: %d", rec.Code)
	}
	for action, n := range map[string]int{"post.archived": 1, "post.unarchived": 1} {
		if got := auditCount(t, w, action, id); got != n {
			t.Errorf("%s: %d", action, got)
		}
	}
	// Publishing an archived post brings it back too.
	c.do("POST", postURL(id, "/archive"), nil)
	if rec := c.do("POST", postURL(id, "/publish"), obj{"lock_version": 1}); rec.Code != 200 || data(t, rec)["status"] != "published" {
		t.Errorf("republish: %d %s", rec.Code, rec.Body.String())
	}
}

func TestDeletingAPostAndTheAuditLabel(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	slug := newSlug()
	id := draftPost(t, c, slug)
	if rec := c.do("PUT", postURL(id, "/draft"), postBody(1, slug, "Doomed post title", nil, []any{}, prose("x"))); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if rec := c.do("DELETE", postURL(id, ""), nil); rec.Code != 204 {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
	if n := w.count(`SELECT (SELECT COUNT(*) FROM posts WHERE id = ?) + (SELECT COUNT(*) FROM post_drafts WHERE post_id = ?) + (SELECT COUNT(*) FROM post_sections WHERE post_id = ?)`, id, id, id); n != 0 {
		t.Errorf("the post, its draft and sections go together: %d", n)
	}
	if auditCount(t, w, "post.deleted", id) != 1 {
		t.Error("post.deleted once")
	}
	if rec := c.do("DELETE", postURL(id, ""), nil); rec.Code != 404 {
		t.Errorf("deleting twice: %d", rec.Code)
	}

	// An audit entry about a post is labelled with its title (the owner's acceptance criterion).
	kept := publishedPost(t, c, newSlug())
	_, body := get(t, c, fmt.Sprintf("/api/v1/admin/audit-logs?filter[subject_type]=post&filter[subject_id]=%d", kept))
	entries := list(body["data"])
	if len(entries) < 2 {
		t.Fatalf("entries: %v", body)
	}
	for _, e := range entries {
		subject := e.(obj)["subject"].(obj)
		if subject["type"] != "post" || !strings.HasPrefix(str(subject["label"]), "Post authoring-test-") {
			t.Errorf("a post entry shows its title: %v", subject)
		}
	}
}

func TestAdminPostList(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	slug := newSlug()
	id := publishedPost(t, c, slug)
	if rec := c.do("PUT", postURL(id, "/draft"), postBody(0, slug, "Edited title for list", nil, []any{"alpha", "beta"}, prose("a"), prose("b"))); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	other := draftPost(t, c, newSlug())

	_, body := get(t, c, "/api/v1/admin/content/posts?q="+slug)
	rows := list(body["data"])
	if len(rows) != 1 {
		t.Fatalf("q finds the slug: %v", body)
	}
	r := rows[0].(obj)
	if r["title"] != "Edited title for list" || r["status"] != "published" || r["has_unpublished_changes"] != true || r["section_count"].(float64) != 2 ||
		r["live"].(obj)["section_count"].(float64) != 1 || len(list(r["tags"])) != 2 || r["last_edited_by"] == nil || r["last_edited_at"] == nil || r["published_at"] == nil {
		t.Errorf("a row shows the draft's title, tags and section count, with the live count beside it (D102): %v", r)
	}
	meta := body["meta"].(obj)
	if meta["page"].(float64) != 1 || meta["per_page"].(float64) != 20 || meta["total"].(float64) != 1 || meta["last_page"].(float64) != 1 {
		t.Errorf("meta: %v", meta)
	}
	_, body = get(t, c, "/api/v1/admin/content/posts?filter[status]=draft&filter[has_draft]=true&per_page=50")
	found := false
	for _, p := range list(body["data"]) {
		if uint64(p.(obj)["id"].(float64)) == other {
			found = true
		}
		if p.(obj)["status"] != "draft" || p.(obj)["has_unpublished_changes"] != true {
			t.Errorf("filters: %v", p)
		}
	}
	if !found {
		t.Error("the draft post is listed")
	}
	_, body = get(t, c, "/api/v1/admin/content/posts?filter[has_draft]=false&per_page=50")
	for _, p := range list(body["data"]) {
		if p.(obj)["has_unpublished_changes"] != false {
			t.Errorf("has_draft=false: %v", p)
		}
	}
	if code, _ := get(t, c, "/api/v1/admin/content/posts?per_page=51"); code != 422 {
		t.Errorf("per_page above 50: %d", code)
	}
}

func TestMediaUpload(t *testing.T) {
	w := authoringWorld(t)
	c, adminID := adminOf(t, w)

	rec := c.uploadWith("/api/v1/admin/content/media", map[string]string{"alt": "  A wide picture  "}, "image", pngOf(2400, 800))
	if rec.Code != 201 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	m := data(t, rec)
	if m["alt"] != "A wide picture" || m["width"].(float64) != 1600 || m["height"].(float64) != 533 || m["size_bytes"].(float64) < 1 || m["created_at"] == nil {
		t.Errorf("trimmed alt, at most 1600 px wide: %v", m)
	}
	var uploader uint64
	var path string
	if err := w.db.QueryRow(`SELECT uploaded_by, path FROM lesson_media WHERE uuid = ?`, m["id"]).Scan(&uploader, &path); err != nil || uploader != adminID || !strings.HasPrefix(path, "lesson-media/") || !strings.HasSuffix(path, ".webp") {
		t.Errorf("stored: %d %q %v", uploader, path, err)
	}
	// The stored file is a WebP at most 1600 px wide.
	file := newClient(t, w.h).do("GET", strings.TrimPrefix(str(m["url"]), "http://localhost:8000"), nil)
	if file.Code != 200 {
		t.Fatalf("the file is served: %d", file.Code)
	}
	cfg, err := webp.DecodeConfig(bytes.NewReader(file.Body.Bytes()))
	if err != nil || cfg.Width != 1600 || cfg.Height != 533 {
		t.Errorf("a WebP of 1600 by 533: %v %v", cfg, err)
	}
	var mediaID uint64
	_ = w.db.QueryRow(`SELECT id FROM lesson_media WHERE uuid = ?`, m["id"]).Scan(&mediaID)
	if auditCount(t, w, "media.uploaded", mediaID) != 1 {
		t.Error("media.uploaded once")
	}
	// The list: newest first, 24 a page, with the E4 meta; the label of the audit entry is the alt text.
	_, body := get(t, c, "/api/v1/admin/content/media")
	rows := list(body["data"])
	if len(rows) == 0 || rows[0].(obj)["id"] != m["id"] || body["meta"].(obj)["per_page"].(float64) != 24 {
		t.Errorf("list: %v", body)
	}
	_, logs := get(t, c, fmt.Sprintf("/api/v1/admin/audit-logs?filter[subject_type]=media&filter[subject_id]=%d", mediaID))
	if e := list(logs["data"]); len(e) != 1 || e[0].(obj)["subject"].(obj)["label"] != "A wide picture" {
		t.Errorf("a media entry shows its alt: %v", logs)
	}

	// A small image keeps its size; the exact limits are accepted.
	if rec := c.uploadWith("/api/v1/admin/content/media", map[string]string{"alt": "abc"}, "image", pngOf(64, 64)); rec.Code != 201 || data(t, rec)["width"].(float64) != 64 {
		t.Errorf("64 px and a 3 character alt: %d %s", rec.Code, rec.Body.String())
	}

	var gifLike bytes.Buffer
	_ = png.Encode(&gifLike, image.NewNRGBA(image.Rect(0, 0, 100, 100)))
	before := w.count(`SELECT COUNT(*) FROM lesson_media`)
	audits := w.count(`SELECT COUNT(*) FROM admin_audit_logs WHERE action = 'media.uploaded'`)
	for name, tc := range map[string]struct {
		alt, field string
		data       []byte
		path, code string
	}{
		"no file":         {"A picture", "", nil, "image", "required"},
		"too large":       {"A picture", "image", bytes.Repeat([]byte{1}, 5<<20+1), "image", "max_size"},
		"not an image":    {"A picture", "image", []byte("hello"), "image", "image"},
		"an svg":          {"A picture", "image", []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`), "image", "image"},
		"too small":       {"A picture", "image", pngOf(63, 200), "image", "image_dimensions"},
		"too wide":        {"A picture", "image", picture(6001, 1, func(b *bytes.Buffer, i image.Image) { _ = png.Encode(b, i) }), "image", "image_dimensions"},
		"a truncated one": {"A picture", "image", pngOf(200, 200)[:60], "image", "image"},
		"no alt":          {"", "image", pngOf(100, 100), "alt", "required"},
		"a blank alt":     {"   ", "image", pngOf(100, 100), "alt", "required"},
		"a short alt":     {" ab ", "image", pngOf(100, 100), "alt", "min_length"},
		"a long alt":      {strings.Repeat("a", 251), "image", pngOf(100, 100), "alt", "max_length"},
	} {
		// Refusals count toward the uploads limit, so each case is its own admin.
		other, _ := adminOf(t, w)
		rec := other.uploadWith("/api/v1/admin/content/media", map[string]string{"alt": tc.alt}, tc.field, tc.data)
		if rec.Code != 422 || issueCodes(t, rec)[tc.path] != tc.code {
			t.Errorf("%s: %d %s (want %s on %s)", name, rec.Code, rec.Body.String(), tc.code, tc.path)
		}
	}
	// Every problem is reported together.
	rec = c.uploadWith("/api/v1/admin/content/media", map[string]string{"alt": "x"}, "image", []byte("nope"))
	if got := issueCodes(t, rec); rec.Code != 422 || got["image"] != "image" || got["alt"] != "min_length" {
		t.Errorf("%d %v", rec.Code, got)
	}
	if w.count(`SELECT COUNT(*) FROM lesson_media`) != before || w.count(`SELECT COUNT(*) FROM admin_audit_logs WHERE action = 'media.uploaded'`) != audits {
		t.Error("a refused upload stores and audits nothing")
	}
}

func TestMediaUploadsHaveTheirOwnLimit(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	img := pngOf(80, 80)
	for i := range 10 {
		if rec := c.uploadWith("/api/v1/admin/content/media", map[string]string{"alt": "Limit test"}, "image", img); rec.Code != 201 {
			t.Fatalf("upload %d: %d %s", i+1, rec.Code, rec.Body.String())
		}
	}
	if rec := c.uploadWith("/api/v1/admin/content/media", map[string]string{"alt": "Limit test"}, "image", img); rec.Code != 429 {
		t.Fatalf("the 11th a minute: %d", rec.Code)
	}
	// The admin limit is separate: other admin routes still answer.
	if code, _ := get(t, c, "/api/v1/admin/content/media"); code != 200 {
		t.Errorf("listing: %d", code)
	}
}
