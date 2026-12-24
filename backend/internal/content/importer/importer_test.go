package importer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"testing/fstest"

	"cybercompass/internal/content/blocks"
	"cybercompass/internal/content/documents"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/storage"
	"cybercompass/internal/platform/yamlx"
	"cybercompass/testkit"
)

// tree is a small, valid content tree: one domain, one course of the given lessons (slug: section
// headings), one topic holding them and one career. Each test uses its own slugs, so tests share
// the package database without seeing each other's rows.
func tree(prefix string, lessons [][2]string) fstest.MapFS {
	var lessonYAML, slugs strings.Builder
	for _, l := range lessons {
		fmt.Fprintf(&slugs, "      - %s\n", l[0])
		fmt.Fprintf(&lessonYAML, `      - slug: %s
        title: Lesson %s
        summary: About %s.
        minutes: 10
        objectives: [Know it]
        takeaways: [It matters]
        resources: []
        sections:
`, l[0], l[0], l[0])
		for _, h := range strings.Split(l[1], "|") {
			fmt.Fprintf(&lessonYAML, "          - type: prose\n            heading: %s\n            payload:\n              text: Text of %s.\n", h, h)
		}
	}
	return fstest.MapFS{
		"domains.yaml": {Data: []byte(fmt.Sprintf(`domains:
  - slug: %[1]s-domain
    name: Domain
    description: A domain.
    skills:
      - slug: %[1]s-skill
        name: Skill
`, prefix))},
		"topics.yaml": {Data: []byte(fmt.Sprintf(`topics:
  - slug: %[1]s-topic
    domain: %[1]s-domain
    level: 1
    title: Topic
    summary: A topic.
    lessons:
%[2]s    requires: []
`, prefix, slugs.String()))},
		"careers.yaml": {Data: []byte(fmt.Sprintf(`careers:
  - slug: %[1]s-career
    title: Career
    summary: A career.
    description: A career.
    responsibilities: [Work]
    domains:
      - domain: %[1]s-domain
        level: 1
    skills: [%[1]s-skill]
    stages:
      - [%[1]s-topic]
`, prefix))},
		"courses/" + prefix + ".yaml": {Data: []byte(fmt.Sprintf(`slug: %[1]s-course
domain: %[1]s-domain
title: Course
summary: A course.
description: A course.
difficulty: 1
published_at: "2026-11-01"
objectives: [Learn]
skills: [%[1]s-skill]
prerequisites: []
chapters:
  - title: Chapter
    lessons:
%[2]s`, prefix, lessonYAML.String()))},
	}
}

func importer(t *testing.T) (*Importer, *sql.DB) {
	t.Helper()
	db := testkit.NewDB(t)
	return New(db, blocks.New(true), storage.Local{Root: t.TempDir(), BaseURL: "http://x/storage"}), db
}

