package app

import (
	"context"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	contentfiles "cybercompass/content"
	"cybercompass/internal/platform/events"
	sharedevents "cybercompass/internal/shared/events"
	"cybercompass/testkit"
)

// The rules are ARCHITECTURE §6.7. The authoring tests change content, so they run over a copy of
// the curriculum of their own (a database the other tests never read).
var (
	authoringOnce sync.Once
	authoringErr  error
	slugCounter   atomic.Uint32
)

func authoringWorld(t *testing.T) *world {
	t.Helper()
	db := testkit.NewExtraDB(t, "authoring")
	dir, err := os.MkdirTemp("", "authoring-uploads")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	transfers, err := os.MkdirTemp("", "authoring-transfers")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(transfers) })
	w := newWorldOn(t, map[string]string{"UPLOADS_ROOT": dir, "TRANSFERS_ROOT": transfers}, db)
	authoringOnce.Do(func() {
		authoringErr = w.app.ImportContent(context.Background(), contentfiles.FS, false, io.Discard)
	})
	if authoringErr != nil {
		t.Fatal(authoringErr)
	}
	return w
}

func newSlug() string { return fmt.Sprintf("authoring-test-%d", slugCounter.Add(1)) }

// firstChapter is a chapter with its course and its course's slug.
func firstChapter(t *testing.T, w *world) (chapter, course uint64, courseSlug string) {
	t.Helper()
	err := w.db.QueryRow(`SELECT ch.id, c.id, c.slug FROM course_chapters ch JOIN courses c ON c.id = ch.course_id WHERE c.is_published = 1 ORDER BY c.id, ch.position LIMIT 1`).Scan(&chapter, &course, &courseSlug)
	if err != nil {
		t.Fatal(err)
	}
	return
}

func data(t *testing.T, rec *httptest.ResponseRecorder) obj {
	t.Helper()
	return decode[obj](t, rec)["data"].(obj)
}

func auditCount(t *testing.T, w *world, action string, subject uint64) int {
	t.Helper()
	return w.count(`SELECT COUNT(*) FROM admin_audit_logs WHERE action = ? AND subject_id = ?`, action, subject)
}

func prose(text string) obj {
	return obj{"type": "prose", "heading": "Intro", "payload": obj{"text": text}}
}

// copyBody is a valid working copy for a lesson in a chapter.
func copyBody(lock any, chapter uint64, slug, title string, sections ...obj) obj {
	list := []any{}
	for _, s := range sections {
		list = append(list, s)
	}
	return obj{
		"lock_version": lock, "chapter_id": chapter, "slug": slug, "title": title, "summary": "A summary.",
		"estimated_minutes": 5, "objectives": []any{"Learn it"}, "key_takeaways": []any{}, "resources": []any{}, "sections": list,
	}
}

// draftLesson creates a lesson through the API and returns its id.
func draftLesson(t *testing.T, c *client, chapter uint64, slug string) uint64 {
	t.Helper()
	rec := c.do("POST", "/api/v1/admin/content/lessons", obj{"chapter_id": chapter, "title": "A new lesson", "slug": slug})
	if rec.Code != 201 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	return uint64(data(t, rec)["id"].(float64))
}

func lessonURL(id uint64, rest string) string {
	return fmt.Sprintf("/api/v1/admin/content/lessons/%d%s", id, rest)
}

// publishNew creates and publishes a one-section lesson.
func publishNew(t *testing.T, c *client, chapter uint64, slug string) uint64 {
	t.Helper()
	id := draftLesson(t, c, chapter, slug)
	if rec := c.do("PUT", lessonURL(id, "/draft"), copyBody(1, chapter, slug, "Published "+slug, prose("Hello"))); rec.Code != 200 {
		t.Fatalf("save: %d %s", rec.Code, rec.Body.String())
	}
	if rec := c.do("POST", lessonURL(id, "/publish"), obj{"lock_version": 2}); rec.Code != 200 {
		t.Fatalf("publish: %d %s", rec.Code, rec.Body.String())
	}
	return id
}

