package app

import (
	"context"
	"encoding/json"
	"io"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	contentfiles "cybercompass/content"
	"cybercompass/testkit"
)

// The public reading modules (catalog, careers, blog, search) run over the real curriculum in a
// database of their own, imported once.
var (
	curriculumOnce sync.Once
	curriculumErr  error
)

func curriculumWorld(t *testing.T) *world {
	t.Helper()
	db := testkit.NewExtraDB(t, "curriculum")
	// Imported images go to a directory of their own, never into the source tree.
	dir, err := os.MkdirTemp("", "curriculum-uploads")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	w := newWorldOn(t, map[string]string{"UPLOADS_ROOT": dir}, db)
	curriculumOnce.Do(func() {
		curriculumErr = w.app.ImportContent(context.Background(), contentfiles.FS, false, io.Discard)
	})
	if curriculumErr != nil {
		t.Fatal(curriculumErr)
	}
	return w
}

type obj = map[string]any

func get(t *testing.T, c *client, path string) (int, obj) {
	t.Helper()
	rec := c.do("GET", path, nil)
	var out obj
	if rec.Body.Len() > 0 {
		out = decode[obj](t, rec)
	}
	return rec.Code, out
}

func list(v any) []any { l, _ := v.([]any); return l }
func str(v any) string { s, _ := v.(string); return s }
func slugs(items []any) []string {
	var out []string
	for _, i := range items {
		out = append(out, str(i.(obj)["slug"]))
	}
	return out
}

func TestDomainsListPublishedCourseCounts(t *testing.T) {
	w := curriculumWorld(t)
	code, body := get(t, newClient(t, w.h), "/api/v1/domains")
	if code != 200 || len(list(body["data"])) == 0 {
		t.Fatalf("%d %v", code, body)
	}
	total := 0
	for _, d := range list(body["data"]) {
		total += int(d.(obj)["course_count"].(float64))
	}
	if want := w.count("SELECT COUNT(*) FROM courses WHERE is_published = 1"); total != want {
		t.Fatalf("counts add up to %d, want %d", total, want)
	}
}

func TestCourseListPagesFiltersSortsAndSearches(t *testing.T) {
	w := curriculumWorld(t)
	c := newClient(t, w.h)

	code, body := get(t, c, "/api/v1/courses")
	meta := body["meta"].(obj)
	if code != 200 || len(list(body["data"])) != 6 || meta["per_page"].(float64) != 6 || meta["total"].(float64) != 10 || meta["last_page"].(float64) != 2 || meta["page"].(float64) != 1 {
		t.Fatalf("%d %v", code, meta)
	}
	if _, has := list(body["data"])[0].(obj)["is_favorited"]; has {
		t.Fatal("a guest gets no is_favorited")
	}
	// Newest first: the course published last leads.
	if first := slugs(list(body["data"]))[0]; first != "computer-networking-101" {
		t.Fatalf("newest first: %s", first)
	}
	_, p2 := get(t, c, "/api/v1/courses?page=2")
	if len(list(p2["data"])) != 4 {
		t.Fatalf("page 2: %v", p2["meta"])
	}

	_, asc := get(t, c, "/api/v1/courses?sort=title&per_page=50")
	_, desc := get(t, c, "/api/v1/courses?sort=-title&per_page=50")
	a, d := slugs(list(asc["data"])), slugs(list(desc["data"]))
	if a[0] != "applied-cryptography" || d[0] != "web-security-foundations" || len(a) != 10 {
		t.Fatalf("%v %v", a, d)
	}

	_, hard := get(t, c, "/api/v1/courses?filter[difficulty]=intermediate&per_page=50")
	for _, s := range list(hard["data"]) {
		if s.(obj)["difficulty"] != "intermediate" {
			t.Fatalf("%v", s)
		}
	}
	if n := len(list(hard["data"])); n != 3 {
		t.Fatalf("intermediate courses: %d", n)
	}
	_, netq := get(t, c, "/api/v1/courses?q="+url.QueryEscape(" NETWORKING "))
	if got := slugs(list(netq["data"])); !slices.Contains(got, "networking-fundamentals") {
		t.Fatalf("search is a trimmed, case-insensitive substring match: %v", got)
	}
	_, none := get(t, c, "/api/v1/courses?q="+url.QueryEscape("100%"))
	if len(list(none["data"])) != 0 {
		t.Fatal("a percent sign matches itself, not everything")
	}

	first := list(asc["data"])[0].(obj)["domain"].(obj)["slug"].(string)
	_, byDomain := get(t, c, "/api/v1/courses?filter[domain]="+first)
	if len(list(byDomain["data"])) == 0 {
		t.Fatal("a domain filter finds its courses")
	}
	for _, code := range []string{"/api/v1/courses?filter[domain]=nope", "/api/v1/courses?sort=popularity", "/api/v1/courses?filter[difficulty]=expert", "/api/v1/courses?per_page=51", "/api/v1/courses?page=0"} {
		if got, _ := get(t, c, code); got != 422 {
			t.Errorf("%s: %d, want 422", code, got)
		}
	}
}

