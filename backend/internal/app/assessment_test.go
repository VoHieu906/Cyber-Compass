package app

import (
	"fmt"
	"strings"
	"testing"
)

// The rules are ARCHITECTURE §6.1 (scoring and attempts); every expectation below is computed from
// the bank's weights here, never copied from the code under test.

type bankQuestion struct {
	ID         uint64
	Domain     string
	Difficulty int
	Right      uint64
	Wrong      uint64
}

func bank(t *testing.T, w *world) []bankQuestion {
	t.Helper()
	rows, err := w.db.Query(`SELECT q.id, d.slug, q.difficulty,
		(SELECT o.id FROM assessment_options o WHERE o.assessment_question_id = q.id AND o.is_correct = 1 ORDER BY o.position LIMIT 1),
		(SELECT o.id FROM assessment_options o WHERE o.assessment_question_id = q.id AND o.is_correct = 0 ORDER BY o.position LIMIT 1)
		FROM assessment_questions q JOIN domains d ON d.id = q.domain_id JOIN assessments a ON a.id = q.assessment_id
		WHERE a.is_active = 1 AND q.is_archived = 0 ORDER BY q.position, q.id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []bankQuestion
	for rows.Next() {
		var q bankQuestion
		if err := rows.Scan(&q.ID, &q.Domain, &q.Difficulty, &q.Right, &q.Wrong); err != nil {
			t.Fatal(err)
		}
		out = append(out, q)
	}
	if err := rows.Err(); err != nil || len(out) != 40 {
		t.Fatalf("%v %d", err, len(out))
	}
	return out
}

func startAttempt(t *testing.T, c *client) (id uint64, body obj, code int) {
	t.Helper()
	rec := c.do("POST", "/api/v1/assessments/initial-knowledge/attempts", nil)
	body = decode[obj](t, rec)["data"].(obj)
	return uint64(body["id"].(float64)), body, rec.Code
}

func save(c *client, attempt, question uint64, option any) int {
	return c.do("PUT", fmt.Sprintf("/api/v1/assessment-attempts/%d/answers/%d", attempt, question), obj{"option_id": option}).Code
}

func roundHalfUp(earned, possible int) int { return (earned*200 + possible) / (2 * possible) }

func TestAssessmentRoutesNeedASession(t *testing.T) {
	w := curriculumWorld(t)
	guest := newClient(t, w.h)
	for _, r := range [][2]string{{"GET", "/api/v1/assessments/active"}, {"POST", "/api/v1/assessments/initial-knowledge/attempts"}, {"GET", "/api/v1/assessment-attempts"}, {"GET", "/api/v1/assessment-attempts/1"}, {"POST", "/api/v1/assessment-attempts/1/submit"}, {"GET", "/api/v1/learning-path"}, {"GET", "/api/v1/knowledge-map"}} {
		if rec := guest.do(r[0], r[1], nil); rec.Code != 401 {
			t.Errorf("%s %s: %d", r[0], r[1], rec.Code)
		}
	}
}

func TestStartingDrawsTheBankOnceAndNeverSendsTheKey(t *testing.T) {
	w := curriculumWorld(t)
	c, _ := signedIn(t, w)
	code, active := get(t, c, "/api/v1/assessments/active")
	a := active["data"].(obj)
	if code != 200 || a["slug"] != "initial-knowledge" || a["question_count"].(float64) != 40 || a["open_attempt"] != nil || a["latest_result"] != nil {
		t.Fatalf("%d %v", code, a)
	}
	f := a["formula"].(obj)
	if f["developing_from"].(float64) != 40 || f["strength_from"].(float64) != 75 || f["unanswered"] != "incorrect" {
		t.Fatalf("%v", f)
	}

	id, first, status := startAttempt(t, c)
	again, _, status2 := startAttempt(t, c)
	if status != 201 || status2 != 200 || again != id {
		t.Fatalf("start is 201 then resumes with 200: %d %d %d %d", status, status2, id, again)
	}
	qs := list(first["questions"])
	if len(qs) != 40 || first["total"].(float64) != 40 || first["answered"].(float64) != 0 || first["status"] != "in_progress" {
		t.Fatalf("%v", first["total"])
	}
	for i, q := range qs {
		if q.(obj)["position"].(float64) != float64(i+1) || len(list(q.(obj)["options"])) < 2 || q.(obj)["selected_option_id"] != nil {
			t.Fatalf("question %d: %v", i, q)
		}
	}
	raw := c.do("GET", fmt.Sprintf("/api/v1/assessment-attempts/%d", id), nil).Body.String()
	for _, leak := range []string{"is_correct", "correct_option", "explanation"} {
		if strings.Contains(raw, leak) {
			t.Errorf("the attempt leaks %s", leak)
		}
	}
	_, active = get(t, c, "/api/v1/assessments/active")
	if open := active["data"].(obj)["open_attempt"].(obj); open["id"].(float64) != float64(id) || open["total"].(float64) != 40 {
		t.Fatalf("%v", open)
	}
	if rec := c.do("POST", "/api/v1/assessments/nope/attempts", nil); rec.Code != 404 {
		t.Fatalf("%d", rec.Code)
	}
}

func TestAutosaveRules(t *testing.T) {
	w := curriculumWorld(t)
	c, _ := signedIn(t, w)
	other, _ := signedIn(t, w)
	qs := bank(t, w)
	id, _, _ := startAttempt(t, c)

	if code := save(c, id, qs[0].ID, qs[0].Right); code != 200 {
		t.Fatalf("%d", code)
	}
	rec := c.do("PUT", fmt.Sprintf("/api/v1/assessment-attempts/%d/answers/%d", id, qs[1].ID), obj{"option_id": qs[1].Wrong})
	saved := decode[obj](t, rec)["data"].(obj)
	if saved["answered"].(float64) != 2 || saved["selected_option_id"].(float64) != float64(qs[1].Wrong) {
		t.Fatalf("%v", saved)
	}
	// An option of another question is 422; a question the attempt did not draw is 404.
	if code := save(c, id, qs[0].ID, qs[1].Right); code != 422 {
		t.Errorf("another question's option: %d", code)
	}
	if code := save(c, id, 999999, 1); code != 404 {
		t.Errorf("an undrawn question: %d", code)
	}
	// null clears the answer; the key is required.
	rec = c.do("PUT", fmt.Sprintf("/api/v1/assessment-attempts/%d/answers/%d", id, qs[0].ID), obj{"option_id": nil})
	if cleared := decode[obj](t, rec)["data"].(obj); rec.Code != 200 || cleared["answered"].(float64) != 1 || cleared["selected_option_id"] != nil {
		t.Fatalf("%d %v", rec.Code, cleared)
	}
	if rec := c.do("PUT", fmt.Sprintf("/api/v1/assessment-attempts/%d/answers/%d", id, qs[0].ID), obj{}); rec.Code != 422 {
		t.Errorf("a missing option_id: %d", rec.Code)
	}
	// Another learner's attempt is 404 on every route.
	for _, r := range [][2]string{{"GET", ""}, {"POST", "/submit"}, {"GET", "/result"}} {
		if rec := other.do(r[0], fmt.Sprintf("/api/v1/assessment-attempts/%d%s", id, r[1]), nil); rec.Code != 404 {
			t.Errorf("%s %s: %d", r[0], r[1], rec.Code)
		}
	}
	if code := save(other, id, qs[0].ID, qs[0].Right); code != 404 {
		t.Errorf("saving to another learner's attempt: %d", code)
	}
	if rec := c.do("GET", fmt.Sprintf("/api/v1/assessment-attempts/%d/result", id), nil); rec.Code != 409 {
		t.Errorf("the result of an open attempt: %d", rec.Code)
	}
}

// §6.1: domain score = earned / possible, rounded half up; unanswered counts as incorrect.
func TestScoringAndTheResult(t *testing.T) {
	w := curriculumWorld(t)
	c, user := signedIn(t, w)
	qs := bank(t, w)
	id, _, _ := startAttempt(t, c)

	// Networking all right, linux all wrong, one cryptography question right and the rest of the bank unanswered.
	chosen := map[uint64]uint64{} // question -> option, 0 for none
	rightCrypto := false
	for _, q := range qs {
		switch {
		case q.Domain == "networking":
			chosen[q.ID] = q.Right
		case q.Domain == "linux":
			chosen[q.ID] = q.Wrong
		case q.Domain == "cryptography" && !rightCrypto:
			chosen[q.ID], rightCrypto = q.Right, true
		}
	}
	for q, o := range chosen {
		if code := save(c, id, q, o); code != 200 {
			t.Fatalf("%d", code)
		}
	}
	type tally struct{ earned, possible, correct, answered, total int }
	want := map[string]*tally{}
	overall := tally{}
	for _, q := range qs {
		d := want[q.Domain]
		if d == nil {
			d = &tally{}
			want[q.Domain] = d
		}
		for _, t := range []*tally{d, &overall} {
			t.possible += q.Difficulty
			t.total++
			if o, ok := chosen[q.ID]; ok {
				t.answered++
				if o == q.Right {
					t.earned += q.Difficulty
					t.correct++
				}
			}
		}
	}

	rec := c.do("POST", fmt.Sprintf("/api/v1/assessment-attempts/%d/submit", id), nil)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	r := decode[obj](t, rec)["data"].(obj)
	row := func(m obj, tl tally, name string) {
		if int(m["earned"].(float64)) != tl.earned || int(m["possible"].(float64)) != tl.possible || int(m["correct"].(float64)) != tl.correct ||
			int(m["answered"].(float64)) != tl.answered || int(m["total"].(float64)) != tl.total || int(m["score"].(float64)) != roundHalfUp(tl.earned, tl.possible) {
			t.Errorf("%s: %v, want %+v score %d", name, m, tl, roundHalfUp(tl.earned, tl.possible))
		}
	}
	row(r["overall"].(obj), overall, "overall")
	band := func(score int) string {
		switch {
		case score >= 75:
			return "strength"
		case score >= 40:
			return "developing"
		}
		return "gap"
	}
	var strengths, gaps []string
	for _, d := range list(r["domains"]) {
		m := d.(obj)
		slug := m["domain"].(obj)["slug"].(string)
		row(m, *want[slug], slug)
		score := roundHalfUp(want[slug].earned, want[slug].possible)
		if m["band"] != band(score) {
			t.Errorf("%s band %v at %d", slug, m["band"], score)
		}
		switch band(score) {
		case "strength":
			strengths = append(strengths, slug)
		case "gap":
			gaps = append(gaps, slug)
		}
	}
	if fmt.Sprint(list(r["strengths"])) != fmt.Sprint(toAny(strengths)) || fmt.Sprint(list(r["gaps"])) != fmt.Sprint(toAny(gaps)) {
		t.Errorf("strengths %v gaps %v, want %v %v", r["strengths"], r["gaps"], strengths, gaps)
	}
	if want["networking"].earned != want["networking"].possible || r["strengths"] == nil {
		t.Fatal("networking was all right")
	}

	// D26: the key and the explanation only for wrong or unanswered questions.
	for _, it := range list(r["review"]) {
		m := it.(obj)
		if m["is_correct"] == true && (m["correct_option"] != nil || m["explanation"] != nil) {
			t.Fatalf("a correct answer is not restated: %v", m)
		}
		if m["is_correct"] == false && (m["correct_option"] == nil || str(m["explanation"]) == "") {
			t.Fatalf("a wrong or unanswered answer reveals the key: %v", m)
		}
	}
	if len(list(r["review"])) != 40 {
		t.Fatalf("%d", len(list(r["review"])))
	}
	if steps := list(r["next_steps"]); len(steps) == 0 || len(steps) > 3 || steps[0].(obj)["reason"] != "gap" {
		t.Fatalf("a gap domain leads the next steps: %v", steps)
	}

	// The result is the same later; submitting again and saving afterwards are 409.
	again := decode[obj](t, c.do("GET", fmt.Sprintf("/api/v1/assessment-attempts/%d/result", id), nil))["data"].(obj)
	if fmt.Sprint(again["overall"]) != fmt.Sprint(r["overall"]) {
		t.Fatal("the result is stable")
	}
	if rec := c.do("POST", fmt.Sprintf("/api/v1/assessment-attempts/%d/submit", id), nil); rec.Code != 409 {
		t.Errorf("second submit: %d", rec.Code)
	}
	if code := save(c, id, qs[0].ID, qs[0].Right); code != 409 {
		t.Errorf("a late save: %d", code)
	}
	var score int
	_ = w.db.QueryRow("SELECT score_percent FROM assessment_attempts WHERE id = ?", id).Scan(&score)
	if score != roundHalfUp(overall.earned, overall.possible) {
		t.Errorf("the overall score is stored: %d", score)
	}
	// The event recorded its activity.
	if a := activities(t, w, user); len(a) != 1 || a[0].Type != "assessment_submitted" || a[0].Subject != "assessment_attempt" || a[0].ID != id {
		t.Fatalf("%+v", a)
	}
	// History and the dashboard's latest result.
	_, hist := get(t, c, "/api/v1/assessment-attempts")
	h := list(hist["data"])
	if len(h) != 1 || h[0].(obj)["score"].(float64) != float64(score) || len(list(h[0].(obj)["domains"])) != 8 || hist["meta"].(obj)["total"].(float64) != 1 {
		t.Fatalf("%v", hist)
	}
	_, act := get(t, c, "/api/v1/assessments/active")
	if lr := act["data"].(obj)["latest_result"].(obj); lr["score"].(float64) != float64(score) || act["data"].(obj)["open_attempt"] != nil {
		t.Fatalf("%v", act["data"])
	}
	// A new attempt is a new row: starting again after submitting creates one.
	if _, _, status := startAttempt(t, c); status != 201 {
		t.Fatalf("a new attempt after submitting: %d", status)
	}
}

func toAny(s []string) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}

// A strength needs 75 or more: 74 is developing (§6.1 bands).
func TestBandEdgesAcrossTheBank(t *testing.T) {
	w := curriculumWorld(t)
	c, _ := signedIn(t, w)
	qs := bank(t, w)
	id, _, _ := startAttempt(t, c)
	// Every networking question answered right except the one of difficulty 3 (earned 6 of 9, 67%): developing.
	for _, q := range qs {
		if q.Domain != "networking" {
			continue
		}
		o := q.Right
		if q.Difficulty == 3 {
			o = q.Wrong
		}
		save(c, id, q.ID, o)
	}
	r := decode[obj](t, c.do("POST", fmt.Sprintf("/api/v1/assessment-attempts/%d/submit", id), nil))["data"].(obj)
	for _, d := range list(r["domains"]) {
		m := d.(obj)
		if m["domain"].(obj)["slug"] == "networking" && (m["score"].(float64) != 67 || m["band"] != "developing") {
			t.Fatalf("%v", m)
		}
	}
}

// §6.1, "The snapshot": editing the bank after a submission changes nothing in what the learner
// sees of it, in the history, or in what the roadmap reads.
func TestAnEditedQuestionNeverChangesASubmittedResult(t *testing.T) {
	w := curriculumWorld(t)
	c, _ := signedIn(t, w)
	qs := bank(t, w)
	id, _, _ := startAttempt(t, c)
	for _, q := range qs {
		if q.Domain == "networking" {
			save(c, id, q.ID, q.Wrong) // wrong, so the review carries the key and the explanation
		}
	}
	result := func() obj {
		return decode[obj](t, c.do("GET", fmt.Sprintf("/api/v1/assessment-attempts/%d/result", id), nil))["data"].(obj)
	}
	history := func() any {
		return decode[obj](t, c.do("GET", "/api/v1/assessment-attempts", nil))["data"]
	}
	submitted := decode[obj](t, c.do("POST", fmt.Sprintf("/api/v1/assessment-attempts/%d/submit", id), nil))["data"].(obj)
	before, historyBefore := result(), history()
	if fmt.Sprint(before) != fmt.Sprint(submitted) {
		t.Fatalf("the result after submitting differs from the one submitted:\n%v\n%v", submitted, before)
	}
	// An author makes every question easy, moves networking's into another domain and rewrites the text.
	var other uint64
	if err := w.db.QueryRow(`SELECT id FROM domains WHERE slug <> 'networking' ORDER BY id LIMIT 1`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	var nid uint64
	if err := w.db.QueryRow(`SELECT id FROM domains WHERE slug = 'networking'`).Scan(&nid); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { // the database is shared by the package's tests
		for _, q := range qs {
			_, _ = w.db.Exec(`UPDATE assessment_questions SET difficulty = ?, prompt = REPLACE(prompt, 'edited ', ''), domain_id = IF(id IN (`+idList(qs, "networking")+`), ?, domain_id) WHERE id = ?`, q.Difficulty, nid, q.ID)
		}
	})
	mustExec(t, w, `UPDATE assessment_questions SET difficulty = 1, prompt = CONCAT('edited ', prompt)`)
	mustExec(t, w, `UPDATE assessment_questions SET domain_id = ? WHERE id IN (`+idList(qs, "networking")+`)`, other)
	if after := result(); fmt.Sprint(after) != fmt.Sprint(before) {
		t.Fatalf("the result changed after the questions were edited:\n%v\n%v", before, after)
	}
	if fmt.Sprint(history()) != fmt.Sprint(historyBefore) {
		t.Fatal("the history changed after the questions were edited")
	}
}

func idList(qs []bankQuestion, domain string) string {
	var ids []string
	for _, q := range qs {
		if q.Domain == domain {
			ids = append(ids, fmt.Sprint(q.ID))
		}
	}
	return strings.Join(ids, ",")
}

// An attempt submitted before snapshots existed gets its snapshot built once, on first read, and
// keeps it from then on.
func TestAnAttemptWithoutASnapshotGetsOneOnFirstRead(t *testing.T) {
	w := curriculumWorld(t)
	c, _ := signedIn(t, w)
	id, _, _ := startAttempt(t, c)
	url := fmt.Sprintf("/api/v1/assessment-attempts/%d/result", id)
	c.do("POST", fmt.Sprintf("/api/v1/assessment-attempts/%d/submit", id), nil)
	mustExec(t, w, `UPDATE assessment_attempts SET domain_snapshot = NULL, review_snapshot = NULL WHERE id = ?`, id)
	first := decode[obj](t, c.do("GET", url, nil))["data"]
	if w.count(`SELECT COUNT(*) FROM assessment_attempts WHERE id = ? AND domain_snapshot IS NOT NULL AND review_snapshot IS NOT NULL`, id) != 1 {
		t.Fatal("the snapshot was not stored")
	}
	if fmt.Sprint(decode[obj](t, c.do("GET", url, nil))["data"]) != fmt.Sprint(first) {
		t.Fatal("the result changed")
	}
}

func TestACodeLanguageReachesTheQuestionAndTheResult(t *testing.T) {
	w := curriculumWorld(t)
	c, _ := signedIn(t, w)
	id, first, _ := startAttempt(t, c)
	byCode := func(items []any) map[string]any {
		out := map[string]any{}
		for _, it := range items {
			if q := it.(obj); q["code"] != nil {
				out[q["code"].(string)] = q["code_language"]
			}
		}
		return out
	}
	check := func(where string, got map[string]any) {
		t.Helper()
		if got["find / -perm -4000 -type f 2>/dev/null"] != "bash" {
			t.Errorf("%s: the shell command has no language: %v", where, got)
		}
		if got["items = [\"a\", \"b\", \"c\"]\nprint(items[3])"] != nil || got["-rw-r----- 1 alice staff 4096 report.txt"] != nil {
			t.Errorf("%s: a question without a language got one: %v", where, got)
		}
	}
	check("attempt", byCode(list(first["questions"])))

	c.do("POST", fmt.Sprintf("/api/v1/assessment-attempts/%d/submit", id), nil)
	result := decode[obj](t, c.do("GET", fmt.Sprintf("/api/v1/assessment-attempts/%d/result", id), nil))["data"].(obj)
	check("result", byCode(list(result["review"])))
}
