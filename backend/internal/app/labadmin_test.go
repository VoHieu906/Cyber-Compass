package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	contentfiles "cybercompass/content"
	"cybercompass/internal/labs"
)

// The rules are ARCHITECTURE §7.2 (lab management) and D73 to D79. Like the authoring tests they
// change content, so they run on the copy of the curriculum of their own.

func labURL(id uint64, rest string) string {
	return fmt.Sprintf("/api/v1/admin/content/labs/%d%s", id, rest)
}

const labsBase = "/api/v1/admin/content/labs"

// newLab creates a lab through the API and returns its id and the working copy (a definition).
func newLab(t *testing.T, c *client, engine string) (id uint64, slug string) {
	t.Helper()
	slug = newSlug()
	rec := c.do("POST", labsBase, obj{"slug": slug, "engine": engine, "title": "Lab " + slug, "domain": "networking"})
	if rec.Code != 201 {
		t.Fatalf("create %s: %d %s", engine, rec.Code, rec.Body.String())
	}
	return uint64(data(t, rec)["id"].(float64)), slug
}

func labDef(t *testing.T, c *client, id uint64) (def obj, lock float64) {
	t.Helper()
	rec := c.do("GET", labURL(id, ""), nil)
	if rec.Code != 200 {
		t.Fatalf("get: %d %s", rec.Code, rec.Body.String())
	}
	d := data(t, rec)
	return d["definition"].(obj), d["lock_version"].(float64)
}

func saveLab(c *client, id uint64, lock float64, def obj) int {
	body := obj{"lock_version": lock}
	for k, v := range def {
		body[k] = v
	}
	return c.do("PUT", labURL(id, "/draft"), body).Code
}

func publishLab(t *testing.T, c *client, id uint64, lock float64, extra obj) int {
	t.Helper()
	body := obj{"lock_version": lock}
	for k, v := range extra {
		body[k] = v
	}
	return c.do("POST", labURL(id, "/publish"), body).Code
}

// publishNewLab creates and publishes a lab (its starter is valid); returns its id and slug.
func publishNewLab(t *testing.T, c *client, engine string) (uint64, string) {
	t.Helper()
	id, slug := newLab(t, c, engine)
	if code := publishLab(t, c, id, 1, nil); code != 200 {
		t.Fatalf("publish: %d", code)
	}
	return id, slug
}

func issuesAt(body obj, path string) []obj {
	var out []obj
	for _, i := range list(body["issues"]) {
		if str(i.(obj)["path"]) == path {
			out = append(out, i.(obj))
		}
	}
	return out
}

func TestLabAdminRoutesAreForAdminsOnly(t *testing.T) {
	w := authoringWorld(t)
	guest := newClient(t, w.h)
	learner, _ := signedIn(t, w)
	body := obj{"lock_version": 0, "ids": []int{1}, "version": 1, "action": obj{"type": "x"}, "slug": "x", "engine": "linux-shell", "title": "x", "domain": "networking"}
	for _, r := range [][2]string{
		{"GET", ""}, {"POST", ""}, {"PUT", "/order"}, {"GET", "/overview"}, {"GET", "/1"}, {"PUT", "/1/draft"}, {"DELETE", "/1/draft"},
		{"POST", "/1/check"}, {"POST", "/1/publish"}, {"POST", "/1/archive"}, {"DELETE", "/1/archive"}, {"GET", "/1/revisions"},
		{"POST", "/1/revisions/1/restore"}, {"POST", "/1/preview"}, {"POST", "/1/preview/actions"}, {"POST", "/1/preview/reset"},
	} {
		path := labsBase + r[1]
		if rec := guest.do(r[0], path, body); rec.Code != 401 {
			t.Errorf("guest %s %s: %d", r[0], path, rec.Code)
		}
		if rec := learner.do(r[0], path, body); rec.Code != 403 {
			t.Errorf("learner %s %s: %d", r[0], path, rec.Code)
		}
	}
}

