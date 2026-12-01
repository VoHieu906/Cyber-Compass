package app

import (
	"fmt"
	"testing"
)

// The rules are ARCHITECTURE §6.2 (generation) and §6.3 (status), checked on the real curriculum.

func setGoal(t *testing.T, c *client, goal obj) {
	t.Helper()
	if rec := c.do("PUT", "/api/v1/me/learning-goal", goal); rec.Code != 200 {
		t.Fatalf("goal: %d %s", rec.Code, rec.Body.String())
	}
}

func nodesOf(p obj) []obj {
	var out []obj
	for _, n := range list(p["nodes"]) {
		out = append(out, n.(obj))
	}
	return out
}

func slugOf(n obj) string { return str(n["topic"].(obj)["slug"]) }

// submitAll answers the bank: domains in right get every answer right, the others every one wrong.
func submitAll(t *testing.T, w *world, c *client, right map[string]bool) uint64 {
	t.Helper()
	id, _, _ := startAttempt(t, c)
	for _, q := range bank(t, w) {
		o := q.Wrong
		if right[q.Domain] {
			o = q.Right
		}
		if code := save(c, id, q.ID, o); code != 200 {
			t.Fatal(code)
		}
	}
	if rec := c.do("POST", fmt.Sprintf("/api/v1/assessment-attempts/%d/submit", id), nil); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	return id
}

func TestGeneratingNeedsACareerGoalAndStartsEmpty(t *testing.T) {
	w := curriculumWorld(t)
	c, _ := signedIn(t, w)
	if code, p := get(t, c, "/api/v1/learning-path"); code != 200 || p["data"] != nil {
		t.Fatalf("no roadmap yet is null: %d %v", code, p)
	}
	rec := c.do("POST", "/api/v1/learning-path/generate", nil)
	if rec.Code != 422 || issueCodes(t, rec)["career"] != "career_required" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if _, v := get(t, c, "/api/v1/learning-paths"); len(list(v["data"])) != 0 {
		t.Fatal("nothing stored")
	}
}

func TestARoadmapWithoutAnAssessmentMakesEveryTopicRequired(t *testing.T) {
	w := curriculumWorld(t)
	c, _ := signedIn(t, w)
	setGoal(t, c, obj{"career": "soc-analyst", "weekly_minutes": 120})

	rec := c.do("POST", "/api/v1/learning-path/generate", nil)
	if rec.Code != 201 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	p := decode[obj](t, rec)["data"].(obj)
	if p["version"].(float64) != 1 || p["status"] != "active" || p["assessment"] != nil || len(list(p["outdated"])) != 0 || p["career"].(obj)["slug"] != "soc-analyst" {
		t.Fatalf("%v", p)
	}
	nodes := nodesOf(p)
	if len(nodes) == 0 {
		t.Fatal("the template has topics with lessons")
	}
	lastStage := 0.0
	for _, n := range nodes {
		if n["recommendation"] != "required" || n["reason"].(obj)["key"] != "career" || n["stage"].(float64) < lastStage || len(list(n["lessons"])) == 0 {
			t.Fatalf("%v", n)
		}
		lastStage = n["stage"].(float64)
	}
	// Positions count from 1 inside each stage.
	pos := map[float64]float64{}
	for _, n := range nodes {
		pos[n["stage"].(float64)]++
		if n["position"].(float64) != pos[n["stage"].(float64)] {
			t.Fatalf("position %v in stage %v", n["position"], n["stage"])
		}
	}
	// The template (the career page) is the same topics, less the ones without lessons.
	_, career := get(t, c, "/api/v1/careers/soc-analyst")
	inTemplate := map[string]bool{}
	for _, s := range list(career["data"].(obj)["roadmap"].(obj)["stages"]) {
		for _, tp := range list(s.(obj)["topics"]) {
			inTemplate[str(tp.(obj)["slug"])] = true
			_ = tp
		}
	}
	for _, n := range nodes {
		if !inTemplate[slugOf(n)] {
			t.Fatalf("%s is not in the template", slugOf(n))
		}
	}
	// The estimate: remaining minutes of required lessons, weeks rounded up (§6.3).
	est := p["estimate"].(obj)
	minutes := 0
	for _, n := range nodes {
		for _, l := range list(n["lessons"]) {
			if lm := l.(obj); lm["is_required"] == true || !anyRequired(n) {
				minutes += int(lm["estimated_minutes"].(float64))
			}
		}
	}
	if int(est["remaining_minutes"].(float64)) != minutes || est["weekly_minutes"].(float64) != 120 || int(est["weeks"].(float64)) != (minutes+119)/120 {
		t.Fatalf("%v, want %d minutes", est, minutes)
	}
	// The same roadmap comes back from GET, and the versions list has it.
	_, again := get(t, c, "/api/v1/learning-path")
	if again["data"].(obj)["id"] != p["id"] {
		t.Fatal("GET returns the active roadmap")
	}
	_, v := get(t, c, "/api/v1/learning-paths")
	if vs := list(v["data"]); len(vs) != 1 || vs[0].(obj)["topic_count"].(float64) != float64(len(nodes)) || vs[0].(obj)["assessment_score"] != nil {
		t.Fatalf("%v", vs)
	}
}

