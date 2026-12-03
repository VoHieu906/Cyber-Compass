package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"

	"cybercompass/internal/platform/events"
	sharedevents "cybercompass/internal/shared/events"
)

var orderCounter atomic.Uint32

func orderPrefix() string { return fmt.Sprintf("orderq%d", orderCounter.Add(1)) }

// ARCHITECTURE §6.7 "Publish" and D30: a section an active exercise question teaches cannot be
// removed by publishing; nothing changes when it is refused.
func TestPublishRefusesDroppingASectionAnExerciseTeaches(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	slug := newSlug()
	id := draftLesson(t, c, chapter, slug)
	if rec := c.do("PUT", lessonURL(id, "/draft"), copyBody(1, chapter, slug, "Two sections", prose("One"), prose("Two"))); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if rec := c.do("POST", lessonURL(id, "/publish"), obj{"lock_version": 2}); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	sections := list(data(t, c.do("GET", lessonURL(id, ""), nil))["working_copy"].(obj)["sections"])
	taught := str(sections[1].(obj)["id"])
	mustExec(t, w, `INSERT INTO exercises (lesson_id, created_at, updated_at) VALUES (?, NOW(), NOW())`, id)
	mustExec(t, w, `INSERT INTO exercise_questions (exercise_id, `+"`key`"+`, position, type, prompt, payload, answer, explanation, lesson_section_id, is_archived, created_at, updated_at)
		SELECT e.id, 'q1', 1, 'true-false', 'Is it?', '{}', '{}', '', s.id, 0, NOW(), NOW() FROM exercises e JOIN lesson_sections s ON s.uuid = ? WHERE e.lesson_id = ?`, taught, id)

	keep := obj{"id": sections[0].(obj)["id"], "type": "prose", "payload": obj{"text": "Only one left"}}
	if rec := c.do("PUT", lessonURL(id, "/draft"), copyBody(0, chapter, slug, "Two sections", keep)); rec.Code != 200 {
		t.Fatalf("a draft may drop it: %d %s", rec.Code, rec.Body.String())
	}
	revisions := w.count(`SELECT COUNT(*) FROM lesson_revisions WHERE lesson_id = ?`, id)
	rec := c.do("POST", lessonURL(id, "/publish"), obj{"lock_version": 1})
	if rec.Code != 409 || problemCode(t, rec) != "section_referenced" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if w.count(`SELECT COUNT(*) FROM lesson_revisions WHERE lesson_id = ?`, id) != revisions || w.count(`SELECT COUNT(*) FROM lesson_sections WHERE lesson_id = ?`, id) != 2 ||
		w.count(`SELECT COUNT(*) FROM lesson_drafts WHERE lesson_id = ?`, id) != 1 || auditCount(t, w, "lesson.published", id) != 1 {
		t.Error("a refused publish writes no revision, keeps the live sections and the draft, audits nothing more")
	}
}

// §6.7 "Publish": LessonPublished is raised once, after the first publication only, whichever way it is published.
func TestPublishingOverHTTPRaisesLessonPublishedOnce(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	var raised []uint64
	events.On(w.svc.Events, func(_ context.Context, e sharedevents.LessonPublished) error {
		raised = append(raised, e.LessonID)
		return nil
	})
	count := func(id uint64) (n int) {
		for _, r := range raised {
			if r == id {
				n++
			}
		}
		return
	}
	id := publishNew(t, c, chapter, newSlug())
	if count(id) != 1 {
		t.Fatalf("first publication: %v", raised)
	}
	if rec := c.do("POST", lessonURL(id, "/publish"), obj{"lock_version": 0}); rec.Code != 200 || count(id) != 1 {
		t.Errorf("republishing: %d %d", rec.Code, count(id))
	}
	if rec := c.do("POST", lessonURL(id, "/archive"), nil); rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	if rec := c.do("POST", lessonURL(id, "/publish"), obj{"lock_version": 0}); rec.Code != 200 || count(id) != 1 {
		t.Errorf("publishing an archived lesson again: %d %d", rec.Code, count(id))
	}
	if rec := c.do("POST", lessonURL(id, "/publish"), obj{"lock_version": 9}); rec.Code != 409 || count(id) != 1 {
		t.Errorf("a refusal raises nothing: %d", rec.Code)
	}
}

