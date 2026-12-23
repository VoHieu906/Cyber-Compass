package app

import (
	"encoding/json"
	"fmt"
	"testing"
)

func headed(heading string, level any) obj {
	s := obj{"type": "prose", "heading": heading, "payload": obj{"text": "Text under " + heading + "."}}
	if level != nil {
		s["heading_level"] = level
	}
	return s
}

// D113: levels go through the editor, the working copy, publishing and the reader; level 1 is
// never written into a snapshot; a skipped level is refused with its body path and nothing is written.
func TestHeadingLevelsInTheEditor(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	slug := newSlug()
	id := draftLesson(t, admin, chapter, slug)

	bad := admin.do("PUT", lessonURL(id, "/draft"), copyBody(1, chapter, slug, "Levels", headed("Top", nil), headed("Too deep", 3)))
	if bad.Code != 422 || !hasIssue(t, bad.Body.Bytes(), "sections.1.heading_level", "heading_level_skip") {
		t.Fatalf("a skipped level is refused at its path: %d %s", bad.Code, bad.Body.String())
	}

	good := copyBody(1, chapter, slug, "Levels", headed("Top", nil), headed("Part", 2), headed("Detail", 3), headed("Next", 1))
	if rec := admin.do("PUT", lessonURL(id, "/draft"), good); rec.Code != 200 {
		t.Fatalf("save: %d %s", rec.Code, rec.Body.String())
	}
	var raw []byte
	if err := w.db.QueryRow(`SELECT snapshot FROM lesson_drafts WHERE lesson_id = ?`, id).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var snap struct{ Sections []obj }
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}
	for i, want := range []any{nil, 2.0, 3.0, nil} {
		if got := snap.Sections[i]["heading_level"]; got != want {
			t.Errorf("snapshot section %d: heading_level %v, want %v (level 1 is left out)", i, got, want)
		}
	}

	editor := admin.do("GET", lessonURL(id, ""), nil)
	var body struct {
		Data struct {
			WorkingCopy     struct{ Sections []obj } `json:"working_copy"`
			PreviewSections []obj                    `json:"preview_sections"`
		}
	}
	if err := json.Unmarshal(editor.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for i, want := range []float64{1, 2, 3, 1} {
		if got := body.Data.WorkingCopy.Sections[i]["heading_level"]; got != want {
			t.Errorf("editor section %d: heading_level %v, want %v", i, got, want)
		}
		if got := body.Data.PreviewSections[i]["heading_level"]; got != want {
			t.Errorf("preview section %d: heading_level %v, want %v", i, got, want)
		}
	}

	if rec := admin.do("POST", lessonURL(id, "/publish"), obj{"lock_version": 2}); rec.Code != 200 {
		t.Fatalf("publish: %d %s", rec.Code, rec.Body.String())
	}
	rows, err := w.db.Query(`SELECT heading_level FROM lesson_sections WHERE lesson_id = ? ORDER BY position`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var stored []int
	for rows.Next() {
		var n int
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		stored = append(stored, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(stored) != "[1 2 3 1]" {
		t.Errorf("stored levels %v", stored)
	}
}

func hasIssue(t *testing.T, body []byte, path, code string) bool {
	t.Helper()
	var p struct{ Issues []struct{ Path, Code string } }
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatal(err)
	}
	for _, is := range p.Issues {
		if is.Path == path && is.Code == code {
			return true
		}
	}
	return false
}

// D113: a package carries levels 2 and 3 into the draft, exports them back (never level 1) and an
// unchanged re-import writes nothing; a package without levels imports as level 1.
func TestHeadingLevelsSurviveExportAndImport(t *testing.T) {
	w := authoringWorld(t)
	admin, adminID := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	slug := newSlug()
	lessonID := publishNew(t, admin, chapter, slug)

	ops := []obj{
		{"op": "append", "section": headed("Part", 2)},
		{"op": "append", "section": headed("Detail", 3)},
		{"op": "append", "section": headed("Back up", nil)},
	}
	if rep, err := importAs(t, w, adminID, pkgJSON(t, sectionsPackage(slug, nil, ops...)), nil); err != nil || !rep.Valid {
		t.Fatalf("import: %v %+v", err, rep)
	}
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
	want := map[string]any{"Intro": nil, "Part": 2.0, "Detail": 3.0, "Back up": nil}
	for _, s := range exported.Document.Sections {
		level, has := s["heading_level"]
		if w, ok := want[str(s["heading"])]; !ok || (w == nil && has) || (w != nil && level != w) {
			t.Errorf("%v is exported with heading_level %v (present %v)", s["heading"], level, has)
		}
	}
	secs := draftSections(t, w, lessonID)
	before := auditCount(t, w, "lesson.package_imported", lessonID)
	if rep, err := importAs(t, w, adminID, exp.Body.Bytes(), nil); err != nil || !rep.Valid {
		t.Fatalf("re-import: %v %+v", err, rep)
	}
	if got := auditCount(t, w, "lesson.package_imported", lessonID); got != before {
		t.Errorf("an unchanged import writes nothing (%d → %d)", before, got)
	}
	if fmt.Sprint(draftSections(t, w, lessonID)) != fmt.Sprint(secs) {
		t.Error("the draft is the same after the round trip")
	}

	// An older package (no heading_level anywhere) still imports, every heading at level 1.
	other := newSlug()
	otherID := publishNew(t, admin, chapter, other)
	if rep, err := importAs(t, w, adminID, pkgJSON(t, sectionsPackage(other, nil, obj{"op": "append", "section": headed("Plain", nil)})), nil); err != nil || !rep.Valid {
		t.Fatalf("old package: %v %+v", err, rep)
	}
	for _, s := range draftSections(t, w, otherID) {
		if _, has := s["heading_level"]; has {
			t.Errorf("%v gained a heading_level", s["heading"])
		}
	}
}