func TestCourseDetailShowsOnlyWhatLearnersMaySee(t *testing.T) {
	w := curriculumWorld(t)
	c := newClient(t, w.h)
	code, body := get(t, c, "/api/v1/courses/networking-fundamentals")
	if code != 200 {
		t.Fatalf("%d", code)
	}
	d := body["data"].(obj)
	lessons := 0
	for _, ch := range list(d["chapters"]) {
		lessons += len(list(ch.(obj)["lessons"]))
	}
	if lessons == 0 || float64(lessons) != d["lesson_count"].(float64) {
		t.Fatalf("lessons %d, count %v", lessons, d["lesson_count"])
	}
	if d["graph"] == nil {
		t.Fatal("networking fundamentals has a course map")
	}
	if len(list(d["related"])) == 0 || len(list(d["related"])) > 3 {
		t.Fatalf("related: %v", d["related"])
	}
	for _, r := range list(d["related"]) {
		if r.(obj)["slug"] == "networking-fundamentals" {
			t.Fatal("a course is not related to itself")
		}
	}
	if got, _ := get(t, c, "/api/v1/courses/nope"); got != 404 {
		t.Fatalf("unknown: %d", got)
	}

	// A draft lesson disappears from the page, the count and the map; an unpublished course is a 404.
	var slug string
	if err := w.db.QueryRow(`SELECT l.slug FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id JOIN courses c ON c.id = ch.course_id
		WHERE c.slug = 'networking-fundamentals' AND l.status = 'published' ORDER BY ch.position, l.position LIMIT 1`).Scan(&slug); err != nil {
		t.Fatal(err)
	}
	mustExec(t, w, "UPDATE lessons SET status = 'draft' WHERE slug = ?", slug)
	t.Cleanup(func() { mustExec(t, w, "UPDATE lessons SET status = 'published' WHERE slug = ?", slug) })
	_, after := get(t, c, "/api/v1/courses/networking-fundamentals")
	ad := after["data"].(obj)
	if ad["lesson_count"].(float64) != float64(lessons-1) {
		t.Fatalf("count after: %v", ad["lesson_count"])
	}
	if strings.Contains(mustJSON(t, ad["chapters"]), `"`+slug+`"`) || strings.Contains(mustJSON(t, ad["graph"]), `"`+slug+`"`) {
		t.Fatal("a draft lesson leaks into the page or its map")
	}

	mustExec(t, w, "UPDATE courses SET is_published = 0 WHERE slug = 'security-fundamentals'")
	t.Cleanup(func() { mustExec(t, w, "UPDATE courses SET is_published = 1 WHERE slug = 'security-fundamentals'") })
	if got, _ := get(t, c, "/api/v1/courses/security-fundamentals"); got != 404 {
		t.Fatalf("unpublished: %d", got)
	}
	_, listing := get(t, c, "/api/v1/courses?per_page=50")
	if len(list(listing["data"])) != 9 {
		t.Fatal("an unpublished course is not listed")
	}
}

