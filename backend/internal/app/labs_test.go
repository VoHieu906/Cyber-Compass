package app

import (
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	contentfiles "cybercompass/content"
	"cybercompass/internal/labs"
	"cybercompass/internal/platform/yamlx"
)

// The rules are ARCHITECTURE §7 and D73 to D81: a learner sees only what the engine makes public,
// every action goes through the one runner, and an attempt is locked by version.

func labFile(t *testing.T, slug string) (raw []byte, def labs.Definition) {
	t.Helper()
	raw, err := fs.ReadFile(contentfiles.FS, "labs/"+slug+".yaml")
	if err != nil {
		t.Fatal(err)
	}
	data, err := yamlx.Generic(raw)
	if err != nil {
		t.Fatal(err)
	}
	return raw, labs.FromContent(data.(map[string]any))
}

// solve plays a solution through the API, returning the last response body.
func solve(t *testing.T, c *client, attempt uint64, version float64, actions []map[string]any) (body obj, v float64) {
	t.Helper()
	v = version
	for _, a := range actions {
		rec := c.do("POST", fmt.Sprintf("/api/v1/lab-attempts/%d/actions", attempt), obj{"version": v, "action": a})
		if rec.Code != 200 {
			t.Fatalf("%v: %d %s", a, rec.Code, rec.Body.String())
		}
		body = decode[obj](t, rec)["data"].(obj)
		v = body["attempt"].(obj)["version"].(float64)
	}
	return body, v
}

func TestLabRoutesNeedASession(t *testing.T) {
	w := curriculumWorld(t)
	c := newClient(t, w.h)
	for _, r := range [][2]string{{"GET", "/api/v1/labs"}, {"GET", "/api/v1/labs/lock-down-a-web-server"}, {"POST", "/api/v1/labs/lock-down-a-web-server/attempts"}, {"POST", "/api/v1/lab-attempts/1/actions"}, {"POST", "/api/v1/lab-attempts/1/reset"}, {"POST", "/api/v1/lab-attempts/1/notice-seen"}} {
		if rec := c.do(r[0], r[1], obj{"version": 1, "action": obj{"type": "x"}}); rec.Code != 401 {
			t.Errorf("%s %s: %d", r[0], r[1], rec.Code)
		}
	}
}

func TestTheLabListAndDetailShowOnlyWhatALearnerMaySee(t *testing.T) {
	w := curriculumWorld(t)
	c, _ := signedIn(t, w)
	code, body := get(t, c, "/api/v1/labs")
	items := list(body["data"])
	if code != 200 || len(items) != 12 {
		t.Fatalf("%d %v", code, body)
	}
	first := items[0].(obj)
	if first["progress"].(obj)["started"] != false || first["progress"].(obj)["passed"].(float64) != 0 {
		t.Fatalf("%v", first)
	}
	// Everything one lab shows before the learner starts: never an answer, an indicator, a hidden packet, a route or a solution.
	for _, slug := range []string{"lock-down-a-web-server", "inspect-a-shop-session", "spot-the-phishing-email", "contain-a-ransomware-incident", "investigate-a-suspicious-login"} {
		raw := c.do("GET", "/api/v1/labs/"+slug, nil).Body.String()
		for _, secret := range []string{`"solutions"`, `"decoys"`, `"expect"`, `"routes"`, `"indicators"`, `"answers"`, `"tradeoff"`, `"explanation"`, `"evidence":[`} {
			if strings.Contains(raw, secret) {
				t.Errorf("%s shows %s before the learner starts", slug, secret)
			}
		}
	}
	_, body = get(t, c, "/api/v1/labs/lock-down-a-web-server")
	d := body["data"].(obj)
	if d["attempt"] != nil || len(list(d["checkpoints"])) == 0 || d["briefing"] == "" {
		t.Fatalf("%v", d)
	}
	if code, _ := get(t, c, "/api/v1/labs/no-such-lab"); code != 404 {
		t.Fatalf("%d", code)
	}
	// An archived lab is gone, and a lesson learners cannot see is not linked.
	var lessonSlug string
	if err := w.db.QueryRow(`SELECT l.slug FROM labs b JOIN lessons l ON l.id = b.lesson_id WHERE b.slug = 'lock-down-a-web-server'`).Scan(&lessonSlug); err != nil {
		t.Fatal(err)
	}
	_, body = get(t, c, "/api/v1/labs/lock-down-a-web-server")
	if body["data"].(obj)["lesson"].(obj)["slug"] != lessonSlug {
		t.Fatalf("%v", body["data"].(obj)["lesson"])
	}
	mustExec(t, w, `UPDATE lessons SET status = 'draft' WHERE slug = ?`, lessonSlug)
	_, body = get(t, c, "/api/v1/labs/lock-down-a-web-server")
	hidden := body["data"].(obj)["lesson"]
	mustExec(t, w, `UPDATE lessons SET status = 'published' WHERE slug = ?`, lessonSlug)
	if hidden != nil {
		t.Fatalf("a draft lesson is not linked: %v", hidden)
	}
	mustExec(t, w, `UPDATE labs SET is_archived = 1 WHERE slug = 'lock-down-a-web-server'`)
	code, _ = get(t, c, "/api/v1/labs/lock-down-a-web-server")
	mustExec(t, w, `UPDATE labs SET is_archived = 0 WHERE slug = 'lock-down-a-web-server'`)
	if code != 404 {
		t.Fatalf("an archived lab is 404: %d", code)
	}
}

