package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// zoomInput reads a real zoom payload from the converter's golden inputs.
func zoomInput(t *testing.T, name string) any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "content", "blocks", "testdata", "upgrade", name+".zoom.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func draftSections(t *testing.T, w *world, lessonID uint64) []obj {
	t.Helper()
	var raw []byte
	if err := w.db.QueryRow(`SELECT snapshot FROM lesson_drafts WHERE lesson_id = ?`, lessonID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var snap struct{ Sections []obj }
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}
	return snap.Sections
}

// D105: a block that fails (unknown type, bad payload, a zoom that does not convert) does not make
// a package invalid: it is imported into the draft as broken, exactly as written, and listed in
// the report with package paths. A zoom that converts comes in as a layer-stack. Exporting that
// draft and importing it again changes nothing, and the export carries no issues.
func TestBlockProblemsImportAsBrokenAndRoundTrip(t *testing.T) {
	w := authoringWorld(t)
	admin, adminID := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	slug := newSlug()
	lessonID := publishNew(t, admin, chapter, slug)

	converts := []string{"memory-hierarchy", "inside-a-file-system", "how-cpus-go-fast", "everything-is-bits", "what-a-computer-really-is"}
	var ops []obj
	for _, name := range converts {
		ops = append(ops, obj{"op": "append", "section": obj{"key": name, "type": "zoom", "heading": name, "payload": zoomInput(t, name)}})
	}
	failing := zoomInput(t, "fail-unknown-field")
	unknown := obj{"text": "Kept as written.", "extra": []any{1.0, "two"}}
	ops = append(ops,
		obj{"op": "append", "section": obj{"key": "old-zoom", "type": "zoom", "heading": "Old", "payload": failing}},
		obj{"op": "append", "section": obj{"key": "paragraph", "type": "paragraph", "payload": unknown}},
		obj{"op": "append", "section": obj{"key": "no-text", "type": "prose", "payload": obj{}}},
	)
	pkg := pkgJSON(t, sectionsPackage(slug, nil, ops...))

	rep := check(t, admin, pkg)
	if rep["valid"] != true || len(list(rep["issues"])) != 0 {
		t.Fatalf("block problems keep the package valid: %v", rep["issues"])
	}
	broken := list(rep["broken_blocks"])
	if len(broken) != 3 {
		t.Fatalf("three broken blocks, got %v", broken)
	}
	want := []struct{ key, typ, path, code string }{
		{"old-zoom", "zoom", "operations.5.section.type", "conversion_failed"},
		{"paragraph", "paragraph", "operations.6.section.type", "enum"},
		{"no-text", "prose", "operations.7.section.payload.text", "required"},
	}
	for i, wnt := range want {
		b := broken[i].(obj)
		if b["key"] != wnt.key || b["type"] != wnt.typ || b["document"] != "lesson:"+slug || b["path"] != fmt.Sprintf("operations.%d.section", 5+i) {
			t.Errorf("block %d: %v", i, b)
		}
		first := list(b["issues"])[0].(obj)
		if first["path"] != wnt.path || first["code"] != wnt.code {
			t.Errorf("block %d first issue: %v", i, first)
		}
	}
	if ex := list(broken[2].(obj)["issues"])[0].(obj)["params"].(obj)["example"]; ex == nil {
		t.Error("a missing field still comes with an example")
	}

	if _, err := importAs(t, w, adminID, pkg, nil); err != nil {
		t.Fatal(err)
	}
	secs := draftSections(t, w, lessonID)
	byKey := map[string]obj{}
	for _, s := range secs {
		if h, ok := s["heading"].(string); ok {
			byKey[h] = s
		}
	}
	for _, name := range converts {
		s := byKey[name]
		if s["type"] != "layer-stack" || s["issues"] != nil {
			t.Errorf("%s converts on import: %v %v", name, s["type"], s["issues"])
		}
	}
	old := byKey["Old"]
	if old["type"] != "zoom" || !reflect.DeepEqual(old["payload"], failing) || old["issues"] == nil {
		t.Errorf("a zoom that does not convert is kept exactly: %v", old)
	}
	kept := 0
	for _, s := range secs {
		if s["issues"] != nil {
			kept++
		}
		if s["type"] == "paragraph" && !reflect.DeepEqual(s["payload"], unknown) {
			t.Errorf("an unknown type is kept exactly: %v", s["payload"])
		}
	}
	if kept != 3 {
		t.Errorf("%d broken sections in the draft, want 3", kept)
	}

	// Export the draft and import it back: lossless, nothing changes.
	exp := admin.do("GET", fmt.Sprintf("%s/lessons/%d/package", pkgBase, lessonID), nil)
	if exp.Code != 200 {
		t.Fatalf("export: %d %s", exp.Code, exp.Body.String())
	}
	if strings.Contains(exp.Body.String(), `"issues"`) {
		t.Error("an export carries no issues; the import computes them again")
	}
	var exported struct {
		Document struct{ Sections []obj }
	}
	if err := json.Unmarshal(exp.Body.Bytes(), &exported); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range exported.Document.Sections {
		if s["type"] == "zoom" {
			found = reflect.DeepEqual(s["payload"], failing)
		}
	}
	if !found {
		t.Error("the broken zoom is exported exactly as stored")
	}
	before := auditCount(t, w, "lesson.package_imported", lessonID)
	rep2, err := importAs(t, w, adminID, exp.Body.Bytes(), nil)
	if err != nil || !rep2.Valid {
		t.Fatalf("re-import: %v %+v", err, rep2)
	}
	if got := auditCount(t, w, "lesson.package_imported", lessonID); got != before {
		t.Errorf("an unchanged import writes nothing (%d → %d)", before, got)
	}
	if len(rep2.BrokenBlocks) != 3 {
		t.Errorf("the re-import lists the same three broken blocks: %v", rep2.BrokenBlocks)
	}
	if !reflect.DeepEqual(draftSections(t, w, lessonID), secs) {
		t.Error("the draft is byte-for-byte the same after the round trip")
	}

	// An editor save that leaves the broken zoom alone keeps why it did not convert, not a bare
	// "unknown type" (review finding, D105).
	ed := data(t, admin.do("GET", lessonURL(lessonID, ""), nil))
	wc := ed["working_copy"].(obj)
	wc["lock_version"] = ed["lock_version"]
	wc["chapter_id"] = chapter
	wc["slug"] = slug
	if rec := admin.do("PUT", lessonURL(lessonID, "/draft"), wc); rec.Code != 200 {
		t.Fatalf("saving the draft as loaded: %d %s", rec.Code, rec.Body.String())
	}
	for _, s := range draftSections(t, w, lessonID) {
		if s["type"] == "zoom" {
			if is := list(s["issues"]); len(is) < 2 || is[0].(obj)["code"] != "conversion_failed" {
				t.Errorf("the conversion reason survives an editor save: %v", s["issues"])
			}
		}
	}
}
