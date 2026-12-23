package app

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"testing"

	contentfiles "cybercompass/content"
	"cybercompass/internal/content/authoring"
	"cybercompass/testkit"
)

// content:apply-heading-levels on the real lessons, as on a site whose lessons were edited in the
// admin before levels existed (ARCHITECTURE §6.7 "Heading levels of admin-owned lessons").
func TestApplyHeadingLevels(t *testing.T) {
	w := newWorldOn(t, map[string]string{"UPLOADS_ROOT": t.TempDir(), "TRANSFERS_ROOT": t.TempDir()}, testkit.NewExtraDB(t, "levels"))
	ctx := context.Background()
	if err := w.app.ImportContent(ctx, contentfiles.FS, false, io.Discard); err != nil {
		t.Fatal(err)
	}
	outlines, err := w.svc.Content.Outlines(contentfiles.FS)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]uint64{}
	for _, o := range outlines {
		var id uint64
		if err := w.db.QueryRow(`SELECT id FROM lessons WHERE slug = ?`, o.Slug).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[o.Slug] = id
		// The UUIDs and texts read from the files are the imported ones.
		for _, h := range o.Headings {
			if w.count(`SELECT COUNT(*) FROM lesson_sections WHERE lesson_id = ? AND uuid = ? AND BINARY heading = ? AND heading_level = ?`, id, h.UUID, h.Text, h.Level) != 1 {
				t.Errorf("%s: %q (level %d) is not the imported section", o.Slug, h.Text, h.Level)
			}
		}
	}
	const edited, drafted, untouched, plain = "processes", "threads-and-concurrency", "containers", "virtual-memory"
	for _, s := range []string{edited, drafted, untouched, plain} {
		if ids[s] == 0 {
			t.Fatalf("%s has no levels in the content files", s)
		}
	}

	admin, adminID := adminOf(t, w)
	var email string
	if err := w.db.QueryRow(`SELECT email FROM users WHERE id = ?`, adminID).Scan(&email); err != nil {
		t.Fatal(err)
	}
	mustExec(t, w, `UPDATE lesson_sections SET heading_level = 1`)
	mustExec(t, w, `UPDATE lessons SET updated_by = ? WHERE id <> ?`, adminID, ids[untouched])

	// edited: a level 2 heading with children gets a new text, and a new heading joins the end.
	edit := func(slug string, publish bool, change func(wc obj)) {
		t.Helper()
		_, ed := get(t, admin, lessonURL(ids[slug], ""))
		wc := ed["data"].(obj)["working_copy"].(obj)
		change(wc)
		wc["lock_version"] = 0
		if rec := admin.do("PUT", lessonURL(ids[slug], "/draft"), wc); rec.Code != 200 {
			t.Fatalf("save %s: %d %s", slug, rec.Code, rec.Body.String())
		}
		if publish {
			if rec := admin.do("POST", lessonURL(ids[slug], "/publish"), obj{"lock_version": 1}); rec.Code != 200 {
				t.Fatalf("publish %s: %d %s", slug, rec.Code, rec.Body.String())
			}
		}
	}
	const renamed, child = "Two kinds of processes, measured", "Reading the counters"
	edit(edited, true, func(wc obj) {
		secs := list(wc["sections"])
		for _, s := range secs {
			if s.(obj)["heading"] == renamed {
				s.(obj)["heading"] = "Two kinds of processes"
			}
		}
		wc["sections"] = append(secs, prose("Added in the admin."))
	})
	edit(drafted, false, func(wc obj) { wc["title"] = "Not published yet" })

	dump := func(query string) string { // every row of a query as text
		t.Helper()
		rows, err := w.db.Query(query)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var b strings.Builder
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			b.WriteString(s + "\n")
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	const (
		levels = `SELECT CONCAT_WS('|', uuid, heading_level) FROM lesson_sections ORDER BY id`
		words  = `SELECT CONCAT_WS('|', id, uuid, lesson_id, position, type, COALESCE(heading, '-'), payload, COALESCE(sources, '-'), COALESCE(issues, '-')) FROM lesson_sections ORDER BY id`
		lesson = `SELECT CONCAT_WS('|', l.id, course_chapter_id, slug, title, summary, estimated_minutes, objectives, key_takeaways, resources, status, position, published_at, updated_by, COALESCE(a.architecture, '-'))
			FROM lessons l LEFT JOIN lesson_architectures a ON a.lesson_id = l.id ORDER BY l.id`
		history = `SELECT CONCAT_WS('|', lesson_id, version, COALESCE(note, '-')) FROM lesson_revisions ORDER BY lesson_id, version`
		audit   = `SELECT CONCAT_WS('|', id, action, subject_id) FROM admin_audit_logs ORDER BY id`
	)
	run := func(dry bool) string {
		t.Helper()
		var out bytes.Buffer
		if err := w.app.ApplyHeadingLevels(ctx, contentfiles.FS, email, dry, &out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	state := func() [5]string {
		return [5]string{dump(levels), dump(words), dump(lesson), dump(history), dump(audit)}
	}
	before := state()

	dry := run(true)
	if state() != before {
		t.Fatal("a dry run changed the database")
	}
	real := run(false)
	after := state()
	if after[1] != before[1] || after[2] != before[2] {
		t.Error("something besides heading levels changed")
	}
	if want := strings.NewReplacer("would publish revision", "published as revision", "Dry run, nothing changed", "Done").Replace(dry); real != want {
		t.Errorf("the dry run said\n%s\nthe real run did\n%s", dry, real)
	}
	for _, line := range []string{
		`processes  SKIPPED  "Two kinds of processes": the text differs: the content file says "` + renamed + `"`,
		`processes  SKIPPED  "` + child + `": level 3 would not put it under "` + renamed + `", as in the content file`,
		`processes  SKIPPED  "Intro": not in the content file (added on this site)`,
		`processes  17 headings, published as revision 2`,
		`threads-and-concurrency  LESSON SKIPPED, nothing written (18 headings to set): it has unpublished changes`,
		`containers  LESSON SKIPPED, nothing written (16 headings to set): it was never edited in the admin`,
		`virtual-memory  17 headings, published as revision 1`,
		fmt.Sprintf(`2 lessons skipped; %d lessons looked at.`, len(outlines)),
	} {
		if !strings.Contains(real, line) {
			t.Errorf("the report lacks %q", line)
		}
	}
	for _, o := range outlines {
		revisions := w.count(`SELECT COUNT(*) FROM lesson_revisions WHERE lesson_id = ? AND note = 'Heading levels from the content files (content:apply-heading-levels)' AND created_by = ?`, ids[o.Slug], adminID)
		deep := w.count(`SELECT COUNT(*) FROM lesson_sections WHERE lesson_id = ? AND heading_level > 1`, ids[o.Slug])
		if o.Slug == drafted || o.Slug == untouched {
			if revisions != 0 || deep != 0 {
				t.Errorf("%s must be left alone: %d revisions, %d levels", o.Slug, revisions, deep)
			}
			continue
		}
		if revisions != 1 || auditCount(t, w, "lesson.published", ids[o.Slug]) < 1 {
			t.Errorf("%s: %d revisions by the command, want 1 with its audit entry", o.Slug, revisions)
		}
		for _, h := range o.Headings {
			if o.Slug != edited && w.count(`SELECT COUNT(*) FROM lesson_sections WHERE uuid = ? AND heading_level = ?`, h.UUID, h.Level) != 1 {
				t.Errorf("%s: %q is not level %d", o.Slug, h.Text, h.Level)
			}
		}
	}

	if out := run(false); state() != after || !strings.Contains(out, "Done: 0 headings in 0 lessons;") {
		t.Errorf("a second run must change nothing:\n%s", out)
	}

	// The editor still opens and publishes what the command wrote.
	_, ed := get(t, admin, lessonURL(ids[plain], ""))
	if ed["data"].(obj)["lock_version"] != 0.0 {
		t.Error("the command must leave no draft")
	}
	if rec := admin.do("POST", lessonURL(ids[plain], "/publish"), obj{"lock_version": 0}); rec.Code != 200 {
		t.Errorf("publish after the command: %d %s", rec.Code, rec.Body.String())
	}
}

// What ApplyLevels must refuse to publish: each lesson is left exactly as it was.
func TestApplyLevelsLeavesALessonAlone(t *testing.T) {
	w := authoringWorld(t)
	admin, adminID := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	for _, c := range []struct{ name, change, reason string }{
		{"archived", `UPDATE lessons SET status = 'archived' WHERE id = ?`, "it is not published (archived)"},
		{"no summary", `UPDATE lessons SET summary = '' WHERE id = ?`, "it cannot be published again: summary"},
		{"stored under older rules", `UPDATE lessons SET title = CONCAT(title, ' ') WHERE id = ?`, "would change more than heading levels"},
		{"nothing wrong", `UPDATE lessons SET updated_at = NOW() WHERE id = ?`, ""},
	} {
		slug := newSlug()
		id := draftLesson(t, admin, chapter, slug)
		if rec := admin.do("PUT", lessonURL(id, "/draft"), copyBody(1, chapter, slug, "Levels", headed("Top", nil), headed("Part", nil))); rec.Code != 200 {
			t.Fatal(rec.Body.String())
		}
		if rec := admin.do("POST", lessonURL(id, "/publish"), obj{"lock_version": 2}); rec.Code != 200 {
			t.Fatal(rec.Body.String())
		}
		mustExec(t, w, c.change, id)
		want := []authoring.OutlineHeading{{Text: "Top", Level: 1}, {Text: "Part", Level: 2}}
		for i := range want {
			if err := w.db.QueryRow(`SELECT uuid FROM lesson_sections WHERE lesson_id = ? AND position = ?`, id, i+1).Scan(&want[i].UUID); err != nil {
				t.Fatal(err)
			}
		}
		res, err := w.svc.Authoring.ApplyLevels(context.Background(), adminID, slug, want, false)
		if err != nil {
			t.Fatal(err)
		}
		revisions, deep := 1, 0
		if c.reason == "" {
			revisions, deep = 2, 1
		}
		if !strings.Contains(res.LeftAlone, c.reason) || (c.reason == "") != (res.LeftAlone == "") {
			t.Errorf("%s: left alone because %q, want %q", c.name, res.LeftAlone, c.reason)
		}
		if n := w.count(`SELECT COUNT(*) FROM lesson_revisions WHERE lesson_id = ?`, id); n != revisions {
			t.Errorf("%s: %d revisions, want %d", c.name, n, revisions)
		}
		if n := w.count(`SELECT COUNT(*) FROM lesson_sections WHERE lesson_id = ? AND heading_level > 1`, id); n != deep {
			t.Errorf("%s: %d levels set, want %d", c.name, n, deep)
		}
	}
	if res, err := w.svc.Authoring.ApplyLevels(context.Background(), adminID, "no-such-lesson", nil, false); err != nil || res.LeftAlone == "" {
		t.Errorf("an unknown slug is reported: %v %v", res, err)
	}
}

func TestApplyHeadingLevelsNeedsAnAdmin(t *testing.T) {
	w := authoringWorld(t)
	for _, as := range []string{"", "nobody@example.test"} {
		if err := w.app.ApplyHeadingLevels(context.Background(), contentfiles.FS, as, true, io.Discard); err == nil {
			t.Errorf("--as %q must be refused", as)
		}
	}
}