func TestAnAttemptIsOneForEachLearnerAndLabAndNobodyElsesIsReachable(t *testing.T) {
	w := curriculumWorld(t)
	c, _ := signedIn(t, w)
	other, _ := signedIn(t, w)
	first := c.do("POST", "/api/v1/labs/lock-down-a-web-server/attempts", nil)
	second := c.do("POST", "/api/v1/labs/lock-down-a-web-server/attempts", nil)
	if first.Code != 201 || second.Code != 200 {
		t.Fatalf("%d then %d", first.Code, second.Code)
	}
	id := decode[obj](t, first)["data"].(obj)["attempt"].(obj)["id"].(float64)
	if decode[obj](t, second)["data"].(obj)["attempt"].(obj)["id"].(float64) != id {
		t.Fatal("a second start returns the same attempt")
	}
	path := fmt.Sprintf("/api/v1/lab-attempts/%d/", int(id))
	for route, body := range map[string]obj{"actions": {"version": 1, "action": obj{"type": "test"}}, "reset": {"version": 1}, "notice-seen": nil} {
		if rec := other.do("POST", path+route, body); rec.Code != 404 {
			t.Errorf("another learner's attempt %s: %d", route, rec.Code)
		}
	}
}

func TestACompleteLabRecordsOnceKeepsItsDebriefAndAnswersOnlyAfterwards(t *testing.T) {
	w := curriculumWorld(t)
	c, user := signedIn(t, w)
	_, def := labFile(t, "lock-down-a-web-server")
	started := decode[obj](t, c.do("POST", "/api/v1/labs/lock-down-a-web-server/attempts", nil))["data"].(obj)
	attempt := started["attempt"].(obj)
	id, version := uint64(attempt["id"].(float64)), attempt["version"].(float64)

	// A stale version is refused and changes nothing; a malformed action is a 422 with its reason.
	if rec := c.do("POST", fmt.Sprintf("/api/v1/lab-attempts/%d/actions", id), obj{"version": version + 5, "action": obj{"type": "set_default", "policy": "deny"}}); rec.Code != 409 {
		t.Fatalf("stale: %d", rec.Code)
	}
	rec := c.do("POST", fmt.Sprintf("/api/v1/lab-attempts/%d/actions", id), obj{"version": version, "action": obj{"type": "set_default", "policy": "maybe"}})
	var pd problem
	if rec.Code != 422 || len(decodeInto(t, rec, &pd).Issues) != 1 || pd.Issues[0].Path != "action" || pd.Issues[0].Code != "action_rejected" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if rec := c.do("POST", fmt.Sprintf("/api/v1/lab-attempts/%d/actions", id), obj{"version": version, "action": obj{"type": "answer", "checkpoint": "x", "value": strings.Repeat("a", 9000)}}); rec.Code != 422 {
		t.Fatalf("an action over 8 KB: %d", rec.Code)
	}
	if rec := c.do("POST", fmt.Sprintf("/api/v1/lab-attempts/%d/actions", id), obj{"version": version}); rec.Code != 422 {
		t.Fatalf("an action is required: %d", rec.Code)
	}

	// Play a decoy: it never completes. Then a solution: it does, exactly once.
	decoy := append([]map[string]any(nil), def.Decoys[0].Actions...)
	body, version := solve(t, c, id, version, decoy)
	if body["attempt"].(obj)["completed_at"] != nil || body["attempt"].(obj)["debrief"] != nil {
		t.Fatalf("a decoy does not complete the lab: %v", body["attempt"])
	}
	reset := decode[obj](t, c.do("POST", fmt.Sprintf("/api/v1/lab-attempts/%d/reset", id), obj{"version": version}))["data"].(obj)["attempt"].(obj)
	version = reset["version"].(float64)
	actions := append([]map[string]any(nil), def.Solutions[0].Actions...)
	body, version = solve(t, c, id, version, actions)
	done := body["attempt"].(obj)
	if done["completed_at"] == nil {
		t.Fatalf("the solution completes the lab: %v", body)
	}
	if n := w.count(`SELECT COUNT(*) FROM learning_activities WHERE user_id = ? AND type = 'lab_completed'`, user); n != 1 {
		t.Fatalf("one lab_completed activity: %d", n)
	}
	for _, cp := range list(body["checkpoints"]) {
		if cp.(obj)["passed"] != true {
			t.Errorf("every checkpoint is passed: %v", cp)
		}
	}
	// Doing it again, or starting over, never completes it a second time; completion is kept.
	reset = decode[obj](t, c.do("POST", fmt.Sprintf("/api/v1/lab-attempts/%d/reset", id), obj{"version": version}))["data"].(obj)["attempt"].(obj)
	if reset["completed_at"] == nil || reset["debrief"] != nil {
		t.Fatalf("completion is kept and the debrief starts over: %v", reset)
	}
	solve(t, c, id, reset["version"].(float64), actions)
	if n := w.count(`SELECT COUNT(*) FROM learning_activities WHERE user_id = ? AND type = 'lab_completed'`, user); n != 1 {
		t.Fatalf("still one lab_completed activity: %d", n)
	}
	// The progress list and the feed see it.
	_, lst := get(t, c, "/api/v1/labs")
	var mine obj
	for _, it := range list(lst["data"]) {
		if it.(obj)["slug"] == "lock-down-a-web-server" {
			mine = it.(obj)["progress"].(obj)
		}
	}
	if mine["completed"] != true || mine["started"] != true {
		t.Fatalf("%v", mine)
	}
	_, feed := get(t, c, "/api/v1/progress/recent")
	found := false
	for _, a := range list(feed["data"]) {
		if sub, ok := a.(obj)["subject"].(obj); ok && a.(obj)["type"] == "lab_completed" && sub["kind"] == "lab" && sub["slug"] == "lock-down-a-web-server" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the feed names the lab: %v", feed)
	}
}

