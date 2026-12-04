package app

import (
	"testing"
	"time"

	"cybercompass/testkit"
)

// docs/PERFORMANCE.md §1: a hot endpoint runs a fixed number of queries however much the learner
// has done. The second (warm) request of each is counted against its budget, then the learner
// completes more lessons and the counts must not move: relations are loaded in batches, never per row.
var queryBudgets = []struct {
	path   string
	budget int
}{
	{"/api/v1/me", 8},
	{"/api/v1/progress/summary", 24},
	{"/api/v1/progress/activity?range=12w", 7},
	{"/api/v1/progress/next", 16},
	{"/api/v1/progress/recent", 6},
	{"/api/v1/assessment-attempts", 7},
	{"/api/v1/progress/courses", 5},
	{"/api/v1/notifications/unread-count", 5},
	{"/api/v1/notifications", 6},
	{"/api/v1/learning-path", 16},
	{"/api/v1/knowledge-map", 14},
	{"/api/v1/lessons/osi-model", 13},
	{"/api/v1/lessons/osi-model/exercise", 8},
	{"/api/v1/courses", 6},
	{"/api/v1/courses/networking-fundamentals", 13},
	{"/api/v1/careers", 6},
	{"/api/v1/careers/soc-analyst", 10},
	{"/api/v1/search?q=net", 8},
	{"/api/v1/labs", 7},
	{"/api/v1/domains", 5},
	{"/api/v1/posts", 7},
}

func TestHotEndpointsStayWithinTheirQueryBudgets(t *testing.T) {
	curriculumWorld(t) // imports the content once into the shared database
	pool, counter := testkit.NewCountingExtraDB(t, "curriculum")
	w := newWorldOn(t, map[string]string{"UPLOADS_ROOT": t.TempDir()}, pool)
	c, user := signedIn(t, w)
	setGoal(t, c, obj{"career": "soc-analyst", "weekly_minutes": 120})
	submitAll(t, w, c, map[string]bool{"networking": true})
	if rec := c.do("POST", "/api/v1/learning-path/generate", nil); rec.Code >= 300 {
		t.Fatalf("generate: %d %s", rec.Code, rec.Body.String())
	}
	measure := func() map[string]int {
		c.ip = newClient(t, w.h).ip // a fresh address: the per-address limits are not what is measured
		out := map[string]int{}
		for _, e := range queryBudgets {
			// One request each: the per-user limit of 120 a minute is part of the contract, not something to spend.
			// Nothing here is cached between requests, so the first is as warm as any.
			for range 1 {
				counter.Reset()
				rec := c.do("GET", e.path, nil)
				if rec.Code != 200 {
					t.Fatalf("%s: %d %s", e.path, rec.Code, rec.Body.String())
				}
				out[e.path] = counter.Count()
			}
		}
		return out
	}
	before := measure()
	for _, e := range queryBudgets {
		t.Logf("%-45s %d queries (budget %d)", e.path, before[e.path], e.budget)
		if before[e.path] > e.budget {
			t.Errorf("%s runs %d queries, over its budget of %d", e.path, before[e.path], e.budget)
		}
	}
	// The learner does more, twice. A query that only runs once there is something to show may appear
	// with the first lessons; after that the counts must not move (relations are batched, never per row).
	finish := func(from, to int) {
		for _, id := range lessonIDs(t, w, to)[from:] { // the rows the exercise's listener would write
			mustExec(t, w, `INSERT INTO lesson_progress (user_id, lesson_id, status, started_at, completed_at, time_spent_seconds, created_at, updated_at)
				VALUES (?, ?, 'completed', NOW(), NOW(), 120, NOW(), NOW())`, user, id)
			insertActivity(t, w, user, "lesson_completed", "lesson", id, 120, time.Now())
		}
	}
	finish(0, 3)
	few := measure()
	finish(3, 9)
	many := measure()
	for _, e := range queryBudgets {
		if many[e.path] != few[e.path] {
			t.Errorf("%s: %d queries with 3 lessons done, %d with 9 (a query per row?)", e.path, few[e.path], many[e.path])
		}
		if many[e.path] > e.budget {
			t.Errorf("%s runs %d queries after more lessons, over its budget of %d", e.path, many[e.path], e.budget)
		}
	}
}

func lessonIDs(t *testing.T, w *world, n int) []uint64 {
	t.Helper()
	rows, err := w.db.Query(`SELECT l.id FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id JOIN courses c ON c.id = ch.course_id
		WHERE l.status = 'published' AND c.slug = 'networking-fundamentals' ORDER BY ch.position, l.position LIMIT ?`, n)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []uint64
	for rows.Next() {
		var s uint64
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}