// §6.7 "The lists": newest edit first, and a draft save is an edit.
func TestListsSortByTheLastEditIncludingDraftSaves(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	prefix := orderPrefix()
	la, lb := prefix+"-a", prefix+"-b"
	ida := publishNew(t, c, chapter, la)
	publishNew(t, c, chapter, lb)
	mustExec(t, w, `UPDATE lessons SET updated_at = '2020-01-01 00:00:00' WHERE slug = ?`, la)
	mustExec(t, w, `UPDATE lessons SET updated_at = '2020-01-02 00:00:00' WHERE slug = ?`, lb)
	order := func(path string) []string {
		_, body := get(t, c, path)
		return slugs(list(body["data"]))
	}
	lessonsPath := "/api/v1/admin/content/lessons?sort=-updated_at&q=" + prefix
	if got := order(lessonsPath); !slices.Equal(got, []string{lb, la}) {
		t.Fatalf("by the live row: %v", got)
	}
	if rec := c.do("PUT", lessonURL(ida, "/draft"), copyBody(0, chapter, la, "Edited", prose("New text"))); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if got := order(lessonsPath); !slices.Equal(got, []string{la, lb}) {
		t.Errorf("a draft saved after a publish moves the lesson up: %v", got)
	}

	pa, pb := prefix+"-pa", prefix+"-pb"
	idpa := publishedPost(t, c, pa)
	publishedPost(t, c, pb)
	mustExec(t, w, `UPDATE posts SET updated_at = '2020-01-01 00:00:00' WHERE slug = ?`, pa)
	mustExec(t, w, `UPDATE posts SET updated_at = '2020-01-02 00:00:00' WHERE slug = ?`, pb)
	postsPath := "/api/v1/admin/content/posts?q=" + prefix
	if got := order(postsPath); !slices.Equal(got, []string{pb, pa}) {
		t.Fatalf("posts by the live row: %v", got)
	}
	if rec := c.do("PUT", postURL(idpa, "/draft"), postBody(0, pa, "Edited post", nil, []any{}, prose("New text"))); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if got := order(postsPath); !slices.Equal(got, []string{pa, pb}) {
		t.Errorf("a draft saved after a publish moves the post up: %v", got)
	}
}

// §6.7 "Delete": an exercise or a lab attached to the lesson also keeps it.
func TestDeletingARefusesALessonWithAnExerciseOrALab(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)

	withExercise := draftLesson(t, c, chapter, newSlug())
	mustExec(t, w, `INSERT INTO exercises (lesson_id, created_at, updated_at) VALUES (?, NOW(), NOW())`, withExercise)
	if rec := c.do("DELETE", lessonURL(withExercise, ""), nil); rec.Code != 409 || problemCode(t, rec) != "conflict" {
		t.Errorf("an exercise: %d", rec.Code)
	}
	if d := data(t, c.do("GET", lessonURL(withExercise, ""), nil)); d["can_delete"] != false {
		t.Errorf("can_delete answers the same: %v", d["can_delete"])
	}
	mustExec(t, w, `DELETE FROM exercises WHERE lesson_id = ?`, withExercise)
	if rec := c.do("DELETE", lessonURL(withExercise, ""), nil); rec.Code != 204 {
		t.Errorf("nothing attached: %d", rec.Code)
	}

	withLab := draftLesson(t, c, chapter, newSlug())
	var lab uint64
	var was *uint64
	if err := w.db.QueryRow(`SELECT id, lesson_id FROM labs ORDER BY id LIMIT 1`).Scan(&lab, &was); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = w.db.Exec(`UPDATE labs SET lesson_id = ? WHERE id = ?`, was, lab) })
	mustExec(t, w, `UPDATE labs SET lesson_id = ? WHERE id = ?`, withLab, lab)
	if rec := c.do("DELETE", lessonURL(withLab, ""), nil); rec.Code != 409 || problemCode(t, rec) != "conflict" {
		t.Errorf("a lab: %d", rec.Code)
	}
	mustExec(t, w, `UPDATE labs SET lesson_id = NULL WHERE id = ?`, lab)
	if rec := c.do("DELETE", lessonURL(withLab, ""), nil); rec.Code != 204 {
		t.Errorf("nothing attached: %d", rec.Code)
	}
}

// A lock version past 32 bits is refused by the contract, never wrapped to 0.
func TestALockVersionPastThirtyTwoBitsIsRefused(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	id := draftLesson(t, c, chapter, newSlug())
	const huge = 4294967296
	if rec := c.do("PUT", lessonURL(id, "/draft"), copyBody(huge, chapter, newSlug(), "x", prose("y"))); rec.Code != 422 {
		t.Errorf("draft: %d", rec.Code)
	}
	if rec := c.do("POST", lessonURL(id, "/publish"), obj{"lock_version": huge}); rec.Code != 422 {
		t.Errorf("publish: %d", rec.Code)
	}
	if rec := c.do("PUT", graphURL(1, ""), mapBody(huge)); rec.Code != 422 {
		t.Errorf("course map: %d", rec.Code)
	}
}

// §6.7 "Media": a refused upload leaves nothing on the disk, and the list shows every image, imported ones included.
func TestRefusedUploadsLeaveTheDiskAndTheListAlone(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	files := func() []string {
		var out []string
		_ = filepath.Walk(w.app.Config.UploadsRoot, func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				out = append(out, p)
			}
			return nil
		})
		return out
	}
	before := files()
	for _, tc := range []struct {
		alt  string
		data []byte
	}{{"A picture", []byte("not an image")}, {"x", pngOf(100, 100)}, {"A picture", pngOf(10, 10)}} {
		if rec := c.uploadWith("/api/v1/admin/content/media", map[string]string{"alt": tc.alt}, "image", tc.data); rec.Code != 422 {
			t.Fatalf("%d", rec.Code)
		}
	}
	if after := files(); !slices.Equal(before, after) {
		t.Errorf("nothing reached the disk: %v -> %v", before, after)
	}
	_, body := get(t, c, "/api/v1/admin/content/media")
	if total := int(body["meta"].(obj)["total"].(float64)); total != w.count(`SELECT COUNT(*) FROM lesson_media`) {
		t.Errorf("every image is listed, imported included: %d", total)
	}
}