func TestEveryEnginesLabIsCreatedFromItsStarterAndAuditedOnce(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	learner, _ := signedIn(t, w)
	for _, engine := range labs.Default().Keys() {
		id, slug := newLab(t, c, engine)
		rec := c.do("GET", labURL(id, ""), nil)
		d := data(t, rec)
		if d["status"] != "draft" || d["lock_version"].(float64) != 1 || d["has_draft"] != true || d["owned"] != true || d["is_archived"] != false {
			t.Errorf("%s: %v", engine, d)
		}
		def := d["definition"].(obj)
		if def["engine"] != engine || def["title"] != "Lab "+slug || def["domain"] != "networking" || def["lesson"] != nil {
			t.Errorf("%s definition: %v", engine, def)
		}
		// The starter is valid and solvable from the first moment.
		check := data(t, c.do("POST", labURL(id, "/check"), nil))
		if check["valid"] != true || len(list(check["errors"])) != 0 {
			t.Errorf("%s starter check: %v", engine, check)
		}
		if auditCount(t, w, "lab.created", id) != 1 {
			t.Errorf("%s: lab.created once", engine)
		}
		// Learners never see a lab that was never published.
		if code, _ := get(t, learner, "/api/v1/labs/"+slug); code != 404 {
			t.Errorf("%s: a draft lab is 404 for learners: %d", engine, code)
		}
	}
	// A slug is taken once; a domain must exist; the request shape is the contract's.
	id, slug := newLab(t, c, "linux-shell")
	_ = id
	rec := c.do("POST", labsBase, obj{"slug": slug, "engine": "linux-shell", "title": "Again", "domain": "networking"})
	if got := issuesAt(decode[obj](t, rec), "slug"); rec.Code != 422 || len(got) != 1 || got[0]["code"] != "slug_taken" {
		t.Errorf("slug_taken: %d %s", rec.Code, rec.Body.String())
	}
	rec = c.do("POST", labsBase, obj{"slug": newSlug(), "engine": "linux-shell", "title": "x", "domain": "no-such-domain"})
	if got := issuesAt(decode[obj](t, rec), "domain"); rec.Code != 422 || len(got) != 1 || got[0]["code"] != "unknown_domain" {
		t.Errorf("unknown_domain: %d %s", rec.Code, rec.Body.String())
	}
	if rec := c.do("POST", labsBase, obj{"slug": "Bad Slug", "engine": "linux-shell", "title": "x", "domain": "networking"}); rec.Code != 422 {
		t.Errorf("a bad slug: %d", rec.Code)
	}
	if rec := c.do("POST", labsBase, obj{"slug": newSlug(), "engine": "nope", "title": "x", "domain": "networking"}); rec.Code != 422 {
		t.Errorf("an unknown engine: %d", rec.Code)
	}
	if rec := c.do("GET", labURL(999999, ""), nil); rec.Code != 404 {
		t.Errorf("unknown id: %d", rec.Code)
	}
}

func TestSavingADraftChecksTheLockAndNamesProblemsByPath(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	id, _ := newLab(t, c, "linux-shell")
	def, lock := labDef(t, c, id)

	// A checkpoint that reads a file the scenario does not have: the path, a code, and what was expected and found.
	bad := engineClone(def)
	cps := bad["scenario"].(obj)["checkpoints"].([]any)
	cps[0].(obj)["path"] = "/nowhere"
	rec := c.do("PUT", labURL(id, "/draft"), withLock(lock, bad))
	body := decode[obj](t, rec)
	got := issuesAt(body, "scenario.checkpoints.0.path")
	if rec.Code != 422 || len(got) != 1 || got[0]["code"] != "unknown_reference" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(str(got[0]["message"]), "Expected") || !strings.Contains(str(got[0]["message"]), `"/nowhere"`) {
		t.Errorf("the message says what was expected and found: %v", got[0])
	}
	params := got[0]["params"].(obj)
	if !strings.Contains(str(params["expected"]), "path of one of the files") || params["found"] != `"/nowhere"` {
		t.Errorf("params: %v", params)
	}

	// Metadata, unknown fields, domain and lesson are reported together, each at its own path.
	worse := engineClone(def)
	worse["title"], worse["difficulty"], worse["domain"], worse["lesson"], worse["colour"] = "   ", 7, "no-such", "no-such-lesson", "blue"
	rec = c.do("PUT", labURL(id, "/draft"), withLock(lock, worse))
	body = decode[obj](t, rec)
	for _, want := range [][2]string{{"title", "min_length"}, {"difficulty", "enum"}, {"domain", "unknown_domain"}, {"lesson", "unknown_lesson"}} {
		if g := issuesAt(body, want[0]); len(g) != 1 || g[0]["code"] != want[1] {
			t.Errorf("%s: %v", want[0], g)
		}
	}
	found := false
	for _, i := range list(body["issues"]) {
		found = found || (i.(obj)["code"] == "unknown_field" && strings.Contains(str(i.(obj)["message"]), "colour"))
	}
	if !found {
		t.Errorf("an unknown field is named: %s", rec.Body.String())
	}

	// A good save bumps the lock; the stale lock is a 409 and nothing changes.
	good := engineClone(def)
	good["summary"] = "A better summary."
	if code := saveLab(c, id, lock, good); code != 200 {
		t.Fatalf("save: %d", code)
	}
	if code := saveLab(c, id, lock, good); code != 409 {
		t.Errorf("stale lock: %d", code)
	}
	got2, lock2 := labDef(t, c, id)
	if lock2 != lock+1 || got2["summary"] != "A better summary." {
		t.Errorf("%v %v", lock2, got2["summary"])
	}
	// A save is not audited and learners see nothing.
	if n := w.count(`SELECT COUNT(*) FROM admin_audit_logs WHERE subject_type = 'lab' AND subject_id = ?`, id); n != 1 {
		t.Errorf("only lab.created is audited: %d", n)
	}
}

