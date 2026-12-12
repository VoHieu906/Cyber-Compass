package app

import (
	"context"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"cybercompass/internal/content/authoring"
	"cybercompass/internal/platform/events"
	sharedevents "cybercompass/internal/shared/events"
)

// F18 Part A (D103): the bulk lesson endpoint runs each item on its own through the single-lesson
// methods.

const bulkURL = "/api/v1/admin/content/lessons/bulk"

// readyLesson is a draft with one section and a summary: publishable with lock 2.
func readyLesson(t *testing.T, c *client, chapter uint64) (id uint64, slug string) {
	t.Helper()
	slug = newSlug()
	id = draftLesson(t, c, chapter, slug)
	if rec := c.do("PUT", lessonURL(id, "/draft"), copyBody(1, chapter, slug, "Bulk "+slug, prose("Hello"))); rec.Code != 200 {
		t.Fatalf("save: %d %s", rec.Code, rec.Body.String())
	}
	return id, slug
}

func publishedLesson(t *testing.T, c *client, chapter uint64) uint64 {
	t.Helper()
	return publishNew(t, c, chapter, newSlug())
}

func bulkItem(id uint64, lock ...int) obj {
	if len(lock) == 0 {
		return obj{"id": id}
	}
	return obj{"id": id, "lock_version": lock[0]}
}

func bulkRun(t *testing.T, c *client, action string, items ...obj) (results []obj, succeeded, failed int) {
	t.Helper()
	rec := c.do("POST", bulkURL, obj{"action": action, "items": items})
	if rec.Code != 200 {
		t.Fatalf("bulk %s: %d %s", action, rec.Code, rec.Body.String())
	}
	d := data(t, rec)
	for _, r := range list(d["results"]) {
		results = append(results, r.(obj))
	}
	return results, int(d["succeeded"].(float64)), int(d["failed"].(float64))
}

func errOf(r obj) (status int, code string) {
	e, ok := r["error"].(obj)
	if !ok {
		return 0, ""
	}
	return int(e["status"].(float64)), e["code"].(string)
}

func TestBulkPublishReportsEachLessonOnItsOwn(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	var raised []uint64
	events.On(w.svc.Events, func(ctx context.Context, e sharedevents.LessonPublished) error {
		raised = append(raised, e.LessonID)
		return nil
	})

	a, _ := readyLesson(t, c, chapter)
	stale, staleSlug := readyLesson(t, c, chapter)
	// Edited in "another tab" after the list loaded: the lock moves from 2 to 3.
	if rec := c.do("PUT", lessonURL(stale, "/draft"), copyBody(2, chapter, staleSlug, "Edited elsewhere", prose("Changed"))); rec.Code != 200 {
		t.Fatalf("edit: %d %s", rec.Code, rec.Body.String())
	}
	empty := draftLesson(t, c, chapter, newSlug()) // no summary, no section: refused by validation
	b, _ := readyLesson(t, c, chapter)

	results, ok, failed := bulkRun(t, c, "publish", bulkItem(a, 2), bulkItem(stale, 2), bulkItem(empty, 1), bulkItem(b, 2))
	if ok != 2 || failed != 2 || len(results) != 4 {
		t.Fatalf("%d ok, %d failed: %v", ok, failed, results)
	}
	if results[0]["ok"] != true || results[3]["ok"] != true {
		t.Errorf("a and b publish: %v", results)
	}
	if s, code := errOf(results[1]); s != 409 || code != "conflict" {
		t.Errorf("a stale lock is that lesson's 409 conflict: %d %s", s, code)
	}
	if s, code := errOf(results[2]); s != 422 || code != "validation_failed" {
		t.Errorf("an unpublishable lesson reports its validation: %d %s", s, code)
	}
	if issues := results[2]["error"].(obj)["issues"]; len(list(issues)) == 0 {
		t.Errorf("validation issues are listed: %v", results[2])
	}
	for id, want := range map[uint64]int{a: 1, b: 1, stale: 0, empty: 0} {
		if got := auditCount(t, w, "lesson.published", id); got != want {
			t.Errorf("lesson %d: %d audit entries, want %d", id, got, want)
		}
	}
	if w.count(`SELECT COUNT(*) FROM lessons WHERE status = 'published' AND id IN (?, ?, ?, ?)`, a, stale, empty, b) != 2 {
		t.Error("only a and b are published")
	}
	if len(raised) != 2 {
		t.Errorf("LessonPublished is raised for the two that published: %v", raised)
	}
	if w.count(`SELECT COUNT(*) FROM lesson_drafts WHERE lesson_id = ?`, stale) != 1 {
		t.Error("the stale lesson keeps its draft")
	}
}

