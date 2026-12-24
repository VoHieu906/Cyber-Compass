package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"cybercompass/contracts"
	"cybercompass/internal/content/packages"
	"cybercompass/internal/platform/httpx"
	"cybercompass/resources"
)

// The rules are ARCHITECTURE §6.9: a package never goes live, a check writes nothing, and every
// problem is reported with its package path, code, what was expected and what was found.

const pkgBase = "/api/v1/admin/content"

func pkgJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func sectionsPackage(slug string, base any, ops ...obj) obj {
	list := []any{}
	for _, o := range ops {
		list = append(list, o)
	}
	p := obj{"format": "cybercompass.content", "format_version": 1, "kind": "lesson-sections", "generator": "a test", "target": obj{"lesson": slug}, "operations": list}
	if base != nil {
		p["base"] = obj{"lesson_fingerprint": base}
	}
	return p
}

func appendProse(heading, text string) obj {
	return obj{"op": "append", "section": obj{"type": "prose", "heading": heading, "payload": obj{"text": text}}}
}

func check(t *testing.T, c *client, raw []byte) obj {
	t.Helper()
	rec := c.do("POST", pkgBase+"/packages/check", obj{"json": string(raw)})
	if rec.Code != 200 {
		t.Fatalf("check: %d %s", rec.Code, rec.Body.String())
	}
	return data(t, rec)
}

func issueAtPath(rep obj, path string) obj {
	for _, i := range list(rep["issues"]) {
		if str(i.(obj)["path"]) == path {
			return i.(obj)
		}
	}
	return nil
}

func importAs(t *testing.T, w *world, actor uint64, raw []byte, expected map[string]uint32) (*packages.Report, error) {
	t.Helper()
	return w.svc.Packages.Import(context.Background(), actor, raw, expected)
}

