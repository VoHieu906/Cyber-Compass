package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"cybercompass/internal/content/packages"
	"cybercompass/internal/content/transfers"
	"cybercompass/internal/labs"
	"cybercompass/internal/labs/engine"
	"cybercompass/internal/labs/engines/incident"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/queue"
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
	chapter, _, courseSlug := firstChapter(t, w)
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
		"gif":         {map[string][]byte{"manifest.json": post(newSlug(), obj{"file": "c.gif", "alt": "A moving cover"}, "x"), "c.gif": []byte("GIF89a")}, "file_type"},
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

// The guide's complete lesson is one a chatbot can copy: the platform accepts it with nothing to fix.
func TestTheLessonExampleOfTheGuideIsValid(t *testing.T) {
	w := authoringWorld(t)
	raw, err := resources.FS.ReadFile("content-format/examples/new-lesson.ccpkg.json")
	if err != nil {
		t.Fatal(err)
	}
	rep, err := w.svc.Packages.CheckSource(context.Background(), packages.Source{Data: raw})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Valid || len(rep.Issues) > 0 || len(rep.BrokenBlocks) > 0 {
		t.Errorf("the example has problems: %+v %+v", rep.Issues, rep.BrokenBlocks)
	}
	for _, warning := range rep.Warnings {
		if warning.Code != "new_lesson" && warning.Code != "new_lesson_map" {
			t.Errorf("the example has a warning: %+v", warning)
		}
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
		// What is printed is what the engine ships (read back from the fenced blocks).
		printed := map[string]json.RawMessage{"Starter (`scenario` and `solutions`):": e.Starter}
		if len(e.Example) > 0 {
			printed["Larger example (`scenario` and `solutions`):"] = e.Example
		}
		for heading, source := range printed {
			_, block, found := strings.Cut(section, heading+"\n\n```json\n")
			if !found {
				t.Errorf("%s: %q is not in its section", e.Key, heading)
				continue
			}
			body, _, _ := strings.Cut(block, "\n```")
			var shown, want any
			if err := json.Unmarshal([]byte(body), &shown); err != nil {
				t.Fatalf("%s: %q is not JSON: %v", e.Key, heading, err)
			}
			if err := json.Unmarshal(source, &want); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(shown, want) {
				t.Errorf("%s: %q differs from the engine's own", e.Key, heading)
			}
		}
		if e.Key == "linux-shell" && (!e.CanConclude || len(e.Example) == 0) {
			t.Error("the shell's guide entry must show a declared system and say it can host a conclusion")
		}
		for _, k := range e.CheckpointKinds {
			if !strings.Contains(section, "`"+k+"`") {
				t.Errorf("%s: task kind %s is not named in its section", e.Key, k)
			}
		}
	}
	// The limits table holds the numbers the code enforces (not merely numbers that appear somewhere).
	for _, row := range []string{
		fmt.Sprintf("| Reference solutions, and decoys | %d each |", labs.MaxListed),
		fmt.Sprintf("| Actions in one solution or decoy | %d |", labs.MaxActions),
		fmt.Sprintf("| A typed answer | %d characters |", engine.MaxAnswerLength),
		fmt.Sprintf("| What a learner's attempt may store | %d KB |", engine.MaxStateBytes/1024),
		fmt.Sprintf("| Actions per learner per minute | %d |", engine.ActionsPerMinute),
	} {
		if !strings.Contains(text, row) {
			t.Errorf("the limits table lacks %q", row)
		}
	}
	if g.Limits["states_max"] != incident.MaxStates || g.Limits["solutions_max"] != labs.MaxListed || g.Limits["max_cited_default"] != labs.MaxCited {
		t.Errorf("the generated limits are not the code's constants: %v", g.Limits)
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

// An apply records that it happened in the transaction of the import (ARCHITECTURE §6.10): a crash
// after the commit leaves the transfer applied, and a job that runs again changes nothing.
func TestARetriedApplyAfterACrashAnswersAlreadyAppliedAndChangesNothing(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	chapter, _, courseSlug := firstChapter(t, w)
	var chapterTitle string
	if err := w.db.QueryRow(`SELECT title FROM course_chapters WHERE id = ?`, chapter).Scan(&chapterTitle); err != nil {
		t.Fatal(err)
	}
	slug := newSlug()
	pkg := pkgJSON(t, obj{"format": "cybercompass.content", "format_version": 1, "kind": "lesson", "generator": "test",
		"target": obj{"course": courseSlug, "chapter": chapterTitle},
		"document": obj{"slug": slug, "title": "Crash", "summary": "S", "minutes": 5, "objectives": []any{"Do it"}, "takeaways": []any{}, "resources": []any{},
			"sections": []any{obj{"type": "prose", "heading": "First", "payload": obj{"text": "One."}}}}})
	id := upload(t, admin, "lesson.ccpkg.json", pkg)
	w.drain()
	svc, _ := w.app.Services()
	svc.Transfers.AfterApply = func() error { return fmt.Errorf("the worker died after the commit") }
	if rec := admin.do("POST", fmt.Sprintf("%s/%d/apply", trBase, id), obj{}); rec.Code != 202 {
		t.Fatalf("apply: %d", rec.Code)
	}
	w.drain()
	if tr := transferOf(t, admin, id); tr["status"] != "applied" || tr["error"] != nil {
		t.Fatalf("a crash after the commit leaves it applied: %v", tr)
	}
	var lessonID uint64
	if err := w.db.QueryRow(`SELECT id FROM lessons WHERE slug = ?`, slug).Scan(&lessonID); err != nil {
		t.Fatalf("the content landed: %v", err)
	}
	svc.Transfers.AfterApply = nil
	before := [3]int{auditCount(t, w, "lesson.package_imported", lessonID), w.count(`SELECT COUNT(*) FROM lesson_drafts WHERE lesson_id = ?`, lessonID), w.count(`SELECT COUNT(*) FROM lessons WHERE slug = ?`, slug)}

	// The job runs again (a lease that expired and a worker that came back), and the admin asks again.
	if err := queue.Enqueue(context.Background(), w.db, transfers.JobApply, obj{"id": id}); err != nil {
		t.Fatal(err)
	}
	w.drain()
	rec := admin.do("POST", fmt.Sprintf("%s/%d/apply", trBase, id), obj{})
	if rec.Code >= 300 || data(t, rec)["status"] != "applied" {
		t.Fatalf("already applied is not an error: %d %s", rec.Code, rec.Body.String())
	}
	w.drain()
	after := [3]int{auditCount(t, w, "lesson.package_imported", lessonID), w.count(`SELECT COUNT(*) FROM lesson_drafts WHERE lesson_id = ?`, lessonID), w.count(`SELECT COUNT(*) FROM lessons WHERE slug = ?`, slug)}
	if before != after || before[0] != 1 {
		t.Errorf("nothing changes: %v then %v", before, after)
	}
	if tr := transferOf(t, admin, id); tr["status"] != "applied" {
		t.Errorf("still applied: %v", tr)
	}
}

// A worker shutting down cancels a running apply (the queue's grace; on Cloud Run about 10 s, D104).
// The apply is cut off at its last write, inside the import's transaction: nothing of it may remain,
// and the transfer is failed so the admin can apply again (the job has one try, so no retry runs it).
func TestAnApplyCutOffByShutdownLeavesNoContent(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	chapter, _, courseSlug := firstChapter(t, w)
	var chapterTitle string
	if err := w.db.QueryRow(`SELECT title FROM course_chapters WHERE id = ?`, chapter).Scan(&chapterTitle); err != nil {
		t.Fatal(err)
	}
	slug := newSlug()
	pkg := pkgJSON(t, obj{"format": "cybercompass.content", "format_version": 1, "kind": "lesson", "generator": "test",
		"target": obj{"course": courseSlug, "chapter": chapterTitle},
		"document": obj{"slug": slug, "title": "Cut", "summary": "S", "minutes": 5, "objectives": []any{"Do it"}, "takeaways": []any{}, "resources": []any{},
			"sections": []any{obj{"type": "prose", "heading": "First", "payload": obj{"text": "One."}}}}})
	id := upload(t, admin, "lesson.ccpkg.json", pkg)
	w.drain()
	audits := w.count(`SELECT COUNT(*) FROM admin_audit_logs WHERE action = 'lesson.package_imported'`)
	if rec := admin.do("POST", fmt.Sprintf("%s/%d/apply", trBase, id), obj{}); rec.Code != 202 {
		t.Fatalf("apply: %d", rec.Code)
	}

	// The import's last statement marks the transfer applied; holding that row stops it there, after
	// the lesson, its draft and its audit entry were written in the same transaction.
	hold, err := w.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = hold.Rollback() })
	if _, err := hold.Exec(`SELECT id FROM content_transfers WHERE id = ? FOR UPDATE`, id); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	svc, _ := w.app.Services()
	done := make(chan error, 1)
	go func() {
		done <- svc.Transfers.Handlers()[transfers.JobApply](ctx, json.RawMessage(fmt.Sprintf(`{"id":%d}`, id)))
	}()

	// A dirty read sees the lesson once the apply wrote it inside its open transaction: only then is
	// the cut-off a cut-off mid-import (and not a cancel before it started).
	peek, err := w.db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = peek.Close() }()
	if _, err := peek.ExecContext(context.Background(), `SET SESSION TRANSACTION ISOLATION LEVEL READ UNCOMMITTED`); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var n int
		if err := peek.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM lessons WHERE slug = ?`, slug).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the apply never wrote its lesson")
		}
	}
	cancel() // the shutdown grace ends
	// The step then records its failure on the transfer row, so the row is let go shortly after.
	time.AfterFunc(500*time.Millisecond, func() { _ = hold.Rollback() })
	if err := <-done; err != nil {
		t.Fatalf("a step reports its own failure: %v", err)
	}
	_ = hold.Rollback()

	if n := w.count(`SELECT COUNT(*) FROM lessons WHERE slug = ?`, slug); n != 0 {
		t.Errorf("the lesson of a cut-off apply must not exist: %d", n)
	}
	if n := w.count(`SELECT COUNT(*) FROM admin_audit_logs WHERE action = 'lesson.package_imported'`); n != audits {
		t.Errorf("no audit entry for an import that did not happen: %d, was %d", n, audits)
	}
	tr := transferOf(t, admin, id)
	if tr["status"] != "failed" || !strings.Contains(str(tr["error"]), "restarted") || strings.Contains(str(tr["error"]), "longer than") {
		t.Fatalf("the transfer is failed with the restart as its reason (not a timeout), so it can be applied again: %v", tr)
	}
	w.drain() // the queued job finds the transfer no longer applying and does nothing
	if n := w.count(`SELECT COUNT(*) FROM lessons WHERE slug = ?`, slug); n != 0 {
		t.Errorf("the queued job must not apply it after all: %d", n)
	}
}

// A job that never reports back must not leave its transfer "running" until prune: the worker fails
// the transfer as it fails the job, and the admin can validate again.
func TestATransferWhoseJobDiedIsFailedWithAReasonAndCanBeCheckedAgain(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	pkg := pkgJSON(t, obj{"format": "cybercompass.content", "format_version": 1, "kind": "post", "target": obj{},
		"document": obj{"slug": newSlug(), "title": "Stuck", "summary": "S", "tags": []any{}, "sections": []any{obj{"type": "prose", "heading": "H", "payload": obj{"text": "x"}}}}})
	id := upload(t, admin, "post.ccpkg.json", pkg)
	if tr := transferOf(t, admin, id); tr["status"] != "validating" {
		t.Fatalf("queued: %v", tr)
	}
	// The worker claimed the job and died: the lease has run out and the attempts are used up.
	if _, err := w.db.Exec("UPDATE jobs SET attempts = max_attempts, locked_until = NOW(3) - INTERVAL 1 SECOND WHERE kind = ? AND JSON_EXTRACT(payload, '$.id') = ?", transfers.JobValidate, id); err != nil {
		t.Fatal(err)
	}
	w.drain()
	tr := transferOf(t, admin, id)
	if tr["status"] != "failed" || !strings.Contains(str(tr["error"]), "Try again") {
		t.Fatalf("failed with a reason: %v", tr)
	}
	if w.count(`SELECT COUNT(*) FROM jobs WHERE kind = ? AND JSON_EXTRACT(payload, '$.id') = ?`, transfers.JobValidate, id) != 0 {
		t.Error("the job is gone")
	}
	if rec := admin.do("POST", fmt.Sprintf("%s/%d/validate", trBase, id), obj{}); rec.Code >= 300 {
		t.Fatalf("validate again: %d %s", rec.Code, rec.Body.String())
	}
	w.drain()
	if tr := transferOf(t, admin, id); tr["status"] != "ready" {
		t.Errorf("checked again: %v", tr)
	}
}

// Every number the lab guide's prose states comes from the code that enforces it: each `{{name}}`
// of the source has a value, and changing a value changes the guide (so a changed constant fails
// TestTheShippedGuidesAreWhatTheGeneratorWrites until the guide is regenerated).
func TestTheLabGuideNumbersAreGeneratedFromTheLimits(t *testing.T) {
	w := authoringWorld(t)
	g, err := w.svc.LabAdmin.Guide()
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(filepath.Join("..", "..", "resources", "content-format", "LAB_AUTHORING_GUIDE.source.md"))
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for _, m := range regexp.MustCompile(`\{\{([a-z_]+)\}\}`).FindAllStringSubmatch(string(src), -1) {
		used[m[1]] = true
	}
	if len(used) < 12 {
		t.Fatalf("the prose names its limits by placeholder: %v", used)
	}
	for name := range used {
		if _, ok := g.Limits[name]; !ok {
			t.Errorf("{{%s}} has no value in labs.Guide().Limits", name)
		}
	}
	// A description's placeholder that was never filled would ship as literal text.
	shipped, err := os.ReadFile(filepath.Join("..", "..", "resources", "content-format", "LAB_AUTHORING_GUIDE.md"))
	if err != nil {
		t.Fatal(err)
	}
	// The JSON shows an engine's own `{{argument}}` places, so only the prose is searched.
	prose := regexp.MustCompile("(?s)```json\n.*?\n```").ReplaceAllString(string(shipped), "")
	for _, bad := range regexp.MustCompile(`\{[a-z_]+\}`).FindAllString(prose, -1) {
		t.Errorf("the lab guide still holds the unfilled placeholder %s", bad)
	}
	// A limit that nothing in the guide uses would be dead weight, and a changed one must show.
	for name := range g.Limits {
		if !used[name] {
			t.Errorf("the limit %q is not used by the guide's source", name)
		}
	}
	base, err := packages.RenderLabGuide(os.DirFS(filepath.Join("..", "..", "resources", "content-format")), labGuideData(g))
	if err != nil {
		t.Fatal(err)
	}
	for name := range used {
		bumped := labGuideData(g)
		bumped.Limits = map[string]int{}
		for k, v := range g.Limits {
			bumped.Limits[k] = v
		}
		bumped.Limits[name] += 1000
		text, err := packages.RenderLabGuide(os.DirFS(filepath.Join("..", "..", "resources", "content-format")), bumped)
		if err != nil {
			t.Fatal(err)
		}
		if text == base {
			t.Errorf("changing %q does not change the guide", name)
		}
	}
}

// ARCHITECTURE §6.10 for a `lab` package: every rule of the validator reaches the chatbot as a path,
// a code, what was expected and what was found; warnings come with their own codes; an import
// creates or changes a draft and nothing else, and says nothing about answers in the audit trail.
func TestALabPackageIsHeldToTheLabRules(t *testing.T) {
	w := authoringWorld(t)
	admin, adminID := adminOf(t, w)
	id, slug := publishNewLab(t, admin, "linux-shell")
	rec := admin.do("GET", labURL(id, "/package"), nil)
	if rec.Code != 200 {
		t.Fatalf("export: %d %s", rec.Code, rec.Body.String())
	}
	fresh := func() obj { return decode[obj](t, rec) }
	codes := func(p obj) map[string]obj { return reportCodes(check(t, admin, pkgJSON(t, p))) }
	withDoc := func(edit func(doc obj)) obj {
		p := fresh()
		edit(p["document"].(obj))
		return p
	}

	// no_solution, a decoy that completes, an unknown field and a bad slug.
	if is := codes(withDoc(func(d obj) { d["solutions"] = obj{"solutions": []any{}, "decoys": []any{}} }))["no_solution"]; is == nil || !strings.HasPrefix(str(is["path"]), "document.solutions") {
		t.Errorf("no_solution: %v", is)
	}
	if is := codes(withDoc(func(d obj) {
		s := d["solutions"].(obj)
		s["decoys"] = s["solutions"]
	}))["decoy_completes"]; is == nil {
		t.Errorf("a decoy that completes the lab is refused")
	}
	if is := codes(withDoc(func(d obj) { d["not_a_field"] = 1 }))["unknown_field"]; is == nil || str(is["path"]) != "document" && !strings.HasPrefix(str(is["path"]), "document") {
		t.Errorf("unknown_field: %v", is)
	}
	if is := codes(withDoc(func(d obj) { d["slug"] = "Not A Slug" }))["slug"]; is == nil || str(is["path"]) != "document.slug" {
		t.Errorf("slug: %v", is)
	}

	// Warnings: a stale base, and the working copy a package replaces.
	stale := fresh()
	stale["base"] = obj{"lab_fingerprint": "0000000000000000"}
	rep := check(t, admin, pkgJSON(t, stale))
	var warned []string
	for _, x := range list(rep["warnings"]) {
		warned = append(warned, str(x.(obj)["code"]))
	}
	if !slices.Contains(warned, "stale_base") {
		t.Errorf("a base that is not the lab's fingerprint warns: %v", warned)
	}

	// A new lab by package: a draft, created, with an audit entry that holds no scenario.
	newSlugLab := newSlug()
	created := fresh()
	created["document"].(obj)["slug"] = newSlugLab
	if r, err := importAs(t, w, adminID, pkgJSON(t, created), nil); err != nil || !r.Valid {
		t.Fatalf("import a new lab: %v %+v", err, r)
	}
	var newID uint64
	var status string
	if err := w.db.QueryRow(`SELECT id, status FROM labs WHERE slug = ?`, newSlugLab).Scan(&newID, &status); err != nil || status != "draft" {
		t.Fatalf("a new lab is a draft: %q %v", status, err)
	}
	var changes string
	if err := w.db.QueryRow(`SELECT CAST(changes AS CHAR) FROM admin_audit_logs WHERE action = 'lab.package_imported' AND subject_id = ?`, newID).Scan(&changes); err != nil {
		t.Fatal(err)
	}
	if compact := strings.ReplaceAll(changes, " ", ""); !strings.Contains(compact, `"created":true`) || strings.Contains(compact, "scenario") || strings.Contains(compact, "actions") {
		t.Errorf("the audit entry says it was created and holds no scenario or solution: %s", changes)
	}

	// Importing it again unchanged writes no second entry; a stale lock is a 409.
	before := auditCount(t, w, "lab.package_imported", newID)
	if _, err := importAs(t, w, adminID, pkgJSON(t, created), nil); err != nil {
		t.Fatal(err)
	}
	if auditCount(t, w, "lab.package_imported", newID) != before {
		t.Error("an unchanged package writes no audit entry")
	}
	changed := fresh()
	changed["document"].(obj)["summary"] = "A new summary."
	_, err := importAs(t, w, adminID, pkgJSON(t, changed), map[string]uint32{"lab:" + slug: 999})
	var p *httpx.Problem
	if !errors.As(err, &p) || p.Status != 409 {
		t.Errorf("a lock that changed since the preview is a 409: %v", err)
	}
}

// A lab with a task map and a declared system leaves as a package and comes back unchanged (F33).
func TestEveryLabOfTheContentFilesComesBackFromItsOwnPackage(t *testing.T) {
	w := authoringWorld(t)
	admin, adminID := adminOf(t, w)
	rows, err := w.db.Query(`SELECT id, slug FROM labs WHERE slug IN ('laptop-cannot-reach-the-internet', 'a-web-shop-is-down', 'a-release-breaks-the-orders-service', 'a-sale-or-a-flood', 'lock-down-a-web-server')`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	bySlug := map[string]uint64{}
	for rows.Next() {
		var id uint64
		var slug string
		if err := rows.Scan(&id, &slug); err != nil {
			t.Fatal(err)
		}
		bySlug[slug] = id
	}
	if err := rows.Err(); err != nil || len(bySlug) != 5 {
		t.Fatalf("%v %v", bySlug, err)
	}
	for slug, id := range bySlug {
		before := decode[obj](t, admin.do("GET", labURL(id, "/package"), nil))
		report, err := importAs(t, w, adminID, pkgJSON(t, before), nil)
		if err != nil || !report.Valid {
			t.Fatalf("%s: %v %+v", slug, err, report)
		}
		after := decode[obj](t, admin.do("GET", labURL(id, "/package"), nil))
		if !reflect.DeepEqual(before["document"], after["document"]) {
			t.Errorf("%s changed on its way through a package", slug)
		}
	}
}
