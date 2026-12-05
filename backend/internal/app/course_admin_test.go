package app

import (
	"fmt"
	"strings"
	"testing"
)

func courseBody(slug string) obj {
	return obj{"slug": slug, "title": "  Computer Architecture 101 ", "summary": "How a computer is built.", "description": "From gates to caches.",
		"domain": "networking", "difficulty": 2, "objectives": []string{"Name the parts of a CPU"}, "skills": []string{}, "prerequisites": []string{}}
}

func issueFor(t *testing.T, body obj, path string) obj {
	t.Helper()
	for _, i := range list(body["issues"]) {
		if m := i.(obj); m["path"] == path {
			return m
		}
	}
	t.Fatalf("no issue at %s: %v", path, body)
	return nil
}

func TestCreatingAndEditingACourse(t *testing.T) {
	w := authoringWorld(t)
	admin, adminID := adminOf(t, w)
	slug := newSlug()

	rec := admin.do("POST", "/api/v1/admin/content/courses", courseBody(slug))
	if rec.Code != 201 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	d := data(t, rec)
	id := uint64(d["id"].(float64))
	if d["title"] != "Computer Architecture 101" || d["is_published"] != false || d["owned_by_admin"] != true || d["published_at"] != nil || d["difficulty"].(float64) != 2 {
		t.Errorf("a new course: %v", d)
	}
	if auditCount(t, w, "course.created", id) != 1 {
		t.Error("creating audits course.created")
	}
	var updatedBy uint64
	_ = w.db.QueryRow(`SELECT updated_by FROM courses WHERE id = ?`, id).Scan(&updatedBy)
	if updatedBy != adminID {
		t.Errorf("owner %d, want %d", updatedBy, adminID)
	}
	if rec := admin.do("POST", "/api/v1/admin/content/courses", courseBody(slug)); rec.Code != 422 {
		t.Errorf("a repeated slug: %d", rec.Code)
	} else if issueFor(t, decode[obj](t, rec), "slug")["code"] != "taken" {
		t.Error("a repeated slug is `taken`")
	}

	// The same metadata does nothing; a change is audited with before and after.
	same := courseBody(slug)
	if rec := admin.do("PATCH", courseURL(id, ""), same); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if auditCount(t, w, "course.updated", id) != 0 {
		t.Error("the same metadata writes no audit entry")
	}
	changed := courseBody(slug)
	changed["title"], changed["difficulty"] = "Architecture", 3
	changed["prerequisites"] = []string{"networking-fundamentals"}
	if rec := admin.do("PATCH", courseURL(id, ""), changed); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	} else if d := data(t, rec); d["title"] != "Architecture" || len(list(d["prerequisites"])) != 1 {
		t.Errorf("after the edit: %v", d)
	}
	if auditCount(t, w, "course.updated", id) != 1 {
		t.Error("an edit audits course.updated")
	}
	moved := courseBody("another-slug")
	if rec := admin.do("PATCH", courseURL(id, ""), moved); rec.Code != 422 || issueFor(t, decode[obj](t, rec), "slug")["code"] != "immutable" {
		t.Errorf("a slug cannot change: %d %s", rec.Code, rec.Body.String())
	}
}

func TestCourseMetadataIsValidatedByTheContentSchemaAndTheCatalog(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	bad := courseBody("Not A Slug")
	bad["title"] = strings.Repeat("x", 161)
	bad["summary"] = "   "
	bad["difficulty"] = 4
	bad["domain"] = "no-such-domain"
	bad["skills"] = []string{"no-such-skill"}
	bad["prerequisites"] = []string{"no-such-course"}
	rec := admin.do("POST", "/api/v1/admin/content/courses", bad)
	if rec.Code != 422 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	// Shape first: limits come from content/course.schema.json, references after they pass.
	b := decode[obj](t, rec)
	for path, code := range map[string]string{"slug": "pattern", "title": "max_length"} {
		if got := issueFor(t, b, path)["code"]; got != code {
			t.Errorf("%s: %v, want %s", path, got, code)
		}
	}
	good := courseBody(newSlug())
	good["domain"], good["skills"], good["prerequisites"] = "no-such-domain", []string{"no-such-skill"}, []string{"no-such-course"}
	b = decode[obj](t, admin.do("POST", "/api/v1/admin/content/courses", good))
	for path, code := range map[string]string{"domain": "unknown_domain", "skills.0": "unknown_skill", "prerequisites.0": "unknown_course"} {
		if got := issueFor(t, b, path)["code"]; got != code {
			t.Errorf("%s: %v, want %s", path, got, code)
		}
	}
}