func lessonFingerprint(t *testing.T, c *client, id uint64) string {
	t.Helper()
	rec := c.do("GET", fmt.Sprintf("%s/lessons/%d/package", pkgBase, id), nil)
	if rec.Code != 200 {
		t.Fatalf("export: %d %s", rec.Code, rec.Body.String())
	}
	var p struct {
		Base struct {
			F string `json:"lesson_fingerprint"`
		} `json:"base"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	return p.Base.F
}

func TestPackageRoutesAreForAdminsOnly(t *testing.T) {
	w := authoringWorld(t)
	guest := newClient(t, w.h)
	learner, _ := signedIn(t, w)
	for _, r := range [][2]string{
		{"POST", "/packages/check"}, {"GET", "/packages/guide"}, {"GET", "/lessons/1/package"}, {"GET", "/posts/1/package"}, {"GET", "/courses/1/overview"},
	} {
		path := pkgBase + r[1]
		if rec := guest.do(r[0], path, obj{"json": "{}"}); rec.Code != 401 {
			t.Errorf("guest %s %s: %d", r[0], path, rec.Code)
		}
		if rec := learner.do(r[0], path, obj{"json": "{}"}); rec.Code != 403 {
			t.Errorf("learner %s %s: %d", r[0], path, rec.Code)
		}
	}
	admin, _ := adminOf(t, w)
	for _, p := range []string{"/lessons/999999/package", "/posts/999999/package", "/courses/999999/overview"} {
		if code, _ := get(t, admin, pkgBase+p); code != 404 {
			t.Errorf("unknown %s: %d", p, code)
		}
	}
}

func TestACheckWritesNothingAndAnImportOnlyTouchesTheDraft(t *testing.T) {
	w := authoringWorld(t)
	admin, adminID := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	slug := newSlug()
	id := publishNew(t, admin, chapter, slug)
	pkg := pkgJSON(t, sectionsPackage(slug, lessonFingerprint(t, admin, id), appendProse("Added by package", "A new paragraph.")))

	auditBefore := w.count(`SELECT COUNT(*) FROM admin_audit_logs`)
	rep := check(t, admin, pkg)
	if rep["valid"] != true || len(list(rep["issues"])) != 0 {
		t.Fatalf("valid package: %v", rep)
	}
	if w.count(`SELECT COUNT(*) FROM lesson_drafts WHERE lesson_id = ?`, id) != 0 || w.count(`SELECT COUNT(*) FROM admin_audit_logs`) != auditBefore {
		t.Error("a check writes no draft and no audit entry")
	}

	rep2, err := importAs(t, w, adminID, pkg, nil)
	if err != nil || !rep2.Valid {
		t.Fatalf("import: %v %+v", err, rep2)
	}
	if w.count(`SELECT COUNT(*) FROM lesson_drafts WHERE lesson_id = ?`, id) != 1 {
		t.Error("the import stores a draft")
	}
	if w.count(`SELECT COUNT(*) FROM lesson_sections WHERE lesson_id = ?`, id) != 1 {
		t.Error("the live sections stay as they were")
	}
	if got := auditCount(t, w, "lesson.package_imported", id); got != 1 {
		t.Fatalf("one audit entry, got %d", got)
	}

}

func TestAStaleBaseIsAWarningAndExplainsAMissingKey(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	slug := newSlug()
	publishNew(t, admin, chapter, slug)
	rep := check(t, admin, pkgJSON(t, sectionsPackage(slug, "0123456789abcdef", appendProse("Fine", "Fine."))))
	if rep["valid"] != true {
		t.Fatalf("a stale base does not refuse the package: %v", rep)
	}
	if len(list(rep["warnings"])) == 0 || str(list(rep["warnings"])[0].(obj)["code"]) != "stale_base" {
		t.Errorf("warnings: %v", rep["warnings"])
	}
	rep = check(t, admin, pkgJSON(t, sectionsPackage(slug, "0123456789abcdef", obj{"op": "remove", "key": "renamed-heading"})))
	is := issueAtPath(rep, "operations.0.key")
	if is == nil || is["code"] != "unknown_key" || !strings.Contains(str(is["message"]), "renamed") {
		t.Errorf("a missing key explains the stale base: %v", is)
	}
}

func TestEveryKindOfMistakeIsReportedPreciselyAndTheImportWritesNothing(t *testing.T) {
	w := authoringWorld(t)
	admin, adminID := adminOf(t, w)
	chapter, _, courseSlug := firstChapter(t, w)
	var chapterTitle string
	if err := w.db.QueryRow(`SELECT title FROM course_chapters WHERE id = ?`, chapter).Scan(&chapterTitle); err != nil {
		t.Fatal(err)
	}
	slug := newSlug()
	id := publishNew(t, admin, chapter, slug)
	var existingUUID string
	if err := w.db.QueryRow(`SELECT uuid FROM lesson_sections WHERE lesson_id = ?`, id).Scan(&existingUUID); err != nil {
		t.Fatal(err)
	}
	section := func(m obj) obj { return obj{"op": "append", "section": m} }
	env := func(m obj) obj {
		e := obj{"format": "cybercompass.content", "format_version": 1, "kind": "lesson-sections", "target": obj{"lesson": slug}, "operations": []any{appendProse("Ok", "Ok.")}}
		for k, v := range m {
			if v == nil {
				delete(e, k)
			} else {
				e[k] = v
			}
		}
		return e
	}
	withOps := func(ops ...obj) obj {
		l := []any{}
		for _, o := range ops {
			l = append(l, o)
		}
		return env(obj{"operations": l})
	}
	lesson := func(doc obj) obj {
		d := obj{"slug": newSlug(), "title": "T", "summary": "S", "sections": []any{}}
		for k, v := range doc {
			if v == nil {
				delete(d, k)
			} else {
				d[k] = v
			}
		}
		return obj{"format": "cybercompass.content", "format_version": 1, "kind": "lesson", "target": obj{"course": courseSlug, "chapter": chapterTitle}, "document": d}
	}
	post := func(doc obj) obj {
		d := obj{"slug": newSlug(), "title": "T", "summary": "S", "tags": []any{}, "cover": nil, "sections": []any{}}
		for k, v := range doc {
			d[k] = v
		}
		return obj{"format": "cybercompass.content", "format_version": 1, "kind": "post", "target": obj{}, "document": d}
	}
	raw := func(s string) []byte { return []byte(s) }
	withTarget := func(p obj, target obj) obj { p["target"] = target; return p }

	cases := []struct {
		name string
		pkg  []byte
		path string
		code string
		in   string
	}{
		{"not json", raw(`{"format": "cybercompass.content",}`), "package", "invalid_json", "line 1"},
		{"an array", raw(`[1]`), "package", "type", "a list of 1 item"},
		{"wrong format", pkgJSON(t, env(obj{"format": "other"})), "format", "format", `"other"`},
		{"future version", pkgJSON(t, env(obj{"format_version": 9})), "format_version", "unsupported_version", "9"},
		{"unknown kind", pkgJSON(t, env(obj{"kind": "lessons"})), "kind", "enum", "lesson-sections"},
		{"unknown envelope field", pkgJSON(t, env(obj{"operation": []any{}})), "operation", "unknown_field", "operations"},
		{"bad fingerprint", pkgJSON(t, env(obj{"base": obj{"lesson_fingerprint": "abc"}})), "base.lesson_fingerprint", "format", `"abc"`},
		{"empty operations", pkgJSON(t, env(obj{"operations": []any{}})), "operations", "min_items", "empty list"},
		{"file reference", pkgJSON(t, withOps(section(obj{"type": "prose", "payload": obj{"text": obj{"$file": "a.md"}}}))), "operations.0.section.payload.text", "file_reference", "zip"},
		{"unknown operation", pkgJSON(t, withOps(obj{"op": "swap"})), "operations.0.op", "enum", "append"},
		{"remove an unknown key", pkgJSON(t, withOps(obj{"op": "remove", "key": "nowhere"})), "operations.0.key", "unknown_key", "nowhere"},
		{"invented uuid", pkgJSON(t, withOps(obj{"op": "remove", "uuid": "11111111-1111-4111-8111-111111111111"})), "operations.0.uuid", "unknown_uuid", "1111"},
		{"heading too long", pkgJSON(t, withOps(section(obj{"type": "prose", "heading": strings.Repeat("h", 400), "payload": obj{"text": "x"}}))), "operations.0.section.heading", "max_length", "400 characters"},
		{"heading level skip", pkgJSON(t, withOps(section(obj{"type": "prose", "heading": "Deep", "heading_level": 3, "payload": obj{"text": "x"}}))), "operations.0.section.heading_level", "heading_level_skip", "level 3"},
		{"bad key", pkgJSON(t, withOps(section(obj{"key": "Not A Key", "type": "prose", "payload": obj{"text": "x"}}))), "operations.0.section.key", "pattern", `"Not A Key"`},
		{"unknown lesson", pkgJSON(t, env(obj{"target": obj{"lesson": "no-such-lesson"}})), "target.lesson", "unknown_lesson", `"no-such-lesson"`},
		{"lesson unknown field", pkgJSON(t, lesson(obj{"takeways": []any{}})), "document.takeways", "unknown_field", "takeways"},
		{"lesson minutes", pkgJSON(t, lesson(obj{"minutes": 999})), "document.minutes", "maximum", "999"},
		{"new lesson unknown course", pkgJSON(t, withTarget(lesson(nil), obj{"course": "nope", "chapter": chapterTitle})), "target.course", "unknown_course", `"nope"`},
		{"post lesson field", pkgJSON(t, post(obj{"minutes": 5})), "document.minutes", "unknown_field", "minutes"},
		{"post unknown", pkgJSON(t, obj{"format": "cybercompass.content", "format_version": 1, "kind": "post-sections", "target": obj{"post": "no-such-post"}, "operations": []any{appendProse("a", "b")}}), "target.post", "unknown_post", `"no-such-post"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rep := check(t, admin, c.pkg)
			if rep["valid"] != false {
				t.Fatalf("the package must be invalid: %v", rep)
			}
			is := issueAtPath(rep, c.path)
			if is == nil {
				t.Fatalf("no issue at %s; issues: %v", c.path, rep["issues"])
			}
			params, _ := is["params"].(obj)
			msg := str(is["message"])
			if is["code"] != c.code || str(params["expected"]) == "" || str(params["found"]) == "" {
				t.Errorf("code %v, params %v", is["code"], params)
			}
			if !strings.Contains(msg, "Expected ") || !strings.Contains(msg, "found: ") || !strings.Contains(msg, c.in) {
				t.Errorf("message %q lacks %q", msg, c.in)
			}
			auditBefore := w.count(`SELECT COUNT(*) FROM admin_audit_logs`)
			_, err := importAs(t, w, adminID, c.pkg, nil)
			var problem *httpx.Problem
			if !errors.As(err, &problem) || problem.Status != http.StatusUnprocessableEntity {
				t.Errorf("a refused import is a 422: %v", err)
			}
			if w.count(`SELECT COUNT(*) FROM admin_audit_logs`) != auditBefore || w.count(`SELECT COUNT(*) FROM lesson_drafts WHERE lesson_id = ?`, id) != 0 {
				t.Error("a refused import writes nothing")
			}
		})
	}
}