func TestAuthoringRoutesAreForAdminsOnly(t *testing.T) {
	w := authoringWorld(t)
	guest := newClient(t, w.h)
	learner, _ := signedIn(t, w)
	admin, _ := adminOf(t, w)
	body := obj{"lock_version": 0, "title": "x", "chapter_ids": []int{1}, "lesson_ids": []int{1}, "chapter_id": 1, "slug": "x"}
	for _, r := range [][2]string{
		{"GET", "/block-types"}, {"GET", "/courses"}, {"POST", "/courses"}, {"GET", "/courses/1"}, {"PATCH", "/courses/1"},
		{"PUT", "/courses/1/published"}, {"GET", "/course-options"}, {"POST", "/courses/1/chapters"}, {"PATCH", "/chapters/1"},
		{"PUT", "/courses/1/chapters/order"}, {"PUT", "/chapters/1/lessons/order"}, {"GET", "/lessons"}, {"POST", "/lessons"},
		{"GET", "/lessons/1"}, {"PUT", "/lessons/1/draft"}, {"DELETE", "/lessons/1/draft"}, {"POST", "/lessons/1/publish"},
		{"POST", "/lessons/1/archive"}, {"DELETE", "/lessons/1"}, {"POST", "/lessons/bulk"}, {"GET", "/lessons/1/revisions"}, {"POST", "/lessons/1/revisions/1/restore"},
	} {
		path := "/api/v1/admin/content" + r[1]
		if rec := guest.do(r[0], path, body); rec.Code != 401 {
			t.Errorf("guest %s %s: %d", r[0], path, rec.Code)
		}
		if rec := learner.do(r[0], path, body); rec.Code != 403 {
			t.Errorf("learner %s %s: %d %s", r[0], path, rec.Code, rec.Body.String())
		}
	}
	if code, _ := get(t, admin, "/api/v1/admin/content/lessons/999999"); code != 404 {
		t.Errorf("unknown lesson: %d", code)
	}
}

func TestBlockTypesAndCourses(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	_, body := get(t, c, "/api/v1/admin/content/block-types")
	types := list(body["data"])
	if len(types) != 22 { // zoom retired (D105)
		t.Fatalf("%d block types", len(types))
	}
	for _, it := range types {
		bt := it.(obj)
		if str(bt["label"]) == "" || str(bt["editor"]) == "" || bt["schema"] == nil || bt["example"] == nil {
			t.Errorf("incomplete %v", bt["key"])
		}
		if bt["key"] == "diagram" {
			keys := list(bt["diagram_keys"])
			if len(keys) != 1 || keys[0] != "cia-triad" {
				t.Errorf("diagram keys %v (legacy keys are not offered)", keys)
			}
		}
	}
	_, body = get(t, c, "/api/v1/admin/content/courses")
	courses := list(body["data"])
	if len(courses) == 0 {
		t.Fatal("no courses")
	}
	chapters := list(courses[0].(obj)["chapters"])
	if len(chapters) == 0 || list(chapters[0].(obj)["lessons"]) == nil {
		t.Fatalf("a course holds its chapters and lessons: %v", courses[0])
	}
}

func TestCreatingALessonMakesAnInvisibleDraft(t *testing.T) {
	w := authoringWorld(t)
	admin, adminID := adminOf(t, w)
	learner, _ := signedIn(t, w)
	chapter, _, _ := firstChapter(t, w)
	slug := newSlug()

	rec := admin.do("POST", "/api/v1/admin/content/lessons", obj{"chapter_id": chapter, "title": "  Padded  ", "slug": slug})
	if rec.Code != 201 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	d := data(t, rec)
	id := uint64(d["id"].(float64))
	if d["status"] != "draft" || d["lock_version"].(float64) != 1 || d["slug_editable"] != true || d["has_unpublished_changes"] != true || d["can_delete"] != true {
		t.Errorf("a new lesson: %v", d)
	}
	if wc := d["working_copy"].(obj); wc["title"] != "Padded" || wc["estimated_minutes"].(float64) != 10 || wc["summary"] != "" {
		t.Errorf("working copy: %v", wc)
	}
	if auditCount(t, w, "lesson.created", id) != 1 {
		t.Error("lesson.created is audited once")
	}
	if code, _ := get(t, learner, "/api/v1/lessons/"+slug); code != 404 {
		t.Errorf("learners never see a draft lesson: %d", code)
	}
	var created, updated uint64
	if err := w.db.QueryRow(`SELECT created_by, updated_by FROM lessons WHERE id = ?`, id).Scan(&created, &updated); err != nil || created != adminID || updated != adminID {
		t.Errorf("admin-owned: %d %d %v", created, updated, err)
	}
	// It joins the end of its chapter.
	var pos, max int
	_ = w.db.QueryRow(`SELECT position FROM lessons WHERE id = ?`, id).Scan(&pos)
	_ = w.db.QueryRow(`SELECT MAX(position) FROM lessons WHERE course_chapter_id = ? AND position < 10000`, chapter).Scan(&max)
	if pos != max {
		t.Errorf("position %d, last %d", pos, max)
	}

	// Refusals write nothing.
	before := w.count(`SELECT COUNT(*) FROM admin_audit_logs WHERE action = 'lesson.created'`)
	rec = admin.do("POST", "/api/v1/admin/content/lessons", obj{"chapter_id": chapter, "title": " ", "slug": slug})
	issues := issueCodes(t, rec)
	if rec.Code != 422 || issues["slug"] != "slug_taken" || issues["title"] != "required" {
		t.Errorf("%d %v", rec.Code, issues)
	}
	rec = admin.do("POST", "/api/v1/admin/content/lessons", obj{"chapter_id": 999999, "title": "T", "slug": "Not A Slug"})
	issues = issueCodes(t, rec)
	if rec.Code != 422 || issues["chapter_id"] != "unknown_chapter" || issues["slug"] != "pattern" {
		t.Errorf("%d %v", rec.Code, issues)
	}
	if w.count(`SELECT COUNT(*) FROM admin_audit_logs WHERE action = 'lesson.created'`) != before {
		t.Error("a refused create is not audited")
	}
}