func TestEnrolFavouriteAndProgress(t *testing.T) {
	w := curriculumWorld(t)
	c := newClient(t, w.h)
	if got, _ := get(t, c, "/api/v1/courses/networking-fundamentals/progress"); got != 401 {
		t.Fatalf("progress needs a session: %d", got)
	}
	if rec := c.do("POST", "/api/v1/courses/networking-fundamentals/enroll", nil); rec.Code != 401 {
		t.Fatalf("enrol needs a session: %d", rec.Code)
	}
	w.register(c, "Reader")

	_, p := get(t, c, "/api/v1/courses/networking-fundamentals/progress")
	pd := p["data"].(obj)
	if pd["enrolled"] != false || pd["percent"].(float64) != 0 || pd["next_lesson"] == nil || pd["favorited"] != false {
		t.Fatalf("%v", pd)
	}
	total := pd["total_lessons"].(float64)
	if total == 0 || float64(len(pd["lessons"].(obj))) != total {
		t.Fatalf("a status for each lesson: %v", pd["lessons"])
	}

	first := c.do("POST", "/api/v1/courses/networking-fundamentals/enroll", nil)
	second := c.do("POST", "/api/v1/courses/networking-fundamentals/enroll", nil)
	if first.Code != 201 || second.Code != 200 {
		t.Fatalf("enrol is 201 then 200: %d %d", first.Code, second.Code)
	}
	if decode[obj](t, first)["data"].(obj)["enrolled_at"] != decode[obj](t, second)["data"].(obj)["enrolled_at"] {
		t.Fatal("the first enrolment date is kept")
	}
	if rec := c.do("POST", "/api/v1/courses/nope/enroll", nil); rec.Code != 404 {
		t.Fatalf("%d", rec.Code)
	}

	// Learning (Phase 4) writes lesson_progress; the progress reads it.
	var lessonID uint64
	var slug string
	_ = w.db.QueryRow(`SELECT l.id, l.slug FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id JOIN courses c ON c.id = ch.course_id
		WHERE c.slug = 'networking-fundamentals' AND l.status = 'published' ORDER BY ch.position, l.position LIMIT 1`).Scan(&lessonID, &slug)
	mustExec(t, w, `INSERT INTO lesson_progress (user_id, lesson_id, status, started_at, completed_at, created_at, updated_at)
		SELECT id, ?, 'completed', NOW(), NOW(), NOW(), NOW() FROM users ORDER BY id DESC LIMIT 1`, lessonID)
	_, after := get(t, c, "/api/v1/courses/networking-fundamentals/progress")
	ad := after["data"].(obj)
	if ad["completed_lessons"].(float64) != 1 || ad["lessons"].(obj)[slug] != "completed" || ad["next_lesson"].(obj)["slug"] == slug || ad["percent"].(float64) != float64(int(100/total)) {
		t.Fatalf("%v", ad)
	}

	for range 2 {
		if rec := c.do("POST", "/api/v1/courses/networking-fundamentals/favorite", nil); rec.Code != 200 {
			t.Fatalf("favourite is idempotent: %d", rec.Code)
		}
	}
	_, mine := get(t, c, "/api/v1/courses?filter[favorited]=true")
	if got := slugs(list(mine["data"])); len(got) != 1 || got[0] != "networking-fundamentals" || list(mine["data"])[0].(obj)["is_favorited"] != true {
		t.Fatalf("%v", got)
	}
	_, guest := get(t, newClient(t, w.h), "/api/v1/courses?filter[favorited]=1")
	if len(list(guest["data"])) != 0 {
		t.Fatal("a guest asking for favourites gets nothing")
	}
	for range 2 {
		if rec := c.do("DELETE", "/api/v1/courses/networking-fundamentals/favorite", nil); rec.Code != 200 {
			t.Fatalf("unfavourite is idempotent: %d", rec.Code)
		}
	}
	_, none := get(t, c, "/api/v1/courses?filter[favorited]=true")
	if len(list(none["data"])) != 0 {
		t.Fatal("no favourites left")
	}
}