func TestMoreThanAHundredIssuesAreCounted(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	slug := newSlug()
	publishNew(t, admin, chapter, slug)
	var ops []obj
	for i := 0; i < 55; i++ {
		ops = append(ops, obj{"op": "append", "section": obj{"type": "prose", "heading": strings.Repeat("h", 400), "payload": obj{"text": "x"}, "sources": "no"}})
	}
	rep := check(t, admin, pkgJSON(t, sectionsPackage(slug, nil, ops...)))
	if n := len(list(rep["issues"])); n != 100 || rep["more_issues"].(float64) < 5 {
		t.Errorf("%d issues, %v more: %v", n, rep["more_issues"], len(list(rep["issues"])))
	}
}

func TestPastingMoreThanTwoMegabytesIsRefused(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	rec := admin.do("POST", pkgBase+"/packages/check", obj{"json": strings.Repeat(" ", 2<<20+1)})
	if rec.Code != 422 || !strings.Contains(rec.Body.String(), "max_size") {
		t.Errorf("%d %.200s", rec.Code, rec.Body.String())
	}
}

func TestExportThenImportChangesNothing(t *testing.T) {
	w := authoringWorld(t)
	admin, adminID := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	lessonID := publishNew(t, admin, chapter, newSlug())

	url := fmt.Sprintf("%s/lessons/%d/package", pkgBase, lessonID)
	rec := admin.do("GET", url, nil)
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Content-Disposition"), ".ccpkg.json") {
		t.Fatalf("export: %d %v", rec.Code, rec.Header())
	}
	rep, err := importAs(t, w, adminID, rec.Body.Bytes(), nil)
	if err != nil || !rep.Valid {
		t.Fatalf("re-import: %v %+v", err, rep)
	}
	if got := auditCount(t, w, "lesson.package_imported", lessonID); got != 0 {
		t.Errorf("nothing changed, so nothing is audited (%d)", got)
	}
	if w.count(`SELECT COUNT(*) FROM lesson_drafts WHERE lesson_id = ?`, lessonID) != 0 {
		t.Error("an unchanged import creates no draft")
	}
	if got := auditCount(t, w, "lesson.package_exported", lessonID); got != 1 {
		t.Errorf("each export is audited, got %d", got)
	}
	part := admin.do("GET", url+"?sections=intro", nil)
	if part.Code != 200 || !strings.Contains(part.Body.String(), "lesson-sections") || !strings.Contains(part.Body.String(), `"replace"`) {
		t.Fatalf("partial export: %d %s", part.Code, part.Body.String())
	}
	if _, err := importAs(t, w, adminID, part.Body.Bytes(), nil); err != nil {
		t.Fatal(err)
	}
	if w.count(`SELECT COUNT(*) FROM lesson_drafts WHERE lesson_id = ?`, lessonID) != 0 {
		t.Error("a partial export imports back unchanged")
	}
	if rec := admin.do("GET", url+"?sections=nope", nil); rec.Code != 422 || !strings.Contains(rec.Body.String(), "unknown_section") {
		t.Errorf("an unknown section: %d %s", rec.Code, rec.Body.String())
	}
}