func TestAChangedScenarioStartsAnAttemptOverAndKeepsCompletion(t *testing.T) {
	w := curriculumWorld(t)
	c, user := signedIn(t, w)
	_, def := labFile(t, "lock-down-a-web-server")
	attempt := decode[obj](t, c.do("POST", "/api/v1/labs/lock-down-a-web-server/attempts", nil))["data"].(obj)["attempt"].(obj)
	id := uint64(attempt["id"].(float64))
	actions := append([]map[string]any(nil), def.Solutions[0].Actions...)
	_, version := solve(t, c, id, attempt["version"].(float64), actions)
	t.Cleanup(func() { _, _ = w.db.Exec(`UPDATE labs SET scenario_version = 1 WHERE slug = 'lock-down-a-web-server'`) })
	mustExec(t, w, `UPDATE labs SET scenario_version = scenario_version + 1 WHERE slug = 'lock-down-a-web-server'`)

	// The client's version is now stale (the attempt restarted), so the action is refused and the next read shows the notice.
	if rec := c.do("POST", fmt.Sprintf("/api/v1/lab-attempts/%d/actions", id), obj{"version": version, "action": obj{"type": "set_default", "policy": "deny"}}); rec.Code != 409 {
		t.Fatalf("%d", rec.Code)
	}
	_, body := get(t, c, "/api/v1/labs/lock-down-a-web-server")
	a := body["data"].(obj)["attempt"].(obj)
	if a["restarted"] != true || a["completed_at"] == nil || a["version"].(float64) <= version || a["debrief"] != nil {
		t.Fatalf("restarted, completion kept, a new version, no debrief: %v", a)
	}
	for _, cp := range list(body["data"].(obj)["checkpoints"]) {
		if cp.(obj)["passed"] == true && cp.(obj)["starts_true"] != true {
			t.Errorf("progress starts over: %v", cp)
		}
	}
	if rec := c.do("POST", fmt.Sprintf("/api/v1/lab-attempts/%d/notice-seen", id), nil); rec.Code != 200 {
		t.Fatalf("%d", rec.Code)
	}
	_, body = get(t, c, "/api/v1/labs/lock-down-a-web-server")
	if body["data"].(obj)["attempt"].(obj)["restarted"] != false {
		t.Fatal("the notice shows once")
	}
	if n := w.count(`SELECT COUNT(*) FROM learning_activities WHERE user_id = ? AND type = 'lab_completed'`, user); n != 1 {
		t.Fatalf("a restart never completes the lab again: %d", n)
	}
}

