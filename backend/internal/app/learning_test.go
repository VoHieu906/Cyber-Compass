package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"cybercompass/internal/learning/questiontypes"
)

// The rules are ARCHITECTURE §6.4; each test names the rule it checks.

type lessonFixture struct {
	slug, course string
	id, courseID uint64
}

// lessonWith finds a published lesson of a published course with (or without) an exercise.
func lessonWith(t *testing.T, w *world, exercise bool) lessonFixture {
	t.Helper()
	cond := "NOT EXISTS"
	if exercise {
		cond = "EXISTS"
	}
	var f lessonFixture
	err := w.db.QueryRow(`SELECT l.slug, l.id, co.slug, co.id FROM lessons l
		JOIN course_chapters ch ON ch.id = l.course_chapter_id JOIN courses co ON co.id = ch.course_id
		WHERE l.status = 'published' AND co.is_published = 1 AND `+cond+` (
		  SELECT 1 FROM exercises e JOIN exercise_questions q ON q.exercise_id = e.id AND q.is_archived = 0 WHERE e.lesson_id = l.id)
		ORDER BY co.id, ch.position, l.position LIMIT 1`).Scan(&f.slug, &f.id, &f.course, &f.courseID)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func signedIn(t *testing.T, w *world) (*client, uint64) {
	t.Helper()
	c := newClient(t, w.h)
	email := w.register(c, "Learner")
	var id uint64
	if err := w.db.QueryRow("SELECT id FROM users WHERE email = ?", email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return c, id
}

type activity struct {
	Type    string
	Subject string
	ID      uint64
	Seconds int
}

func activities(t *testing.T, w *world, user uint64) []activity {
	t.Helper()
	rows, err := w.db.Query("SELECT type, subject_type, subject_id, duration_seconds FROM learning_activities WHERE user_id = ? ORDER BY id", user)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []activity
	for rows.Next() {
		var a activity
		if err := rows.Scan(&a.Type, &a.Subject, &a.ID, &a.Seconds); err != nil {
			t.Fatal(err)
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestLessonRoutesNeedASessionAndAVisibleLesson(t *testing.T) {
	w := curriculumWorld(t)
	l := lessonWith(t, w, false)
	guest := newClient(t, w.h)
	for _, r := range [][2]string{{"GET", "/api/v1/lessons/" + l.slug}, {"POST", "/api/v1/lessons/" + l.slug + "/start"}, {"GET", "/api/v1/lessons/" + l.slug + "/exercise"}, {"GET", "/api/v1/exercise-attempts/1"}} {
		if rec := guest.do(r[0], r[1], nil); rec.Code != 401 {
			t.Errorf("%s %s as a guest: %d", r[0], r[1], rec.Code)
		}
	}
	c, _ := signedIn(t, w)
	if code, _ := get(t, c, "/api/v1/lessons/nope"); code != 404 {
		t.Fatalf("unknown: %d", code)
	}
	mustExec(t, w, "UPDATE lessons SET status = 'draft' WHERE id = ?", l.id)
	t.Cleanup(func() { mustExec(t, w, "UPDATE lessons SET status = 'published' WHERE id = ?", l.id) })
	for _, r := range [][2]string{{"GET", "/api/v1/lessons/" + l.slug}, {"POST", "/api/v1/lessons/" + l.slug + "/start"}} {
		if rec := c.do(r[0], r[1], nil); rec.Code != 404 {
			t.Errorf("a draft is 404 for %s: %d", r[0], rec.Code)
		}
	}
}

func TestReadingALesson(t *testing.T) {
	w := curriculumWorld(t)
	l := lessonWith(t, w, true)
	c, _ := signedIn(t, w)
	code, body := get(t, c, "/api/v1/lessons/"+l.slug)
	d := body["data"].(obj)
	if code != 200 || d["slug"] != l.slug || len(list(d["sections"])) == 0 || d["course"].(obj)["slug"] != l.course {
		t.Fatalf("%d %v", code, d["slug"])
	}
	nav := d["navigation"].(obj)
	if nav["position"].(float64) < 1 || nav["total"].(float64) < nav["position"].(float64) {
		t.Fatalf("navigation %v", nav)
	}
	ex := d["exercise"].(obj)
	if ex["passed"] != false || ex["question_count"].(float64) == 0 || ex["pass_percent"].(float64) == 0 {
		t.Fatalf("exercise %v", ex)
	}
	if d["progress"].(obj)["status"] != "not_started" || d["progress"].(obj)["completed_at"] != nil || len(list(d["labs"])) != 0 {
		t.Fatalf("progress %v labs %v", d["progress"], d["labs"])
	}
	first := list(d["sections"])[0].(obj)
	if str(first["id"]) == "" || first["type"] == nil {
		t.Fatalf("section %v", first)
	}
}

// §6.4 Starting: idempotent, one lesson_started activity.
func TestStartingIsIdempotent(t *testing.T) {
	w := curriculumWorld(t)
	l := lessonWith(t, w, false)
	c, user := signedIn(t, w)
	for range 2 {
		rec := c.do("POST", "/api/v1/lessons/"+l.slug+"/start", nil)
		if rec.Code != 200 || decode[obj](t, rec)["data"].(obj)["status"] != "started" {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
	}
	if a := activities(t, w, user); len(a) != 1 || a[0] != (activity{"lesson_started", "lesson", l.id, 0}) {
		t.Fatalf("%+v", a)
	}
}

// §6.4 Completing by reading: capped seconds, the first completion counts once, repeats are study.
func TestCompletingByReading(t *testing.T) {
	w := curriculumWorld(t)
	l := lessonWith(t, w, false)
	c, user := signedIn(t, w)
	rec := c.do("POST", "/api/v1/lessons/"+l.slug+"/complete", obj{"time_spent_seconds": 86400})
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	first := decode[obj](t, rec)["data"].(obj)
	if first["status"] != "completed" || first["completed_at"] == nil {
		t.Fatalf("%v", first)
	}
	again := decode[obj](t, c.do("POST", "/api/v1/lessons/"+l.slug+"/complete", obj{"time_spent_seconds": 300}))["data"].(obj)
	if again["completed_at"] != first["completed_at"] {
		t.Fatal("the first completion's time is kept")
	}
	var spent int
	_ = w.db.QueryRow("SELECT time_spent_seconds FROM lesson_progress WHERE user_id = ? AND lesson_id = ?", user, l.id).Scan(&spent)
	if spent != 14400+300 {
		t.Fatalf("four hours at most per call: %d", spent)
	}
	// Completing a lesson never started also starts it (one lesson_started per lesson, §6.4).
	want := []activity{{"lesson_started", "lesson", l.id, 0}, {"lesson_completed", "lesson", l.id, 14400}, {"study_session", "lesson", l.id, 300}}
	if a := activities(t, w, user); fmt.Sprint(a) != fmt.Sprint(want) {
		t.Fatalf("%+v, want %+v", a, want)
	}
	for _, bad := range []obj{{}, {"time_spent_seconds": -1}, {"time_spent_seconds": 86401}, {"time_spent_seconds": "5"}} {
		if rec := c.do("POST", "/api/v1/lessons/"+l.slug+"/complete", bad); rec.Code != 422 {
			t.Errorf("%v: %d", bad, rec.Code)
		}
	}
}

// §6.4 step 1: an exercise not yet passed blocks completing by reading.
func TestAnUnpassedExerciseBlocksCompletion(t *testing.T) {
	w := curriculumWorld(t)
	l := lessonWith(t, w, true)
	c, user := signedIn(t, w)
	rec := c.do("POST", "/api/v1/lessons/"+l.slug+"/complete", obj{"time_spent_seconds": 60})
	if rec.Code != 422 || issueCodes(t, rec)["exercise"] != "exercise_required" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if w.count("SELECT COUNT(*) FROM lesson_progress WHERE user_id = ?", user) != 0 || len(activities(t, w, user)) != 0 {
		t.Fatal("nothing changes")
	}
}

type question struct {
	ID          uint64
	Type        string
	Answer      map[string]any
	Explanation string
}

func questionsOf(t *testing.T, w *world, lessonID uint64) []question {
	t.Helper()
	rows, err := w.db.Query(`SELECT q.id, q.type, q.answer, q.explanation FROM exercise_questions q JOIN exercises e ON e.id = q.exercise_id
		WHERE e.lesson_id = ? AND q.is_archived = 0 ORDER BY q.position, q.id`, lessonID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []question
	for rows.Next() {
		var q question
		var raw []byte
		if err := rows.Scan(&q.ID, &q.Type, &raw, &q.Explanation); err != nil {
			t.Fatal(err)
		}
		_ = json.Unmarshal(raw, &q.Answer)
		out = append(out, q)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTheExerciseNeverShowsItsKeyBeforeSubmission(t *testing.T) {
	w := curriculumWorld(t)
	l := lessonWith(t, w, true)
	c, _ := signedIn(t, w)
	rec := c.do("GET", "/api/v1/lessons/"+l.slug+"/exercise", nil)
	if rec.Code != 200 {
		t.Fatalf("%d", rec.Code)
	}
	body := rec.Body.String()
	for _, leak := range []string{`"answer"`, `"correct_answer"`, `"explanation"`, `"matches"`, `"order"`} {
		if strings.Contains(body, leak) {
			t.Errorf("the exercise leaks %s", leak)
		}
	}
	d := decode[obj](t, rec)["data"].(obj)
	qs := questionsOf(t, w, l.id)
	if len(list(d["questions"])) != len(qs) || d["best_score"] != nil || d["attempt_count"].(float64) != 0 || d["passed"] != false {
		t.Fatalf("%v", d)
	}
	nl := lessonWith(t, w, false)
	if code, _ := get(t, c, "/api/v1/lessons/"+nl.slug+"/exercise"); code != 404 {
		t.Fatalf("a lesson without an exercise: %d", code)
	}
}

func TestAnAttemptOfTheWrongShapeWritesNothing(t *testing.T) {
	w := curriculumWorld(t)
	l := lessonWith(t, w, true)
	c, user := signedIn(t, w)
	qs := questionsOf(t, w, l.id)
	path := "/api/v1/lessons/" + l.slug + "/exercise/attempts"
	for name, answers := range map[string][]obj{
		"another exercise's question":   {{"question_id": 999999, "response": nil}},
		"the same question twice":       {{"question_id": qs[0].ID, "response": nil}, {"question_id": qs[0].ID, "response": nil}},
		"a response of the wrong shape": {{"question_id": qs[0].ID, "response": obj{"nonsense": true}}},
	} {
		if rec := c.do("POST", path, obj{"answers": answers}); rec.Code != 422 {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if w.count("SELECT COUNT(*) FROM exercise_attempts WHERE user_id = ?", user) != 0 || len(activities(t, w, user)) != 0 {
		t.Fatal("nothing is written")
	}
}

// §6.4 An exercise attempt: grading, the rounded score, passing completes the lesson.
func TestAnExerciseAttempt(t *testing.T) {
	w := curriculumWorld(t)
	l := lessonWith(t, w, true)
	c, user := signedIn(t, w)
	qs := questionsOf(t, w, l.id)
	path := "/api/v1/lessons/" + l.slug + "/exercise/attempts"

	// Only the first question answered: the rest are unanswered and wrong; it fails.
	rec := c.do("POST", path, obj{"answers": []obj{{"question_id": qs[0].ID, "response": questiontypes.CorrectResponse(qs[0].Type, qs[0].Answer)}}, "time_spent_seconds": 90})
	if rec.Code != 201 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	r := decode[obj](t, rec)["data"].(obj)
	if r["score"].(float64) != float64(questiontypes.Score(1, len(qs))) || r["passed"] != false || r["correct"].(float64) != 1 || r["total"].(float64) != float64(len(qs)) || r["lesson_status"] != "started" {
		t.Fatalf("%v", r)
	}
	rq := list(r["questions"])
	if rq[0].(obj)["is_correct"] != true || rq[0].(obj)["correct_answer"] != nil || rq[1].(obj)["correct_answer"] == nil || rq[1].(obj)["response"] != nil || str(rq[1].(obj)["explanation"]) == "" {
		t.Fatalf("the reveal: %v %v", rq[0], rq[1])
	}
	failedID := uint64(r["id"].(float64))

	// Every question right: it passes and completes the lesson.
	var answers []obj
	for _, q := range qs {
		answers = append(answers, obj{"question_id": q.ID, "response": questiontypes.CorrectResponse(q.Type, q.Answer)})
	}
	rec = c.do("POST", path, obj{"answers": answers, "time_spent_seconds": 20000})
	r = decode[obj](t, rec)["data"].(obj)
	if rec.Code != 201 || r["score"].(float64) != 100 || r["passed"] != true || r["lesson_status"] != "completed" {
		t.Fatalf("%d %v", rec.Code, r)
	}
	passedID := uint64(r["id"].(float64))
	_, lesson := get(t, c, "/api/v1/lessons/"+l.slug)
	if lesson["data"].(obj)["exercise"].(obj)["passed"] != true || lesson["data"].(obj)["progress"].(obj)["status"] != "completed" {
		t.Fatal("the lesson shows the passed exercise and the completion")
	}
	// Reading to the end now just adds study time.
	if rec := c.do("POST", "/api/v1/lessons/"+l.slug+"/complete", obj{"time_spent_seconds": 10}); rec.Code != 200 {
		t.Fatalf("%d", rec.Code)
	}
	_, ex := get(t, c, "/api/v1/lessons/"+l.slug+"/exercise")
	if ed := ex["data"].(obj); ed["best_score"].(float64) != 100 || ed["attempt_count"].(float64) != 2 || ed["passed"] != true {
		t.Fatalf("%v", ed)
	}

	want := []activity{
		{"lesson_started", "lesson", l.id, 0},
		{"exercise_submitted", "exercise_attempt", failedID, 90},
		{"lesson_completed", "lesson", l.id, 0},
		{"exercise_submitted", "exercise_attempt", passedID, 14400}, // capped at four hours
		{"study_session", "lesson", l.id, 10},
	}
	if a := activities(t, w, user); fmt.Sprint(a) != fmt.Sprint(want) {
		t.Fatalf("activities\n%+v\nwant\n%+v", a, want)
	}

	// Attempts are private.
	other, _ := signedIn(t, w)
	if code, _ := get(t, other, fmt.Sprintf("/api/v1/exercise-attempts/%d", passedID)); code != 404 {
		t.Fatalf("someone else's attempt: %d", code)
	}
	if code, mine := get(t, c, fmt.Sprintf("/api/v1/exercise-attempts/%d", failedID)); code != 200 || mine["data"].(obj)["passed"] != false {
		t.Fatalf("%d", code)
	}
}

// §6.4 step 3: the enrolment is stamped once, when every published lesson is completed.
func TestFinishingACourseStampsTheEnrolmentOnce(t *testing.T) {
	w := curriculumWorld(t)
	l := lessonWith(t, w, false)
	c, user := signedIn(t, w)
	if rec := c.do("POST", "/api/v1/courses/"+l.course+"/enroll", nil); rec.Code != 201 {
		t.Fatalf("%d", rec.Code)
	}
	// Every other published lesson of the course is already completed.
	mustExec(t, w, `INSERT INTO lesson_progress (user_id, lesson_id, status, started_at, completed_at, time_spent_seconds, created_at, updated_at)
		SELECT ?, l.id, 'completed', NOW(), NOW(), 0, NOW(), NOW() FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id
		WHERE ch.course_id = ? AND l.status = 'published' AND l.id <> ?`, user, l.courseID, l.id)
	stamped := func() bool {
		return w.count("SELECT COUNT(*) FROM enrollments WHERE user_id = ? AND course_id = ? AND completed_at IS NOT NULL", user, l.courseID) == 1
	}
	if stamped() {
		t.Fatal("not yet")
	}
	if rec := c.do("POST", "/api/v1/lessons/"+l.slug+"/complete", obj{"time_spent_seconds": 5}); rec.Code != 200 {
		t.Fatalf("%d", rec.Code)
	}
	if !stamped() {
		t.Fatal("the last lesson finishes the course")
	}
	mustExec(t, w, "UPDATE enrollments SET completed_at = '2020-01-01 00:00:00' WHERE user_id = ?", user)
	_ = c.do("POST", "/api/v1/lessons/"+l.slug+"/complete", obj{"time_spent_seconds": 5})
	if w.count("SELECT COUNT(*) FROM enrollments WHERE user_id = ? AND completed_at = '2020-01-01 00:00:00'", user) != 1 {
		t.Fatal("stamped once")
	}
	_, p := get(t, c, "/api/v1/courses/"+l.course+"/progress")
	if p["data"].(obj)["percent"].(float64) != 100 {
		t.Fatalf("%v", p["data"])
	}
}