func TestANewLessonAndPostComeInAsDrafts(t *testing.T) {
	w := authoringWorld(t)
	_, adminID := adminOf(t, w)
	chapter, _, courseSlug := firstChapter(t, w)
	var chapterTitle string
	if err := w.db.QueryRow(`SELECT title FROM course_chapters WHERE id = ?`, chapter).Scan(&chapterTitle); err != nil {
		t.Fatal(err)
	}
	lessonSlug, postSlug := newSlug(), newSlug()
	lessonPkg := pkgJSON(t, obj{"format": "cybercompass.content", "format_version": 1, "kind": "lesson", "generator": "test",
		"target": obj{"course": courseSlug, "chapter": chapterTitle},
		"document": obj{"slug": lessonSlug, "title": "From a package", "summary": "S", "minutes": 7, "objectives": []any{"Do it"}, "takeaways": []any{}, "resources": []any{},
			"sections": []any{obj{"type": "prose", "heading": "First", "payload": obj{"text": "One."}}}}})
	postPkg := pkgJSON(t, obj{"format": "cybercompass.content", "format_version": 1, "kind": "post", "target": obj{},
		"document": obj{"slug": postSlug, "title": "A package post", "summary": "S", "tags": []any{"go"}, "cover": nil,
			"sections": []any{obj{"type": "prose", "heading": "Hello", "payload": obj{"text": "Hi."}}}}})
	for _, p := range [][]byte{lessonPkg, postPkg} {
		if r, err := importAs(t, w, adminID, p, nil); err != nil || !r.Valid {
			t.Fatalf("import: %v %+v", err, r)
		}
	}
	var lessonID, postID uint64
	var status string
	if err := w.db.QueryRow(`SELECT id, status FROM lessons WHERE slug = ?`, lessonSlug).Scan(&lessonID, &status); err != nil || status != "draft" {
		t.Fatalf("lesson %q: %v", status, err)
	}
	if err := w.db.QueryRow(`SELECT id FROM posts WHERE slug = ?`, postSlug).Scan(&postID); err != nil {
		t.Fatal(err)
	}
	if w.count(`SELECT COUNT(*) FROM lesson_sections WHERE lesson_id = ?`, lessonID) != 0 || w.count(`SELECT COUNT(*) FROM lesson_drafts WHERE lesson_id = ?`, lessonID) != 1 {
		t.Error("a new lesson has a draft and no live sections")
	}
	if auditCount(t, w, "lesson.package_imported", lessonID) != 1 || auditCount(t, w, "post.package_imported", postID) != 1 {
		t.Error("each import is audited once")
	}
	if code, _ := get(t, newClient(t, w.h), "/api/v1/posts/"+postSlug); code != 404 {
		t.Errorf("readers never see an imported post: %d", code)
	}
}

func TestAnImportRefusesADocumentThatChangedSinceThePreview(t *testing.T) {
	w := authoringWorld(t)
	admin, adminID := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	slug := newSlug()
	publishNew(t, admin, chapter, slug)
	pkg := pkgJSON(t, sectionsPackage(slug, nil, appendProse("Late", "Late.")))
	if _, err := importAs(t, w, adminID, pkgJSON(t, sectionsPackage(slug, nil, appendProse("Other", "Other."))), nil); err != nil {
		t.Fatal(err)
	}
	_, err := importAs(t, w, adminID, pkg, map[string]uint32{"lesson:" + slug: 0})
	var problem *httpx.Problem
	if !errors.As(err, &problem) || problem.Status != 409 {
		t.Errorf("a changed draft is a 409: %v", err)
	}
}