func engineClone(o obj) obj {
	out := obj{}
	for k, v := range o {
		out[k] = cloneAny(v)
	}
	return out
}

func cloneAny(v any) any {
	switch x := v.(type) {
	case obj:
		return engineClone(x)
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = cloneAny(e)
		}
		return out
	}
	return v
}

func withLock(lock float64, def obj) obj {
	out := engineClone(def)
	out["lock_version"] = lock
	return out
}

func TestCheckReplaysSolutionsAndDecoysAndSaysWhichFailed(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	id, _ := newLab(t, c, "linux-shell")
	def, _ := labDef(t, c, id)

	broken := engineClone(def)
	sol := broken["solutions"].(obj)
	solution := sol["solutions"].([]any)[0].(obj)
	solution["actions"] = []any{obj{"type": "command", "command": "cat /etc/hostname"}} // never answers
	sol["decoys"] = []any{obj{"name": "The winner", "actions": engineClone(def)["solutions"].(obj)["solutions"].([]any)[0].(obj)["actions"]}}
	rec := c.do("POST", labURL(id, "/check"), broken)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	check := data(t, rec)
	if check["valid"] != false {
		t.Fatalf("%v", check)
	}
	codes := map[string]obj{}
	for _, e := range list(check["errors"]) {
		codes[str(e.(obj)["path"])+" "+str(e.(obj)["code"])] = e.(obj)
	}
	inc := codes["solutions.solutions.0 solution_incomplete"]
	if inc == nil || !strings.Contains(str(inc["message"]), "host-name") || !strings.Contains(str(inc["message"]), "Expected every checkpoint passed") {
		t.Errorf("which checkpoint was missing: %v", inc)
	}
	if codes["solutions.decoys.0 decoy_completes"] == nil {
		t.Errorf("a decoy that wins is named: %v", check["errors"])
	}
	// A refused action says which one.
	refused := engineClone(def)
	refused["solutions"].(obj)["solutions"].([]any)[0].(obj)["actions"] = []any{obj{"type": "answer", "checkpoint": "no-such", "value": "x"}}
	check = data(t, c.do("POST", labURL(id, "/check"), refused))
	if e := list(check["errors"]); len(e) == 0 || e[0].(obj)["code"] != "action_refused" || e[0].(obj)["path"] != "solutions.solutions.0.actions.0" {
		t.Errorf("%v", check["errors"])
	}
	// The saved working copy is untouched by a check.
	if _, lock := labDef(t, c, id); lock != 1 {
		t.Errorf("lock %v", lock)
	}
}

func TestPublishReplaysSolutionsAndNeedsADraft(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	learner, _ := signedIn(t, w)
	id, slug := newLab(t, c, "linux-shell")
	def, lock := labDef(t, c, id)

	// A lab whose reference solution fails cannot go live (saving it is fine: an editor saves half-written work).
	broken := engineClone(def)
	broken["solutions"].(obj)["solutions"].([]any)[0].(obj)["actions"] = []any{obj{"type": "command", "command": "cat /etc/hostname"}}
	if code := saveLab(c, id, lock, broken); code != 200 {
		t.Fatalf("saving a half-written lab: %d", code)
	}
	rec := c.do("POST", labURL(id, "/publish"), obj{"lock_version": lock + 1})
	if rec.Code != 422 || len(issuesAt(decode[obj](t, rec), "solutions.solutions.0")) != 1 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if rec := c.do("POST", labURL(id, "/publish"), obj{"lock_version": lock}); rec.Code != 409 {
		t.Errorf("a stale lock: %d", rec.Code)
	}
	if st := w.count(`SELECT COUNT(*) FROM labs WHERE id = ? AND status = 'draft'`, id); st != 1 || auditCount(t, w, "lab.published", id) != 0 {
		t.Error("nothing went live, nothing was audited")
	}
	if code, _ := get(t, learner, "/api/v1/labs/"+slug); code != 404 {
		t.Errorf("%d", code)
	}

	// Fixed, it publishes: revision 1, the draft is gone, learners see it, the audit holds counts only.
	if code := saveLab(c, id, lock+1, def); code != 200 {
		t.Fatal(code)
	}
	if code := publishLab(t, c, id, lock+2, obj{"note": "  first  "}); code != 200 {
		t.Fatalf("publish: %d", code)
	}
	d := data(t, c.do("GET", labURL(id, ""), nil))
	if d["status"] != "published" || d["has_draft"] != false || d["lock_version"].(float64) != 0 || d["scenario_version"].(float64) != 1 {
		t.Errorf("%v", d)
	}
	if code, _ := get(t, learner, "/api/v1/labs/"+slug); code != 200 {
		t.Errorf("published labs are offered: %d", code)
	}
	revs := list(labList(t, c.do("GET", labURL(id, "/revisions"), nil)))
	if len(revs) != 1 || revs[0].(obj)["version"].(float64) != 1 || revs[0].(obj)["note"] != "first" {
		t.Errorf("%v", revs)
	}
	if rec := c.do("POST", labURL(id, "/publish"), obj{"lock_version": 0}); rec.Code != 422 || len(issuesAt(decode[obj](t, rec), "lab")) != 1 {
		t.Errorf("nothing to publish: %d %s", rec.Code, rec.Body.String())
	}
	if auditCount(t, w, "lab.published", id) != 1 {
		t.Error("lab.published once")
	}
}