func TestTheLabLoaderIsIdempotentArchivesAndLeavesAdminLabsAlone(t *testing.T) {
	w := curriculumWorld(t)
	raw, _ := labFile(t, "lock-down-a-web-server")
	copyOf := func(slug, title string) []byte {
		return []byte(strings.Replace(strings.Replace(string(raw), "slug: lock-down-a-web-server", "slug: "+slug, 1), "title: Lock down a web server's firewall", "title: "+title, 1))
	}
	files := func(extra map[string][]byte) fs.FS {
		m := fstest.MapFS{}
		entries, _ := fs.ReadDir(contentfiles.FS, "labs")
		for _, e := range entries {
			b, _ := fs.ReadFile(contentfiles.FS, "labs/"+e.Name())
			m["labs/"+e.Name()] = &fstest.MapFile{Data: b}
		}
		for name, b := range extra {
			m["labs/"+name+".yaml"] = &fstest.MapFile{Data: b}
		}
		return m
	}
	ctx := t.Context()
	loader := labs.NewLoader(w.db)
	version := func(slug string) int { return w.count(`SELECT scenario_version FROM labs WHERE slug = ?`, slug) }
	t.Cleanup(func() { _, _ = w.db.Exec(`DELETE FROM labs WHERE slug LIKE 'zz-%'`) })

	if _, err := loader.Load(ctx, files(map[string][]byte{"zz-extra": copyOf("zz-extra", "Extra lab")}), false); err != nil {
		t.Fatal(err)
	}
	if w.count(`SELECT COUNT(*) FROM labs WHERE slug = 'zz-extra' AND is_archived = 0`) != 1 {
		t.Fatal("a new lab is created")
	}
	// The same files again change nothing, not even a scenario version.
	if _, err := loader.Load(ctx, files(map[string][]byte{"zz-extra": copyOf("zz-extra", "Extra lab")}), false); err != nil || version("zz-extra") != 1 {
		t.Fatalf("%v version %d", err, version("zz-extra"))
	}
	// Words never restart learners; a scenario change does (D75).
	if _, err := loader.Load(ctx, files(map[string][]byte{"zz-extra": copyOf("zz-extra", "A better title")}), false); err != nil || version("zz-extra") != 1 {
		t.Fatalf("a title change: %v version %d", err, version("zz-extra"))
	}
	changed := strings.Replace(string(copyOf("zz-extra", "Extra lab")), "ip: 10.0.20.10", "ip: 10.0.20.11", 1)
	if changed == string(copyOf("zz-extra", "Extra lab")) {
		t.Fatal("the lab file has no server address to change")
	}
	if _, err := loader.Load(ctx, files(map[string][]byte{"zz-extra": []byte(changed)}), false); err != nil || version("zz-extra") != 2 {
		t.Fatalf("a scenario change restarts attempts: %v version %d", err, version("zz-extra"))
	}
	// A scenario edit that breaks the lab's own solutions is refused whole; nothing is written.
	broken := strings.ReplaceAll(changed, "policy: deny", "policy: allow")
	if _, err := loader.Load(ctx, files(map[string][]byte{"zz-extra": []byte(broken)}), false); err == nil || version("zz-extra") != 2 {
		t.Fatalf("a lab that fails its own solutions is refused: %v", err)
	}
	// An admin edit makes the database the owner: the files skip it, --force takes it back.
	_, admin := signedIn(t, w)
	mustExec(t, w, `UPDATE labs SET updated_by = ?, title = 'Edited in the admin' WHERE slug = 'zz-extra'`, admin)
	rep, err := loader.Load(ctx, files(map[string][]byte{"zz-extra": copyOf("zz-extra", "From the files")}), false)
	if err != nil || len(rep.Skipped) != 1 || w.count(`SELECT COUNT(*) FROM labs WHERE slug = 'zz-extra' AND title = 'Edited in the admin'`) != 1 {
		t.Fatalf("%v %+v", err, rep)
	}
	// The admin has a working copy open; --force bumps the lab's and the working copy's lock version, so their next save is a 409.
	mustExec(t, w, `INSERT INTO lab_drafts (lab_id, snapshot, lock_version, created_at, updated_at) SELECT id, '{}', 3, NOW(), NOW() FROM labs WHERE slug = 'zz-extra'`)
	labLock := w.count(`SELECT lock_version FROM labs WHERE slug = 'zz-extra'`)
	if _, err := loader.Load(ctx, files(map[string][]byte{"zz-extra": copyOf("zz-extra", "From the files")}), true); err != nil || w.count(`SELECT COUNT(*) FROM labs WHERE slug = 'zz-extra' AND title = 'From the files' AND updated_by IS NULL`) != 1 {
		t.Fatalf("--force takes it back: %v", err)
	}
	if got := w.count(`SELECT lock_version FROM labs WHERE slug = 'zz-extra'`); got != labLock+1 {
		t.Fatalf("--force must bump the lab's lock_version: %d, was %d", got, labLock)
	}
	if got := w.count(`SELECT d.lock_version FROM lab_drafts d JOIN labs l ON l.id = d.lab_id WHERE l.slug = 'zz-extra'`); got != 4 {
		t.Fatalf("--force must bump the open working copy's lock_version: %d", got)
	}
	mustExec(t, w, `DELETE FROM lab_drafts WHERE lab_id = (SELECT id FROM labs WHERE slug = 'zz-extra')`)
	// A lab that leaves the files is archived, never deleted; an admin-owned one is left alone.
	rep, err = loader.Load(ctx, files(nil), false)
	if err != nil || len(rep.Archived) != 1 || rep.Archived[0] != "zz-extra" || w.count(`SELECT COUNT(*) FROM labs WHERE slug = 'zz-extra' AND is_archived = 1`) != 1 {
		t.Fatalf("%v %+v", err, rep)
	}
	if w.count(`SELECT COUNT(*) FROM labs WHERE is_archived = 0`) != 12 {
		t.Fatal("the twelve labs of the files are still offered")
	}
	// A file with problems loads nothing and says where.
	_, err = loader.Load(ctx, files(map[string][]byte{"zz-bad": []byte(strings.Replace(string(copyOf("zz-bad", "Bad")), "domain: system-administration", "domain: nowhere", 1))}), false)
	if err == nil || !strings.Contains(err.Error(), "lab zz-bad: domain") {
		t.Fatalf("%v", err)
	}
	if w.count(`SELECT COUNT(*) FROM labs WHERE slug = 'zz-bad'`) != 0 {
		t.Fatal("an invalid file writes nothing")
	}
}