func scalar[T any](t *testing.T, db *sql.DB, query string, args ...any) T {
	t.Helper()
	var v T
	if err := db.QueryRow(query, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return v
}

func TestImportsAndReimportsTheSameRows(t *testing.T) {
	im, db := importer(t)
	ctx := context.Background()
	fsys := tree("basic", [][2]string{{"basic-a", "Intro|Details"}, {"basic-b", "Only"}})
	for range 2 {
		report, err := im.Import(ctx, fsys, false)
		if err != nil {
			t.Fatal(err)
		}
		if report.LessonsWritten != 2 {
			t.Fatalf("report %+v", report)
		}
	}
	if n := scalar[int](t, db, `SELECT COUNT(*) FROM lesson_sections s JOIN lessons l ON l.id = s.lesson_id WHERE l.slug LIKE 'basic-%'`); n != 3 {
		t.Fatalf("%d sections", n)
	}
	want := documents.LessonSectionUUID("basic-a", "details")
	if got := scalar[string](t, db, `SELECT s.uuid FROM lesson_sections s JOIN lessons l ON l.id = s.lesson_id WHERE l.slug = 'basic-a' AND s.position = 2`); got != want {
		t.Fatalf("section uuid %s, want %s", got, want)
	}
}

func TestProblemsNameFileLineAndPath(t *testing.T) {
	im, _ := importer(t)
	fsys := tree("bad", [][2]string{{"bad-a", "Intro"}})
	course := string(fsys["courses/bad.yaml"].Data)
	course = strings.Replace(course, "              text: Text of Intro.", "              text: \"\"\n              colour: red", 1)
	fsys["courses/bad.yaml"] = &fstest.MapFile{Data: []byte(course)}
	_, err := im.Import(context.Background(), fsys, false)
	var problems yamlx.Problems
	if !errors.As(err, &problems) {
		t.Fatalf("got %v", err)
	}
	text := problems.Error()
	for _, want := range []string{"courses/bad.yaml:", "chapters.0.lessons.0.sections.0.payload", "Unknown field: colour."} {
		if !strings.Contains(text, want) {
			t.Errorf("problems do not mention %q:\n%s", want, text)
		}
	}
	if problems[0].Line == 0 {
		t.Error("no line number")
	}
}

func TestEditedLessonsAreSkippedUnlessForced(t *testing.T) {
	im, db := importer(t)
	ctx := context.Background()
	if _, err := im.Import(ctx, tree("edit", [][2]string{{"edit-a", "Intro"}}), false); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users (name, email, password, role, created_at, updated_at) VALUES ('Admin', 'edit-admin@example.test', 'x', 'admin', NOW(), NOW())`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE lessons SET title = 'Edited in the admin', updated_by = (SELECT id FROM users WHERE email = 'edit-admin@example.test') WHERE slug = 'edit-a'`); err != nil {
		t.Fatal(err)
	}
	report, err := im.Import(ctx, tree("edit", [][2]string{{"edit-a", "Intro"}}), false)
	if err != nil || len(report.Skipped) != 1 || report.Skipped[0] != "edit-a" {
		t.Fatalf("%v %+v", err, report)
	}
	if got := scalar[string](t, db, `SELECT title FROM lessons WHERE slug = 'edit-a'`); got != "Edited in the admin" {
		t.Fatalf("an admin edit was overwritten: %q", got)
	}
	if _, err := im.Import(ctx, tree("edit", [][2]string{{"edit-a", "Intro"}}), true); err != nil {
		t.Fatal(err)
	}
	if got := scalar[string](t, db, `SELECT title FROM lessons WHERE slug = 'edit-a'`); got != "Lesson edit-a" {
		t.Fatalf("--force did not overwrite: %q", got)
	}
}

func TestLessonsThatLeaveTheFileAreArchived(t *testing.T) {
	im, db := importer(t)
	ctx := context.Background()
	if _, err := im.Import(ctx, tree("gone", [][2]string{{"gone-a", "Intro"}, {"gone-b", "Intro"}}), false); err != nil {
		t.Fatal(err)
	}
	report, err := im.Import(ctx, tree("gone", [][2]string{{"gone-a", "Intro"}}), false)
	if err != nil || len(report.Archived) != 1 || report.Archived[0] != "gone-b" {
		t.Fatalf("%v %+v", err, report)
	}
	if status := scalar[string](t, db, `SELECT status FROM lessons WHERE slug = 'gone-b'`); status != "archived" {
		t.Fatalf("status %s: archived, never deleted", status)
	}
}