// data2 is the list under "data".
func labList(t *testing.T, rec *httptest.ResponseRecorder) []any {
	t.Helper()
	return list(decode[obj](t, rec)["data"])
}

// playStarter plays a lab's first reference solution as a learner and returns the attempt id and its last version.
func playStarter(t *testing.T, c *client, slug string, actions []any, upTo int) (attempt uint64, version float64) {
	t.Helper()
	rec := c.do("POST", "/api/v1/labs/"+slug+"/attempts", nil)
	if rec.Code != 201 && rec.Code != 200 {
		t.Fatalf("start: %d %s", rec.Code, rec.Body.String())
	}
	at := data(t, rec)["attempt"].(obj)
	attempt, version = uint64(at["id"].(float64)), at["version"].(float64)
	var list []map[string]any
	for _, a := range actions[:upTo] {
		list = append(list, a.(obj))
	}
	_, version = solve(t, c, attempt, version, list)
	return
}

func starterActions(def obj) []any {
	return def["solutions"].(obj)["solutions"].([]any)[0].(obj)["actions"].([]any)
}

func TestABreakingChangeNeedsConfirmationAndRestartsAttemptsButKeepsCompletion(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	done, _ := signedIn(t, w)
	busy, _ := signedIn(t, w)
	idle, _ := signedIn(t, w)
	id, slug := publishNewLab(t, c, "linux-shell")
	def, _ := labDef(t, c, id)
	actions := starterActions(def)

	finishedAttempt, _ := playStarter(t, done, slug, actions, len(actions))
	busyAttempt, _ := playStarter(t, busy, slug, actions, 1)
	idleRec := idle.do("POST", "/api/v1/labs/"+slug+"/attempts", nil) // started, no action yet: not counted
	if idleRec.Code != 201 {
		t.Fatal(idleRec.Code)
	}

	// Words are not breaking: no confirmation, attempts keep their state and the scenario version.
	words := engineClone(def)
	words["title"] = "A new title"
	words["scenario"].(obj)["checkpoints"].([]any)[0].(obj)["hint"] = "A different hint."
	if code := saveLab(c, id, 0, words); code != 200 {
		t.Fatal(code)
	}
	if d := data(t, c.do("GET", labURL(id, ""), nil)); d["impact"].(obj)["breaking"] != false || d["impact"].(obj)["in_progress"].(float64) != 1 || d["impact"].(obj)["completed"].(float64) != 1 {
		t.Fatalf("impact %v", d["impact"])
	}
	if code := publishLab(t, c, id, 1, nil); code != 200 {
		t.Fatalf("a wording change publishes freely: %d", code)
	}
	if v := w.count(`SELECT scenario_version FROM labs WHERE id = ?`, id); v != 1 {
		t.Errorf("scenario_version %d", v)
	}

	// A new file in the virtual file system is breaking: attempts' state was built from the old one.
	breaking := engineClone(words)
	breaking["scenario"].(obj)["files"].(obj)["/home/learner/new.txt"] = "A new file.\n"
	if code := saveLab(c, id, 0, breaking); code != 200 {
		t.Fatal(code)
	}
	if d := data(t, c.do("GET", labURL(id, ""), nil)); d["impact"].(obj)["breaking"] != true {
		t.Fatalf("impact %v", d["impact"])
	}
	rec := c.do("POST", labURL(id, "/publish"), obj{"lock_version": 1})
	got := issuesAt(decode[obj](t, rec), "confirm_restart")
	if rec.Code != 422 || len(got) != 1 || got[0]["params"].(obj)["in_progress"].(float64) != 1 || got[0]["params"].(obj)["completed"].(float64) != 1 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(str(got[0]["message"]), "1 learners in progress") {
		t.Errorf("how many: %v", got[0]["message"])
	}
	if v := w.count(`SELECT scenario_version FROM labs WHERE id = ?`, id); v != 1 || auditCount(t, w, "lab.published", id) != 2 {
		t.Error("a refusal changes and records nothing")
	}
	if code := publishLab(t, c, id, 1, obj{"confirm_restart": true}); code != 200 {
		t.Fatalf("confirmed: %d", code)
	}
	if v := w.count(`SELECT scenario_version FROM labs WHERE id = ?`, id); v != 2 {
		t.Errorf("scenario_version %d", v)
	}
	if rows := auditRows(t, w, "lab.published", id); len(rows) != 3 {
		t.Fatalf("%v", rows)
	} else {
		var ch obj
		_ = json.Unmarshal([]byte(rows[2]["changes"].(string)), &ch)
		if ch["restarts_attempts"] != true || ch["attempts"].(float64) != 2 || ch["version"].(float64) != 3 {
			t.Errorf("counts only: %v", ch)
		}
	}

	// D75: the learner who was busy starts over on the next visit; the one who finished keeps completed_at.
	b := data(t, busy.do("GET", "/api/v1/labs/"+slug, nil))
	if b["attempt"].(obj)["restarted"] != true || b["progress"].(obj)["passed"].(float64) != 0 {
		t.Errorf("restarted: %v", b["attempt"])
	}
	f := data(t, done.do("GET", "/api/v1/labs/"+slug, nil))
	if f["attempt"].(obj)["restarted"] != true || f["attempt"].(obj)["completed_at"] == nil || f["progress"].(obj)["completed"] != true {
		t.Errorf("completion is kept: %v", f["attempt"])
	}
	if f["attempt"].(obj)["id"].(float64) != float64(finishedAttempt) || b["attempt"].(obj)["id"].(float64) != float64(busyAttempt) {
		t.Error("attempts are restarted in place")
	}
	// A lab nobody has played changes without a word.
	id2, _ := publishNewLab(t, c, "firewall-rules")
	def2, _ := labDef(t, c, id2)
	chg := engineClone(def2)
	chg["scenario"].(obj)["server"].(obj)["ip"] = "10.9.9.9"
	if saveLab(c, id2, 0, chg) != 200 || publishLab(t, c, id2, 1, nil) != 200 {
		t.Error("with no attempts a breaking change needs no confirmation")
	}
	if v := w.count(`SELECT scenario_version FROM labs WHERE id = ?`, id2); v != 2 {
		t.Errorf("but the version still moves: %d", v)
	}
}

