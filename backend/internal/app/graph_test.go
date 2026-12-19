package app

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	contentfiles "cybercompass/content"
	"cybercompass/testkit"
)

// The rules are ARCHITECTURE §6.8.

// newCourse is a published course of its own with one chapter, so a test never touches another's map.
func newCourse(t *testing.T, w *world, c *client) (course uint64, slug string, chapter uint64) {
	t.Helper()
	slug = newSlug()
	mustExec(t, w, `INSERT INTO courses (domain_id, slug, title, summary, description, difficulty, objectives, is_published, published_at, created_at, updated_at)
		SELECT domain_id, ?, 'Graph course', 'What the course is for.', description, difficulty, '[]', 1, NOW(), NOW(), NOW() FROM courses ORDER BY id LIMIT 1`, slug)
	if err := w.db.QueryRow(`SELECT id FROM courses WHERE slug = ?`, slug).Scan(&course); err != nil {
		t.Fatal(err)
	}
	if rec := c.do("POST", fmt.Sprintf("/api/v1/admin/content/courses/%d/chapters", course), obj{"title": "Only chapter"}); rec.Code != 200 {
		t.Fatalf("chapter: %d %s", rec.Code, rec.Body.String())
	}
	if err := w.db.QueryRow(`SELECT id FROM course_chapters WHERE course_id = ?`, course).Scan(&chapter); err != nil {
		t.Fatal(err)
	}
	return
}

func graphURL(course uint64, rest string) string {
	return fmt.Sprintf("/api/v1/admin/content/courses/%d/graph%s", course, rest)
}

func mapBody(lock any, edges ...obj) obj {
	list := []any{}
	for _, e := range edges {
		list = append(list, e)
	}
	return obj{"lock_version": lock, "graph": obj{"version": 1, "problem": "Why this course exists", "layout": "auto", "edges": list}}
}

func link(from, to string) obj { return obj{"from": from, "to": to, "type": "builds-on"} }

func issueTypes(panel obj) []string {
	var out []string
	for _, i := range list(panel["issues"]) {
		m := i.(obj)
		s := str(m["type"]) + ":" + str(m["lesson"])
		if d := str(m["detail"]); d != "" {
			s += ":" + d
		}
		out = append(out, s)
	}
	return out
}

func TestCourseGraphRoutesAreForAdminsOnly(t *testing.T) {
	w := authoringWorld(t)
	guest := newClient(t, w.h)
	learner, _ := signedIn(t, w)
	admin, _ := adminOf(t, w)
	body := mapBody(0)
	for _, r := range [][2]string{{"GET", "/graph"}, {"PUT", "/graph"}, {"POST", "/graph/restore/1"}} {
		path := "/api/v1/admin/content/courses/1" + r[1]
		if rec := guest.do(r[0], path, body); rec.Code != 401 {
			t.Errorf("guest %s %s: %d", r[0], path, rec.Code)
		}
		if rec := learner.do(r[0], path, body); rec.Code != 403 {
			t.Errorf("learner %s %s: %d", r[0], path, rec.Code)
		}
	}
	for _, r := range [][2]string{{"GET", "/graph"}, {"PUT", "/graph"}, {"POST", "/graph/restore/1"}} {
		sent := body
		if r[0] == "POST" {
			sent = obj{"lock_version": 0}
		}
		if rec := admin.do(r[0], "/api/v1/admin/content/courses/999999"+r[1], sent); rec.Code != 404 {
			t.Errorf("unknown course %s: %d", r[0], rec.Code)
		}
	}
}

