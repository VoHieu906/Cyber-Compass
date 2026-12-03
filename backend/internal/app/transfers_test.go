package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cybercompass/internal/content/transfers"
	"cybercompass/resources"
)

// The rules are ARCHITECTURE §6.10: a transfer belongs to the admin who started it, every step is a
// queue job, and every problem of a package is reported as path, code, expected and found.

const trBase = pkgBase + "/transfers"

// send is a request with a raw body (a part of a file).
func (c *client) send(method, path, contentType string, body []byte) *httptest.ResponseRecorder {
	c.t.Helper()
	req := httptest.NewRequest(method, "http://localhost:8000"+path, bytes.NewReader(body))
	req.RemoteAddr = c.ip + ":4000"
	req.Header.Set("Content-Type", contentType)
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	return rec
}

// upload runs start, one part and complete for a file that fits one part; returns the transfer id.
func upload(t *testing.T, c *client, name string, file []byte) uint64 {
	t.Helper()
	rec := c.do("POST", trBase, obj{"file_name": name, "size": len(file)})
	if rec.Code != 201 {
		t.Fatalf("start: %d %s", rec.Code, rec.Body.String())
	}
	d := data(t, rec)
	id := uint64(d["id"].(float64))
	up := d["upload"].(obj)
	if up["mode"] != "chunked" || up["part_bytes"].(float64) != transfers.PartBytes || len(list(up["parts"])) != 1 {
		t.Fatalf("upload: %v", up)
	}
	if rec := c.send("PUT", fmt.Sprintf("%s/%d/parts/1", trBase, id), "application/octet-stream", file); rec.Code != 200 {
		t.Fatalf("part: %d %s", rec.Code, rec.Body.String())
	}
	if rec := c.do("POST", fmt.Sprintf("%s/%d/complete", trBase, id), obj{}); rec.Code != 200 || data(t, rec)["status"] != "validating" {
		t.Fatalf("complete: %d %s", rec.Code, rec.Body.String())
	}
	return id
}

func transferOf(t *testing.T, c *client, id uint64) obj {
	t.Helper()
	rec := c.do("GET", fmt.Sprintf("%s/%d", trBase, id), nil)
	if rec.Code != 200 {
		t.Fatalf("get: %d %s", rec.Code, rec.Body.String())
	}
	return data(t, rec)
}