func TestArchiveHidesALabFromLearnersAndNoOpsWriteNothing(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	learner, _ := signedIn(t, w)
	id, slug := publishNewLab(t, c, "linux-shell")
	if code, _ := get(t, learner, "/api/v1/labs/"+slug); code != 200 {
		t.Fatal(code)
	}
	if rec := c.do("POST", labURL(id, "/archive"), nil); rec.Code != 200 || data(t, rec)["is_archived"] != true {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	c.do("POST", labURL(id, "/archive"), nil)
	if code, _ := get(t, learner, "/api/v1/labs/"+slug); code != 404 {
		t.Errorf("archived is 404: %d", code)
	}
	if auditCount(t, w, "lab.archived", id) != 1 {
		t.Error("archiving twice records once")
	}
	if rec := c.do("DELETE", labURL(id, "/archive"), nil); rec.Code != 200 || data(t, rec)["is_archived"] != false {
		t.Fatal(rec.Code)
	}
	c.do("DELETE", labURL(id, "/archive"), nil)
	if code, _ := get(t, learner, "/api/v1/labs/"+slug); code != 200 {
		t.Errorf("offered again: %d", code)
	}
	if auditCount(t, w, "lab.unarchived", id) != 1 {
		t.Error("unarchiving twice records once")
	}
	// The admin list still shows it with its counts, archived or not.
	found := false
	for _, r := range list(decode[obj](t, c.do("GET", labsBase, nil))["data"]) {
		if r.(obj)["id"].(float64) == float64(id) {
			found = r.(obj)["status"] == "published" && r.(obj)["owned"] == true
		}
	}
	if !found {
		t.Error("the list shows the lab")
	}
}

func TestOrderNeedsEveryLabOnceAndANoOpWritesNothing(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	publishNewLab(t, c, "linux-shell")
	var ids []uint64
	for _, r := range list(decode[obj](t, c.do("GET", labsBase, nil))["data"]) {
		ids = append(ids, uint64(r.(obj)["id"].(float64)))
	}
	if len(ids) < 3 {
		t.Fatal(len(ids))
	}
	for name, body := range map[string][]uint64{"missing": ids[1:], "twice": append(slices.Clone(ids[1:]), ids[1]), "unknown": append(slices.Clone(ids[1:]), 999999)} {
		rec := c.do("PUT", labsBase+"/order", obj{"ids": body})
		if rec.Code != 422 || len(issuesAt(decode[obj](t, rec), "ids")) != 1 || issuesAt(decode[obj](t, rec), "ids")[0]["code"] != "set_mismatch" {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	before := w.count(`SELECT COUNT(*) FROM admin_audit_logs WHERE action = 'labs.reordered'`)
	if rec := c.do("PUT", labsBase+"/order", obj{"ids": ids}); rec.Code != 200 { // the order it already has
		t.Fatalf("%d", rec.Code)
	}
	if w.count(`SELECT COUNT(*) FROM admin_audit_logs WHERE action = 'labs.reordered'`) != before {
		t.Error("the same order records nothing")
	}
	rev := slices.Clone(ids)
	slices.Reverse(rev)
	if rec := c.do("PUT", labsBase+"/order", obj{"ids": rev}); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	var got []uint64
	for _, r := range list(decode[obj](t, c.do("GET", labsBase, nil))["data"]) {
		got = append(got, uint64(r.(obj)["id"].(float64)))
	}
	if !slices.Equal(got, rev) {
		t.Errorf("order %v want %v", got, rev)
	}
	if w.count(`SELECT COUNT(*) FROM admin_audit_logs WHERE action = 'labs.reordered'`) != before+1 {
		t.Error("labs.reordered once")
	}
}

func TestRevisionsListNewestFirstAndRestoreGoesIntoTheDraftOnly(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	id, _ := publishNewLab(t, c, "linux-shell")
	def, _ := labDef(t, c, id)
	second := engineClone(def)
	second["title"] = "Second title"
	if saveLab(c, id, 0, second) != 200 || publishLab(t, c, id, 1, obj{"note": "second"}) != 200 {
		t.Fatal("publish v2")
	}
	revs := labList(t, c.do("GET", labURL(id, "/revisions"), nil))
	if len(revs) != 2 || revs[0].(obj)["version"].(float64) != 2 || revs[1].(obj)["version"].(float64) != 1 {
		t.Fatalf("%v", revs)
	}
	if rec := c.do("POST", labURL(id, "/revisions/9/restore"), nil); rec.Code != 404 {
		t.Errorf("unknown version: %d", rec.Code)
	}
	if rec := c.do("POST", labURL(id, "/revisions/1/restore"), obj{"lock_version": 5}); rec.Code != 409 {
		t.Errorf("a stale lock: %d", rec.Code)
	}
	rec := c.do("POST", labURL(id, "/revisions/1/restore"), nil)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	d := data(t, rec)
	if d["has_draft"] != true || d["definition"].(obj)["title"] == "Second title" || d["lock_version"].(float64) != 1 {
		t.Errorf("the draft holds version 1: %v", d["definition"].(obj)["title"])
	}
	if title := w.count(`SELECT COUNT(*) FROM labs WHERE id = ? AND title = 'Second title'`, id); title != 1 {
		t.Error("the live lab is untouched until the draft is published")
	}
	if auditCount(t, w, "lab.revision_restored", id) != 1 {
		t.Error("lab.revision_restored once")
	}
	// Discarding the draft goes back to the live lab, once; with no draft it writes nothing.
	if rec := c.do("DELETE", labURL(id, "/draft"), nil); rec.Code != 200 || data(t, rec)["has_draft"] != false || data(t, rec)["definition"].(obj)["title"] != "Second title" {
		t.Fatalf("%d", rec.Code)
	}
	c.do("DELETE", labURL(id, "/draft"), nil)
	if auditCount(t, w, "lab.draft_discarded", id) != 1 {
		t.Error("lab.draft_discarded once")
	}
	// A lab that was never published has nothing to fall back to.
	draftID, _ := newLab(t, c, "linux-shell")
	if rec := c.do("DELETE", labURL(draftID, "/draft"), nil); rec.Code != 422 || issuesAt(decode[obj](t, rec), "lab")[0]["code"] != "never_published" {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestThePreviewPlaysTheWorkingCopyAndWritesNothing(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	other, _ := adminOf(t, w)
	id, _ := newLab(t, c, "linux-shell") // never published: only the admin can play it
	def, _ := labDef(t, c, id)
	actions := starterActions(def)
	tables := []string{"lab_attempts", "learning_activities", "notifications", "admin_audit_logs", "lab_drafts", "lab_revisions", "labs", "jobs"}
	before := map[string]int{}
	for _, tb := range tables {
		before[tb] = w.count("SELECT COUNT(*) FROM " + tb)
	}

	rec := c.do("POST", labURL(id, "/preview"), nil)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	raw := rec.Body.String()
	for _, secret := range []string{`"solutions"`, `"decoys"`, `"answers"`, `"explanation"`, `"expect"`} {
		if strings.Contains(raw, secret) {
			t.Errorf("the opened preview shows %s", secret)
		}
	}
	d := data(t, rec)
	at := d["attempt"].(obj)
	if at["id"].(float64) != 0 || at["version"].(float64) != 1 || d["slug"] == "" || len(list(d["checkpoints"])) != 2 {
		t.Fatalf("%v", d)
	}
	// Play the reference solution: the same shapes as a learner's actions.
	version := at["version"].(float64)
	var last obj
	for i, a := range actions {
		rec := c.do("POST", labURL(id, "/preview/actions"), obj{"version": version, "action": a})
		if rec.Code != 200 {
			t.Fatalf("%v: %d %s", a, rec.Code, rec.Body.String())
		}
		last = data(t, rec)
		version = last["attempt"].(obj)["version"].(float64)
		if i < len(actions)-1 && last["attempt"].(obj)["debrief"] != nil {
			t.Error("a debrief only once the lab is complete")
		}
	}
	if last["attempt"].(obj)["completed_at"] == nil || last["attempt"].(obj)["id"].(float64) != 0 {
		t.Errorf("completed in the preview: %v", last["attempt"])
	}
	// A stale version is 409; a rejected action is 422 action_rejected.
	if rec := c.do("POST", labURL(id, "/preview/actions"), obj{"version": 1, "action": actions[0]}); rec.Code != 409 {
		t.Errorf("stale: %d", rec.Code)
	}
	if rec := c.do("POST", labURL(id, "/preview/actions"), obj{"version": version, "action": obj{"type": "answer", "checkpoint": "nope", "value": "x"}}); rec.Code != 422 || issuesAt(decode[obj](t, rec), "action")[0]["code"] != "action_rejected" {
		t.Errorf("rejected: %d", rec.Code)
	}
	// Another admin has a preview of their own.
	if d := data(t, other.do("POST", labURL(id, "/preview"), nil)); d["attempt"].(obj)["version"].(float64) != 1 {
		t.Errorf("per admin: %v", d["attempt"])
	}
	// Changing the working copy starts the preview over (the notice shows once).
	_, lock := labDef(t, c, id)
	changed := engineClone(def)
	changed["scenario"].(obj)["checkpoints"].([]any)[1].(obj)["answers"] = []any{"lab-01", "lab01"}
	if saveLab(c, id, lock, changed) != 200 {
		t.Fatal("save")
	}
	if rec := c.do("POST", labURL(id, "/preview/actions"), obj{"version": version, "action": actions[0]}); rec.Code != 409 {
		t.Errorf("a changed draft makes the old version stale: %d", rec.Code)
	}
	// The save above wrote rows; the preview itself never does.
	for _, tb := range []string{"lab_attempts", "learning_activities", "notifications", "lab_revisions", "labs", "jobs"} {
		if n := w.count("SELECT COUNT(*) FROM " + tb); n != before[tb] {
			t.Errorf("%s: %d rows before, %d after", tb, before[tb], n)
		}
	}
	if w.count("SELECT COUNT(*) FROM admin_audit_logs") != before["admin_audit_logs"] {
		t.Error("nothing was audited")
	}
	reset := data(t, c.do("POST", labURL(id, "/preview/reset"), nil))
	if reset["attempt"].(obj)["completed_at"] != nil || reset["attempt"].(obj)["restarted"] == true {
		t.Errorf("reset: %v", reset["attempt"])
	}
}

func TestTheOverviewHoldsNoAnswer(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	id, slug := newLab(t, c, "linux-shell")
	def, lock := labDef(t, c, id)
	titled := engineClone(def)
	titled["title"] = "A draft's new title"
	if saveLab(c, id, lock, titled) != 200 {
		t.Fatal("save")
	}
	md := c.do("GET", labsBase+"/overview", nil)
	if md.Code != 200 || !strings.HasPrefix(md.Header().Get("Content-Type"), "text/markdown") {
		t.Fatalf("%d %s", md.Code, md.Header().Get("Content-Type"))
	}
	js := c.do("GET", labsBase+"/overview?format=json", nil)
	if js.Code != 200 {
		t.Fatal(js.Code)
	}
	for _, body := range []string{md.Body.String(), js.Body.String()} {
		if !strings.Contains(body, slug) || !strings.Contains(body, "A draft's new title") || !strings.Contains(body, "linux-shell") || !strings.Contains(body, "conclusion") {
			t.Errorf("the overview shows the labs, the engines and the kinds: %.300s", body)
		}
		// No answer of any lab: not the starter's, nor a seeded lab's briefing or scenario.
		for _, secret := range []string{`"scenario"`, `"solutions"`, `"decoys"`, `"briefing"`, `lab-01`, "Everything here is simulated", "/etc/hostname"} {
			if strings.Contains(body, secret) {
				t.Errorf("the overview shows %s", secret)
			}
		}
	}
	var briefing string
	if err := w.db.QueryRow(`SELECT LEFT(briefing, 40) FROM labs WHERE slug = 'inspect-a-shop-session'`).Scan(&briefing); err != nil || briefing == "" {
		t.Fatal(err)
	}
	if strings.Contains(md.Body.String(), briefing) || strings.Contains(js.Body.String(), briefing) {
		t.Error("a briefing leaked")
	}
	got := decode[obj](t, js)["data"].(obj)
	if len(list(got["engines"])) != 5 || len(list(got["domains"])) == 0 || len(list(got["lessons"])) == 0 {
		t.Errorf("%v", got)
	}
}

func TestAnAdminWriteMakesTheDatabaseOwnTheLabAndAuditEntriesNameIt(t *testing.T) {
	w := authoringWorld(t)
	c, _ := adminOf(t, w)
	const seeded = "inspect-a-shop-session"
	var id uint64
	if err := w.db.QueryRow(`SELECT id FROM labs WHERE slug = ?`, seeded).Scan(&id); err != nil {
		t.Fatal(err)
	}
	// A file-owned lab: nobody has edited it.
	mustExec(t, w, `UPDATE labs SET updated_by = NULL WHERE id = ?`, id)
	mustExec(t, w, `DELETE FROM lab_drafts WHERE lab_id = ?`, id)
	mustExec(t, w, `DELETE FROM lab_revisions WHERE lab_id = ?`, id)
	rows := list(decode[obj](t, c.do("GET", labsBase, nil))["data"])
	for _, r := range rows {
		if r.(obj)["id"].(float64) == float64(id) && r.(obj)["owned"] != false {
			t.Fatalf("a file lab is not owned: %v", r)
		}
	}
	// The live definition saves as it is (it passes every rule), and the save makes the lab the database's, even after the draft is discarded.
	def, lock := labDef(t, c, id)
	edited := engineClone(def)
	edited["summary"] = "An edited summary."
	if saveLab(c, id, lock, edited) != 200 {
		t.Fatal("save")
	}
	if rec := c.do("DELETE", labURL(id, "/draft"), nil); rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	report, err := labs.NewLoader(w.db).Load(context.Background(), contentfiles.FS, false)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(report.Skipped, seeded) {
		t.Errorf("the loader skips an admin-owned lab: %v", report.Skipped)
	}
	// A forced import takes the file back and invalidates an open draft (the next save is a 409).
	if saveLab(c, id, 0, edited) != 200 {
		t.Fatal("save 2")
	}
	if _, err := labs.NewLoader(w.db).Load(context.Background(), contentfiles.FS, true); err != nil {
		t.Fatal(err)
	}
	if code := saveLab(c, id, 1, edited); code != 409 {
		t.Errorf("a forced import makes the open draft stale: %d", code)
	}

	// Every audit entry about a lab shows its title; none holds a scenario or a solution.
	nid, slug := publishNewLab(t, c, "linux-shell")
	c.do("POST", labURL(nid, "/archive"), nil)
	ndef, _ := labDef(t, c, nid)
	_, body := get(t, c, fmt.Sprintf("/api/v1/admin/audit-logs?filter[subject_type]=lab&filter[subject_id]=%d", nid))
	entries := list(body["data"])
	if len(entries) != 3 {
		t.Fatalf("created, published, archived: %v", body)
	}
	for _, e := range entries {
		subject := e.(obj)["subject"].(obj)
		if subject["type"] != "lab" || subject["label"] != "Lab "+slug {
			t.Errorf("a lab entry shows its title: %v", subject)
		}
	}
	rawLog := fmt.Sprint(body)
	for _, secret := range []string{"scenario", "solutions", "decoys", "briefing", "lab-01", "/etc/hostname"} {
		if strings.Contains(rawLog, secret) {
			t.Errorf("the audit log shows %s", secret)
		}
	}
	_ = ndef
}