func anyRequired(n obj) bool {
	for _, l := range list(n["lessons"]) {
		if l.(obj)["is_required"] == true {
			return true
		}
	}
	return false
}

func TestAssessmentScoresShapeTheRoadmapAndVersionsArchive(t *testing.T) {
	w := curriculumWorld(t)
	c, _ := signedIn(t, w)
	setGoal(t, c, obj{"career": "soc-analyst"})
	c.do("POST", "/api/v1/learning-path/generate", nil)

	// Networking right, every other domain wrong: the roadmap is out of date until it is rebuilt.
	attempt := submitAll(t, w, c, map[string]bool{"networking": true})
	_, cur := get(t, c, "/api/v1/learning-path")
	if out := list(cur["data"].(obj)["outdated"]); fmt.Sprint(out) != "[new_assessment]" {
		t.Fatalf("outdated: %v", out)
	}

	rec := c.do("POST", "/api/v1/learning-path/generate", nil)
	p := decode[obj](t, rec)["data"].(obj)
	if rec.Code != 201 || p["version"].(float64) != 2 || len(list(p["outdated"])) != 0 || p["assessment"].(obj)["attempt_id"].(float64) != float64(attempt) {
		t.Fatalf("%d %v", rec.Code, p["version"])
	}
	var gaps, strengths, foundations int
	for _, n := range nodesOf(p) {
		reason := n["reason"].(obj)
		switch reason["key"] {
		case "gap":
			gaps++
			if n["recommendation"] != "required" || reason["params"].(obj)["score"].(float64) >= 40 {
				t.Fatalf("%v", n)
			}
		case "strength":
			strengths++
			if n["recommendation"] != "review" || reason["params"].(obj)["score"].(float64) < 75 || n["topic"].(obj)["level"].(float64) > 2 {
				t.Fatalf("%v", n)
			}
		case "foundation":
			foundations++
			if n["recommendation"] != "required" || str(reason["params"].(obj)["topic"]) == "" {
				t.Fatalf("%v", n)
			}
		}
	}
	if gaps == 0 || strengths == 0 {
		t.Fatalf("gaps %d strengths %d: the scores shape the roadmap", gaps, strengths)
	}
	// A foundation sits in the same stage, before the topic that needed it.
	nodes := nodesOf(p)
	for i, n := range nodes {
		if n["reason"].(obj)["key"] != "foundation" {
			continue
		}
		needed := n["reason"].(obj)["params"].(obj)["topic"]
		found := false
		for _, later := range nodes[i+1:] {
			if later["topic"].(obj)["title"] == needed && later["stage"] == n["stage"] {
				found = true
			}
		}
		if !found {
			t.Fatalf("foundation %s has no later topic %v in its stage", slugOf(n), needed)
		}
	}

	// Versions: newest first, one active, the old one archived with no assessment.
	_, v := get(t, c, "/api/v1/learning-paths")
	vs := list(v["data"])
	if len(vs) != 2 || vs[0].(obj)["version"].(float64) != 2 || vs[0].(obj)["status"] != "active" || vs[1].(obj)["status"] != "archived" || vs[1].(obj)["assessment_score"] != nil || vs[0].(obj)["assessment_score"] == nil {
		t.Fatalf("%v", vs)
	}
	if w.count("SELECT COUNT(*) FROM learning_paths WHERE status = 'active' AND user_id = (SELECT user_id FROM learning_paths ORDER BY id DESC LIMIT 1)") != 1 {
		t.Fatal("one active path per learner")
	}

	// Changing the career goal marks the roadmap out of date again.
	setGoal(t, c, obj{"career": "security-engineer"})
	_, cur = get(t, c, "/api/v1/learning-path")
	if out := fmt.Sprint(list(cur["data"].(obj)["outdated"])); out != "[career_changed]" {
		t.Fatalf("outdated: %v", out)
	}
}