func TestTheCoursePanelWithoutAndWithAMap(t *testing.T) {
	w := authoringWorld(t)
	c, adminID := adminOf(t, w)
	course, slug, chapter := newCourse(t, w, c)
	a, b, d := newSlug(), newSlug(), newSlug()
	publishNew(t, c, chapter, a)
	publishNew(t, c, chapter, b)
	draftLesson(t, c, chapter, d) // not live

	rec := c.do("GET", graphURL(course, ""), nil)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	p := data(t, rec)
	if p["graph"] != nil || p["lock_version"].(float64) != 0 || p["owned_by_admin"] != false || str(p["course"].(obj)["slug"]) != slug {
		t.Errorf("no map: %v", p)
	}
	var seen []string
	for _, l := range list(p["lessons"]) {
		seen = append(seen, str(l.(obj)["slug"])+":"+str(l.(obj)["status"]))
	}
	if !slices.Equal(seen, []string{a + ":published", b + ":published", d + ":draft"}) {
		t.Errorf("every lesson of the course, any status: %v", seen)
	}
	if len(list(p["issues"])) != 0 || len(list(p["history"])) != 0 {
		t.Errorf("nothing to report yet: %v %v", p["issues"], p["history"])
	}
	sug := list(p["suggestions"])
	first := sug[0].(obj)
	g := first["graph"].(obj)
	if first["type"] != "start_map" || g["problem"] != "What the course is for." || len(list(g["edges"])) != 1 {
		t.Errorf("a course with live lessons and no map starts one: %v", first)
	}

	// Saving: live, the lock moves, the entry holds the whole map before (null) and after.
	rec = c.do("PUT", graphURL(course, ""), mapBody(0, link(a, b)))
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	p = data(t, rec)
	for _, sg := range list(p["suggestions"]) {
		if sg.(obj)["type"] == "relation" || sg.(obj)["type"] == "start_map" {
			t.Errorf("a connected map needs neither: %v", sg)
		}
	}
	if p["lock_version"].(float64) != 1 || p["owned_by_admin"] != true || len(list(p["history"])) != 1 {
		t.Errorf("saved: %v", p)
	}
	h := list(p["history"])[0].(obj)
	if h["action"] != "course_graph.saved" || h["has_before"] != false || h["actor"] == nil {
		t.Errorf("history: %v", h)
	}
	if auditCount(t, w, "course_graph.saved", course) != 1 {
		t.Error("one audit entry per save")
	}
	var actor uint64
	var changes string
	if err := w.db.QueryRow(`SELECT actor_id, changes FROM admin_audit_logs WHERE action = 'course_graph.saved' AND subject_type = 'course' AND subject_id = ?`, course).Scan(&actor, &changes); err != nil ||
		actor != adminID || !strings.Contains(changes, `"graph": [null, {`) || !strings.Contains(changes, "Why this course exists") {
		t.Errorf("the entry holds the map: %d %s %v", actor, changes, err)
	}

	// A second save: the first map is the entry's `before`.
	if rec := c.do("PUT", graphURL(course, ""), mapBody(1, link(a, b), link(b, a))); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	_, body := get(t, c, graphURL(course, ""))
	hist := list(body["data"].(obj)["history"])
	if len(hist) != 2 || hist[0].(obj)["has_before"] != true || hist[1].(obj)["has_before"] != false || hist[0].(obj)["id"].(float64) < hist[1].(obj)["id"].(float64) {
		t.Errorf("newest first: %v", hist)
	}
	if body["data"].(obj)["lock_version"].(float64) != 2 {
		t.Errorf("lock: %v", body["data"])
	}

	// Stale lock: 409, nothing saved, nothing audited.
	rec = c.do("PUT", graphURL(course, ""), mapBody(1, link(a, b)))
	if rec.Code != 409 || problemCode(t, rec) != "conflict" || auditCount(t, w, "course_graph.saved", course) != 2 {
		t.Errorf("stale: %d", rec.Code)
	}
	if rec := c.do("PUT", graphURL(course, ""), mapBody(0, link(a, b))); rec.Code != 409 {
		t.Errorf("0 once a map exists: %d", rec.Code)
	}
}

