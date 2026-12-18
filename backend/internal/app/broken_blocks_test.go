package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"cybercompass/internal/content"
)

// A broken section (D105) is kept as it was: learners get `broken: true` and no payload rules, admins
// get its issues, sending it back unchanged keeps it, a change must make it valid, fixing it clears the
// mark, and a client cannot mark a section broken by itself.
func TestBrokenSectionsAreKeptAndCanBeFixed(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	learner, _ := signedIn(t, w)
	chapter, _, courseSlug := firstChapter(t, w)
	slug := newSlug()
	id := publishNew(t, c, chapter, slug)
	if _, err := w.db.Exec(`UPDATE lesson_sections SET type = 'zoom', payload = '{"levels": "x"}',
		issues = '[{"path": "type", "code": "enum", "message": "Unknown block type."}]' WHERE lesson_id = ?`, id); err != nil {
		t.Fatal(err)
	}

	// A content file cannot hold a broken block (content:import is strict), so the YAML export refuses.
	if _, err := w.svc.Content.ExportCourse(context.Background(), courseSlug); err == nil || !strings.Contains(err.Error(), "broken blocks at 1 (zoom)") {
		t.Errorf("content:export refuses a broken block: %v", err)
	}

	_, lesson := get(t, learner, "/api/v1/lessons/"+slug)
	sec := list(lesson["data"].(obj)["sections"])[0].(obj)
	if sec["broken"] != true || sec["issues"] != nil || len(sec["payload"].(obj)) != 0 {
		t.Errorf("learners see broken: true, an empty payload and never the issues: %v", sec)
	}

	_, ed := get(t, c, lessonURL(id, ""))
	wc := ed["data"].(obj)["working_copy"].(obj)
	stored := list(wc["sections"])[0].(obj)
	if is := list(stored["issues"]); len(is) != 1 || is[0].(obj)["code"] != "enum" {
		t.Fatalf("the editor gets the issues: %v", stored)
	}
	pv := list(ed["data"].(obj)["preview_sections"])[0].(obj)
	if pv["broken"] != true || len(pv["payload"].(obj)) != 0 {
		t.Errorf("the admin preview draws the placeholder like learners do: %v", pv)
	}
	lock := ed["data"].(obj)["lock_version"]

	// Unchanged (issues echoed back, heading edited): saved, still broken.
	stored["heading"] = "A new heading"
	body := copyBody(lock, chapter, slug, "Title", stored)
	if rec := c.do("PUT", lessonURL(id, "/draft"), body); rec.Code != 200 {
		t.Fatalf("an unchanged broken section must save: %d %s", rec.Code, rec.Body.String())
	}
	if n := w.count(`SELECT COUNT(*) FROM lesson_drafts WHERE lesson_id = ? AND JSON_LENGTH(snapshot, '$.sections[0].issues') = 1`, id); n != 1 {
		t.Error("the draft keeps the issues")
	}

	// A broken payload that is not an object reaches the editor as {} and is kept as it was when sent back.
	if _, err := w.db.Exec(`UPDATE lesson_drafts SET snapshot = JSON_SET(snapshot, '$.sections[0].payload', JSON_ARRAY(1, 2)) WHERE lesson_id = ?`, id); err != nil {
		t.Fatal(err)
	}
	_, ed = get(t, c, lessonURL(id, ""))
	listed := list(ed["data"].(obj)["working_copy"].(obj)["sections"])[0].(obj)
	if len(listed["payload"].(obj)) != 0 {
		t.Fatalf("the editor holds {}: %v", listed["payload"])
	}
	if rec := c.do("PUT", lessonURL(id, "/draft"), copyBody(ed["data"].(obj)["lock_version"], chapter, slug, "Title", listed)); rec.Code != 200 {
		t.Fatalf("a broken list payload must save unchanged: %d %s", rec.Code, rec.Body.String())
	}
	if w.count(`SELECT COUNT(*) FROM lesson_drafts WHERE lesson_id = ? AND JSON_TYPE(JSON_EXTRACT(snapshot, '$.sections[0].payload')) = 'ARRAY'`, id) != 1 {
		t.Error("the stored list payload is kept, not replaced by the editor's {}")
	}
	if _, err := w.db.Exec(`UPDATE lesson_drafts SET snapshot = JSON_SET(snapshot, '$.sections[0].payload', JSON_OBJECT('levels', 'x')) WHERE lesson_id = ?`, id); err != nil {
		t.Fatal(err)
	}

	// Changed but still invalid: refused at its path.
	changed := obj{"id": stored["id"], "type": "zoom", "heading": nil, "payload": obj{"levels": "y"}, "sources": nil}
	rec := c.do("PUT", lessonURL(id, "/draft"), copyBody(2, chapter, slug, "Title", changed))
	if got := issueCodes(t, rec); rec.Code != 422 || got["sections.0.type"] != "enum" {
		t.Errorf("a changed broken section must be valid: %d %v", rec.Code, got)
	}

	// A new id with a broken payload: the client cannot mark it broken.
	forged := obj{"id": uuid.NewString(), "type": "zoom", "heading": nil, "payload": obj{"levels": "x"}, "sources": nil,
		"issues": []any{obj{"path": "type", "code": "enum", "message": "x"}}}
	if rec := c.do("PUT", lessonURL(id, "/draft"), copyBody(2, chapter, slug, "Title", forged)); rec.Code != 422 {
		t.Errorf("forged issues must not keep a section: %d", rec.Code)
	}

	// Publishing with a broken section is allowed (owner, 2026-12-18) and keeps the mark live.
	if rec := c.do("POST", lessonURL(id, "/publish"), obj{"lock_version": 2}); rec.Code != 200 {
		t.Fatalf("publish: %d %s", rec.Code, rec.Body.String())
	}
	if w.count(`SELECT COUNT(*) FROM lesson_sections WHERE lesson_id = ? AND issues IS NOT NULL AND heading = 'A new heading'`, id) != 1 {
		t.Error("the live section keeps its issues")
	}
	// The chapter is shared with tests running beside this one, so its roll-up is a lower bound.
	if n := brokenCounts(t, c, slug, chapter); n[0] != 1 || n[1] != 1 || n[2] < 1 || n[3] < n[2] {
		t.Errorf("list row, filtered list, chapter and course count the broken block: %v", n)
	}

	// Fixed: the mark is gone.
	fixed := obj{"id": stored["id"], "type": "prose", "heading": "Fixed", "payload": obj{"text": "Now it is text."}, "sources": nil}
	if rec := c.do("PUT", lessonURL(id, "/draft"), copyBody(0, chapter, slug, "Title", fixed)); rec.Code != 200 {
		t.Fatalf("fix: %d %s", rec.Code, rec.Body.String())
	}
	if rec := c.do("POST", lessonURL(id, "/publish"), obj{"lock_version": 1}); rec.Code != 200 {
		t.Fatalf("publish the fix: %d %s", rec.Code, rec.Body.String())
	}
	if w.count(`SELECT COUNT(*) FROM lesson_sections WHERE lesson_id = ? AND issues IS NULL AND type = 'prose'`, id) != 1 {
		t.Error("fixing a section clears its issues")
	}
	if n := brokenCounts(t, c, slug, chapter); n[0] != 0 || n[1] != 0 {
		t.Errorf("a fixed lesson counts no broken block and leaves the filtered list: %v", n)
	}
	_, lesson = get(t, learner, "/api/v1/lessons/"+slug)
	if s := list(lesson["data"].(obj)["sections"])[0].(obj); s["broken"] != nil || !strings.Contains(str(s["payload"].(obj)["text"]), "Now") {
		t.Errorf("fixed section for learners: %v", s)
	}
}