func TestStatusFollowsLessonProgress(t *testing.T) {
	w := curriculumWorld(t)
	c, user := signedIn(t, w)
	setGoal(t, c, obj{"career": "soc-analyst"})
	p := decode[obj](t, c.do("POST", "/api/v1/learning-path/generate", nil))["data"].(obj)
	nodes := nodesOf(p)

	// Before any progress: a topic with a prerequisite in the path is locked, one without is available.
	statuses := map[string]string{}
	for _, n := range nodes {
		statuses[slugOf(n)] = str(n["status"])
		wantLocked := false
		for _, r := range list(n["requires"]) {
			for _, other := range nodes {
				if slugOf(other) == str(r) && other["recommendation"] == "required" {
					wantLocked = true
				}
			}
		}
		if wantLocked != (n["status"] == "locked") || (!wantLocked && n["status"] != "available") {
			t.Fatalf("%s: %v requires %v", slugOf(n), n["status"], n["requires"])
		}
	}
	if p["completion_percent"].(float64) != 0 || p["next_lesson"] == nil {
		t.Fatalf("%v %v", p["completion_percent"], p["next_lesson"])
	}
	first := nodes[0]
	if next := p["next_lesson"].(obj); next["topic"] != first["topic"].(obj)["title"] || next["slug"] != first["lessons"].([]any)[0].(obj)["slug"] {
		t.Fatalf("the next lesson is the first unfinished one of the first open topic: %v", next)
	}

	// Complete every lesson of the first topic: it is completed, 100%, and what it unlocks opens.
	for _, l := range list(first["lessons"]) {
		mustExec(t, w, `INSERT INTO lesson_progress (user_id, lesson_id, status, started_at, completed_at, time_spent_seconds, created_at, updated_at)
			SELECT ?, id, 'completed', NOW(), NOW(), 0, NOW(), NOW() FROM lessons WHERE slug = ?`, user, l.(obj)["slug"])
	}
	_, cur := get(t, c, "/api/v1/learning-path")
	q := cur["data"].(obj)
	got := nodesOf(q)
	if got[0]["status"] != "completed" || got[0]["percent"].(float64) != 100 || q["completion_percent"].(float64) <= 0 {
		t.Fatalf("%v %v", got[0]["status"], q["completion_percent"])
	}
	for _, l := range list(got[0]["lessons"]) {
		if l.(obj)["status"] != "completed" {
			t.Fatalf("%v", l)
		}
	}
	for _, n := range got[1:] {
		for _, r := range list(n["requires"]) {
			if str(r) == slugOf(first) && n["status"] == "locked" {
				t.Fatalf("%s should be open once %s is completed", slugOf(n), slugOf(first))
			}
		}
	}
	if next := q["next_lesson"]; next != nil && next.(obj)["topic"] == first["topic"].(obj)["title"] {
		t.Fatalf("the next lesson moved on: %v", next)
	}
}

func TestTheKnowledgeMap(t *testing.T) {
	w := curriculumWorld(t)
	c, user := signedIn(t, w)
	code, body := get(t, c, "/api/v1/knowledge-map")
	m := body["data"].(obj)
	if code != 200 || len(list(m["topics"])) == 0 || len(list(m["domains"])) != 8 {
		t.Fatalf("%d topics %d domains %d", code, len(list(m["topics"])), len(list(m["domains"])))
	}
	onMap := map[string]bool{}
	level, domain := 0.0, ""
	for _, tp := range list(m["topics"]) {
		x := tp.(obj)
		onMap[str(x["slug"])] = true
		if str(x["domain"]) == domain && x["level"].(float64) < level {
			t.Fatalf("topics are in level order inside a domain: %v", x)
		}
		domain, level = str(x["domain"]), x["level"].(float64)
		if len(list(x["lessons"])) == 0 || x["in_path"] != false {
			t.Fatalf("a topic on the map has lessons; no roadmap yet: %v", x)
		}
		// Without progress: available only when it has no prerequisite on the map.
		wantStatus := "available"
		if len(list(x["requires"])) > 0 {
			wantStatus = "locked"
		}
		if x["status"] != wantStatus {
			t.Fatalf("%s: %v", x["slug"], x["status"])
		}
	}
	for _, e := range list(m["edges"]) {
		if !onMap[str(e.(obj)["from"])] || !onMap[str(e.(obj)["to"])] {
			t.Fatalf("an edge between topics on the map: %v", e)
		}
	}
	for _, d := range list(m["domains"]) {
		if x := d.(obj); x["score"] != nil || x["band"] != nil || x["completion"].(obj)["completed"].(float64) != 0 {
			t.Fatalf("no assessment, no progress: %v", x)
		}
	}

	// After an assessment the domains carry score and band; completing lessons moves completion.
	submitAll(t, w, c, map[string]bool{"networking": true})
	first := list(m["topics"])[0].(obj)
	for _, l := range list(first["lessons"]) {
		mustExec(t, w, `INSERT IGNORE INTO lesson_progress (user_id, lesson_id, status, started_at, completed_at, time_spent_seconds, created_at, updated_at)
			SELECT ?, id, 'completed', NOW(), NOW(), 0, NOW(), NOW() FROM lessons WHERE slug = ?`, user, l.(obj)["slug"])
	}
	_, body = get(t, c, "/api/v1/knowledge-map")
	m = body["data"].(obj)
	scored, progressed := 0, 0
	for _, d := range list(m["domains"]) {
		x := d.(obj)
		if x["score"] != nil && x["band"] != nil {
			scored++
		}
		if x["completion"].(obj)["completed"].(float64) > 0 {
			progressed++
		}
		if x["slug"] == "networking" && x["band"] != "strength" {
			t.Fatalf("networking was all right: %v", x)
		}
	}
	if scored != 8 || progressed == 0 {
		t.Fatalf("scored %d progressed %d", scored, progressed)
	}
	if st := list(m["topics"])[0].(obj)["status"]; st != "completed" {
		t.Fatalf("the first topic: %v", st)
	}
}