func TestCourseGraphValidationIsKeyedByPath(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	course, _, chapter := newCourse(t, w, c)
	a, b := newSlug(), newSlug()
	publishNew(t, c, chapter, a)
	publishNew(t, c, chapter, b)

	rec := c.do("PUT", graphURL(course, ""), mapBody(0, link(a, b), obj{"from": a, "to": b, "type": "nope"}))
	if rec.Code != 422 || issueCodes(t, rec)["graph.edges.1.type"] == "" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	rec = c.do("PUT", graphURL(course, ""), mapBody(0, link(a, b), obj{"from": a, "to": a, "type": "requires"}, link(a, b)))
	codes := issueCodes(t, rec)
	if rec.Code != 422 || codes["graph.edges.1.to"] != "same_ends" || codes["graph.edges.2"] != "duplicate_edge" {
		t.Errorf("%d %v", rec.Code, codes)
	}
	noProblem := obj{"lock_version": 0, "graph": obj{"version": 1, "layout": "auto", "edges": []any{}}}
	if rec := c.do("PUT", graphURL(course, ""), noProblem); rec.Code != 422 || issueCodes(t, rec)["graph.problem"] == "" {
		t.Errorf("problem: %d %s", rec.Code, rec.Body.String())
	}
	newer := obj{"lock_version": 0, "graph": obj{"version": 99, "problem": "p", "layout": "auto", "edges": []any{}}}
	if rec := c.do("PUT", graphURL(course, ""), newer); rec.Code != 422 || issueCodes(t, rec)["graph.version"] != "version" {
		t.Errorf("version: %d", rec.Code)
	}
	if rec := c.do("PUT", graphURL(course, ""), obj{"lock_version": 0, "graph": "x"}); rec.Code != 422 {
		t.Errorf("not an object: %d", rec.Code)
	}
	if auditCount(t, w, "course_graph.saved", course) != 0 || w.count(`SELECT COUNT(*) FROM course_graphs WHERE course_id = ?`, course) != 0 {
		t.Error("a refusal stores and audits nothing")
	}
}

func TestReferencesToLessonsThatAreNotLiveAreKeptAndReported(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	course, slug, chapter := newCourse(t, w, c)
	a, b, gone := newSlug(), newSlug(), newSlug()
	publishNew(t, c, chapter, a)
	publishNew(t, c, chapter, b)
	goneID := publishNew(t, c, chapter, gone)

	graph := mapBody(0, link(a, b), link(b, gone))
	graph["graph"].(obj)["layout"] = "manual"
	graph["graph"].(obj)["placement"] = obj{a: obj{"col": 0, "row": 0}, gone: obj{"col": 1, "row": 0}, "never-existed": obj{"col": 2, "row": 0}}
	if rec := c.do("PUT", graphURL(course, ""), graph); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	_, pub := get(t, newClient(t, w.h), "/api/v1/courses/"+slug)
	g := pub["data"].(obj)["graph"].(obj)
	if len(list(g["edges"])) != 2 {
		t.Fatalf("both edges are live: %v", g["edges"])
	}

	// The lesson stops being live: the map keeps the references, the learner map drops them.
	if rec := c.do("POST", lessonURL(goneID, "/archive"), nil); rec.Code != 200 {
		t.Fatalf("%d", rec.Code)
	}
	_, panel := get(t, c, graphURL(course, ""))
	p := panel["data"].(obj)
	if len(list(p["graph"].(obj)["edges"])) != 2 {
		t.Error("the stored map keeps its edges")
	}
	want := []string{"dangling:" + gone + ":edge", "dangling:" + gone + ":placement", "dangling:never-existed:placement", "unplaced:" + b}
	got := issueTypes(p)
	for _, x := range want {
		if !slices.Contains(got, x) {
			t.Errorf("missing issue %s in %v", x, got)
		}
	}
	_, pub = get(t, newClient(t, w.h), "/api/v1/courses/"+slug)
	g = pub["data"].(obj)["graph"].(obj)
	if len(list(g["edges"])) != 1 || strings.Contains(mustJSON(t, g), gone) {
		t.Errorf("learners see no edge or lesson that is not live: %v", g)
	}
	// And a save that still names it is not refused.
	if rec := c.do("PUT", graphURL(course, ""), graphWith(p["lock_version"], graph)); rec.Code != 200 {
		t.Errorf("a missing lesson never blocks a save: %d %s", rec.Code, rec.Body.String())
	}
}