func TestACourseIsPublishedOnlyWithAPublishedLesson(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	learner, _ := signedIn(t, w)
	slug := newSlug()
	d := data(t, admin.do("POST", "/api/v1/admin/content/courses", courseBody(slug)))
	id := uint64(d["id"].(float64))

	rec := admin.do("PUT", courseURL(id, "/published"), obj{"published": true})
	if rec.Code != 422 || issueFor(t, decode[obj](t, rec), "published")["code"] != "no_published_lessons" {
		t.Fatalf("an empty course: %d %s", rec.Code, rec.Body.String())
	}
	admin.do("POST", courseURL(id, "/chapters"), obj{"title": "One"})
	var chapter uint64
	_ = w.db.QueryRow(`SELECT id FROM course_chapters WHERE course_id = ?`, id).Scan(&chapter)
	lesson := draftLesson(t, admin, chapter, newSlug())
	if rec := admin.do("PUT", courseURL(id, "/published"), obj{"published": true}); rec.Code != 422 {
		t.Fatalf("a draft lesson does not count: %d", rec.Code)
	}
	if rec := admin.do("PUT", lessonURL(lesson, "/draft"), copyBody(1, chapter, "x-"+slug, "A lesson", prose("Hello"))); rec.Code != 200 {
		t.Fatalf("save: %d %s", rec.Code, rec.Body.String())
	}
	if rec := admin.do("POST", lessonURL(lesson, "/publish"), obj{"lock_version": 2}); rec.Code != 200 {
		t.Fatalf("publish lesson: %d %s", rec.Code, rec.Body.String())
	}
	rec = admin.do("PUT", courseURL(id, "/published"), obj{"published": true})
	if rec.Code != 200 || data(t, rec)["is_published"] != true || data(t, rec)["published_at"] == nil {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if auditCount(t, w, "course.published", id) != 1 {
		t.Error("publishing audits course.published")
	}
	admin.do("PUT", courseURL(id, "/published"), obj{"published": true}) // the same state: nothing
	if auditCount(t, w, "course.published", id) != 1 {
		t.Error("the same state writes no audit entry")
	}
	if code, _ := get(t, learner, "/api/v1/courses/"+slug); code != 200 {
		t.Errorf("a published course is visible: %d", code)
	}
	if rec := admin.do("PUT", courseURL(id, "/published"), obj{"published": false}); rec.Code != 200 || auditCount(t, w, "course.unpublished", id) != 1 {
		t.Errorf("unpublish: %d", rec.Code)
	}
	if code, _ := get(t, learner, "/api/v1/courses/"+slug); code != 404 {
		t.Errorf("an unpublished course is hidden: %d", code)
	}
	if code, body := get(t, admin, "/api/v1/admin/content/course-options"); code != 200 || len(list(body["data"].(obj)["domains"])) == 0 {
		t.Errorf("options: %d %v", code, body)
	}
}

func courseURL(id uint64, rest string) string {
	return fmt.Sprintf("/api/v1/admin/content/courses/%d%s", id, rest)
}

func TestPrerequisitesMayNotFormACycleOfAnyLength(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	make := func(slug string, prereqs ...string) uint64 {
		b := courseBody(slug)
		b["prerequisites"] = prereqs
		rec := admin.do("POST", "/api/v1/admin/content/courses", b)
		if rec.Code != 201 {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
		return uint64(data(t, rec)["id"].(float64))
	}
	a, b, c := newSlug(), newSlug(), newSlug()
	idA := make(a, []string{}...)
	make(b, a) // b requires a
	idC := make(c, b)
	// a requiring c would close a -> c -> b -> a.
	body := courseBody(a)
	body["prerequisites"] = []string{c}
	rec := admin.do("PATCH", courseURL(idA, ""), body)
	if rec.Code != 422 {
		t.Fatalf("a cycle of three: %d %s", rec.Code, rec.Body.String())
	}
	is := issueFor(t, decode[obj](t, rec), "prerequisites.0")
	if is["code"] != "prerequisite_cycle" || !strings.Contains(str(is["message"]), a+" requires "+c+" requires "+b+" requires "+a) {
		t.Errorf("the issue names the cycle: %v", is)
	}
	// A chain that does not close is fine, and so is re-saving a course with its own prerequisites.
	body["prerequisites"] = []string{}
	if rec := admin.do("PATCH", courseURL(idA, ""), body); rec.Code != 200 {
		t.Errorf("no prerequisites: %d", rec.Code)
	}
	again := courseBody(c)
	again["prerequisites"] = []string{b}
	if rec := admin.do("PATCH", courseURL(idC, ""), again); rec.Code != 200 {
		t.Errorf("the same prerequisites again: %d %s", rec.Code, rec.Body.String())
	}
}