func TestSavingADraftValidatesByBodyPathAndNeverAudits(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	slug := newSlug()
	id := draftLesson(t, c, chapter, slug)
	other := draftLesson(t, c, chapter, newSlug())
	var foreign string
	good := copyBody(1, chapter, slug, "Fine", prose("One"))
	if rec := c.do("PUT", lessonURL(other, "/draft"), copyBody(1, chapter, newSlug(), "Other", prose("Two"))); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if rec := c.do("POST", lessonURL(other, "/publish"), obj{"lock_version": 2}); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if err := w.db.QueryRow(`SELECT uuid FROM lesson_sections WHERE lesson_id = ?`, other).Scan(&foreign); err != nil {
		t.Fatal(err)
	}

	bad := copyBody(1, 999999, "ignored", "", prose("ok"), obj{"type": "prose", "payload": obj{}}, obj{"type": "nope", "payload": obj{}},
		obj{"id": "not-a-uuid", "type": "prose", "payload": obj{"text": "x"}},
		obj{"id": foreign, "type": "prose", "payload": obj{"text": "x"}},
		prose("six"),
		obj{"id": "11111111-1111-4111-8111-111111111111", "type": "prose", "payload": obj{"text": "x"}},
		obj{"id": "11111111-1111-4111-8111-111111111111", "type": "prose", "payload": obj{"text": "y"}})
	bad["estimated_minutes"] = 0
	bad["objectives"] = []any{"fine", " "}
	bad["resources"] = []any{obj{"label": "L", "url": "http://insecure.example"}}
	rec := c.do("PUT", lessonURL(id, "/draft"), bad)
	if rec.Code != 422 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	got := issueCodes(t, rec)
	for path, code := range map[string]string{
		"chapter_id": "unknown_chapter", "title": "required", "estimated_minutes": "minimum", "objectives.1": "required",
		"resources.0.url": "format", "sections.1.payload.text": "required", "sections.2.type": "enum", "sections.3.id": "format",
		"sections.4.id": "foreign_section", "sections.7.id": "duplicate_id",
	} {
		if got[path] == "" || (code != "required" && got[path] != code) {
			t.Errorf("%s: want %s, got %q (all: %v)", path, code, got[path], got)
		}
	}
	if w.count(`SELECT lock_version FROM lesson_drafts WHERE lesson_id = ?`, id) != 1 {
		t.Error("a refused save keeps the draft as it was")
	}

	missing := copyBody(1, chapter, slug, "Fine", obj{"type": "media", "payload": obj{"media": "00000000-0000-4000-8000-000000000000", "caption": "c"}})
	if rec := c.do("PUT", lessonURL(id, "/draft"), missing); rec.Code != 422 || issueCodes(t, rec)["sections.0.payload.media"] != "missing_media" {
		t.Errorf("a missing image: %d %s", rec.Code, rec.Body.String())
	}
	rec = c.do("PUT", lessonURL(id, "/draft"), good)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	d := data(t, rec)
	secs := d["working_copy"].(obj)["sections"].([]any)
	sid := str(secs[0].(obj)["id"])
	if d["lock_version"].(float64) != 2 || len(sid) != 36 {
		t.Errorf("lock %v, section id %q (a new section gets a UUID)", d["lock_version"], sid)
	}
	if len(list(d["preview_sections"])) != 1 {
		t.Error("the preview holds the working copy's sections")
	}
	// The section keeps its id through the next save.
	good2 := copyBody(2, chapter, slug, "Fine again", obj{"id": sid, "type": "prose", "payload": obj{"text": "One"}})
	rec = c.do("PUT", lessonURL(id, "/draft"), good2)
	if rec.Code != 200 || str(data(t, rec)["working_copy"].(obj)["sections"].([]any)[0].(obj)["id"]) != sid {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if w.count(`SELECT COUNT(*) FROM admin_audit_logs WHERE subject_id = ? AND action LIKE 'lesson.%'`, id) != 1 {
		t.Error("only lesson.created is audited; draft saves never are")
	}
	// Stale lock: 409, and the draft is untouched.
	rec = c.do("PUT", lessonURL(id, "/draft"), copyBody(3, chapter, slug, "Stale", prose("x")))
	if rec.Code != 200 {
		t.Fatalf("%d", rec.Code)
	}
	rec = c.do("PUT", lessonURL(id, "/draft"), copyBody(3, chapter, slug, "Stale again", prose("x")))
	if rec.Code != 409 || problemCode(t, rec) != "conflict" {
		t.Errorf("stale lock: %d", rec.Code)
	}
	var title string
	_ = w.db.QueryRow(`SELECT JSON_UNQUOTE(JSON_EXTRACT(snapshot, '$.title')) FROM lesson_drafts WHERE lesson_id = ?`, id).Scan(&title)
	if title != "Stale" {
		t.Errorf("draft title %q", title)
	}
}

func TestPublishingAndItsPreconditions(t *testing.T) {
	w := authoringWorld(t)
	c, adminID := adminOf(t, w)
	learner, _ := signedIn(t, w)
	chapter, _, courseSlug := firstChapter(t, w)
	slug := newSlug()
	id := draftLesson(t, c, chapter, slug)

	var raised []uint64
	events.On(w.svc.Events, func(ctx context.Context, e sharedevents.LessonPublished) error {
		var status string
		_ = w.db.QueryRowContext(ctx, `SELECT status FROM lessons WHERE id = ?`, e.LessonID).Scan(&status)
		if status != "published" {
			t.Errorf("LessonPublished must follow the commit, status is %q", status)
		}
		raised = append(raised, e.LessonID)
		return nil
	})

	// A summary and a section are needed; nothing changes when refused.
	rec := c.do("POST", lessonURL(id, "/publish"), obj{"lock_version": 1})
	got := issueCodes(t, rec)
	if rec.Code != 422 || got["summary"] != "required" || got["sections"] != "min_items" {
		t.Errorf("%d %v", rec.Code, got)
	}
	if w.count(`SELECT COUNT(*) FROM lesson_revisions WHERE lesson_id = ?`, id) != 0 || auditCount(t, w, "lesson.published", id) != 0 {
		t.Error("a refused publish writes nothing")
	}
	if rec := c.do("POST", lessonURL(id, "/publish"), obj{"lock_version": 7}); rec.Code != 409 {
		t.Errorf("stale lock: %d", rec.Code)
	}

	body := copyBody(1, chapter, slug, "Publish me", prose("Hello"))
	body["architecture"] = nil
	if rec := c.do("PUT", lessonURL(id, "/draft"), body); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if code, _ := get(t, learner, "/api/v1/lessons/"+slug); code != 404 {
		t.Error("still a draft for learners")
	}
	// Publish through the service so the event is observable (the router has a bus of its own).
	if err := w.svc.Authoring.Publish(context.Background(), adminID, id, 2, "  first  "); err != nil {
		t.Fatal(err)
	}
	if len(raised) != 1 || raised[0] != id {
		t.Errorf("LessonPublished raised %v", raised)
	}
	rec = c.do("GET", lessonURL(id, ""), nil)
	d := data(t, rec)
	if d["status"] != "published" || d["has_unpublished_changes"] != false || d["lock_version"].(float64) != 0 || d["slug_editable"] != false || d["published_at"] == nil {
		t.Errorf("after publishing: %v", d)
	}
	if w.count(`SELECT COUNT(*) FROM lesson_revisions WHERE lesson_id = ? AND version = 1 AND note = 'first'`, id) != 1 || w.count(`SELECT COUNT(*) FROM lesson_drafts WHERE lesson_id = ?`, id) != 0 {
		t.Error("revision 1 with the trimmed note, draft dropped")
	}
	if auditCount(t, w, "lesson.published", id) != 1 {
		t.Error("lesson.published is audited once")
	}
	if code, body := get(t, learner, "/api/v1/lessons/"+slug); code != 200 || str(body["data"].(obj)["title"]) != "Publish me" {
		t.Errorf("learners see it: %d", code)
	}
	if _, body := get(t, learner, "/api/v1/courses/"+courseSlug); !strings.Contains(fmt.Sprint(body), slug) {
		t.Error("the course page lists the lesson")
	}

	// A second publication writes revision 2 and does not raise the event again.
	kept := data(t, c.do("GET", lessonURL(id, ""), nil))["working_copy"].(obj)["sections"].([]any)
	second2 := copyBody(0, chapter, "ignored-after-publish", "Second title", prose("More"))
	second2["sections"] = append(kept, prose("More"))
	if rec := c.do("PUT", lessonURL(id, "/draft"), second2); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if err := w.svc.Authoring.Publish(context.Background(), adminID, id, 1, ""); err != nil {
		t.Fatal(err)
	}
	if len(raised) != 1 {
		t.Errorf("republishing raises nothing: %v", raised)
	}
	var live string
	_ = w.db.QueryRow(`SELECT slug FROM lessons WHERE id = ?`, id).Scan(&live)
	if live != slug {
		t.Errorf("a published slug is kept: %q", live)
	}

	// Revisions: newest first, each against the one before.
	_, body2 := get(t, c, lessonURL(id, "/revisions"))
	revs := list(body2["data"])
	if len(revs) != 2 || revs[0].(obj)["version"].(float64) != 2 || revs[1].(obj)["note"] != "first" {
		t.Fatalf("revisions: %v", revs)
	}
	first := revs[1].(obj)["changes"].(obj)
	if first["initial"] != true || first["sections"].(obj)["added"].(float64) != 1 {
		t.Errorf("initial: %v", first)
	}
	second := revs[0].(obj)["changes"].(obj)
	secs := second["sections"].(obj)
	if second["initial"] != false || fmt.Sprint(second["fields"]) != "[title]" || secs["added"].(float64) != 1 || secs["edited"].(float64) != 0 || secs["reordered"] != false {
		t.Errorf("second: %v", second)
	}
}

func TestRestoreGoesIntoTheDraftOnly(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	learner, _ := signedIn(t, w)
	chapter, _, _ := firstChapter(t, w)
	slug := newSlug()
	id := publishNew(t, c, chapter, slug) // revision 1: "Published <slug>"
	if rec := c.do("PUT", lessonURL(id, "/draft"), copyBody(0, chapter, slug, "Version two", prose("Hello"))); rec.Code != 200 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := c.do("POST", lessonURL(id, "/publish"), obj{"lock_version": 1}); rec.Code != 200 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := c.do("POST", lessonURL(id, "/revisions/9/restore"), obj{"lock_version": 0}); rec.Code != 404 {
		t.Errorf("unknown version: %d", rec.Code)
	}
	if rec := c.do("POST", lessonURL(id, "/revisions/1/restore"), obj{"lock_version": 3}); rec.Code != 409 {
		t.Errorf("stale lock: %d", rec.Code)
	}
	rec := c.do("POST", lessonURL(id, "/revisions/1/restore"), obj{"lock_version": 0})
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	d := data(t, rec)
	if d["has_unpublished_changes"] != true || d["lock_version"].(float64) != 1 || d["working_copy"].(obj)["title"] != "Published "+slug {
		t.Errorf("restored into the draft: %v", d["working_copy"])
	}
	if _, body := get(t, learner, "/api/v1/lessons/"+slug); str(body["data"].(obj)["title"]) != "Version two" {
		t.Error("the live lesson is unchanged until the draft is published")
	}
	if auditCount(t, w, "lesson.revision_restored", id) != 1 {
		t.Error("lesson.revision_restored is audited once")
	}
	if w.count(`SELECT COUNT(*) FROM lesson_revisions WHERE lesson_id = ?`, id) != 2 {
		t.Error("restoring writes no revision")
	}
}

func TestDiscardingADraft(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	fresh := draftLesson(t, c, chapter, newSlug())
	rec := c.do("DELETE", lessonURL(fresh, "/draft"), nil)
	if rec.Code != 422 || issueCodes(t, rec)["lesson"] != "never_published" {
		t.Errorf("never published: %d %s", rec.Code, rec.Body.String())
	}
	id := publishNew(t, c, chapter, newSlug())
	if rec := c.do("DELETE", lessonURL(id, "/draft"), nil); rec.Code != 200 || auditCount(t, w, "lesson.draft_discarded", id) != 0 {
		t.Errorf("no draft: a no-op that writes nothing (%d)", rec.Code)
	}
	if rec := c.do("PUT", lessonURL(id, "/draft"), copyBody(0, chapter, "x", "Edited", prose("Hello"))); rec.Code != 200 {
		t.Fatalf("%d", rec.Code)
	}
	rec = c.do("DELETE", lessonURL(id, "/draft"), nil)
	d := data(t, rec)
	if rec.Code != 200 || d["has_unpublished_changes"] != false || d["lock_version"].(float64) != 0 || auditCount(t, w, "lesson.draft_discarded", id) != 1 {
		t.Errorf("discard: %d %v", rec.Code, d)
	}
}

func TestArchivingHidesAndPublishingBringsBack(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	learner, _ := signedIn(t, w)
	chapter, _, courseSlug := firstChapter(t, w)
	fresh := draftLesson(t, c, chapter, newSlug())
	if rec := c.do("POST", lessonURL(fresh, "/archive"), nil); rec.Code != 422 || issueCodes(t, rec)["lesson"] != "not_published" || auditCount(t, w, "lesson.archived", fresh) != 0 {
		t.Errorf("only a published lesson: %d", rec.Code)
	}
	slug := newSlug()
	id := publishNew(t, c, chapter, slug)
	if rec := c.do("POST", lessonURL(id, "/archive"), nil); rec.Code != 200 || data(t, rec)["status"] != "archived" {
		t.Fatalf("archive: %d", rec.Code)
	}
	if auditCount(t, w, "lesson.archived", id) != 1 {
		t.Error("lesson.archived is audited once")
	}
	if code, _ := get(t, learner, "/api/v1/lessons/"+slug); code != 404 {
		t.Errorf("an archived lesson is gone for learners: %d", code)
	}
	if _, body := get(t, learner, "/api/v1/courses/"+courseSlug); strings.Contains(fmt.Sprint(body), slug) {
		t.Error("the course page leaves it out")
	}
	if rec := c.do("POST", lessonURL(id, "/publish"), obj{"lock_version": 0}); rec.Code != 200 || data(t, rec)["status"] != "published" {
		t.Fatalf("republish: %d", rec.Code)
	}
	if code, _ := get(t, learner, "/api/v1/lessons/"+slug); code != 200 {
		t.Errorf("back for learners: %d", code)
	}
	if w.count(`SELECT COUNT(*) FROM lesson_revisions WHERE lesson_id = ?`, id) != 2 {
		t.Error("republishing writes a revision")
	}
}

func TestDeleteRules(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	_, learnerID := signedIn(t, w)
	chapter, _, _ := firstChapter(t, w)

	published := publishNew(t, c, chapter, newSlug())
	if rec := c.do("DELETE", lessonURL(published, ""), nil); rec.Code != 409 {
		t.Errorf("published: %d", rec.Code)
	}
	withProgress := draftLesson(t, c, chapter, newSlug())
	mustExec(t, w, `INSERT INTO lesson_progress (user_id, lesson_id, status, started_at, created_at, updated_at) VALUES (?, ?, 'started', NOW(), NOW(), NOW())`, learnerID, withProgress)
	if rec := c.do("DELETE", lessonURL(withProgress, ""), nil); rec.Code != 409 {
		t.Errorf("progress: %d", rec.Code)
	}
	linked := draftLesson(t, c, chapter, newSlug())
	mustExec(t, w, `INSERT INTO topic_lessons (topic_id, lesson_id, position, is_required) SELECT id, ?, 99, 1 FROM topics LIMIT 1`, linked)
	if rec := c.do("DELETE", lessonURL(linked, ""), nil); rec.Code != 409 || data(t, c.do("GET", lessonURL(linked, ""), nil))["can_delete"] != false {
		t.Errorf("topic link: %d", rec.Code)
	}
	for _, id := range []uint64{published, withProgress, linked} {
		if auditCount(t, w, "lesson.deleted", id) != 0 {
			t.Error("a refused delete is not audited")
		}
	}
	free := draftLesson(t, c, chapter, newSlug())
	if rec := c.do("DELETE", lessonURL(free, ""), nil); rec.Code != 204 {
		t.Fatalf("free: %d", rec.Code)
	}
	if w.count(`SELECT COUNT(*) FROM lessons WHERE id = ?`, free) != 0 || w.count(`SELECT COUNT(*) FROM lesson_drafts WHERE lesson_id = ?`, free) != 0 {
		t.Error("the lesson and its draft are gone")
	}
	if auditCount(t, w, "lesson.deleted", free) != 1 {
		t.Error("lesson.deleted is audited once")
	}
	var changes string
	_ = w.db.QueryRow(`SELECT changes FROM admin_audit_logs WHERE action = 'lesson.deleted' AND subject_id = ?`, free).Scan(&changes)
	if !strings.Contains(changes, "A new lesson") {
		t.Errorf("the audit entry keeps the title: %s", changes)
	}
}

func TestAPublishedLessonCanChangeChapter(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	var from, to uint64
	if err := w.db.QueryRow(`SELECT a.id, b.id FROM course_chapters a JOIN course_chapters b ON b.course_id = a.course_id AND b.id <> a.id ORDER BY a.id LIMIT 1`).Scan(&from, &to); err != nil {
		t.Skip("needs a course with two chapters")
	}
	id := publishNew(t, c, from, newSlug())
	var slug string
	_ = w.db.QueryRow(`SELECT slug FROM lessons WHERE id = ?`, id).Scan(&slug)
	if rec := c.do("PUT", lessonURL(id, "/draft"), copyBody(0, to, slug, "Moved", prose("Hello"))); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if rec := c.do("POST", lessonURL(id, "/publish"), obj{"lock_version": 1}); rec.Code != 200 {
		t.Fatalf("%d", rec.Code)
	}
	var chapter uint64
	var pos, max int
	_ = w.db.QueryRow(`SELECT course_chapter_id, position FROM lessons WHERE id = ?`, id).Scan(&chapter, &pos)
	_ = w.db.QueryRow(`SELECT MAX(position) FROM lessons WHERE course_chapter_id = ?`, to).Scan(&max)
	if chapter != to || pos != max {
		t.Errorf("chapter %d position %d (last %d)", chapter, pos, max)
	}
}

func TestCourseStructure(t *testing.T) {
	w := authoringWorld(t)
	c, adminID := adminOf(t, w)
	_, course, _ := firstChapter(t, w)

	url := fmt.Sprintf("/api/v1/admin/content/courses/%d/chapters", course)
	rec := c.do("POST", url, obj{"title": "  Brand new chapter "})
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	var chapter uint64
	var title string
	if err := w.db.QueryRow(`SELECT id, title FROM course_chapters WHERE course_id = ? ORDER BY position DESC LIMIT 1`, course).Scan(&chapter, &title); err != nil || title != "Brand new chapter" {
		t.Fatalf("added at the end: %q %v", title, err)
	}
	if auditCount(t, w, "chapter.created", chapter) != 1 {
		t.Error("chapter.created audited")
	}
	if rec := c.do("POST", url, obj{"title": " "}); rec.Code != 422 {
		t.Errorf("empty title: %d", rec.Code)
	}

	curl := fmt.Sprintf("/api/v1/admin/content/chapters/%d", chapter)
	if rec := c.do("PATCH", curl, obj{"title": "Brand new chapter"}); rec.Code != 200 || auditCount(t, w, "chapter.renamed", chapter) != 0 {
		t.Errorf("the same title is a no-op: %d", rec.Code)
	}
	if rec := c.do("PATCH", curl, obj{"title": "Renamed"}); rec.Code != 200 || auditCount(t, w, "chapter.renamed", chapter) != 1 {
		t.Errorf("rename: %d", rec.Code)
	}

	// Order the chapters: the set must match.
	var ids []uint64
	rows, err := w.db.Query(`SELECT id FROM course_chapters WHERE course_id = ? ORDER BY position`, course)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uint64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	order := fmt.Sprintf("/api/v1/admin/content/courses/%d/chapters/order", course)
	if rec := c.do("PUT", order, obj{"chapter_ids": ids[1:]}); rec.Code != 422 || issueCodes(t, rec)["chapter_ids"] != "set_mismatch" {
		t.Errorf("missing a chapter: %d", rec.Code)
	}
	if rec := c.do("PUT", order, obj{"chapter_ids": append(append([]uint64{}, ids[:len(ids)-1]...), ids[0])}); rec.Code != 422 {
		t.Errorf("a repeated chapter: %d", rec.Code)
	}
	if rec := c.do("PUT", order, obj{"chapter_ids": ids}); rec.Code != 200 || auditCount(t, w, "chapters.reordered", course) != 0 {
		t.Errorf("the same order is a no-op: %d", rec.Code)
	}
	rev := make([]uint64, len(ids))
	for i, id := range ids {
		rev[len(ids)-1-i] = id
	}
	if rec := c.do("PUT", order, obj{"chapter_ids": rev}); rec.Code != 200 || auditCount(t, w, "chapters.reordered", course) != 1 {
		t.Fatalf("reorder: %d %s", rec.Code, rec.Body.String())
	}
	var first uint64
	_ = w.db.QueryRow(`SELECT id FROM course_chapters WHERE course_id = ? ORDER BY position LIMIT 1`, course).Scan(&first)
	if first != rev[0] {
		t.Errorf("first chapter %d, want %d", first, rev[0])
	}

	// Lessons: every lesson of the chapter, any status; the reordered ones become admin-owned.
	lc, _ := adminOf(t, w)
	a := draftLesson(t, lc, chapter, newSlug())
	b := publishNew(t, lc, chapter, newSlug())
	lorder := fmt.Sprintf("/api/v1/admin/content/chapters/%d/lessons/order", chapter)
	if rec := lc.do("PUT", lorder, obj{"lesson_ids": []uint64{a}}); rec.Code != 422 || issueCodes(t, rec)["lesson_ids"] != "set_mismatch" {
		t.Errorf("set mismatch: %d", rec.Code)
	}
	mustExec(t, w, `UPDATE lessons SET updated_by = NULL WHERE id IN (?, ?)`, a, b)
	if rec := lc.do("PUT", lorder, obj{"lesson_ids": []uint64{b, a}}); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	var pa, pb int
	var owner uint64
	_ = w.db.QueryRow(`SELECT position FROM lessons WHERE id = ?`, a).Scan(&pa)
	_ = w.db.QueryRow(`SELECT position, updated_by FROM lessons WHERE id = ?`, b).Scan(&pb, &owner)
	if pb != 1 || pa != 2 || owner == 0 || auditCount(t, w, "lessons.reordered", chapter) != 1 {
		t.Errorf("positions %d %d, owner %d", pb, pa, owner)
	}
	_ = adminID
}

func TestTheLessonListSearchesAndPages(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	chapter, course, _ := firstChapter(t, w)
	slug := newSlug()
	id := draftLesson(t, c, chapter, slug)
	_, body := get(t, c, fmt.Sprintf("/api/v1/admin/content/lessons?q=%s&filter[status]=draft&filter[has_draft]=true&filter[course]=%d", slug, course))
	items := list(body["data"])
	meta := body["meta"].(obj)
	if len(items) != 1 || uint64(items[0].(obj)["id"].(float64)) != id || meta["total"].(float64) != 1 || meta["per_page"].(float64) != 20 || meta["last_page"].(float64) != 1 {
		t.Fatalf("%v %v", items, meta)
	}
	row := items[0].(obj)
	if row["title"] != "A new lesson" || row["has_unpublished_changes"] != true || row["section_count"].(float64) != 0 || row["last_edited_by"] == nil {
		t.Errorf("row %v", row)
	}
	_, body = get(t, c, "/api/v1/admin/content/lessons?per_page=2&sort=course&page=2")
	if len(list(body["data"])) != 2 || body["meta"].(obj)["page"].(float64) != 2 {
		t.Errorf("page 2: %v", body["meta"])
	}
	if code, _ := get(t, c, "/api/v1/admin/content/lessons?filter[status]=nope"); code != 422 {
		t.Errorf("a bad filter: %d", code)
	}
}

// D102: a list row counts the working copy, so a draft-only lesson is not 0, and `live` shows only
// when the published counts differ.
func TestTheLessonListCountsTheWorkingCopy(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	_, bt := get(t, c, "/api/v1/admin/content/block-types")
	var timeline obj
	visual := map[string]bool{}
	for _, raw := range list(bt["data"]) {
		b := raw.(obj)
		visual[b["key"].(string)] = b["visual"] == true
		if b["key"] == "timeline" {
			timeline = obj{"type": "timeline", "heading": "When", "payload": b["example"]}
		}
	}
	if !visual["layer-stack"] || !visual["timeline"] || visual["prose"] || visual["callout"] || visual["knowledge-check"] {
		t.Fatalf("the registry's visual flags: %v", visual)
	}
	row := func(id uint64, slug string) obj {
		_, body := get(t, c, "/api/v1/admin/content/lessons?q="+slug)
		for _, r := range list(body["data"]) {
			if uint64(r.(obj)["id"].(float64)) == id {
				return r.(obj)
			}
		}
		t.Fatalf("lesson %d not listed", id)
		return nil
	}

	// Never published: only a draft. The count is the draft's, and there is no live to show.
	slug := newSlug()
	id := draftLesson(t, c, chapter, slug)
	if rec := c.do("PUT", lessonURL(id, "/draft"), copyBody(1, chapter, slug, "Draft only", prose("Hello"), timeline, prose("More"))); rec.Code != 200 {
		t.Fatalf("save: %d %s", rec.Code, rec.Body.String())
	}
	if r := row(id, slug); r["section_count"].(float64) != 3 || r["visual_count"].(float64) != 1 || r["live"] != nil {
		t.Errorf("draft-only row: %v", r)
	}

	// Published, then edited: the draft's counts, with the live ones beside them; equal counts hide live.
	if rec := c.do("POST", lessonURL(id, "/publish"), obj{"lock_version": 2}); rec.Code != 200 {
		t.Fatalf("publish: %d %s", rec.Code, rec.Body.String())
	}
	if r := row(id, slug); r["section_count"].(float64) != 3 || r["visual_count"].(float64) != 1 || r["live"] != nil {
		t.Errorf("published row: %v", r)
	}
	_, cur := get(t, c, lessonURL(id, ""))
	if rec := c.do("PUT", lessonURL(id, "/draft"), copyBody(cur["data"].(obj)["lock_version"], chapter, slug, "Draft only", prose("Hello"))); rec.Code != 200 {
		t.Fatalf("edit: %d %s", rec.Code, rec.Body.String())
	}
	r := row(id, slug)
	live, _ := r["live"].(obj)
	if r["section_count"].(float64) != 1 || r["visual_count"].(float64) != 0 || live["section_count"].(float64) != 3 || live["visual_count"].(float64) != 1 {
		t.Errorf("edited row: %v", r)
	}
}