func TestTheGuideIsServedAsShipped(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	rec := admin.do("GET", pkgBase+"/packages/guide", nil)
	want, _ := resources.FS.ReadFile("content-format/AI_AUTHORING_GUIDE.md")
	if rec.Code != 200 || rec.Body.String() != string(want) {
		t.Errorf("%d %v", rec.Code, rec.Header())
	}
}

func TestANewLessonNamesItsChapterByNumber(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	issuesWith := func(chapter any) map[string]string {
		return issuePaths(check(t, admin, pkgJSON(t, obj{
			"format": "cybercompass.content", "format_version": 1, "kind": "lesson",
			"target":   obj{"course": "networking-fundamentals", "chapter": chapter},
			"document": lessonDoc(newSlug(), "By number"),
		})))
	}
	if issues := issuesWith(1); len(issues) != 0 {
		t.Errorf("chapter 1 is refused: %v", issues)
	}
	for _, unknown := range []any{0, 1.5, 999} {
		if issues := issuesWith(unknown); issues["target.chapter"] != "unknown_chapter" {
			t.Errorf("chapter %v: %v", unknown, issues)
		}
	}
	if issues := issuesWith(true); issues["target.chapter"] != "type" {
		t.Errorf("chapter true: %v", issues)
	}
}

// A chatbot that inserts a section must know the levels around it, or it breaks the heading order.
func TestTheCourseOverviewShowsHeadingLevels(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	var course uint64
	if err := w.db.QueryRow(`SELECT id FROM courses WHERE slug = 'computer-architecture-101'`).Scan(&course); err != nil {
		t.Fatal(err)
	}
	md := admin.do("GET", fmt.Sprintf("%s/courses/%d/overview", pkgBase, course), nil).Body.String()
	for _, want := range []string{
		"| # | key | uuid | type | heading | level | gist | exercise | sources |",
		"**Difficulty:** 1 of 3",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("the overview lacks %q", want)
		}
	}
	for name, row := range map[string]string{
		"a level 2 heading":         `(?m)^\| \d+ \| .* \| prose \| [^|–]+ \| 2 \| `,
		"a recap without a heading": `(?m)^\| \d+ \| .* \| callout \| – \| – \| `,
	} {
		if !regexp.MustCompile(row).MatchString(md) {
			t.Errorf("the overview shows no row for %s", name)
		}
	}
	js := admin.do("GET", fmt.Sprintf("%s/courses/%d/overview?format=json", pkgBase, course), nil).Body.String()
	if !strings.Contains(js, `"heading_level":2`) && !strings.Contains(js, `"heading_level": 2`) {
		t.Error("the JSON overview has no heading levels")
	}
}

func TestTheCourseOverviewHasFingerprintsAndNoAnswers(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	var course uint64
	if err := w.db.QueryRow(`SELECT id FROM courses WHERE slug = 'networking-fundamentals'`).Scan(&course); err != nil {
		t.Fatal(err)
	}
	md := admin.do("GET", fmt.Sprintf("%s/courses/%d/overview", pkgBase, course), nil)
	if md.Code != 200 || !strings.Contains(md.Body.String(), "Networking Fundamentals") {
		t.Fatalf("%d %.300s", md.Code, md.Body.String())
	}
	js := admin.do("GET", fmt.Sprintf("%s/courses/%d/overview?format=json", pkgBase, course), nil)
	if js.Code != 200 {
		t.Fatalf("%d %.300s", js.Code, js.Body.String())
	}
	for _, banned := range []string{`"correct`, `answer_key`, `"is_correct"`} {
		if strings.Contains(js.Body.String(), banned) {
			t.Errorf("the overview holds %s", banned)
		}
	}
	if got := auditCount(t, w, "course.overview_exported", course); got != 2 {
		t.Errorf("each export is audited: %d", got)
	}
}