func pngBytes(t *testing.T, size int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for x := 0; x < size; x++ {
		for y := 0; y < size; y++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 90, 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func zipOf(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for name, content := range files {
		f, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.Write(content)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func reportCodes(rep obj) map[string]obj {
	out := map[string]obj{}
	for _, i := range list(rep["issues"]) {
		out[str(i.(obj)["code"])] = i.(obj)
	}
	return out
}

func TestTransferRoutesAreForAdminsAndEachTransferBelongsToItsAdmin(t *testing.T) {
	w := authoringWorld(t)
	guest := newClient(t, w.h)
	learner, _ := signedIn(t, w)
	owner, _ := adminOf(t, w)
	other, _ := adminOf(t, w)
	id := upload(t, owner, "a.ccpkg.json", pkgJSON(t, obj{"format": "cybercompass.content"}))
	routes := [][2]string{
		{"POST", ""}, {"POST", "/exports"}, {"GET", "/1"}, {"DELETE", "/1"}, {"PUT", "/1/parts/1"},
		{"POST", "/1/complete"}, {"POST", "/1/validate"}, {"POST", "/1/apply"}, {"GET", "/1/download"}, {"GET", "/1/file"},
		{"GET", "/labs-guide"},
	}
	for _, r := range routes[:len(routes)-1] {
		path := trBase + r[1]
		if rec := guest.do(r[0], path, obj{}); rec.Code != 401 {
			t.Errorf("guest %s %s: %d", r[0], path, rec.Code)
		}
		if rec := learner.do(r[0], path, obj{}); rec.Code != 403 {
			t.Errorf("learner %s %s: %d", r[0], path, rec.Code)
		}
	}
	for _, p := range []string{"/labs/guide", "/labs/1/package"} {
		if rec := guest.do("GET", pkgBase+p, nil); rec.Code != 401 {
			t.Errorf("guest %s: %d", p, rec.Code)
		}
		if rec := learner.do("GET", pkgBase+p, nil); rec.Code != 403 {
			t.Errorf("learner %s: %d", p, rec.Code)
		}
	}
	for _, r := range [][2]string{{"GET", ""}, {"DELETE", ""}, {"POST", "/validate"}, {"POST", "/apply"}, {"GET", "/download"}, {"GET", "/file"}, {"POST", "/complete"}} {
		path := fmt.Sprintf("%s/%d%s", trBase, id, r[1])
		if rec := other.do(r[0], path, obj{}); rec.Code != 404 {
			t.Errorf("another admin %s %s: %d", r[0], path, rec.Code)
		}
	}
	if rec := other.send("PUT", fmt.Sprintf("%s/%d/parts/1", trBase, id), "application/octet-stream", []byte("x")); rec.Code != 404 {
		t.Errorf("another admin part: %d", rec.Code)
	}
	if rec := owner.do("GET", fmt.Sprintf("%s/%d", trBase, id), nil); rec.Code != 200 {
		t.Errorf("the owner reads it: %d", rec.Code)
	}
}

func TestAnUploadIsCheckedAtTheStart(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	for name, body := range map[string]obj{
		"type":      {"file_name": "a.exe", "size": 10},
		"empty":     {"file_name": "a.json", "size": 0},
		"json size": {"file_name": "a.json", "size": 11 << 20},
		"zip size":  {"file_name": "a.zip", "size": 251 << 20},
	} {
		rec := admin.do("POST", trBase, body)
		if rec.Code != 422 {
			t.Errorf("%s: %d", name, rec.Code)
			continue
		}
		issue := list(decode[obj](t, rec)["issues"])[0].(obj)
		params, _ := issue["params"].(obj)
		if str(issue["path"]) == "" || str(issue["code"]) == "" || params["expected"] == nil || params["found"] == nil {
			t.Errorf("%s: an issue names path, code, expected and found: %v", name, issue)
		}
	}
	id := upload(t, admin, "ok.json", []byte("{}"))
	if rec := admin.send("PUT", fmt.Sprintf("%s/%d/parts/1", trBase, id), "application/octet-stream", []byte("x")); rec.Code != 409 {
		t.Errorf("a part after complete: %d", rec.Code)
	}
}

func TestAJSONTransferRunsFromUploadToADraftAndIsAuditedOnce(t *testing.T) {
	w := authoringWorld(t)
	admin, adminID := adminOf(t, w)
	chapter, _, courseSlug := firstChapter(t, w)
	var chapterTitle string
	if err := w.db.QueryRow(`SELECT title FROM course_chapters WHERE id = ?`, chapter).Scan(&chapterTitle); err != nil {
		t.Fatal(err)
	}
	slug := newSlug()
	pkg := pkgJSON(t, obj{"format": "cybercompass.content", "format_version": 1, "kind": "lesson", "generator": "test",
		"target": obj{"course": courseSlug, "chapter": chapterTitle},
		"document": obj{"slug": slug, "title": "Transferred", "summary": "S", "minutes": 5, "objectives": []any{"Do it"}, "takeaways": []any{}, "resources": []any{},
			"sections": []any{obj{"type": "prose", "heading": "First", "payload": obj{"text": obj{"$file": "x.md"}}}}}})
	id := upload(t, admin, "lesson.ccpkg.json", pkg)
	w.drain()
	tr := transferOf(t, admin, id)
	if tr["status"] != "ready" {
		t.Fatalf("validated: %v", tr)
	}
	rep := tr["report"].(obj)
	if rep["valid"] != false || reportCodes(rep)["file_reference"] == nil {
		t.Errorf("a $file in a plain .json is reported: %v", rep["issues"])
	}
	if rec := admin.do("POST", fmt.Sprintf("%s/%d/apply", trBase, id), obj{}); rec.Code != 422 {
		t.Errorf("an invalid package cannot be applied: %d %s", rec.Code, rec.Body.String())
	}

	// A valid one.
	ok := pkgJSON(t, obj{"format": "cybercompass.content", "format_version": 1, "kind": "lesson", "generator": "test",
		"target": obj{"course": courseSlug, "chapter": chapterTitle},
		"document": obj{"slug": slug, "title": "Transferred", "summary": "S", "minutes": 5, "objectives": []any{"Do it"}, "takeaways": []any{}, "resources": []any{},
			"sections": []any{obj{"type": "prose", "heading": "First", "payload": obj{"text": "One."}}}}})
	id = upload(t, admin, "lesson.ccpkg.json", ok)
	if rec := admin.do("POST", fmt.Sprintf("%s/%d/apply", trBase, id), obj{}); rec.Code != 409 {
		t.Errorf("apply before validation: %d", rec.Code)
	}
	w.drain()
	if tr := transferOf(t, admin, id); tr["status"] != "ready" || tr["report"].(obj)["valid"] != true {
		t.Fatalf("ready: %v", tr)
	}
	if w.count(`SELECT COUNT(*) FROM lessons WHERE slug = ?`, slug) != 0 {
		t.Fatal("a check writes nothing")
	}
	for i := 0; i < 2; i++ { // applying twice starts one job
		if rec := admin.do("POST", fmt.Sprintf("%s/%d/apply", trBase, id), obj{}); rec.Code != 202 {
			t.Fatalf("apply: %d %s", rec.Code, rec.Body.String())
		}
	}
	w.drain()
	if tr := transferOf(t, admin, id); tr["status"] != "applied" {
		t.Fatalf("applied: %v", tr)
	}
	var lessonID uint64
	var status string
	if err := w.db.QueryRow(`SELECT id, status FROM lessons WHERE slug = ?`, slug).Scan(&lessonID, &status); err != nil || status != "draft" {
		t.Fatalf("a draft: %q %v", status, err)
	}
	if auditCount(t, w, "lesson.package_imported", lessonID) != 1 {
		t.Error("audited once")
	}
	_ = adminID
	if rec := admin.do("DELETE", fmt.Sprintf("%s/%d", trBase, id), nil); rec.Code != 204 {
		t.Errorf("delete: %d", rec.Code)
	}
	if code, _ := get(t, admin, fmt.Sprintf("%s/%d", trBase, id)); code != 404 {
		t.Errorf("deleted: %d", code)
	}
	if _, err := os.Stat(filepath.Join(w.app.Config.TransfersRoot, "imports", fmt.Sprint(id))); !os.IsNotExist(err) {
		t.Errorf("the file is removed: %v", err)
	}
}

func TestAZipBringsTextFilesAndImagesAndRefusesTheRest(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	_, _, courseSlug := firstChapter(t, w)
	chapter, _, _ := firstChapter(t, w)
	var chapterTitle string
	if err := w.db.QueryRow(`SELECT title FROM course_chapters WHERE id = ?`, chapter).Scan(&chapterTitle); err != nil {
		t.Fatal(err)
	}
	post := func(slug string, cover any, text any) []byte {
		return pkgJSON(t, obj{"format": "cybercompass.content", "format_version": 1, "kind": "post", "target": obj{},
			"document": obj{"slug": slug, "title": "Zip post", "summary": "S", "tags": []any{}, "cover": cover,
				"sections": []any{obj{"type": "prose", "heading": "H", "payload": obj{"text": text}}}}})
	}
	slug := newSlug()
	good := zipOf(t, map[string][]byte{
		"manifest.json":    post(slug, obj{"file": "images/cover.png", "alt": "A gradient cover"}, obj{"$file": "text/body.md"}),
		"text/body.md":     []byte("Body from a file."),
		"images/cover.png": pngBytes(t, 80),
	})
	id := upload(t, admin, "post.ccpkg.zip", good)
	w.drain()
	tr := transferOf(t, admin, id)
	if tr["status"] != "ready" || tr["report"].(obj)["valid"] != true {
		t.Fatalf("a good zip: %v", tr)
	}
	if rec := admin.do("POST", fmt.Sprintf("%s/%d/apply", trBase, id), obj{}); rec.Code != 202 {
		t.Fatalf("apply: %d", rec.Code)
	}
	w.drain()
	if tr := transferOf(t, admin, id); tr["status"] != "applied" {
		t.Fatalf("applied: %v", tr)
	}
	if w.count(`SELECT COUNT(*) FROM posts WHERE slug = ?`, slug) != 1 || w.count(`SELECT COUNT(*) FROM lesson_media WHERE alt = 'A gradient cover'`) < 1 {
		t.Error("the post and its cover are stored")
	}

	bad := map[string]struct {
		files map[string][]byte
		code  string
	}{
		"traversal":   {map[string][]byte{"manifest.json": post(newSlug(), nil, "x"), "../evil.md": []byte("x")}, "entry_path"},
		"nested":      {map[string][]byte{"manifest.json": post(newSlug(), nil, "x"), "inner.zip": []byte("PK")}, "nested_archive"},
		"no manifest": {map[string][]byte{"other.json": []byte("{}")}, "no_manifest"},
		"missing":     {map[string][]byte{"manifest.json": post(newSlug(), nil, obj{"$file": "nope.md"})}, "file_missing"},
		"escape":      {map[string][]byte{"manifest.json": post(newSlug(), nil, obj{"$file": "../x.md"})}, "file_path"},
		"gif":         {map[string][]byte{"manifest.json": post(newSlug(), obj{"file": "c.gif", "alt": "A moving cover"}, "x"), "c.gif": []byte("GIF89a")}, ""},
		"tiny":        {map[string][]byte{"manifest.json": post(newSlug(), obj{"file": "c.png", "alt": "A tiny cover"}, "x"), "c.png": pngBytes(t, 8)}, "image_dimensions"},
		"alt":         {map[string][]byte{"manifest.json": post(newSlug(), obj{"file": "c.png", "alt": "ab"}, "x"), "c.png": pngBytes(t, 80)}, "min_length"},
		"big text":    {map[string][]byte{"manifest.json": post(newSlug(), nil, obj{"$file": "t.md"}), "t.md": noise(1<<20 + 1)}, "file_size"},
	}
	for name, c := range bad {
		id := upload(t, admin, "bad.ccpkg.zip", zipOf(t, c.files))
		w.drain()
		tr := transferOf(t, admin, id)
		rep, _ := tr["report"].(obj)
		if tr["status"] != "ready" || rep["valid"] != false {
			t.Errorf("%s: %v", name, tr)
			continue
		}
		issues := list(rep["issues"])
		if len(issues) == 0 {
			t.Errorf("%s: no issue", name)
			continue
		}
		found := c.code == ""
		for _, i := range issues {
			issue := i.(obj)
			params, _ := issue["params"].(obj)
			if str(issue["code"]) == "" || params["expected"] == nil || params["found"] == nil {
				t.Errorf("%s: an issue carries code, expected and found: %v", name, issue)
			}
			if str(issue["code"]) == c.code {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: want code %s in %v", name, c.code, issues)
		}
		if rec := admin.do("POST", fmt.Sprintf("%s/%d/apply", trBase, id), obj{}); rec.Code != 422 {
			t.Errorf("%s: apply of an invalid package: %d", name, rec.Code)
		}
	}
	_ = courseSlug
}

func TestAZipBombIsRefusedByTheRatio(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	big := bytes.Repeat([]byte("a"), 3<<20) // compresses to a few KB: ratio far above 100
	files := map[string][]byte{"manifest.json": pkgJSON(t, obj{"format": "cybercompass.content"}), "pad.txt": big}
	id := upload(t, admin, "bomb.ccpkg.zip", zipOf(t, files))
	w.drain()
	rep := transferOf(t, admin, id)["report"].(obj)
	if reportCodes(rep)["zip_bomb"] == nil {
		t.Errorf("zip_bomb: %v", rep["issues"])
	}
}

// The review of Phase 11: references that fan out, a flood of directory records and a very long
// name must each stop at a limit and come back as one short, precise issue.
func TestAZipThatFansOutItsFileReferencesIsStopped(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	refs := make([]any, 0, 3000)
	for range 3000 {
		refs = append(refs, obj{"$file": "big.md"})
	}
	// 3000 references to one 1 MB file would resolve to 3 GB; each is counted against the budget.
	files := map[string][]byte{
		"manifest.json": pkgJSON(t, obj{"format": "cybercompass.content", "version": refs}),
		"big.md":        bytes.Repeat([]byte("a"), 1<<20),
	}
	id := upload(t, admin, "fan.ccpkg.zip", zipOf(t, files))
	w.drain()
	rep := transferOf(t, admin, id)["report"].(obj)
	is := reportCodes(rep)["file_budget"]
	if is == nil {
		t.Fatalf("file_budget: %v", rep["issues"])
	}
	if n := len(list(rep["issues"])); n > 5 {
		t.Errorf("%d issues for one cause: %v", n, list(rep["issues"])[:3])
	}
}

func TestAZipWithAFloodOfEntriesIsRefusedBeforeItsDirectoryIsLoaded(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	files := map[string][]byte{"manifest.json": pkgJSON(t, obj{"format": "cybercompass.content"})}
	for i := range 5100 {
		files[fmt.Sprintf("n/%d.txt", i)] = []byte("x")
	}
	id := upload(t, admin, "flood.ccpkg.zip", zipOf(t, files))
	w.drain()
	rep := transferOf(t, admin, id)["report"].(obj)
	if reportCodes(rep)["max_entries"] == nil {
		t.Errorf("max_entries: %v", rep["issues"])
	}
}

func TestALongFileNameIsShortenedInTheIssue(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	long := strings.Repeat("x", 50000) + ".md"
	files := map[string][]byte{"manifest.json": pkgJSON(t, obj{"format": "cybercompass.content", "document": obj{"$file": long}})}
	id := upload(t, admin, "long.ccpkg.zip", zipOf(t, files))
	w.drain()
	rep := transferOf(t, admin, id)["report"].(obj)
	b, _ := json.Marshal(rep["issues"])
	if len(b) > 8000 {
		t.Errorf("the issues are %d bytes", len(b))
	}
	if reportCodes(rep)["file_missing"] == nil {
		t.Errorf("file_missing: %s", b)
	}
}

func TestAnExportIsBuiltByAJobAndDownloaded(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	var course uint64
	if err := w.db.QueryRow(`SELECT id FROM courses WHERE slug = 'networking-fundamentals'`).Scan(&course); err != nil {
		t.Fatal(err)
	}
	chapter, _, _ := firstChapter(t, w)
	slug := newSlug()
	lesson := publishNew(t, admin, chapter, slug)
	for _, c := range []struct {
		typ string
		id  uint64
	}{{"lesson", lesson}, {"course", course}} {
		rec := admin.do("POST", trBase+"/exports", obj{"type": c.typ, "id": c.id})
		if rec.Code != 202 {
			t.Fatalf("%s export: %d %s", c.typ, rec.Code, rec.Body.String())
		}
		id := uint64(data(t, rec)["id"].(float64))
		w.drain()
		tr := transferOf(t, admin, id)
		if tr["status"] != "ready" || tr["direction"] != "export" {
			t.Fatalf("%s: %v", c.typ, tr)
		}
		rec = admin.do("GET", fmt.Sprintf("%s/%d/download", trBase, id), nil)
		url := str(data(t, rec)["url"])
		if rec.Code != 200 || !strings.HasPrefix(url, "/api/v1/admin/content/transfers/") {
			t.Fatalf("download: %d %s", rec.Code, rec.Body.String())
		}
		file := admin.do("GET", url, nil)
		if file.Code != 200 {
			t.Fatalf("file: %d", file.Code)
		}
		zr, err := zip.NewReader(bytes.NewReader(file.Body.Bytes()), int64(file.Body.Len()))
		if err != nil {
			t.Fatal(err)
		}
		if zr.File[0].Name != "manifest.json" && zr.File[len(zr.File)-1].Name != "manifest.json" {
			t.Errorf("%s: no manifest in %v", c.typ, zr.File[0].Name)
		}
		if c.typ == "lesson" && auditCount(t, w, "lesson.package_exported", lesson) != 1 {
			t.Error("exported once")
		}
	}
}

func TestALabPackageGoesThroughTheValidatorAndOnlyIntoTheDraft(t *testing.T) {
	w := authoringWorld(t)
	admin, adminID := adminOf(t, w)
	id, slug := publishNewLab(t, admin, "linux-shell")
	rec := admin.do("GET", labURL(id, "/package"), nil)
	if rec.Code != 200 {
		t.Fatalf("export: %d %s", rec.Code, rec.Body.String())
	}
	if auditCount(t, w, "lab.package_exported", id) != 1 {
		t.Error("exported once")
	}
	pkg := decode[obj](t, rec)
	if pkg["kind"] != "lab" || pkg["document"].(obj)["slug"] != slug {
		t.Fatalf("envelope: %v", pkg)
	}
	rep := check(t, admin, rec.Body.Bytes())
	if rep["valid"] != true {
		t.Fatalf("the export is valid: %v", rep["issues"])
	}
	// Changed in the package, imported to the draft only.
	pkg["document"].(obj)["summary"] = "Summary from a package."
	if r, err := importAs(t, w, adminID, pkgJSON(t, pkg), nil); err != nil || !r.Valid {
		t.Fatalf("import: %v %+v", err, r)
	}
	var live, draft string
	if err := w.db.QueryRow(`SELECT summary FROM labs WHERE id = ?`, id).Scan(&live); err != nil {
		t.Fatal(err)
	}
	if err := w.db.QueryRow(`SELECT JSON_UNQUOTE(JSON_EXTRACT(snapshot, '$.summary')) FROM lab_drafts WHERE lab_id = ?`, id).Scan(&draft); err != nil {
		t.Fatal(err)
	}
	if live == "Summary from a package." || draft != "Summary from a package." {
		t.Errorf("draft only: live %q, draft %q", live, draft)
	}
	if auditCount(t, w, "lab.package_imported", id) != 1 {
		t.Error("imported once")
	}
	// A broken lab: every issue is pasteable.
	pkg["document"].(obj)["solutions"] = []any{}
	broken := check(t, admin, pkgJSON(t, pkg))
	if broken["valid"] != false || len(list(broken["issues"])) == 0 {
		t.Fatalf("a lab without solutions is not valid: %v", broken)
	}
	for _, i := range list(broken["issues"]) {
		issue := i.(obj)
		params, _ := issue["params"].(obj)
		if !strings.HasPrefix(str(issue["path"]), "document") || str(issue["code"]) == "" || params["expected"] == nil || params["found"] == nil {
			t.Errorf("an issue carries path, code, expected and found: %v", issue)
		}
	}
	// The lab guide is served from the shipped file.
	g := admin.do("GET", pkgBase+"/labs/guide", nil)
	want, _ := resources.FS.ReadFile("content-format/LAB_AUTHORING_GUIDE.md")
	if g.Code != 200 || g.Body.String() != string(want) {
		t.Errorf("the lab guide: %d", g.Code)
	}
}

func TestPruneRemovesOnlyExpiredTransfersAndTheirFiles(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	old := upload(t, admin, "old.json", []byte("{}"))
	fresh := upload(t, admin, "fresh.json", []byte("{}"))
	mustExec(t, w, `UPDATE content_transfers SET expires_at = ? WHERE id = ?`, time.Now().Add(-time.Hour).UTC(), old)
	n, _, err := w.app.PruneTransfers(context.Background())
	if err != nil || n < 1 {
		t.Fatalf("prune: %d %v", n, err)
	}
	if code, _ := get(t, admin, fmt.Sprintf("%s/%d", trBase, old)); code != 404 {
		t.Errorf("an expired transfer is gone: %d", code)
	}
	if _, err := os.Stat(filepath.Join(w.app.Config.TransfersRoot, "imports", fmt.Sprint(old))); !os.IsNotExist(err) {
		t.Errorf("its file is gone: %v", err)
	}
	if transferOf(t, admin, fresh)["status"] == nil {
		t.Error("a fresh transfer stays")
	}
	if _, err := os.Stat(filepath.Join(w.app.Config.TransfersRoot, "imports", fmt.Sprint(fresh))); err != nil {
		t.Errorf("its file stays: %v", err)
	}
}

func TestTheSchedulerPrunesTransfersEveryHour(t *testing.T) {
	w := authoringWorld(t)
	s, err := w.app.Scheduler()
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range s.Tasks {
		if task.Name == "content:prune-transfers" {
			if task.Every != time.Hour || task.Run == nil {
				t.Errorf("task: %+v", task)
			}
			return
		}
	}
	t.Error("content:prune-transfers is not scheduled")
}

func TestTheShippedGuidesAreWhatTheGeneratorWrites(t *testing.T) {
	w := authoringWorld(t)
	cwd, _ := os.Getwd()
	dir := filepath.Join(cwd, "..", "..", "resources", "content-format")
	var out bytes.Buffer
	if err := w.app.FormatGuides(context.Background(), dir, true, &out); err != nil {
		t.Fatalf("a guide is out of date (run content:format-guide): %v\n%s", err, out.String())
	}
}

// noise is bytes that do not compress (a text file over the limit, not a zip bomb).
func noise(n int) []byte {
	b := make([]byte, n)
	x := uint32(2463534242)
	for i := range b {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		b[i] = 'a' + byte(x%26)
	}
	return b
}

// The lab guide may not drift from the engines: each engine has its section, with its description,
// its starter and its task kinds, and the example package in it passes the real validator (with the
// replay of its solution and decoy).
func TestTheLabGuideAgreesWithTheEngines(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	g, err := w.svc.LabAdmin.Guide()
	if err != nil {
		t.Fatal(err)
	}
	guide, err := resources.FS.ReadFile("content-format/LAB_AUTHORING_GUIDE.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(guide)
	if len(g.Engines) < 5 {
		t.Fatalf("engines: %d", len(g.Engines))
	}
	for _, e := range g.Engines {
		start := strings.Index(text, "### `"+e.Key+"`")
		if start < 0 {
			t.Errorf("no section for %s", e.Key)
			continue
		}
		section := text[start:]
		if next := strings.Index(section[4:], "\n### "); next >= 0 {
			section = section[:next+4]
		}
		if end := strings.Index(section, "\n## "); end >= 0 {
			section = section[:end]
		}
		if !strings.Contains(section, strings.TrimSpace(e.Description)) {
			t.Errorf("%s: the description is not in its section", e.Key)
		}
		for _, k := range e.CheckpointKinds {
			if !strings.Contains(section, "`"+k+"`") && !strings.Contains(section, "\""+k+"\"") {
				t.Errorf("%s: task kind %s is missing", e.Key, k)
			}
		}
		var starter map[string]any
		if err := json.Unmarshal(e.Starter, &starter); err != nil {
			t.Fatal(err)
		}
		for k := range starter {
			if !strings.Contains(section, "\""+k+"\"") {
				t.Errorf("%s: starter field %s is not in the guide", e.Key, k)
			}
		}
	}
	for _, limit := range []int{g.MaxListed, g.MaxActions, g.MaxAnswerLength, g.MaxStateKB, g.PerMin, g.MaxCheckpoints} {
		if !strings.Contains(text, fmt.Sprint(limit)) {
			t.Errorf("limit %d is not in the guide", limit)
		}
	}
	// The example package.
	from := strings.Index(text, "## 13. Example lab package")
	open := strings.Index(text[from:], "```json\n") + from + len("```json\n")
	end := strings.Index(text[open:], "\n```") + open
	rep := check(t, admin, []byte(text[open:end]))
	if rep["valid"] != true {
		t.Errorf("the example package is valid: %v", rep["issues"])
	}
}
