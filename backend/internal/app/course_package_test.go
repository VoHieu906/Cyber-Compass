package app

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"

	"cybercompass/internal/content/packages"
)

// A course package may carry the course, its chapters and its map (ARCHITECTURE §6.9). Planning
// writes nothing; the import writes it all in one transaction.

func lessonDoc(slug, title string) obj {
	return obj{"slug": slug, "title": title, "summary": "S", "minutes": 5, "objectives": []any{"Do it"}, "takeaways": []any{}, "resources": []any{},
		"sections": []any{obj{"type": "prose", "heading": "First", "payload": obj{"text": "One."}}}}
}

func edge(from, to string) obj { return obj{"from": from, "to": to, "type": "builds-on"} }

func coursePkg(slug string, extra obj, docs ...obj) obj {
	items := make([]any, len(docs))
	for i, d := range docs {
		items[i] = d
	}
	m := obj{"format": "cybercompass.content", "format_version": 1, "kind": "course", "generator": "test", "target": obj{"course": slug}, "documents": items}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func item(chapter any, doc obj) obj { return obj{"chapter": chapter, "document": doc} }

func graphOf(edges ...any) obj {
	return obj{"version": 1, "problem": "Why this course exists.", "layout": "auto", "edges": edges}
}

// checkCourse uploads a course package as a zip and returns its transfer id and report.
func checkCourse(t *testing.T, w *world, c *client, manifest obj) (uint64, obj) {
	t.Helper()
	id := upload(t, c, "course.ccpkg.zip", zipOf(t, map[string][]byte{"manifest.json": pkgJSON(t, manifest)}))
	w.drain()
	tr := transferOf(t, c, id)
	if tr["status"] != "ready" {
		t.Fatalf("validated: %v", tr)
	}
	return id, tr["report"].(obj)
}

func applyTransfer(t *testing.T, w *world, c *client, id uint64) {
	t.Helper()
	if rec := c.do("POST", fmt.Sprintf("%s/%d/apply", trBase, id), obj{}); rec.Code != 202 {
		t.Fatalf("apply: %d %s", rec.Code, rec.Body.String())
	}
	w.drain()
	if tr := transferOf(t, c, id); tr["status"] != "applied" {
		t.Fatalf("applied: %v", tr)
	}
}

func newCourseMeta() obj {
	return obj{"title": "Computer Architecture 101", "summary": "How a computer is built.", "description": "From gates to caches.", "domain": "networking",
		"difficulty": 1, "objectives": []any{"Name the parts of a CPU"}, "skills": []any{}, "prerequisites": []any{}}
}

func issuePaths(rep obj) map[string]string {
	out := map[string]string{}
	for _, i := range list(rep["issues"]) {
		m := i.(obj)
		out[str(m["path"])] = str(m["code"])
	}
	return out
}

func TestACoursePackageCreatesTheCourseItsChaptersLessonsAndMapInOneImport(t *testing.T) {
	w := authoringWorld(t)
	admin, adminID := adminOf(t, w)
	slug, a, b := newSlug(), newSlug(), newSlug()
	m := coursePkg(slug, obj{
		"course":   newCourseMeta(),
		"chapters": []any{obj{"title": "Basics"}, obj{"title": "Memory"}},
		"graph":    graphOf(edge(a, b)),
	}, item("Basics", lessonDoc(a, "Gates")), item(2, lessonDoc(b, "Caches")))

	id, rep := checkCourse(t, w, admin, m)
	if rep["valid"] != true {
		t.Fatalf("report: %v", rep)
	}
	cr := rep["course"].(obj)
	if cr["action"] != "create" || cr["map"].(obj)["action"] != "create" || len(list(cr["chapters"])) != 2 || list(cr["chapters"])[0].(obj)["action"] != "create" {
		t.Errorf("the preview says what will be created: %v", cr)
	}
	for _, d := range list(rep["documents"]) {
		if d.(obj)["is_new"] != true {
			t.Errorf("a new lesson: %v", d)
		}
	}
	if w.count(`SELECT COUNT(*) FROM courses WHERE slug = ?`, slug) != 0 {
		t.Fatal("a check writes nothing")
	}

	applyTransfer(t, w, admin, id)
	var courseID, owner uint64
	var published bool
	if err := w.db.QueryRow(`SELECT id, is_published, updated_by FROM courses WHERE slug = ?`, slug).Scan(&courseID, &published, &owner); err != nil || published || owner != adminID {
		t.Fatalf("an unpublished course owned by the admin: %v %v %d", err, published, owner)
	}
	if w.count(`SELECT COUNT(*) FROM course_chapters WHERE course_id = ?`, courseID) != 2 {
		t.Error("two chapters")
	}
	var chapterOfB string
	_ = w.db.QueryRow(`SELECT ch.title FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id WHERE l.slug = ?`, b).Scan(&chapterOfB)
	if chapterOfB != "Memory" || w.count(`SELECT COUNT(*) FROM lessons WHERE slug IN (?, ?) AND status = 'draft'`, a, b) != 2 {
		t.Errorf("two draft lessons in their chapters: %q", chapterOfB)
	}
	if w.count(`SELECT COUNT(*) FROM course_graphs WHERE course_id = ? AND updated_by = ?`, courseID, adminID) != 1 {
		t.Error("the map is saved and owned by the admin")
	}
	if auditCount(t, w, "course.created", courseID) != 1 || auditCount(t, w, "course_graph.saved", courseID) != 1 || w.count(`SELECT COUNT(*) FROM admin_audit_logs WHERE action = 'chapter.created' AND JSON_EXTRACT(changes, '$.course_id') = ?`, courseID) != 2 {
		t.Error("the course, its chapters and its map are each audited")
	}
	var changes string
	_ = w.db.QueryRow(`SELECT changes FROM admin_audit_logs WHERE action = 'course_graph.saved' AND subject_id = ?`, courseID).Scan(&changes)
	if !strings.Contains(changes, `"source": "package"`) {
		t.Errorf("the map history says where the map came from: %s", changes)
	}
	// The course is invisible to learners until it is published (it has no published lesson yet).
	learner, _ := signedIn(t, w)
	if code, _ := get(t, learner, "/api/v1/courses/"+slug); code != 404 {
		t.Errorf("an unpublished course is hidden: %d", code)
	}

	// Round trip: export, import again: nothing changes.
	var out bytes.Buffer
	if _, _, err := w.pkgs().ExportZip(context.Background(), &out, "course", courseID, nil); err != nil {
		t.Fatal(err)
	}
	id = upload(t, admin, "again.ccpkg.zip", out.Bytes())
	w.drain()
	rep = transferOf(t, admin, id)["report"].(obj)
	cr = rep["course"].(obj)
	if rep["valid"] != true || cr["action"] != "unchanged" || cr["map"].(obj)["action"] != "unchanged" || list(cr["chapters"])[0].(obj)["action"] != "exists" {
		t.Errorf("an exported course imports back unchanged: %v", rep)
	}
}

func (w *world) pkgs() *packages.Service {
	svc, _ := w.app.Services()
	return svc.Packages
}

func TestACourseMapSavedInTheAdminIsKeptUnlessTheAdminChoosesToReplaceIt(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	slug, a, b := newSlug(), newSlug(), newSlug()
	first := coursePkg(slug, obj{"course": newCourseMeta(), "chapters": []any{obj{"title": "One"}}, "graph": graphOf(edge(a, b))},
		item("One", lessonDoc(a, "A")), item("One", lessonDoc(b, "B")))
	id, _ := checkCourse(t, w, admin, first)
	applyTransfer(t, w, admin, id)

	second := coursePkg(slug, obj{"graph": graphOf(edge(b, a))}, item("One", lessonDoc(a, "A")), item("One", lessonDoc(b, "B")))
	id, rep := checkCourse(t, w, admin, second)
	if rep["valid"] != true || rep["course"].(obj)["map"].(obj)["action"] != "skip" {
		t.Fatalf("the admin's map is skipped: %v", rep)
	}
	if !hasWarning(rep, "graph_skipped") {
		t.Error("a warning says the map was skipped")
	}
	if rec := admin.do("POST", fmt.Sprintf("%s/%d/validate", trBase, id), obj{"replace_map": true}); rec.Code != 200 {
		t.Fatalf("validate: %d %s", rec.Code, rec.Body.String())
	}
	w.drain()
	rep = transferOf(t, admin, id)["report"].(obj)
	if rep["course"].(obj)["map"].(obj)["action"] != "replace" || !hasWarning(rep, "graph_replaced") {
		t.Fatalf("replace_map is kept with the transfer: %v", rep["course"])
	}
	applyTransfer(t, w, admin, id)
	var g string
	_ = w.db.QueryRow(`SELECT g.graph FROM course_graphs g JOIN courses c ON c.id = g.course_id WHERE c.slug = ?`, slug).Scan(&g)
	if !strings.Contains(g, `"from": "`+b+`"`) {
		t.Errorf("the package's map replaced it: %s", g)
	}
}

func hasWarning(rep obj, code string) bool {
	for _, x := range list(rep["warnings"]) {
		if str(x.(obj)["code"]) == code {
			return true
		}
	}
	return false
}

func TestACoursePackageReportsEveryProblemByItsPackagePath(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	slug, a := newSlug(), newSlug()
	meta := newCourseMeta()
	meta["domain"] = "no-such-domain"
	meta["prerequisites"] = []any{"no-such-course"}
	meta["difficulty"] = 4
	m := coursePkg(slug, obj{
		"course":   meta,
		"chapters": []any{obj{"title": "One"}, obj{"title": "One"}, obj{"title": ""}},
		"graph":    graphOf(edge(a, "no-such-lesson")),
	}, item("One", lessonDoc(a, "A")), item("Missing chapter", lessonDoc(newSlug(), "B")))
	_, rep := checkCourse(t, w, admin, m)
	got := issuePaths(rep)
	for path, code := range map[string]string{
		"course.difficulty":   "enum",
		"chapters.1.title":    "duplicate_chapter",
		"chapters.2.title":    "min_length",
		"documents.1.chapter": "unknown_chapter",
		"graph.edges.0.to":    "unknown_lesson",
	} {
		if got[path] != code {
			t.Errorf("%s: %q, want %q (all: %v)", path, got[path], code, got)
		}
	}
	meta["difficulty"] = 1
	m = coursePkg(slug, obj{"course": meta, "chapters": []any{obj{"title": "One"}}}, item("One", lessonDoc(a, "A")))
	_, rep = checkCourse(t, w, admin, m)
	got = issuePaths(rep)
	if got["course.domain"] != "unknown_domain" || got["course.prerequisites.0"] != "unknown_course" {
		t.Errorf("references: %v", got)
	}
	// Without a `course` object a missing course stays an error that says how to fix it.
	_, rep = checkCourse(t, w, admin, coursePkg(newSlug(), nil, item("One", lessonDoc(newSlug(), "A"))))
	if issuePaths(rep)["target.course"] != "unknown_course" {
		t.Errorf("an unknown course: %v", issuePaths(rep))
	}
}

func TestAFailureAfterTheWritesLeavesNothingBehind(t *testing.T) {
	w := authoringWorld(t)
	_, adminID := adminOf(t, w)
	slug, a, b := newSlug(), newSlug(), newSlug()
	manifest := pkgJSON(t, coursePkg(slug, obj{"course": newCourseMeta(), "chapters": []any{obj{"title": "One"}}, "graph": graphOf(edge(a, b))},
		item("One", lessonDoc(a, "A")), item("One", lessonDoc(b, "B"))))
	b2 := zipOf(t, map[string][]byte{"manifest.json": manifest})
	bundle, issues := packages.OpenBundle(bytes.NewReader(b2), int64(len(b2)))
	if len(issues) > 0 {
		t.Fatal(issues)
	}
	chapters := w.count(`SELECT COUNT(*) FROM course_chapters`)
	graphs := w.count(`SELECT COUNT(*) FROM course_graphs`)
	boom := errors.New("boom")
	_, err := w.pkgs().ImportSource(context.Background(), adminID, packages.Source{Bundle: bundle}, nil, func(context.Context, *sql.Tx, *packages.Report) error { return boom })
	if !errors.Is(err, boom) {
		t.Fatalf("%v", err)
	}
	if w.count(`SELECT COUNT(*) FROM courses WHERE slug = ?`, slug) != 0 || w.count(`SELECT COUNT(*) FROM lessons WHERE slug IN (?, ?)`, a, b) != 0 ||
		w.count(`SELECT COUNT(*) FROM course_chapters`) != chapters || w.count(`SELECT COUNT(*) FROM course_graphs`) != graphs {
		t.Error("the course, its chapters, its lessons and its map are all rolled back")
	}
}

func TestAPublishedCourseKeepsItsDetailsWhenAPackageChangesThem(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	slug, a := newSlug(), newSlug()
	id, _ := checkCourse(t, w, admin, coursePkg(slug, obj{"course": newCourseMeta(), "chapters": []any{obj{"title": "One"}}}, item("One", lessonDoc(a, "A"))))
	applyTransfer(t, w, admin, id)
	var courseID, lessonID uint64
	_ = w.db.QueryRow(`SELECT c.id, l.id FROM courses c JOIN course_chapters ch ON ch.course_id = c.id JOIN lessons l ON l.course_chapter_id = ch.id WHERE c.slug = ?`, slug).Scan(&courseID, &lessonID)
	if rec := admin.do("POST", lessonURL(lessonID, "/publish"), obj{"lock_version": 2}); rec.Code != 200 {
		t.Fatalf("publish lesson: %d %s", rec.Code, rec.Body.String())
	}
	if rec := admin.do("PUT", courseURL(courseID, "/published"), obj{"published": true}); rec.Code != 200 {
		t.Fatalf("publish course: %d %s", rec.Code, rec.Body.String())
	}
	meta := newCourseMeta()
	meta["title"] = "Renamed by a package"
	id, rep := checkCourse(t, w, admin, coursePkg(slug, obj{"course": meta}, item("One", lessonDoc(a, "A"))))
	if rep["valid"] != true || rep["course"].(obj)["action"] != "skipped" || !hasWarning(rep, "course_published") {
		t.Fatalf("the preview says the details are kept: %v", rep)
	}
	applyTransfer(t, w, admin, id)
	var title string
	_ = w.db.QueryRow(`SELECT title FROM courses WHERE id = ?`, courseID).Scan(&title)
	if title != "Computer Architecture 101" {
		t.Errorf("a published course's details are the form's to change: %q", title)
	}
}

func TestTheCommandLineExportsACourseAsAZipThatImportsBack(t *testing.T) {
	w := authoringWorld(t)
	_, adminID := adminOf(t, w)
	var email string
	if err := w.db.QueryRow(`SELECT email FROM users WHERE id = ?`, adminID).Scan(&email); err != nil {
		t.Fatal(err)
	}
	file := t.TempDir() + "/course.ccpkg.zip"
	var out bytes.Buffer
	ctx := context.Background()
	if err := w.app.Package(ctx, PackageOptions{Action: "export", As: email, Course: "networking-fundamentals", Out: file}, nil, &out); err != nil {
		t.Fatal(err)
	}
	if err := w.app.Package(ctx, PackageOptions{Action: "export", As: email, Course: "networking-fundamentals"}, nil, &out); err == nil || !strings.Contains(err.Error(), "--out") {
		t.Errorf("a zip needs a file: %v", err)
	}
	out.Reset()
	if err := w.app.Package(ctx, PackageOptions{Action: "validate", File: file, ReplaceMap: true}, nil, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
}

func archOf(links ...[2]string) obj { // links: {node id, lesson slug}
	for len(links) < 2 { // an architecture has at least two nodes
		links = append(links, [2]string{fmt.Sprintf("plain%d", len(links)), ""})
	}
	nodes := make([]any, len(links))
	for i, l := range links {
		n := obj{"id": fmt.Sprintf("n%d", i), "label": "Node " + l[0], "section": "first"}
		if l[1] != "" {
			n["lesson"] = l[1]
		}
		nodes[i] = n
	}
	return obj{"version": 1, "problem": "How the pieces fit.", "shape": "pipeline", "nodes": nodes}
}

func TestANewCourseWithNewChaptersAndLessonsIsCheckedAgainstItsOwnCourseOnly(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	slug, a, b, c, d := newSlug(), newSlug(), newSlug(), newSlug(), newSlug()
	withArch := func(doc obj, links ...[2]string) obj { doc["architecture"] = archOf(links...); return doc }
	m := coursePkg(slug, obj{
		"course":   newCourseMeta(),
		"chapters": []any{obj{"title": "Gates"}, obj{"title": "CPU"}, obj{"title": "Memory"}},
		"graph": obj{"version": 1, "problem": "From gates to caches.", "layout": "manual",
			"placement": obj{a: obj{"col": 0, "row": 0}, b: obj{"col": 1, "row": 0}, c: obj{"col": 2, "row": 0}, d: obj{"col": 2, "row": 1}},
			"edges":     []any{edge(a, b), edge(b, c), edge(b, d)}},
	},
		item(1, withArch(lessonDoc(a, "Gates"), [2]string{"cpu", b})),
		item("CPU", withArch(lessonDoc(b, "CPU"), [2]string{"gates", a}, [2]string{"cache", c})),
		item(3, withArch(lessonDoc(c, "Caches"), [2]string{"cpu", b})),
		item("Memory", lessonDoc(d, "RAM")))

	id, rep := checkCourse(t, w, admin, m)
	if rep["valid"] != true {
		t.Fatalf("lessons that link each other inside their own new course: %v", rep["issues"])
	}
	for _, x := range list(rep["warnings"]) {
		if code := str(x.(obj)["code"]); strings.HasPrefix(code, "map_") && code != "map_no_problem" {
			t.Errorf("every lesson is placed and connected: %v", x)
		}
	}
	applyTransfer(t, w, admin, id)
	var lessonID uint64
	_ = w.db.QueryRow(`SELECT id FROM lessons WHERE slug = ?`, b).Scan(&lessonID)
	_, body := get(t, admin, fmt.Sprintf("/api/v1/admin/content/lessons/%d", lessonID))
	arch := fmt.Sprint(body["data"].(obj)["working_copy"].(obj)["architecture"])
	if !strings.Contains(arch, a) || !strings.Contains(arch, c) {
		t.Errorf("the links between the package's lessons are kept in the draft: %s", arch)
	}
	var courseID uint64
	_ = w.db.QueryRow(`SELECT id FROM courses WHERE slug = ?`, slug).Scan(&courseID)
	var chapters string
	_ = w.db.QueryRow(`SELECT GROUP_CONCAT(title ORDER BY position) FROM course_chapters WHERE course_id = ?`, courseID).Scan(&chapters)
	if chapters != "Gates,CPU,Memory" {
		t.Errorf("chapters in order: %s", chapters)
	}

	// A link to a lesson of ANOTHER course is refused, even though that lesson exists: the package is
	// checked against its own course, whatever chapter of whatever course happens to be first.
	var other string
	_ = w.db.QueryRow(`SELECT l.slug FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id JOIN courses co ON co.id = ch.course_id WHERE co.slug = 'networking-fundamentals' ORDER BY l.id LIMIT 1`).Scan(&other)
	x, y := newSlug(), newSlug()
	bad := coursePkg(newSlug(), obj{"course": newCourseMeta(), "chapters": []any{obj{"title": "One"}}},
		item("One", withArch(lessonDoc(x, "X"), [2]string{"other", other}, [2]string{"gone", "no-such-lesson"}, [2]string{"self", x}, [2]string{"fine", y})),
		item("One", lessonDoc(y, "Y")))
	_, rep = checkCourse(t, w, admin, bad)
	got := issuePaths(rep)
	for _, i := range []int{0, 1, 2} {
		if p := fmt.Sprintf("documents.0.document.architecture.nodes.%d.lesson", i); got[p] != "link_outside" {
			t.Errorf("%s: %q (all: %v)", p, got[p], got)
		}
	}
	if got["documents.0.document.architecture.nodes.3.lesson"] != "" {
		t.Errorf("a link to a lesson of the package is fine: %v", got)
	}
}

func TestACourseSkeletonNeedsNoLessonsAndAnEmptyCourseExportsAndImportsBack(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	slug := newSlug()
	skeleton := obj{"format": "cybercompass.content", "format_version": 1, "kind": "course", "target": obj{"course": slug},
		"course": newCourseMeta(), "chapters": []any{obj{"title": "One"}, obj{"title": "Two"}}}
	id, rep := checkCourse(t, w, admin, skeleton)
	if rep["valid"] != true || len(list(rep["documents"])) != 0 {
		t.Fatalf("a skeleton: %v", rep)
	}
	applyTransfer(t, w, admin, id)
	var courseID uint64
	_ = w.db.QueryRow(`SELECT id FROM courses WHERE slug = ?`, slug).Scan(&courseID)
	if w.count(`SELECT COUNT(*) FROM course_chapters WHERE course_id = ?`, courseID) != 2 {
		t.Fatal("the chapters exist")
	}
	var out bytes.Buffer
	if _, _, err := w.pkgs().ExportZip(context.Background(), &out, "course", courseID, nil); err != nil {
		t.Fatal(err)
	}
	id = upload(t, admin, "empty.ccpkg.zip", out.Bytes())
	w.drain()
	rep = transferOf(t, admin, id)["report"].(obj)
	if rep["valid"] != true || rep["course"].(obj)["action"] != "unchanged" {
		t.Errorf("an empty course imports back: %v", rep)
	}
	// Neither a `course` nor `chapters`, and no lessons: still refused.
	bare := obj{"format": "cybercompass.content", "format_version": 1, "kind": "course", "target": obj{"course": slug}}
	_, rep = checkCourse(t, w, admin, bare)
	if issuePaths(rep)["documents"] != "required" {
		t.Errorf("lessons are needed unless the package carries a course or chapters: %v", issuePaths(rep))
	}
}

func TestUnpublishingACourseHidesItAndKeepsEveryLearnersData(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	learner, userID := signedIn(t, w)
	slug, lessonSlug := newSlug(), newSlug()
	id, _ := checkCourse(t, w, admin, coursePkg(slug, obj{"course": newCourseMeta(), "chapters": []any{obj{"title": "One"}}}, item("One", lessonDoc(lessonSlug, "A lesson"))))
	applyTransfer(t, w, admin, id)
	var courseID, lessonID uint64
	_ = w.db.QueryRow(`SELECT c.id, l.id FROM courses c JOIN course_chapters ch ON ch.course_id = c.id JOIN lessons l ON l.course_chapter_id = ch.id WHERE c.slug = ?`, slug).Scan(&courseID, &lessonID)
	if rec := admin.do("POST", lessonURL(lessonID, "/publish"), obj{"lock_version": 2}); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if rec := admin.do("PUT", courseURL(courseID, "/published"), obj{"published": true}); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}

	// The learner enrols, favourites it and completes its lesson; a roadmap topic holds the lesson.
	for _, r := range [][2]string{{"POST", "/api/v1/courses/" + slug + "/enroll"}, {"POST", "/api/v1/courses/" + slug + "/favorite"}} {
		if rec := learner.do(r[0], r[1], nil); rec.Code > 201 {
			t.Fatalf("%s: %d %s", r[1], rec.Code, rec.Body.String())
		}
	}
	if rec := learner.do("POST", "/api/v1/lessons/"+lessonSlug+"/complete", obj{"time_spent_seconds": 60}); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	topic := newSlug()
	mustExec(t, w, `INSERT INTO topics (domain_id, slug, title, summary, level, created_at, updated_at) SELECT id, ?, 'Own topic', 'S', 1, NOW(), NOW() FROM domains LIMIT 1`, topic)
	mustExec(t, w, `INSERT INTO topic_lessons (topic_id, lesson_id, position, is_required) SELECT id, ?, 1, 1 FROM topics WHERE slug = ?`, lessonID, topic)
	mustExec(t, w, `INSERT INTO learning_paths (user_id, career_id, version, status, generated_at, created_at, updated_at) SELECT ?, id, 1, 'active', NOW(), NOW(), NOW() FROM careers LIMIT 1`, userID)
	mustExec(t, w, `INSERT INTO learning_path_nodes (learning_path_id, topic_id, stage, position, recommendation, reason_key, reason_params, created_at, updated_at)
		SELECT p.id, t.id, 1, 1, 'required', 'career', '{}', NOW(), NOW() FROM learning_paths p, topics t WHERE p.user_id = ? AND t.slug = ?`, userID, topic)

	data := func() [5]int {
		return [5]int{
			w.count(`SELECT COUNT(*) FROM enrollments WHERE user_id = ? AND course_id = ?`, userID, courseID),
			w.count(`SELECT COUNT(*) FROM course_favorites WHERE user_id = ? AND course_id = ?`, userID, courseID),
			w.count(`SELECT COUNT(*) FROM lesson_progress WHERE user_id = ? AND lesson_id = ? AND status = 'completed'`, userID, lessonID),
			w.count(`SELECT COUNT(*) FROM learning_path_nodes n JOIN learning_paths p ON p.id = n.learning_path_id WHERE p.user_id = ?`, userID),
			w.count(`SELECT COUNT(*) FROM learning_activities WHERE user_id = ?`, userID),
		}
	}
	before := data()
	if before[0] != 1 || before[1] != 1 || before[2] != 1 || before[3] != 1 || before[4] == 0 {
		t.Fatalf("the learner's data exists: %v", before)
	}
	visible := func() (course, lesson, roadmapLessons int) {
		course, _ = get(t, learner, "/api/v1/courses/"+slug)
		lesson, _ = get(t, learner, "/api/v1/lessons/"+lessonSlug)
		_, p := get(t, learner, "/api/v1/learning-path")
		if path, ok := p["data"].(obj); ok {
			for _, n := range nodesOf(path) {
				if slugOf(n) == topic {
					roadmapLessons = len(list(n["lessons"]))
				}
			}
		}
		return
	}
	if c, l, r := visible(); c != 200 || l != 200 || r != 1 {
		t.Fatalf("published: course %d, lesson %d, roadmap lessons %d", c, l, r)
	}

	if rec := admin.do("PUT", courseURL(courseID, "/published"), obj{"published": false}); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if c, l, r := visible(); c != 404 || l != 404 || r != 0 {
		t.Errorf("unpublished: course %d, lesson %d, roadmap lessons %d (all hidden)", c, l, r)
	}
	if _, body := get(t, learner, "/api/v1/courses"); strings.Contains(fmt.Sprint(body), slug) {
		t.Error("the catalog no longer lists it")
	}
	if after := data(); after != before {
		t.Errorf("nothing of the learner's is deleted: %v, was %v", after, before)
	}

	if rec := admin.do("PUT", courseURL(courseID, "/published"), obj{"published": true}); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if c, l, r := visible(); c != 200 || l != 200 || r != 1 {
		t.Errorf("republished: course %d, lesson %d, roadmap lessons %d (all back)", c, l, r)
	}
	if after := data(); after != before {
		t.Errorf("the same data: %v, was %v", after, before)
	}
}