// D122: one chapter in full, the rest as titles and objectives, small enough for a chatbot.
func TestTheOverviewOfOneChapter(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	var course uint64
	if err := w.db.QueryRow(`SELECT id FROM courses WHERE slug = 'computer-architecture-101'`).Scan(&course); err != nil {
		t.Fatal(err)
	}
	address := fmt.Sprintf("%s/courses/%d/overview", pkgBase, course)
	overview := func(query string) obj {
		return decode[obj](t, admin.do("GET", address+"?format=json"+query, nil))["data"].(obj)
	}
	whole, part := overview(""), overview("&chapter=5")
	chapters, others := list(part["chapters"]), list(part["other_chapters"])
	if len(chapters) != 1 || !reflect.DeepEqual(chapters[0], list(whole["chapters"])[4]) {
		t.Fatal("the chapter is as in the whole overview, and alone")
	}
	if len(others) != len(list(whole["chapters"]))-1 || len(list(whole["other_chapters"])) != 0 {
		t.Fatalf("%d other chapters", len(others))
	}
	first := others[0].(obj)
	lesson := list(first["lessons"])[0].(obj)
	if first["position"] != 1.0 || lesson["slug"] == nil || lesson["title"] == nil || lesson["status"] == nil || lesson["unpublished_draft"] != false || len(list(lesson["objectives"])) == 0 || len(lesson) != 5 {
		t.Errorf("another lesson is its slug, title, state and objectives: %v", lesson)
	}
	// No term is lost: it keeps its places here, or is a name.
	names := map[string]bool{}
	for _, term := range list(part["terms"]) {
		names[str(term.(obj)["term"])] = true
	}
	for _, term := range list(part["terms_elsewhere"]) {
		if names[str(term)] {
			t.Errorf("%v is listed twice", term)
		}
		names[str(term)] = true
	}
	if len(names) != len(list(whole["terms"])) {
		t.Errorf("%d terms, the whole overview has %d", len(names), len(list(whole["terms"])))
	}

	all, md := admin.do("GET", address, nil).Body.Len(), admin.do("GET", address+"?chapter=5", nil)
	if md.Body.Len() > all/3 {
		t.Errorf("the largest chapter's overview has %d bytes, the course's %d", md.Body.Len(), all)
	}
	if got := md.Header().Get("Content-Disposition"); !strings.Contains(got, "computer-architecture-101.chapter-5.overview.md") {
		t.Errorf("%s", got)
	}
	for _, want := range []string{"## The other chapters", "### Chapter 5: ", "**Terms the other chapters explain:** "} {
		if !strings.Contains(md.Body.String(), want) {
			t.Errorf("the overview lacks %q", want)
		}
	}
	// A source is a label and its address, so an author can cite the same page.
	sources := 0
	for _, lesson := range list(chapters[0].(obj)["lessons"]) {
		for _, section := range list(lesson.(obj)["sections"]) {
			for _, source := range list(section.(obj)["sources"]) {
				sources++
				link := fmt.Sprintf("[%s](<%s>)", source.(obj)["label"], source.(obj)["url"])
				if !strings.HasPrefix(str(source.(obj)["url"]), "http") || !strings.Contains(md.Body.String(), strings.ReplaceAll(link, "|", `\|`)) {
					t.Errorf("%v", source)
				}
			}
		}
	}
	if sources == 0 {
		t.Error("the chapter has sources")
	}
	for _, chapter := range []string{"99", "0"} {
		rec := admin.do("GET", address+"?chapter="+chapter, nil)
		if rec.Code != 422 {
			t.Errorf("chapter %s: %d", chapter, rec.Code)
		}
	}
	if issues := issuePaths(decode[obj](t, admin.do("GET", address+"?chapter=99", nil))); issues["chapter"] != "unknown_chapter" {
		t.Errorf("%v", issues)
	}
}

// D122: which sections cannot be removed (D30), and not a word of what the exercise asks.
func TestTheOverviewMarksTheSectionsOfExercisesAndShowsNoQuestion(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	var course uint64
	if err := w.db.QueryRow(`SELECT id FROM courses WHERE slug = 'networking-fundamentals'`).Scan(&course); err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	rows, err := w.db.Query(`SELECT DISTINCT s.uuid FROM exercise_questions q JOIN lesson_sections s ON s.id = q.lesson_section_id JOIN lessons l ON l.id = s.lesson_id JOIN course_chapters c ON c.id = l.course_chapter_id WHERE c.course_id = ? AND q.is_archived = 0`, course)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		used[id] = true
	}
	if err := rows.Err(); err != nil || len(used) == 0 {
		t.Fatalf("%v, %d sections", err, len(used))
	}
	address := fmt.Sprintf("%s/courses/%d/overview", pkgBase, course)
	js := admin.do("GET", address+"?format=json", nil)
	for _, chapter := range list(decode[obj](t, js)["data"].(obj)["chapters"]) {
		for _, lesson := range list(chapter.(obj)["lessons"]) {
			for _, s := range list(lesson.(obj)["sections"]) {
				section := s.(obj)
				if section["used_by_exercise"] != used[str(section["uuid"])] {
					t.Errorf("section %v: used_by_exercise %v", section["key"], section["used_by_exercise"])
				}
			}
		}
	}
	md := admin.do("GET", address, nil).Body.String()
	overview := md + strings.Join(textsOf(decode[any](t, js)), "\n")
	if !strings.Contains(md, "| keep |") {
		t.Error("the Markdown marks the sections to keep")
	}
	// Not a word of a question, unless it is a sentence of the lesson too. Short options ("TCP") are ordinary words.
	var lessons string
	if err := w.db.QueryRow(`SELECT JSON_ARRAYAGG(s.payload) FROM lesson_sections s JOIN lessons l ON l.id = s.lesson_id JOIN course_chapters c ON c.id = l.course_chapter_id WHERE c.course_id = ?`, course).Scan(&lessons); err != nil {
		t.Fatal(err)
	}
	var payloads any
	if err := json.Unmarshal([]byte(lessons), &payloads); err != nil {
		t.Fatal(err)
	}
	taught := strings.Join(textsOf(payloads), "\n")
	questions, err := w.db.Query(`SELECT q.prompt, q.explanation, q.payload, q.answer FROM exercise_questions q JOIN exercises e ON e.id = q.exercise_id JOIN lessons l ON l.id = e.lesson_id JOIN course_chapters c ON c.id = l.course_chapter_id WHERE c.course_id = ?`, course)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = questions.Close() }()
	for questions.Next() {
		var prompt, explanation string
		var payload, answer []byte
		if err := questions.Scan(&prompt, &explanation, &payload, &answer); err != nil {
			t.Fatal(err)
		}
		hidden := []string{prompt, explanation}
		for _, raw := range [][]byte{payload, answer} {
			var value any
			if err := json.Unmarshal(raw, &value); err != nil {
				t.Fatal(err)
			}
			hidden = append(hidden, textsOf(value)...)
		}
		for _, text := range hidden {
			if len(text) >= 30 && !strings.Contains(taught, text) && strings.Contains(overview, text) {
				t.Errorf("the overview holds %q of the question %q", text, prompt)
			}
		}
	}
	if err := questions.Err(); err != nil {
		t.Fatal(err)
	}
}