func TestBulkRefusesAnUnreadableRequestWhole(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	a, _ := readyLesson(t, c, chapter)

	var many []obj
	for i := 1; i <= 51; i++ {
		many = append(many, bulkItem(uint64(i), 0))
	}
	for name, body := range map[string]obj{
		"51 items":             {"action": "publish", "items": many},
		"no items":             {"action": "publish", "items": []obj{}},
		"a repeated id":        {"action": "archive", "items": []obj{bulkItem(a), bulkItem(a)}},
		"publish without lock": {"action": "publish", "items": []obj{bulkItem(a, 2), bulkItem(a + 1)}},
		"an unknown action":    {"action": "restore", "items": []obj{bulkItem(a)}},
	} {
		if rec := c.do("POST", bulkURL, body); rec.Code != 422 {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	rec := c.do("POST", bulkURL, obj{"action": "publish", "items": []obj{bulkItem(a, 2), bulkItem(a + 1000000)}})
	if got := issueCodes(t, rec); rec.Code != 422 || got["items.1.lock_version"] != "required" {
		t.Errorf("a missing lock is keyed by item: %d %v", rec.Code, got)
	}
	// Archive, discard and delete need no lock_version, and the 50th item is accepted.
	var fifty []obj
	for i := 0; i < 50; i++ {
		fifty = append(fifty, bulkItem(uint64(900000000+i)))
	}
	if _, ok, failed := bulkRun(t, c, "delete", fifty...); ok != 0 || failed != 50 {
		t.Errorf("fifty unknown lessons: %d ok, %d failed", ok, failed)
	}
	if w.count(`SELECT COUNT(*) FROM admin_audit_logs WHERE action LIKE 'lesson.%' AND subject_id = ?`, a) != 1 { // lesson.created only
		t.Error("a refused request changes nothing")
	}
}

// A bulk run is the same calls made one by one: same outcome per lesson, same audit entries.
func TestBulkEqualsTheSingleCallsOneByOne(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)

	type lesson struct {
		id   uint64
		lock int
	}
	// two lessons per action: one the action applies to, one it is refused for
	build := func(action string) []lesson {
		switch action {
		case "publish":
			ok, _ := readyLesson(t, c, chapter)
			return []lesson{{ok, 2}, {draftLesson(t, c, chapter, newSlug()), 1}}
		case "archive":
			return []lesson{{publishedLesson(t, c, chapter), 0}, {draftLesson(t, c, chapter, newSlug()), 0}}
		case "discard_draft":
			p := publishedLesson(t, c, chapter)
			_, cur := get(t, c, lessonURL(p, ""))
			if rec := c.do("PUT", lessonURL(p, "/draft"), copyBody(cur["data"].(obj)["lock_version"], chapter, str(cur["data"].(obj)["slug"]), "Changed", prose("More"))); rec.Code != 200 {
				t.Fatalf("edit: %d %s", rec.Code, rec.Body.String())
			}
			return []lesson{{p, 0}, {draftLesson(t, c, chapter, newSlug()), 0}}
		default: // delete
			return []lesson{{draftLesson(t, c, chapter, newSlug()), 0}, {publishedLesson(t, c, chapter), 0}}
		}
	}
	single := func(action string, l lesson) (int, string) {
		var rec *httptest.ResponseRecorder
		switch action {
		case "publish":
			rec = c.do("POST", lessonURL(l.id, "/publish"), obj{"lock_version": l.lock})
		case "archive":
			rec = c.do("POST", lessonURL(l.id, "/archive"), nil)
		case "discard_draft":
			rec = c.do("DELETE", lessonURL(l.id, "/draft"), nil)
		default:
			rec = c.do("DELETE", lessonURL(l.id, ""), nil)
		}
		if rec.Code < 300 {
			return 0, ""
		}
		p := decode[problem](t, rec)
		return rec.Code, p.Code
	}
	audits := func(ids ...uint64) string {
		out := ""
		for _, id := range ids {
			out += lessonAudits(t, w, id) + "|"
		}
		return out
	}
	for _, action := range []string{"publish", "archive", "discard_draft", "delete"} {
		one, many := build(action), build(action)
		var wantStatus []string
		for _, l := range one {
			s, code := single(action, l)
			wantStatus = append(wantStatus, fmt.Sprint(s, code))
		}
		items := []obj{}
		for _, l := range many {
			if action == "publish" {
				items = append(items, bulkItem(l.id, l.lock))
			} else {
				items = append(items, bulkItem(l.id))
			}
		}
		results, _, _ := bulkRun(t, c, action, items...)
		for i, r := range results {
			s, code := errOf(r)
			if got := fmt.Sprint(s, code); got != wantStatus[i] {
				t.Errorf("%s item %d: bulk %q, single %q", action, i, got, wantStatus[i])
			}
		}
		if got, want := audits(many[0].id, many[1].id), audits(one[0].id, one[1].id); got != want {
			t.Errorf("%s audit entries: bulk %q, single %q", action, got, want)
		}
	}
}

func TestBulkArchiveDiscardAndDeleteHaveTheirOwnRules(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	pub := publishedLesson(t, c, chapter)
	draft := draftLesson(t, c, chapter, newSlug())

	res, _, _ := bulkRun(t, c, "archive", bulkItem(pub), bulkItem(draft), bulkItem(999999999))
	if s, code := errOf(res[1]); s != 422 || code != "validation_failed" {
		t.Errorf("a draft is not archived: %d %s", s, code)
	}
	if s, code := errOf(res[2]); s != 404 || code != "not_found" {
		t.Errorf("an unknown id: %d %s", s, code)
	}
	if auditCount(t, w, "lesson.archived", pub) != 1 || auditCount(t, w, "lesson.archived", draft) != 0 {
		t.Error("archive is audited per lesson")
	}
	res, _, _ = bulkRun(t, c, "delete", bulkItem(pub), bulkItem(draft))
	if s, code := errOf(res[0]); s != 409 || code != "conflict" {
		t.Errorf("a lesson that reached learners is not deleted: %d %s", s, code)
	}
	if res[1]["ok"] != true || auditCount(t, w, "lesson.deleted", draft) != 1 || w.count(`SELECT COUNT(*) FROM lessons WHERE id = ?`, draft) != 0 {
		t.Errorf("a draft lesson is deleted and audited: %v", res[1])
	}
}

// lessonAudits lists the audit actions of a lesson in order, without its creation.
func lessonAudits(t *testing.T, w *world, id uint64) string {
	t.Helper()
	rows, err := w.db.Query(`SELECT action FROM admin_audit_logs WHERE subject_id = ? AND subject_type = 'lesson' AND action <> 'lesson.created' ORDER BY id`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	out := ""
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			t.Fatal(err)
		}
		out += a + ";"
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// The whole batch has a deadline: what it has not reached is reported as not attempted, and nothing of it is applied.
func TestBulkDeadlineReportsTheRestAsNotAttempted(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	a := draftLesson(t, c, chapter, newSlug())
	b := draftLesson(t, c, chapter, newSlug())
	old := authoring.BulkDeadline
	authoring.BulkDeadline = time.Nanosecond
	t.Cleanup(func() { authoring.BulkDeadline = old })

	results, ok, failed := bulkRun(t, c, "delete", bulkItem(a), bulkItem(b))
	if ok != 0 || failed != 2 {
		t.Fatalf("%d ok, %d failed: %v", ok, failed, results)
	}
	for _, r := range results {
		if s, code := errOf(r); s != 503 || code != "not_attempted" {
			t.Errorf("not reached: %d %s", s, code)
		}
	}
	if w.count(`SELECT COUNT(*) FROM lessons WHERE id IN (?, ?)`, a, b) != 2 || auditCount(t, w, "lesson.deleted", a) != 0 {
		t.Error("an item the deadline cut off changes nothing")
	}
}

// The deadline expires while an item's transaction is open: a second connection holds the lesson's
// row lock, so the item blocks inside `Repo.Lock`. It must be cut off and rolled back: the lesson is
// unchanged, no audit row, no LessonPublished, and the item is reported 503 not_attempted. The item
// before it, which finished in time, keeps its result, audit entry and event.
func TestBulkDeadlineCutsAnItemOffMidFlight(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	var raised []uint64
	events.On(w.svc.Events, func(ctx context.Context, e sharedevents.LessonPublished) error {
		raised = append(raised, e.LessonID)
		return nil
	})
	done, _ := readyLesson(t, c, chapter)
	stuck, _ := readyLesson(t, c, chapter)
	after, _ := readyLesson(t, c, chapter)

	hold, err := w.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = hold.Rollback() })
	if _, err := hold.Exec(`SELECT id FROM lessons WHERE id = ? FOR UPDATE`, stuck); err != nil {
		t.Fatal(err)
	}
	old := authoring.BulkDeadline
	authoring.BulkDeadline = 1500 * time.Millisecond
	t.Cleanup(func() { authoring.BulkDeadline = old })

	// The lock is released after the deadline: an item that ignored its cancelled context would go on and commit then.
	release := time.AfterFunc(3*time.Second, func() { _ = hold.Rollback() })
	defer release.Stop()
	started := time.Now()
	results, ok, failed := bulkRun(t, c, "publish", bulkItem(done, 2), bulkItem(stuck, 2), bulkItem(after, 2))
	if took := time.Since(started); took < time.Second || took > 10*time.Second {
		t.Errorf("the batch ends at its deadline, not before and not never: %s", took)
	}
	if ok != 1 || failed != 2 || results[0]["ok"] != true {
		t.Fatalf("%d ok, %d failed: %v", ok, failed, results)
	}
	for _, i := range []int{1, 2} {
		if s, code := errOf(results[i]); s != 503 || code != "not_attempted" {
			t.Errorf("item %d: %d %s", i, s, code)
		}
	}
	_ = hold.Rollback() // release the lock (again, if the timer has not): whatever the cut-off item did is now visible
	time.Sleep(500 * time.Millisecond)
	for _, id := range []uint64{stuck, after} {
		if w.count(`SELECT COUNT(*) FROM lessons WHERE id = ? AND status = 'draft'`, id) != 1 ||
			w.count(`SELECT COUNT(*) FROM lesson_revisions WHERE lesson_id = ?`, id) != 0 ||
			w.count(`SELECT COUNT(*) FROM lesson_drafts WHERE lesson_id = ?`, id) != 1 ||
			auditCount(t, w, "lesson.published", id) != 0 {
			t.Errorf("lesson %d must be unchanged: no status change, revision, lost draft or audit row", id)
		}
	}
	if auditCount(t, w, "lesson.published", done) != 1 || len(raised) != 1 || raised[0] != done {
		t.Errorf("only the item that finished in time is audited and announced: %v", raised)
	}
}