func TestARenamedHeadingGetsANewSectionUnlessAnExerciseNeedsTheOldOne(t *testing.T) {
	im, db := importer(t)
	ctx := context.Background()
	if _, err := im.Import(ctx, tree("rename", [][2]string{{"rename-a", "Old name"}}), false); err != nil {
		t.Fatal(err)
	}
	old := documents.LessonSectionUUID("rename-a", "old-name")

	// An active exercise question teaches from the old section: removing it is refused (D30).
	if _, err := db.Exec(`INSERT INTO exercises (lesson_id, pass_percent, created_at, updated_at) SELECT id, 70, NOW(), NOW() FROM lessons WHERE slug = 'rename-a'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO exercise_questions (exercise_id, ` + "`key`" + `, position, type, prompt, payload, answer, explanation, lesson_section_id, is_archived, created_at, updated_at)
		SELECT e.id, 'q1', 1, 'true_false', 'P', '[]', '{"value": true}', 'E', s.id, 0, NOW(), NOW()
		FROM exercises e JOIN lessons l ON l.id = e.lesson_id JOIN lesson_sections s ON s.lesson_id = l.id WHERE l.slug = 'rename-a'`); err != nil {
		t.Fatal(err)
	}
	_, err := im.Import(ctx, tree("rename", [][2]string{{"rename-a", "New name"}}), false)
	var p *httpx.Problem
	if !errors.As(err, &p) || p.Status != 409 || !strings.Contains(p.Title, `"Old name" (q1)`) {
		t.Fatalf("got %v", err)
	}
	if n := scalar[int](t, db, `SELECT COUNT(*) FROM lesson_sections WHERE uuid = ?`, old); n != 1 {
		t.Fatal("the refused import changed the sections")
	}

	if _, err := db.Exec(`UPDATE exercise_questions SET is_archived = 1 WHERE ` + "`key`" + ` = 'q1'`); err != nil {
		t.Fatal(err)
	}
	if _, err := im.Import(ctx, tree("rename", [][2]string{{"rename-a", "New name"}}), false); err != nil {
		t.Fatal(err)
	}
	if n := scalar[int](t, db, `SELECT COUNT(*) FROM lesson_sections WHERE uuid = ?`, old); n != 0 {
		t.Fatal("the old section is still there")
	}
	if n := scalar[int](t, db, `SELECT COUNT(*) FROM lesson_sections WHERE uuid = ?`, documents.LessonSectionUUID("rename-a", "new-name")); n != 1 {
		t.Fatal("the renamed section did not get its new UUID")
	}
}

func TestCrossFileReferencesAreChecked(t *testing.T) {
	im, _ := importer(t)
	fsys := tree("refs", [][2]string{{"refs-a", "Intro"}})
	topics := strings.Replace(string(fsys["topics.yaml"].Data), "      - refs-a\n", "      - refs-a\n      - missing-lesson\n", 1)
	fsys["topics.yaml"] = &fstest.MapFile{Data: []byte(topics)}
	_, err := im.Import(context.Background(), fsys, false)
	if err == nil || !strings.Contains(err.Error(), "topics.yaml:") || !strings.Contains(err.Error(), "Unknown lesson missing-lesson.") {
		t.Fatalf("got %v", err)
	}
}

func withPost(fsys fstest.MapFS, slug string) fstest.MapFS {
	fsys["posts/"+slug+".yaml"] = &fstest.MapFile{Data: []byte(`slug: ` + slug + `
title: Post
summary: A post.
tags: [one]
published_at: "2026-11-22"
sections:
  - type: prose
    heading: Intro
    payload:
      text: Text.
`)}
	return fsys
}

func withGraph(fsys fstest.MapFS, prefix, from, to string) fstest.MapFS {
	name := "courses/" + prefix + ".yaml"
	course := strings.Replace(string(fsys[name].Data), "prerequisites: []\n", `prerequisites: []
graph:
  version: 1
  problem: Why this course exists.
  layout: auto
  edges:
    - from: `+from+`
      to: `+to+`
      type: builds-on
`, 1)
	fsys[name] = &fstest.MapFile{Data: []byte(course)}
	return fsys
}