// Two tabs acting at once on one version: exactly one wins and the other is told to reload.
func TestTwoActionsOnOneVersionCannotBothWin(t *testing.T) {
	w := curriculumWorld(t)
	c, _ := signedIn(t, w)
	attempt := decode[obj](t, c.do("POST", "/api/v1/labs/lock-down-a-web-server/attempts", nil))["data"].(obj)["attempt"].(obj)
	url := fmt.Sprintf("/api/v1/lab-attempts/%d/actions", int(attempt["id"].(float64)))
	codes := make(chan int, 6)
	for i := 0; i < 6; i++ {
		go func() {
			codes <- c.do("POST", url, obj{"version": attempt["version"], "action": obj{"type": "set_default", "policy": "deny"}}).Code
		}()
	}
	won := 0
	for i := 0; i < 6; i++ {
		switch code := <-codes; code {
		case 200:
			won++
		case 409:
		default:
			t.Errorf("unexpected %d", code)
		}
	}
	if won != 1 {
		t.Fatalf("%d actions won on one version", won)
	}
}

// A lab request loads its one lab (and its one attempt), however many labs there are (plan J.13).
func TestADetailRequestReadsOneLabNotAll(t *testing.T) {
	w := curriculumWorld(t)
	c, _ := signedIn(t, w)
	w.db.SetMaxOpenConns(1) // one connection: its session counters are exact
	t.Cleanup(func() { w.db.SetMaxOpenConns(0) })
	selects := func() int {
		var name string
		var n int
		if err := w.db.QueryRow(`SHOW SESSION STATUS LIKE 'Com_select'`).Scan(&name, &n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	detail := func() int {
		before := selects()
		if code, _ := get(t, c, "/api/v1/labs/lock-down-a-web-server"); code != 200 {
			t.Fatal(code)
		}
		return selects() - before - 1 // the measuring SELECT itself
	}
	few := detail()
	t.Cleanup(func() { _, _ = w.db.Exec(`DELETE FROM labs WHERE slug LIKE 'zz-many-%'`) })
	for i := 0; i < 60; i++ {
		mustExec(t, w, `INSERT INTO labs (slug, title, summary, briefing, domain_id, engine, provider, status, scenario_version, lock_version, scenario, difficulty, estimated_minutes, position, is_archived, created_at, updated_at)
			SELECT ?, 'many', 'many', 'many', domain_id, engine, provider, 'published', 1, 1, scenario, 1, 5, 900 + ?, 0, NOW(), NOW() FROM labs WHERE slug = 'lock-down-a-web-server'`, fmt.Sprintf("zz-many-%d", i), i)
	}
	if many := detail(); many != few || few > 8 {
		t.Fatalf("a detail request runs %d queries with 12 labs and %d with 72 (at most 8, and the same)", few, many)
	}
	// The list is paginated like every list: 12 a page by default, meta says how many there are.
	code, body := get(t, c, "/api/v1/labs")
	meta := body["meta"].(obj)
	if code != 200 || len(list(body["data"])) != 12 || meta["total"] != float64(72) || meta["last_page"] != float64(6) || meta["page"] != float64(1) || meta["per_page"] != float64(12) {
		t.Fatalf("%d %d %v", code, len(list(body["data"])), meta)
	}
	seen := map[string]bool{}
	for page := 1; page <= 6; page++ {
		_, body := get(t, c, fmt.Sprintf("/api/v1/labs?page=%d", page))
		for _, l := range list(body["data"]) {
			slug := str(l.(obj)["slug"])
			if seen[slug] {
				t.Fatalf("%s is on two pages", slug)
			}
			seen[slug] = true
		}
	}
	if len(seen) != 72 {
		t.Fatalf("every lab is on exactly one page: %d", len(seen))
	}
	if _, body := get(t, c, "/api/v1/labs?per_page=50&page=2"); len(list(body["data"])) != 22 {
		t.Fatalf("the second page of 50: %d", len(list(body["data"])))
	}
	if code, _ := get(t, c, "/api/v1/labs?per_page=51"); code != 422 && code != 400 {
		t.Fatalf("the page size is capped by the spec: %d", code)
	}
}

// A conditions that holds from the start is shown as holding the moment an attempt begins.
func TestConditionsThatHoldFromTheStartShowAsPassedInANewAttempt(t *testing.T) {
	w := curriculumWorld(t)
	c, _ := signedIn(t, w)
	started := decode[obj](t, c.do("POST", "/api/v1/labs/lock-down-a-web-server/attempts", nil))["data"].(obj)
	holding := 0
	for _, cp := range list(started["checkpoints"]) {
		if cp.(obj)["starts_true"] == true {
			holding++
			if cp.(obj)["passed"] != true {
				t.Errorf("a condition that holds from the start is passed: %v", cp)
			}
		} else if cp.(obj)["passed"] == true {
			t.Errorf("a task is not done before the first action: %v", cp)
		}
	}
	if holding != 2 {
		t.Fatalf("the seeded lab starts with two conditions: %d", holding)
	}
}