// graphWith is a copy of a save body with another lock.
func graphWith(lock any, body obj) obj {
	return obj{"lock_version": lock, "graph": body["graph"]}
}

func TestHistoryAndRestore(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	course, _, chapter := newCourse(t, w, c)
	otherCourse, _, otherChapter := newCourse(t, w, c)
	a, b := newSlug(), newSlug()
	publishNew(t, c, chapter, a)
	publishNew(t, c, chapter, b)
	oa, ob := newSlug(), newSlug()
	publishNew(t, c, otherChapter, oa)
	publishNew(t, c, otherChapter, ob)

	one, two := mapBody(0, link(a, b)), mapBody(1)
	if rec := c.do("PUT", graphURL(course, ""), one); rec.Code != 200 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := c.do("PUT", graphURL(course, ""), two); rec.Code != 200 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := c.do("PUT", graphURL(otherCourse, ""), mapBody(0, link(oa, ob))); rec.Code != 200 {
		t.Fatalf("%d", rec.Code)
	}
	hist := func(course uint64) []any {
		_, body := get(t, c, graphURL(course, ""))
		return list(body["data"].(obj)["history"])
	}
	first, second := uint64(hist(course)[1].(obj)["id"].(float64)), uint64(hist(course)[0].(obj)["id"].(float64))
	foreign := uint64(hist(otherCourse)[0].(obj)["id"].(float64))
	edges := func() int {
		_, body := get(t, c, graphURL(course, ""))
		return len(list(body["data"].(obj)["graph"].(obj)["edges"]))
	}

	// `after` (the default) of the first save has the edge; the current map has none.
	restore := func(entry uint64, lock int, side any) int {
		body := obj{"lock_version": lock}
		if side != nil {
			body["side"] = side
		}
		return c.do("POST", graphURL(course, fmt.Sprintf("/restore/%d", entry)), body).Code
	}
	if edges() != 0 {
		t.Fatal("the second save removed the edge")
	}
	if code := restore(first, 5, nil); code != 409 {
		t.Errorf("stale lock: %d", code)
	}
	if code := restore(first, 2, nil); code != 200 || edges() != 1 {
		t.Errorf("restore after: %d", code)
	}
	if auditCount(t, w, "course_graph.restored", course) != 1 {
		t.Error("a restore is audited once")
	}
	var changes string
	if err := w.db.QueryRow(`SELECT changes FROM admin_audit_logs WHERE action = 'course_graph.restored' AND subject_id = ?`, course).Scan(&changes); err != nil ||
		!strings.Contains(changes, fmt.Sprintf(`"restored_from": %d`, first)) || !strings.Contains(changes, `"side": "after"`) {
		t.Errorf("%s %v", changes, err)
	}
	// `before` of the second save is the map with the edge; `before` of the first has no map.
	if code := restore(second, 3, "before"); code != 200 || edges() != 1 {
		t.Errorf("restore before: %d", code)
	}
	if code := restore(first, 4, "before"); code != 422 {
		t.Errorf("the first save has no before: %d", code)
	}
	// A foreign course's entry, a non-map entry and an unknown entry are 422 `entry`.
	mustExec(t, w, `INSERT INTO admin_audit_logs (action, subject_type, subject_id, changes) VALUES ('chapter.renamed', 'course', ?, '{"graph": [null, {"version": 1, "problem": "p", "layout": "auto", "edges": []}]}')`, course)
	var other uint64
	if err := w.db.QueryRow(`SELECT id FROM admin_audit_logs WHERE action = 'chapter.renamed' AND subject_id = ? ORDER BY id DESC LIMIT 1`, course).Scan(&other); err != nil {
		t.Fatal(err)
	}
	for name, entry := range map[string]uint64{"foreign": foreign, "not a map change": other, "unknown": 999999999} {
		rec := c.do("POST", graphURL(course, fmt.Sprintf("/restore/%d", entry)), obj{"lock_version": 4})
		if rec.Code != 422 || issueCodes(t, rec)["entry"] == "" {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if rec := c.do("POST", graphURL(course, fmt.Sprintf("/restore/%d", first)), obj{"lock_version": 4, "side": "sideways"}); rec.Code != 422 {
		t.Errorf("side: %d", rec.Code)
	}
	if n := w.count(`SELECT COUNT(*) FROM admin_audit_logs WHERE action = 'course_graph.restored' AND subject_id = ?`, course); n != 2 {
		t.Errorf("refusals audit nothing: %d restores", n)
	}
	if got := hist(course); len(got) != 4 || got[0].(obj)["action"] != "course_graph.restored" {
		t.Errorf("history: %v", got)
	}
	// The history is the last 20.
	for i := 0; i < 22; i++ {
		_, body := get(t, c, graphURL(course, ""))
		lock := body["data"].(obj)["lock_version"]
		if rec := c.do("PUT", graphURL(course, ""), mapBody(lock)); rec.Code != 200 {
			t.Fatalf("%d", rec.Code)
		}
	}
	if len(hist(course)) != 20 {
		t.Errorf("last 20: %d", len(hist(course)))
	}
}

func TestLessonSuggestionsAndCheckGraphs(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	course, slug, chapter := newCourse(t, w, c)
	a, b, d := newSlug(), newSlug(), newSlug()
	ida := publishNew(t, c, chapter, a)
	publishNew(t, c, chapter, b)
	publishNew(t, c, chapter, d)

	// A layer-stack block with the example payload offers the "layers" shape, and the summary a problem.
	var example any
	_, types := get(t, c, "/api/v1/admin/content/block-types")
	for _, bt := range list(types["data"]) {
		if bt.(obj)["key"] == "layer-stack" {
			example = bt.(obj)["example"]
		}
	}
	if example == nil {
		t.Fatal("no layer-stack example")
	}
	stack := obj{"type": "layer-stack", "heading": "The layers", "payload": example}
	if rec := c.do("PUT", lessonURL(ida, "/draft"), copyBody(0, chapter, a, "Published "+a, prose("Hello"), stack)); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	_, body := get(t, c, lessonURL(ida, ""))
	sug := list(body["data"].(obj)["architecture_suggestions"])
	var problem, shape obj
	for _, s := range sug {
		switch s.(obj)["type"] {
		case "problem":
			problem = s.(obj)
		case "shape":
			shape = s.(obj)
		}
	}
	sections := list(body["data"].(obj)["working_copy"].(obj)["sections"])
	if problem == nil || problem["problem"] != "A summary." || problem["resolves"] != "no_problem" || shape == nil || shape["shape"] != "layers" ||
		shape["block"] != "layer-stack" || shape["heading"] != "The layers" || shape["section"] != sections[1].(obj)["id"] {
		t.Errorf("%v", sug)
	}

	// content:check-graphs prints the suggestions of a course with a map after its issues.
	if rec := c.do("PUT", graphURL(course, ""), mapBody(0, link(a, b))); rec.Code != 200 {
		t.Fatalf("%d", rec.Code)
	}
	svc, err := w.app.Content(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	check, err := svc.CheckGraphs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{slug + ": unconnected " + d, slug + ": suggest relation:" + d} {
		if !slices.Contains(check.Warnings, line) {
			t.Errorf("missing %q in %v", line, check.Warnings)
		}
	}
	for _, e := range check.Errors {
		if strings.Contains(e, slug) {
			t.Errorf("suggestions are never errors: %s", e)
		}
	}
	// The panel offers the same relation, and applying it by a save settles it.
	_, panel := get(t, c, graphURL(course, ""))
	var relation obj
	for _, s := range list(panel["data"].(obj)["suggestions"]) {
		if s.(obj)["key"] == "relation:"+d {
			relation = s.(obj)
		}
	}
	if relation == nil || relation["resolves"] != "unconnected" || relation["lesson"] != d {
		t.Fatalf("%v", panel["data"].(obj)["suggestions"])
	}
	e := relation["edge"].(obj)
	if rec := c.do("PUT", graphURL(course, ""), mapBody(1, link(a, b), obj{"from": e["from"], "to": e["to"], "type": e["type"]})); rec.Code != 200 {
		t.Fatalf("%d", rec.Code)
	}
	_, panel = get(t, c, graphURL(course, ""))
	for _, s := range list(panel["data"].(obj)["suggestions"]) {
		if s.(obj)["type"] == "relation" {
			t.Errorf("settled: %v", s)
		}
	}
}

func TestASavedMapBelongsToTheDatabaseUntilForced(t *testing.T) {
	db := testkit.NewExtraDB(t, "coursegraph")
	w := newWorldOn(t, map[string]string{"UPLOADS_ROOT": t.TempDir()}, db) // the import writes the course images
	if err := w.app.ImportContent(context.Background(), contentfiles.FS, false, io.Discard); err != nil {
		t.Fatal(err)
	}
	c, _ := adminOf(t, w)
	var course uint64
	var courseSlug string
	if err := w.db.QueryRow(`SELECT c.id, c.slug FROM course_graphs g JOIN courses c ON c.id = g.course_id ORDER BY g.id LIMIT 1`).Scan(&course, &courseSlug); err != nil {
		t.Fatal(err)
	}
	_, body := get(t, c, graphURL(course, ""))
	p := body["data"].(obj)
	if p["owned_by_admin"] != false || p["graph"] == nil {
		t.Fatalf("an imported map is the file's: %v", p["owned_by_admin"])
	}
	fromFile := str(p["graph"].(obj)["problem"])
	lock := p["lock_version"]
	var live []string
	for _, l := range list(p["lessons"]) {
		if l.(obj)["status"] == "published" {
			live = append(live, str(l.(obj)["slug"]))
		}
	}

	mine := obj{"lock_version": lock, "graph": obj{"version": 1, "problem": "Written in the admin", "layout": "auto", "edges": []any{link(live[0], live[1])}}}
	if rec := c.do("PUT", graphURL(course, ""), mine); rec.Code != 200 || data(t, rec)["owned_by_admin"] != true {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	problemNow := func() string {
		_, body := get(t, c, graphURL(course, ""))
		return str(body["data"].(obj)["graph"].(obj)["problem"])
	}
	var out strings.Builder
	if err := w.app.ImportContent(context.Background(), contentfiles.FS, false, &out); err != nil {
		t.Fatal(err)
	}
	if problemNow() != "Written in the admin" || !strings.Contains(out.String(), courseSlug) {
		t.Errorf("a plain import skips and reports the map: %q", out.String())
	}
	_, body = get(t, c, graphURL(course, ""))
	saved := body["data"].(obj)["lock_version"].(float64)
	if err := w.app.ImportContent(context.Background(), contentfiles.FS, true, io.Discard); err != nil {
		t.Fatal(err)
	}
	_, body = get(t, c, graphURL(course, ""))
	after := body["data"].(obj)
	if problemNow() != fromFile || after["owned_by_admin"] != false || after["lock_version"].(float64) <= saved {
		t.Errorf("a forced import overwrites the map and moves the lock: %v", after["lock_version"])
	}
	// The panel loaded before the forced import now holds a stale lock.
	if rec := c.do("PUT", graphURL(course, ""), obj{"lock_version": saved, "graph": mine["graph"]}); rec.Code != 409 {
		t.Errorf("stale after a forced import: %d", rec.Code)
	}
}