func adminUser(t *testing.T, db *sql.DB, email string) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO users (name, email, password, role, created_at, updated_at) VALUES ('Admin', ?, 'x', 'admin', NOW(), NOW())`, email); err != nil {
		t.Fatal(err)
	}
}

func TestPostsAreSkippedWhenEditedAndArchivedWhenGone(t *testing.T) {
	im, db := importer(t)
	ctx := context.Background()
	lessons := [][2]string{{"posts-a", "Intro"}}
	if _, err := im.Import(ctx, withPost(withPost(tree("posts", lessons), "keep-post"), "drop-post"), false); err != nil {
		t.Fatal(err)
	}
	adminUser(t, db, "posts-admin@example.test")
	if _, err := db.Exec(`UPDATE posts SET title = 'Edited', updated_by = (SELECT id FROM users WHERE email = 'posts-admin@example.test') WHERE slug = 'keep-post'`); err != nil {
		t.Fatal(err)
	}
	report, err := im.Import(ctx, withPost(tree("posts", lessons), "keep-post"), false)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(report.Skipped) != "[keep-post]" || !strings.Contains(fmt.Sprint(report.Archived), "drop-post") {
		t.Fatalf("%+v", report)
	}
	if got := scalar[string](t, db, `SELECT title FROM posts WHERE slug = 'keep-post'`); got != "Edited" {
		t.Fatalf("an admin edit was overwritten: %q", got)
	}
	if got := scalar[string](t, db, `SELECT status FROM posts WHERE slug = 'drop-post'`); got != "archived" {
		t.Fatalf("status %s", got)
	}
}

func TestTopicLinksToAdminOwnedLessonsAreKept(t *testing.T) {
	im, db := importer(t)
	ctx := context.Background()
	if _, err := im.Import(ctx, tree("links", [][2]string{{"links-a", "Intro"}, {"links-b", "Intro"}}), false); err != nil {
		t.Fatal(err)
	}
	adminUser(t, db, "links-admin@example.test")
	if _, err := db.Exec(`UPDATE lessons SET updated_by = (SELECT id FROM users WHERE email = 'links-admin@example.test') WHERE slug = 'links-b'`); err != nil {
		t.Fatal(err)
	}
	// links-b leaves the topic in the file but is admin-owned: its link stays (D19).
	fsys := tree("links", [][2]string{{"links-a", "Intro"}, {"links-b", "Intro"}})
	fsys["topics.yaml"] = &fstest.MapFile{Data: []byte(strings.Replace(string(fsys["topics.yaml"].Data), "      - links-b\n", "", 1))}
	if _, err := im.Import(ctx, fsys, false); err != nil {
		t.Fatal(err)
	}
	if n := scalar[int](t, db, `SELECT COUNT(*) FROM topic_lessons x JOIN topics t ON t.id = x.topic_id WHERE t.slug = 'links-topic'`); n != 2 {
		t.Fatalf("%d links: the admin-owned lesson's link was removed", n)
	}
}

func TestCourseMapsSavedInTheAdminAreSkipped(t *testing.T) {
	im, db := importer(t)
	ctx := context.Background()
	lessons := [][2]string{{"map-a", "Intro"}, {"map-b", "Intro"}}
	if _, err := im.Import(ctx, withGraph(tree("map", lessons), "map", "map-a", "map-b"), false); err != nil {
		t.Fatal(err)
	}
	lock := `SELECT g.lock_version FROM course_graphs g JOIN courses c ON c.id = g.course_id WHERE c.slug = 'map-course'`
	if _, err := im.Import(ctx, withGraph(tree("map", lessons), "map", "map-a", "map-b"), false); err != nil {
		t.Fatal(err)
	}
	if v := scalar[int](t, db, lock); v != 1 {
		t.Fatalf("an unchanged map bumped its lock to %d", v)
	}
	if _, err := im.Import(ctx, withGraph(tree("map", lessons), "map", "map-b", "map-a"), false); err != nil {
		t.Fatal(err)
	}
	if v := scalar[int](t, db, lock); v != 2 {
		t.Fatalf("a changed map has lock %d, want 2", v)
	}
	adminUser(t, db, "map-admin@example.test")
	if _, err := db.Exec(`UPDATE course_graphs SET updated_by = (SELECT id FROM users WHERE email = 'map-admin@example.test')`); err != nil {
		t.Fatal(err)
	}
	report, err := im.Import(ctx, tree("map", lessons), false) // the file drops the map
	if err != nil || fmt.Sprint(report.GraphsSkipped) != "[map-course]" {
		t.Fatalf("%v %+v", err, report)
	}
	if n := scalar[int](t, db, `SELECT COUNT(*) FROM course_graphs g JOIN courses c ON c.id = g.course_id WHERE c.slug = 'map-course'`); n != 1 {
		t.Fatal("the admin's map was removed")
	}
}

func TestALockedLessonKeepsItsPositionAndTheFileLessonMovesToTheEnd(t *testing.T) {
	im, db := importer(t)
	ctx := context.Background()
	if _, err := im.Import(ctx, tree("pos", [][2]string{{"pos-a", "Intro"}, {"pos-b", "Intro"}}), false); err != nil {
		t.Fatal(err)
	}
	adminUser(t, db, "pos-admin@example.test")
	if _, err := db.Exec(`UPDATE lessons SET updated_by = (SELECT id FROM users WHERE email = 'pos-admin@example.test') WHERE slug = 'pos-a'`); err != nil {
		t.Fatal(err)
	}
	// The file swaps them: pos-b wants position 1, which the locked pos-a holds.
	if _, err := im.Import(ctx, tree("pos", [][2]string{{"pos-b", "Intro"}, {"pos-a", "Intro"}}), false); err != nil {
		t.Fatal(err)
	}
	if a, b := scalar[int](t, db, `SELECT position FROM lessons WHERE slug = 'pos-a'`), scalar[int](t, db, `SELECT position FROM lessons WHERE slug = 'pos-b'`); a != 1 || b != 2 {
		t.Fatalf("positions a=%d b=%d, want 1 and 2", a, b)
	}
}

func TestRepeatedSlugsAreRefused(t *testing.T) {
	im, _ := importer(t)
	fsys := tree("twice", [][2]string{{"twice-a", "Intro"}})
	careers := string(fsys["careers.yaml"].Data)
	fsys["careers.yaml"] = &fstest.MapFile{Data: []byte(careers + strings.TrimPrefix(careers, "careers:\n"))}
	_, err := im.Import(context.Background(), fsys, false)
	if err == nil || !strings.Contains(err.Error(), "careers.yaml:") || !strings.Contains(err.Error(), "used twice") {
		t.Fatalf("got %v", err)
	}
}

// A forced import overwrites what an admin may have open: their working copy gets a new lock
// version, so saving it is a 409 instead of a silent overwrite (plan J.13).
func TestAForcedImportInvalidatesTheAdminsOpenWorkingCopy(t *testing.T) {
	im, db := importer(t)
	ctx := context.Background()
	lessons := [][2]string{{"lockd-a", "Intro"}}
	if _, err := im.Import(ctx, withPost(tree("lockd", lessons), "lockd-post"), false); err != nil {
		t.Fatal(err)
	}
	adminUser(t, db, "lockd-admin@example.test")
	for _, q := range []string{
		`INSERT INTO lesson_drafts (lesson_id, snapshot, lock_version, created_at, updated_at) SELECT id, '{}', 4, NOW(), NOW() FROM lessons WHERE slug = 'lockd-a'`,
		`INSERT INTO post_drafts (post_id, snapshot, lock_version, created_at, updated_at) SELECT id, '{}', 7, NOW(), NOW() FROM posts WHERE slug = 'lockd-post'`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	lessonLock := `SELECT d.lock_version FROM lesson_drafts d JOIN lessons l ON l.id = d.lesson_id WHERE l.slug = 'lockd-a'`
	postLock := `SELECT d.lock_version FROM post_drafts d JOIN posts p ON p.id = d.post_id WHERE p.slug = 'lockd-post'`
	// Without --force a draft makes the lesson and the post skipped, and nothing changes.
	if _, err := im.Import(ctx, withPost(tree("lockd", lessons), "lockd-post"), false); err != nil {
		t.Fatal(err)
	}
	if scalar[int](t, db, lessonLock) != 4 || scalar[int](t, db, postLock) != 7 {
		t.Fatal("a skipped import leaves the working copies alone")
	}
	if _, err := im.Import(ctx, withPost(tree("lockd", lessons), "lockd-post"), true); err != nil {
		t.Fatal(err)
	}
	if got := scalar[int](t, db, lessonLock); got != 5 {
		t.Fatalf("lesson draft lock_version %d, want 5", got)
	}
	if got := scalar[int](t, db, postLock); got != 8 {
		t.Fatalf("post draft lock_version %d, want 8", got)
	}
}

// withImage adds a media block naming an image file to the first lesson of a tree.
func withImage(fsys fstest.MapFS, prefix, file string) {
	name := "courses/" + prefix + ".yaml"
	course := string(fsys[name].Data)
	course = strings.Replace(course, "        sections:\n", "        sections:\n          - type: media\n            heading: A picture\n            payload:\n              media: {file: "+file+", alt: A picture}\n", 1)
	fsys[name] = &fstest.MapFile{Data: []byte(course)}
	img := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for x := range 40 {
		img.Set(x, x%30, color.RGBA{R: uint8(x * 6), A: 255}) //nolint:gosec // small
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	fsys[file] = &fstest.MapFile{Data: buf.Bytes()}
}

func TestAMissingMediaFileIsRestoredWithTheSameRowAndBytes(t *testing.T) {
	im, db := importer(t)
	disk := im.disk
	ctx := context.Background()
	fsys := tree("pic", [][2]string{{"pic-a", "Intro"}})
	withImage(fsys, "pic", "media/pic.png")
	if _, err := im.Import(ctx, fsys, false); err != nil {
		t.Fatal(err)
	}
	id := scalar[uint64](t, db, `SELECT id FROM lesson_media WHERE source = 'media/pic.png'`)
	path := scalar[string](t, db, `SELECT path FROM lesson_media WHERE id = ?`, id)
	before, err := disk.Get(ctx, path)
	if err != nil {
		t.Fatal(err)
	}

	check, err := CheckMedia(ctx, db, disk)
	if err != nil || len(check.Missing) != 0 {
		t.Fatalf("nothing is missing yet: %+v %v", check, err)
	}
	if err := disk.Delete(ctx, path); err != nil {
		t.Fatal(err)
	}
	if err := disk.Put(ctx, "lesson-media/stray.webp", []byte("x"), ""); err != nil {
		t.Fatal(err)
	}
	check, err = CheckMedia(ctx, db, disk)
	if err != nil {
		t.Fatal(err)
	}
	if len(check.Missing) != 1 || !strings.HasSuffix(check.Missing[0], path) || len(check.Orphans) != 1 || check.Orphans[0] != "lesson-media/stray.webp" {
		t.Fatalf("the check reports the missing file and the orphan: %+v", check)
	}
	if ok, _ := disk.Exists(ctx, "lesson-media/stray.webp"); !ok {
		t.Fatal("the check deletes nothing")
	}

	report, err := im.Import(ctx, fsys, false)
	if err != nil {
		t.Fatal(err)
	}
	if report.MediaRestored != 1 {
		t.Fatalf("restored %d", report.MediaRestored)
	}
	after, err := disk.Get(ctx, path)
	if err != nil || sha256.Sum256(after) != sha256.Sum256(before) {
		t.Fatalf("the file is back with the same bytes: %v", err)
	}
	if got := scalar[uint64](t, db, `SELECT id FROM lesson_media WHERE source = 'media/pic.png'`); got != id {
		t.Fatalf("row id %d, was %d", got, id)
	}
	if report, err = im.Import(ctx, fsys, false); err != nil || report.MediaRestored != 0 {
		t.Fatalf("a second import restores nothing: %+v %v", report, err)
	}
}

func TestACourseWrittenInTheAdminKeepsItsMetadataUnlessForced(t *testing.T) {
	im, db := importer(t)
	ctx := context.Background()
	lessons := [][2]string{{"own-a", "Intro"}}
	if _, err := im.Import(ctx, tree("own", lessons), false); err != nil {
		t.Fatal(err)
	}
	adminUser(t, db, "own-admin@example.test")
	if _, err := db.Exec(`UPDATE courses SET title = 'Edited', is_published = 0, updated_by = (SELECT id FROM users WHERE email = 'own-admin@example.test') WHERE slug = 'own-course'`); err != nil {
		t.Fatal(err)
	}
	report, err := im.Import(ctx, tree("own", lessons), false)
	if err != nil || fmt.Sprint(report.CoursesSkipped) != "[own-course]" {
		t.Fatalf("%v %+v", err, report)
	}
	if got := scalar[string](t, db, `SELECT title FROM courses WHERE slug = 'own-course'`); got != "Edited" {
		t.Fatalf("title %q: the import overwrote the admin's course", got)
	}
	if scalar[int](t, db, `SELECT is_published FROM courses WHERE slug = 'own-course'`) != 0 {
		t.Fatal("the import published a course the admin unpublished")
	}
	if _, err := im.Import(ctx, tree("own", lessons), true); err != nil {
		t.Fatal(err)
	}
	if got := scalar[string](t, db, `SELECT title FROM courses WHERE slug = 'own-course'`); got == "Edited" {
		t.Fatal("--force did not restore the file's course")
	}
	if n := scalar[int](t, db, `SELECT COUNT(*) FROM courses WHERE slug = 'own-course' AND updated_by IS NULL`); n != 1 {
		t.Fatal("--force hands the course back to the files")
	}
}

// §6.5: an import announces nothing, and a lesson an interrupted publish left waiting keeps waiting.
func TestAnImportMarksOnlyTheLessonsItMakesVisibleAsAnnounced(t *testing.T) {
	im, db := importer(t)
	ctx := context.Background()
	if _, err := im.Import(ctx, tree("ann", [][2]string{{"ann-a", "Intro"}}), false); err != nil {
		t.Fatal(err)
	}
	waiting := func() string {
		return scalar[string](t, db, `SELECT COALESCE(GROUP_CONCAT(slug ORDER BY slug), '') FROM lessons WHERE slug LIKE 'ann-%' AND announced_at IS NULL`)
	}
	if got := waiting(); got != "" {
		t.Fatalf("lessons an import made visible: %q wait", got)
	}
	if _, err := db.Exec(`UPDATE lessons SET announced_at = NULL WHERE slug = 'ann-a'`); err != nil {
		t.Fatal(err)
	}
	if _, err := im.Import(ctx, tree("ann", [][2]string{{"ann-a", "Intro"}, {"ann-b", "Intro"}}), false); err != nil {
		t.Fatal(err)
	}
	if got := waiting(); got != "ann-a" {
		t.Fatalf("waiting after the next import: %q", got)
	}
}

func TestADatabaseOnlyCourseIsLeftAloneByAnImport(t *testing.T) {
	im, db := importer(t)
	ctx := context.Background()
	if _, err := im.Import(ctx, tree("only", [][2]string{{"only-a", "Intro"}}), false); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO courses (domain_id, slug, title, summary, description, difficulty, objectives, is_published, created_at, updated_at)
		SELECT domain_id, 'db-only', 'Only here', 's', 'd', 1, '[]', 0, NOW(), NOW() FROM courses WHERE slug = 'only-course'`); err != nil {
		t.Fatal(err)
	}
	if _, err := im.Import(ctx, tree("only", [][2]string{{"only-a", "Intro"}}), true); err != nil {
		t.Fatal(err)
	}
	if n := scalar[int](t, db, `SELECT COUNT(*) FROM courses WHERE slug = 'db-only' AND is_published = 0 AND title = 'Only here'`); n != 1 {
		t.Fatal("a course that is in no file was changed")
	}
}