func TestCareers(t *testing.T) {
	w := curriculumWorld(t)
	c := newClient(t, w.h)
	code, body := get(t, c, "/api/v1/careers")
	if code != 200 || len(list(body["data"])) != 7 {
		t.Fatalf("%d %v", code, len(list(body["data"])))
	}
	first := list(body["data"])[0].(obj)
	if first["slug"] != "soc-analyst" || len(list(first["domains"])) == 0 || first["topic_count"].(float64) == 0 {
		t.Fatalf("%v", first)
	}
	levels := -1.0
	for _, d := range list(first["domains"]) {
		l := d.(obj)["required_level"].(float64)
		if levels >= 0 && l > levels {
			t.Fatal("the most required domain comes first")
		}
		levels = l
	}

	code, detail := get(t, c, "/api/v1/careers/soc-analyst")
	d := detail["data"].(obj)
	if code != 200 || len(list(d["responsibilities"])) == 0 || len(list(d["skills"])) == 0 || len(list(d["suggested_courses"])) == 0 {
		t.Fatalf("%d %v", code, d)
	}
	stages := list(d["roadmap"].(obj)["stages"])
	prev, topics := 0.0, 0
	for _, s := range stages {
		st := s.(obj)["stage"].(float64)
		if st <= prev {
			t.Fatal("stages ascend")
		}
		prev = st
		topics += len(list(s.(obj)["topics"]))
	}
	if float64(topics) != d["topic_count"].(float64) {
		t.Fatalf("topics %d, count %v", topics, d["topic_count"])
	}
	// Suggested courses: the first one's domain is the career's most required one.
	level := map[string]float64{}
	for _, dm := range list(d["domains"]) {
		level[str(dm.(obj)["slug"])] = dm.(obj)["required_level"].(float64)
	}
	if sc := str(list(d["suggested_courses"])[0].(obj)["domain"].(obj)["slug"]); level[sc] != list(d["domains"])[0].(obj)["required_level"].(float64) {
		t.Fatalf("suggestions lead with a most required domain: %v", sc)
	}
	if got, _ := get(t, c, "/api/v1/careers/nope"); got != 404 {
		t.Fatalf("%d", got)
	}
	mustExec(t, w, "UPDATE careers SET is_published = 0 WHERE slug = 'soc-analyst'")
	t.Cleanup(func() { mustExec(t, w, "UPDATE careers SET is_published = 1 WHERE slug = 'soc-analyst'") })
	if got, _ := get(t, c, "/api/v1/careers/soc-analyst"); got != 404 {
		t.Fatalf("unpublished: %d", got)
	}
}

func TestBlogReader(t *testing.T) {
	w := curriculumWorld(t)
	c := newClient(t, w.h)
	code, body := get(t, c, "/api/v1/posts")
	if code != 200 || len(list(body["data"])) != 1 || len(list(body["tags"])) == 0 {
		t.Fatalf("%d %v", code, body)
	}
	post := list(body["data"])[0].(obj)
	if _, has := post["sections"]; has {
		t.Fatal("a list never carries sections")
	}
	slug := str(post["slug"])
	tag := str(list(post["tags"])[0])
	_, tagged := get(t, c, "/api/v1/posts?tag="+url.QueryEscape(tag))
	_, other := get(t, c, "/api/v1/posts?tag=no-such-tag")
	if len(list(tagged["data"])) != 1 || len(list(other["data"])) != 0 || len(list(other["tags"])) == 0 {
		t.Fatal("tag filter; the tag list stays whole")
	}

	_, one := get(t, c, "/api/v1/posts/"+slug)
	d := one["data"].(obj)
	secs := list(d["sections"])
	if len(secs) == 0 || str(secs[0].(obj)["id"]) == "" || d["updated_at"] == nil {
		t.Fatalf("%v", d)
	}
	for _, s := range secs {
		if s.(obj)["type"] == "media" {
			p := s.(obj)["payload"].(obj)
			if p["url"] == nil || !strings.Contains(str(p["url"]), "/") {
				t.Fatalf("an image is resolved to a url: %v", p)
			}
		}
	}
	mustExec(t, w, "UPDATE posts SET status = 'draft' WHERE slug = ?", slug)
	t.Cleanup(func() { mustExec(t, w, "UPDATE posts SET status = 'published' WHERE slug = ?", slug) })
	if got, _ := get(t, c, "/api/v1/posts/"+slug); got != 404 {
		t.Fatalf("a draft is a 404: %d", got)
	}
	_, empty := get(t, c, "/api/v1/posts")
	if len(list(empty["data"])) != 0 || len(list(empty["tags"])) != 0 {
		t.Fatal("a draft is not listed and its tags are gone")
	}
}