// content:upgrade-blocks converts a zoom block everywhere it is stored (live, draft, revision), keeps
// one it cannot convert exactly as it was with its issues, changes nothing on a dry run, and a second
// run converts and writes nothing (D105).
func TestUpgradeBlocks(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	slug := newSlug()
	id := publishNew(t, c, chapter, slug)
	zoom := `{"levels": [{"title": "Outer", "items": [{"id": "a", "label": "A"}, {"id": "b", "label": "B"}], "focus": "a"},` +
		`{"title": "Inner", "same_as_above": "Again.", "items": [{"id": "c", "label": "C"}, {"id": "d", "label": "D"}]}]}`
	bad := `{"levels": [{"title": "Only one", "items": [{"id": "a", "label": "A"}, {"id": "b", "label": "B"}]}]}`
	if _, err := w.db.Exec(`UPDATE lesson_sections SET type = 'zoom', payload = ? WHERE lesson_id = ?`, zoom, id); err != nil {
		t.Fatal(err)
	}
	snap := `{"title": "T", "sections": [{"uuid": "u1", "type": "zoom", "heading": null, "payload": ` + zoom + `, "sources": null},` +
		`{"uuid": "u2", "type": "zoom", "heading": null, "payload": ` + bad + `, "sources": null}]}`
	if _, err := w.db.Exec(`INSERT INTO lesson_drafts (lesson_id, snapshot, lock_version, created_at, updated_at) VALUES (?, ?, 1, NOW(), NOW())`, id, snap); err != nil {
		t.Fatal(err)
	}
	if _, err := w.db.Exec(`UPDATE lesson_revisions SET snapshot = ? WHERE lesson_id = ?`, snap, id); err != nil {
		t.Fatal(err)
	}
	svc, err := w.app.Content(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	mine := func(r content.UpgradeReport) (conv, broken int, items []content.UpgradeItem) {
		for _, it := range r.Items {
			if it.Document == "lesson:"+slug {
				items = append(items, it)
				if it.Outcome == "converted" {
					conv++
				} else {
					broken++
				}
			}
		}
		return
	}

	dry, err := svc.UpgradeBlocks(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	if conv, broken, _ := mine(dry); conv != 3 || broken != 2 {
		t.Fatalf("dry run: %d converted, %d broken: %+v", conv, broken, dry.Items)
	}
	if w.count(`SELECT COUNT(*) FROM lesson_sections WHERE lesson_id = ? AND type = 'zoom'`, id) != 1 {
		t.Fatal("a dry run changes nothing")
	}

	real, err := svc.UpgradeBlocks(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	_, _, items := mine(real)
	for _, it := range items {
		if it.Outcome == "broken" && (len(it.Issues) == 0 || it.Issues[0].Code != "conversion_failed") {
			t.Errorf("a failed conversion says so first: %+v", it)
		}
	}
	var typ, payload string
	if err := w.db.QueryRow(`SELECT type, payload FROM lesson_sections WHERE lesson_id = ?`, id).Scan(&typ, &payload); err != nil {
		t.Fatal(err)
	}
	if typ != "layer-stack" || !strings.Contains(payload, `"uses": ["level-2"]`) || !strings.Contains(payload, `"repeats": "Again."`) {
		t.Errorf("live section: %s %s", typ, payload)
	}
	for _, table := range []string{"lesson_drafts", "lesson_revisions"} {
		var s string
		if err := w.db.QueryRow(`SELECT snapshot FROM `+table+` WHERE lesson_id = ?`, id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Sections []struct {
				Type    string
				Payload map[string]any
				Issues  []any
			}
		}
		if err := json.Unmarshal([]byte(s), &doc); err != nil {
			t.Fatal(err)
		}
		first, second := doc.Sections[0], doc.Sections[1]
		if first.Type != "layer-stack" || first.Issues != nil {
			t.Errorf("%s: the zoom block is converted: %+v", table, first)
		}
		if second.Type != "zoom" || len(second.Issues) == 0 || len(list(second.Payload["levels"])) != 1 {
			t.Errorf("%s: the bad one is kept as it was, with issues: %+v", table, second)
		}
	}
	if w.count(`SELECT lock_version FROM lesson_drafts WHERE lesson_id = ?`, id) != 2 {
		t.Error("an open editor must reload: the draft's lock goes up")
	}

	again, err := svc.UpgradeBlocks(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if conv, broken, _ := mine(again); conv != 0 || broken != 2 {
		t.Errorf("second run: %d converted, %d broken", conv, broken)
	}
	if w.count(`SELECT lock_version FROM lesson_drafts WHERE lesson_id = ?`, id) != 2 {
		t.Error("a second run writes nothing")
	}

	// A mark on a section that validates again is cleared.
	if _, err := w.db.Exec(`UPDATE lesson_sections SET issues = '[{"path": "type", "code": "enum", "message": "x"}]' WHERE lesson_id = ?`, id); err != nil {
		t.Fatal(err)
	}
	cleared, err := svc.UpgradeBlocks(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Cleared < 1 || w.count(`SELECT COUNT(*) FROM lesson_sections WHERE lesson_id = ? AND issues IS NULL`, id) != 1 {
		t.Errorf("a valid section's mark is cleared: %d cleared", cleared.Cleared)
	}
}

// brokenCounts reads the lesson's broken_count from the lesson list, whether the broken filter lists it,
// and the counts its chapter and course roll up in the course tree.
func brokenCounts(t *testing.T, c *client, slug string, chapter uint64) (n [4]int) {
	t.Helper()
	_, all := get(t, c, "/api/v1/admin/content/lessons?q="+slug)
	for _, r := range list(all["data"]) {
		if r.(obj)["slug"] == slug {
			n[0] = int(r.(obj)["broken_count"].(float64))
		}
	}
	_, only := get(t, c, "/api/v1/admin/content/lessons?filter[broken]=true&q="+slug)
	n[1] = len(list(only["data"]))
	_, tree := get(t, c, "/api/v1/admin/content/courses")
	for _, co := range list(tree["data"]) {
		for _, ch := range list(co.(obj)["chapters"]) {
			if uint64(ch.(obj)["id"].(float64)) == chapter {
				n[2] = int(ch.(obj)["broken_count"].(float64))
				n[3] = int(co.(obj)["broken_count"].(float64))
			}
		}
	}
	return n
}