// textsOf is every string in a decoded JSON value.
func textsOf(value any) []string {
	var texts []string
	switch v := value.(type) {
	case string:
		texts = append(texts, v)
	case []any:
		for _, item := range v {
			texts = append(texts, textsOf(item)...)
		}
	case map[string]any:
		for _, item := range v {
			texts = append(texts, textsOf(item)...)
		}
	}
	return texts
}

// An empty chapter, a lesson with unpublished changes in another chapter, a source nobody has checked, no chapters.
func TestTheOverviewOfAChapterInAnUnfinishedCourse(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	course, _, chapter := newCourse(t, w, admin)
	if rec := admin.do("POST", fmt.Sprintf("%s/courses/%d/chapters", pkgBase, course), obj{"title": "Empty"}); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	slug := newSlug()
	id := publishNew(t, admin, chapter, slug)
	unchecked := prose("Changed")
	unchecked["sources"] = []any{obj{"label": "Notes [draft]", "url": "https://example.com/a_(b)", "kind": "article", "note": "needs verification"}}
	lock := data(t, admin.do("GET", lessonURL(id, ""), nil))["lock_version"]
	if rec := admin.do("PUT", lessonURL(id, "/draft"), copyBody(lock, chapter, slug, "Changed title", unchecked)); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	address := fmt.Sprintf("%s/courses/%d/overview", pkgBase, course)

	empty := decode[obj](t, admin.do("GET", address+"?format=json&chapter=2", nil))["data"].(obj)
	if chapters := list(empty["chapters"]); len(chapters) != 1 || len(list(chapters[0].(obj)["lessons"])) != 0 {
		t.Errorf("%v", empty["chapters"])
	}
	other := list(list(empty["other_chapters"])[0].(obj)["lessons"])[0].(obj)
	if other["title"] != "Changed title" || other["status"] != "published" || other["unpublished_draft"] != true {
		t.Errorf("%v", other)
	}
	if md := admin.do("GET", address+"?chapter=2", nil).Body.String(); !strings.Contains(md, "**Changed title** (`"+slug+"`) (draft, not yet published)") {
		t.Errorf("%s", md)
	}
	full := admin.do("GET", address+"?chapter=1", nil).Body.String()
	if !strings.Contains(full, `[Notes \[draft\]](<https://example.com/a_(b)>) (needs verification)`) {
		t.Errorf("an unchecked source says so: %s", full)
	}

	bare := newSlug()
	mustExec(t, w, `INSERT INTO courses (domain_id, slug, title, summary, description, difficulty, objectives, is_published, created_at, updated_at)
		SELECT domain_id, ?, 'Bare', 'Nothing yet.', description, difficulty, '[]', 0, NOW(), NOW() FROM courses ORDER BY id LIMIT 1`, bare)
	if err := w.db.QueryRow(`SELECT id FROM courses WHERE slug = ?`, bare).Scan(&course); err != nil {
		t.Fatal(err)
	}
	rec := admin.do("GET", fmt.Sprintf("%s/courses/%d/overview?chapter=1", pkgBase, course), nil)
	if rec.Code != 422 || !strings.Contains(rec.Body.String(), "no chapters yet") {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
}

// A section that fails its own checks is left out of the plan; the errors that only follow from
// that (a removed section that exercises teach, missing items) are not reported on top of it.
func TestAFailedSectionAddsNoCascadingErrors(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	slug := newSlug()
	id := draftLesson(t, c, chapter, slug)
	if rec := c.do("PUT", lessonURL(id, "/draft"), copyBody(1, chapter, slug, "Two", prose("One"), prose("Two"))); rec.Code != 200 {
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

	rec := c.do("GET", fmt.Sprintf("%s/lessons/%d/package", pkgBase, id), nil)
	var p obj
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	secs := list(p["document"].(obj)["sections"])
	secs[1].(obj)["not_a_field"] = 1 // the taught section is the one that is wrong
	rep := check(t, c, pkgJSON(t, p))
	if rep["valid"] != false {
		t.Fatal("a section with an unknown field is invalid")
	}
	codes := reportCodes(rep)
	if codes["unknown_field"] == nil {
		t.Errorf("the real problem is reported: %v", rep["issues"])
	}
	if codes["section_referenced"] != nil {
		t.Errorf("no bogus 'cannot be removed' for a section that is only misspelled: %v", rep["issues"])
	}
	if n := len(list(rep["issues"])); n != 1 {
		t.Errorf("one cause, one issue; got %d: %v", n, rep["issues"])
	}
}

// A loop whose edges all have effects but no loop_kind imports; the suggestion is a warning, never a refusal (D94).
func TestALoopWithoutItsKindImportsWithAHint(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	slug := newSlug()
	id := publishNew(t, admin, chapter, slug)
	n := func(i string) obj { return obj{"id": i, "label": i} }
	e := func(a, b, effect string) obj { return obj{"from": a, "to": b, "effect": effect} }
	section := obj{"type": "flow", "heading": "A loop", "payload": obj{
		"layout": "loop", "loop": []any{"a", "b", "c"}, "nodes": []any{n("a"), n("b"), n("c")},
		"edges": []any{e("a", "b", "same"), e("b", "c", "same"), e("c", "a", "opposite")},
	}, "sources": []any{obj{"label": "A source", "url": "https://example.com/", "kind": "other"}}}
	rep := check(t, admin, pkgJSON(t, sectionsPackage(slug, lessonFingerprint(t, admin, id), obj{"op": "append", "section": section})))
	if rep["valid"] != true {
		t.Fatalf("a missing loop_kind does not refuse the package: %v", rep)
	}
	for _, x := range list(rep["warnings"]) {
		if str(x.(obj)["code"]) == "loop_kind_missing" {
			if !strings.Contains(str(x.(obj)["message"]), "loop_kind: balancing") {
				t.Errorf("the hint names the derived value: %v", x)
			}
			return
		}
	}
	t.Errorf("no loop_kind_missing warning: %v", rep["warnings"])
}

// Author colours and legends (D112) come in through a package, go out in its export exactly as written, and the
// export imports back without a change.
func TestDiagramColoursSurviveExportAndImport(t *testing.T) {
	w := authoringWorld(t)
	admin, adminID := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	slug := newSlug()
	lessonID := publishNew(t, admin, chapter, slug)

	sources := []any{obj{"label": "A source", "url": "https://example.com/", "kind": "other"}}
	var ops []obj
	want := map[string]any{}
	for _, typ := range []string{"flow", "tree", "topology", "cluster"} {
		raw, err := fs.ReadFile(contracts.FS, "blocks/fixtures/"+typ+".valid.json")
		if err != nil {
			t.Fatal(err)
		}
		var all []any
		if err := json.Unmarshal(raw, &all); err != nil {
			t.Fatal(err)
		}
		payload := all[len(all)-2] // the coloured fixture
		if _, ok := payload.(obj)["legend"]; !ok {
			t.Fatalf("%s: the second-to-last valid fixture has no legend", typ)
		}
		want["Coloured "+typ] = payload
		ops = append(ops, obj{"op": "append", "section": obj{"type": typ, "heading": "Coloured " + typ, "payload": payload, "sources": sources}})
	}
	if rep, err := importAs(t, w, adminID, pkgJSON(t, sectionsPackage(slug, nil, ops...)), nil); err != nil || !rep.Valid {
		t.Fatalf("import: %v %+v", err, rep)
	}
	secs := draftSections(t, w, lessonID)

	exp := admin.do("GET", fmt.Sprintf("%s/lessons/%d/package", pkgBase, lessonID), nil)
	if exp.Code != 200 {
		t.Fatalf("export: %d %s", exp.Code, exp.Body.String())
	}
	var exported struct {
		Document struct{ Sections []obj }
	}
	if err := json.Unmarshal(exp.Body.Bytes(), &exported); err != nil {
		t.Fatal(err)
	}
	for _, s := range exported.Document.Sections {
		if p, ok := want[str(s["heading"])]; ok {
			if !reflect.DeepEqual(s["payload"], p) {
				t.Errorf("%s is exported as %v, want %v", s["heading"], s["payload"], p)
			}
			delete(want, str(s["heading"]))
		}
	}
	if len(want) != 0 {
		t.Errorf("not exported: %v", want)
	}
	before := auditCount(t, w, "lesson.package_imported", lessonID)
	if rep, err := importAs(t, w, adminID, exp.Body.Bytes(), nil); err != nil || !rep.Valid {
		t.Fatalf("re-import: %v %+v", err, rep)
	}
	if got := auditCount(t, w, "lesson.package_imported", lessonID); got != before {
		t.Errorf("an unchanged import writes nothing (%d → %d)", before, got)
	}
	if !reflect.DeepEqual(draftSections(t, w, lessonID), secs) {
		t.Error("the draft is the same after the round trip")
	}
}