func TestSearch(t *testing.T) {
	w := curriculumWorld(t)
	c := newClient(t, w.h)
	code, body := get(t, c, "/api/v1/search?q="+url.QueryEscape("  network "))
	d := body["data"].(obj)
	if code != 200 || d["query"] != "network" || len(list(d["courses"])) == 0 || len(list(d["lessons"])) == 0 {
		t.Fatalf("%d %v", code, d)
	}
	if got := slugs(list(d["courses"])); got[0] != "networking-fundamentals" {
		t.Fatalf("a title that starts with the term comes first: %v", got)
	}
	for _, group := range []string{"courses", "lessons", "careers", "posts"} {
		if len(list(d[group])) > 5 {
			t.Fatalf("%s: more than five", group)
		}
	}
	if l := list(d["lessons"])[0].(obj); str(l["course"]) == "" {
		t.Fatalf("a lesson names its course: %v", l)
	}
	for _, q := range []string{"a", "%20a%20", "", strings.Repeat("x", 101)} {
		if got, _ := get(t, c, "/api/v1/search?q="+q); got != 422 {
			t.Errorf("q=%q: %d, want 422", q, got)
		}
	}
	if got, _ := get(t, c, "/api/v1/search"); got != 422 {
		t.Errorf("a missing q: %d", got)
	}
	_, all := get(t, c, "/api/v1/search?q="+url.QueryEscape("%%"))
	if n := len(list(all["data"].(obj)["courses"])); n != 0 {
		t.Fatalf("wildcards match themselves: %d", n)
	}
	_, post := get(t, c, "/api/v1/search?q=docker")
	if len(list(post["data"].(obj)["posts"])) != 1 {
		t.Fatalf("%v", post["data"])
	}
	mustExec(t, w, "UPDATE posts SET status = 'draft' WHERE slug = 'docker-containers-101'")
	t.Cleanup(func() { mustExec(t, w, "UPDATE posts SET status = 'published' WHERE slug = 'docker-containers-101'") })
	_, gone := get(t, c, "/api/v1/search?q=docker")
	if len(list(gone["data"].(obj)["posts"])) != 0 {
		t.Fatal("a draft never shows in search")
	}
}

func TestSearchIsRateLimited(t *testing.T) {
	w := curriculumWorld(t)
	c := newClient(t, w.h)
	var last int
	for range 62 {
		last, _ = get(t, c, "/api/v1/search?q=net")
		if last == 429 {
			return
		}
	}
	t.Fatalf("no 429 after 62 searches: %d", last)
}

func mustExec(t *testing.T, w *world, q string, args ...any) {
	t.Helper()
	if _, err := w.db.Exec(q, args...); err != nil {
		t.Fatal(err)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestTestCourseMapInstallsAndRemovesOnlyItself(t *testing.T) {
	w := curriculumWorld(t)
	c := newClient(t, w.h)
	graphOf := func() any {
		_, b := get(t, c, "/api/v1/courses/applied-cryptography")
		return b["data"].(obj)["graph"]
	}
	if graphOf() != nil {
		t.Fatal("no map to start with")
	}
	var out strings.Builder
	if err := w.app.E2ECourseMap(context.Background(), "install", &out); err != nil || !strings.Contains(out.String(), "installed") {
		t.Fatalf("%v %s", err, out.String())
	}
	g, _ := graphOf().(obj)
	if g == nil || len(list(g["lessons"])) == 0 || len(list(g["edges"])) != 2 {
		t.Fatalf("the installed map reaches the course page: %v", g)
	}
	// A real map is never overwritten or removed.
	mustExec(t, w, `UPDATE course_graphs SET graph = JSON_SET(graph, '$.problem', 'edited by an author') WHERE course_id = (SELECT id FROM courses WHERE slug = 'applied-cryptography')`)
	if err := w.app.E2ECourseMap(context.Background(), "remove", io.Discard); err != nil {
		t.Fatal(err)
	}
	if w.count("SELECT COUNT(*) FROM course_graphs g JOIN courses c ON c.id = g.course_id WHERE c.slug = 'applied-cryptography'") != 1 {
		t.Fatal("an edited map survives remove")
	}
	mustExec(t, w, `UPDATE course_graphs SET graph = JSON_SET(graph, '$.problem', 'Keep data secret and unaltered, at rest and on the way, from people who should not read or change it.') WHERE course_id = (SELECT id FROM courses WHERE slug = 'applied-cryptography')`)
	if err := w.app.E2ECourseMap(context.Background(), "remove", io.Discard); err != nil || graphOf() != nil {
		t.Fatalf("remove deletes what equals the fixture: %v", err)
	}
	mustExec(t, w, "DELETE FROM lesson_architectures WHERE lesson_id IN (SELECT id FROM lessons WHERE slug IN ('hashing-and-passwords','symmetric-asymmetric-encryption','tls-overview'))")

	prod := &App{Config: w.app.Config, DB: w.db}
	prod.Config.Env = "production"
	if err := prod.E2ECourseMap(context.Background(), "install", io.Discard); err == nil {
		t.Fatal("never in production")
	}
}
