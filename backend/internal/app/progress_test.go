package app

import (
	"context"
	"fmt"
	"testing"
	"time"

	"cybercompass/internal/shared/events"
)

// The rules are ARCHITECTURE §6.5; every expectation is worked out here from the rows inserted,
// not copied from the code under test. Learners use the UTC timezone (none stored).

func insertActivity(t *testing.T, w *world, user uint64, typ, subject string, id uint64, seconds int, at time.Time) {
	t.Helper()
	mustExec(t, w, `INSERT INTO learning_activities (user_id, type, subject_type, subject_id, duration_seconds, occurred_at) VALUES (?, ?, ?, ?, ?, ?)`,
		user, typ, subject, id, seconds, at.UTC().Truncate(time.Second))
}

func mondayOf(now time.Time) time.Time {
	d := now.UTC().Truncate(24 * time.Hour)
	return d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
}

func TestProgressFiguresFollowTheActivityRows(t *testing.T) {
	w := curriculumWorld(t)
	c, user := signedIn(t, w)
	f := lessonWith(t, w, false)
	if rec := c.do("POST", "/api/v1/courses/"+f.course+"/enroll", nil); rec.Code != 201 {
		t.Fatalf("%d", rec.Code)
	}
	now := time.Now().UTC()
	// today 600 s, yesterday 95 s, three days ago 30 s: 725 s in all, a streak of 2 ending today.
	insertActivity(t, w, user, "lesson_completed", "lesson", f.id, 600, now)
	insertActivity(t, w, user, "study_session", "lesson", f.id, 95, now.AddDate(0, 0, -1))
	insertActivity(t, w, user, "study_session", "lesson", f.id, 30, now.AddDate(0, 0, -3))
	insertActivity(t, w, user, "lesson_started", "lesson", f.id, 0, now.Add(-time.Minute))

	code, body := get(t, c, "/api/v1/progress/summary")
	d, _ := body["data"].(obj)
	if code != 200 {
		t.Fatalf("%d %v", code, body)
	}
	if d["total_minutes"].(float64) != 12 || d["enrolled_courses"].(float64) != 1 || d["completed_courses"].(float64) != 0 || d["timezone"] != "UTC" || d["roadmap"] != nil {
		t.Fatalf("%v", d)
	}
	weekSeconds := 600
	monday := mondayOf(now)
	for _, r := range []struct {
		at time.Time
		s  int
	}{{now.AddDate(0, 0, -1), 95}, {now.AddDate(0, 0, -3), 30}} {
		if !r.at.Before(monday) {
			weekSeconds += r.s
		}
	}
	week := d["week"].(obj)
	if week["starts_on"] != monday.Format(time.DateOnly) || week["minutes"].(float64) != float64(weekSeconds/60) || week["goal_minutes"] != nil {
		t.Fatalf("%v (want %d minutes)", week, weekSeconds/60)
	}
	st := d["streak"].(obj)
	if st["current"].(float64) != 2 || st["longest"].(float64) != 2 || st["active_today"] != true || st["last_active_on"] != now.Format(time.DateOnly) {
		t.Fatalf("%v", st)
	}

	// The feed: newest first, lesson starts left out, the subject is the lesson.
	_, body = get(t, c, "/api/v1/progress/recent")
	feed := list(body["data"])
	if len(feed) != 3 || feed[0].(obj)["type"] != "lesson_completed" || feed[0].(obj)["minutes"].(float64) != 10 {
		t.Fatalf("%v", feed)
	}
	if sub := feed[0].(obj)["subject"].(obj); sub["kind"] != "lesson" || sub["slug"] != f.slug {
		t.Fatalf("%v", sub)
	}

	// Weekly figures: the weeks asked for, oldest first, the last one this week.
	_, body = get(t, c, "/api/v1/progress/activity?range=4w")
	weeks := list(body["data"].(obj)["weeks"])
	if len(weeks) != 4 || weeks[3].(obj)["starts_on"] != monday.Format(time.DateOnly) || weeks[0].(obj)["starts_on"] != monday.AddDate(0, 0, -21).Format(time.DateOnly) {
		t.Fatalf("%v", weeks)
	}
	if weeks[3].(obj)["lessons_completed"].(float64) != 1 {
		t.Fatalf("%v", weeks[3])
	}
	for _, bad := range []string{"3w", "53w", "abc", "12"} {
		if code, _ := get(t, c, "/api/v1/progress/activity?range="+bad); code != 422 {
			t.Errorf("range=%s: %d", bad, code)
		}
	}
	if code, body := get(t, c, "/api/v1/progress/activity"); code != 200 || len(list(body["data"].(obj)["weeks"])) != 12 {
		t.Fatalf("the default is 12 weeks: %d", code)
	}

	// What to study next, without a roadmap: the first lesson of the enrolled course; and the course list.
	_, body = get(t, c, "/api/v1/progress/next")
	next := body["data"].(obj)
	lessons := list(next["lessons"])
	if next["source"] != "courses" || len(lessons) != 1 || lessons[0].(obj)["course"] == nil {
		t.Fatalf("%v", next)
	}
	_, body = get(t, c, "/api/v1/progress/courses")
	courses := list(body["data"])
	if len(courses) != 1 || courses[0].(obj)["slug"] != f.course || courses[0].(obj)["percent"].(float64) != 0 || courses[0].(obj)["completed_at"] != nil {
		t.Fatalf("%v", courses)
	}

	// A learner with no activity: zeros, no streak date, nothing to study next.
	other, _ := signedIn(t, w)
	_, body = get(t, other, "/api/v1/progress/summary")
	d = body["data"].(obj)
	if d["total_minutes"].(float64) != 0 || d["streak"].(obj)["current"].(float64) != 0 || d["streak"].(obj)["last_active_on"] != nil {
		t.Fatalf("%v", d)
	}
	_, body = get(t, other, "/api/v1/progress/next")
	if body["data"].(obj)["source"] != nil || len(list(body["data"].(obj)["lessons"])) != 0 {
		t.Fatalf("%v", body)
	}
	if code, _ := get(t, newClient(t, w.h), "/api/v1/progress/summary"); code != 401 {
		t.Fatalf("%d", code)
	}
}

// Completing a lesson needs no enrolment (ARCHITECTURE §6.4), so the dashboard counts it all the same.
func TestTheDashboardCountsALessonCompletedWithoutAnEnrolment(t *testing.T) {
	w := curriculumWorld(t)
	c, _ := signedIn(t, w)
	f := lessonWith(t, w, false)
	if rec := c.do("POST", "/api/v1/lessons/"+f.slug+"/complete", obj{"time_spent_seconds": 60}); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	_, body := get(t, c, "/api/v1/progress/summary")
	d := body["data"].(obj)
	if d["enrolled_courses"].(float64) != 0 || d["completed_lessons"].(float64) != 1 {
		t.Fatalf("%v", d)
	}
	// A lesson that is no longer visible stops counting.
	mustExec(t, w, `UPDATE lessons SET status = 'draft' WHERE id = ?`, f.id)
	t.Cleanup(func() { _, _ = w.db.Exec(`UPDATE lessons SET status = 'published' WHERE id = ?`, f.id) })
	_, body = get(t, c, "/api/v1/progress/summary")
	if body["data"].(obj)["completed_lessons"].(float64) != 0 {
		t.Fatalf("%v", body)
	}
}

func TestTheFeedHoldsTheLatest15AndTheLearnersLocalDaysDecideTheStreak(t *testing.T) {
	w := curriculumWorld(t)
	c, user := signedIn(t, w)
	f := lessonWith(t, w, false)
	now := time.Now().UTC()
	for i := 0; i < 20; i++ {
		insertActivity(t, w, user, "study_session", "lesson", f.id, 60, now.Add(-time.Duration(i)*time.Minute))
	}
	_, body := get(t, c, "/api/v1/progress/recent")
	if len(list(body["data"])) != 15 {
		t.Fatalf("%d", len(list(body["data"])))
	}
	// 23:30 UTC yesterday is already today in Ho Chi Minh City (UTC+7): the same row, a different day.
	mustExec(t, w, `DELETE FROM learning_activities WHERE user_id = ?`, user)
	late := time.Date(now.Year(), now.Month(), now.Day(), 23, 30, 0, 0, time.UTC).AddDate(0, 0, -1)
	insertActivity(t, w, user, "study_session", "lesson", f.id, 60, late)
	mustExec(t, w, `UPDATE user_profiles SET timezone = 'Asia/Ho_Chi_Minh' WHERE user_id = ?`, user)
	_, body = get(t, c, "/api/v1/progress/summary")
	st := body["data"].(obj)["streak"].(obj)
	want := late.In(time.FixedZone("x", 7*3600)).Format(time.DateOnly)
	if st["last_active_on"] != want || body["data"].(obj)["timezone"] != "Asia/Ho_Chi_Minh" {
		t.Fatalf("%v, want %s", st, want)
	}
}

func notificationsOf(t *testing.T, w *world, user uint64) []map[string]string {
	t.Helper()
	rows, err := w.db.Query(`SELECT type, params, url FROM notifications WHERE user_id = ? ORDER BY created_at, id`, user)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []map[string]string
	for rows.Next() {
		var typ, params, url string
		if err := rows.Scan(&typ, &params, &url); err != nil {
			t.Fatal(err)
		}
		out = append(out, map[string]string{"type": typ, "params": params, "url": url})
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestEventsBecomeNotificationsAndMilestonesAreSentOnce(t *testing.T) {
	w := curriculumWorld(t)
	_, user := signedIn(t, w)
	f := lessonWith(t, w, false)
	ctx := context.Background()
	bus := w.svc.Events

	// A repeat completion tells nothing; the first one does.
	bus.Publish(ctx, events.LessonCompleted{UserID: user, LessonID: f.id, FirstTime: false, At: time.Now()})
	if n := notificationsOf(t, w, user); len(n) != 0 {
		t.Fatalf("%v", n)
	}
	bus.Publish(ctx, events.LessonCompleted{UserID: user, LessonID: f.id, FirstTime: true, Seconds: 60, At: time.Now()})
	got := notificationsOf(t, w, user)
	if len(got) != 1 || got[0]["type"] != "lesson_completed" || got[0]["url"] != "/dashboard" {
		t.Fatalf("%v", got)
	}

	// A finished enrolment makes a course milestone, once.
	mustExec(t, w, `INSERT INTO enrollments (user_id, course_id, enrolled_at, completed_at, created_at, updated_at) VALUES (?, ?, NOW(), NOW(), NOW(), NOW())`, user, f.courseID)
	bus.Publish(ctx, events.LessonCompleted{UserID: user, LessonID: f.id, FirstTime: true, At: time.Now()})
	bus.Publish(ctx, events.LessonCompleted{UserID: user, LessonID: f.id, FirstTime: false, At: time.Now()})
	if n := w.count(`SELECT COUNT(*) FROM notifications WHERE user_id = ? AND type = 'milestone' AND JSON_UNQUOTE(JSON_EXTRACT(params, '$.kind')) = 'course'`, user); n != 1 {
		t.Fatalf("course milestones: %d", n)
	}
	if n := w.count(`SELECT COUNT(*) FROM notification_sends WHERE user_id = ? AND `+"`key`"+` = ?`, user, fmt.Sprintf("course:%d", f.courseID)); n != 1 {
		t.Fatalf("the key is claimed: %d", n)
	}

	// Six earlier days of activity and a seventh today make a streak of 7, announced once.
	now := time.Now().UTC()
	for i := 1; i <= 6; i++ {
		insertActivity(t, w, user, "study_session", "lesson", f.id, 60, now.AddDate(0, 0, -i))
	}
	bus.Publish(ctx, events.LessonStarted{UserID: user, LessonID: f.id, At: now}) // progress records the activity, then looks for milestones
	bus.Publish(ctx, events.LessonStarted{UserID: user, LessonID: f.id, At: now})
	var params string
	if err := w.db.QueryRow(`SELECT params FROM notifications WHERE user_id = ? AND type = 'milestone' AND JSON_UNQUOTE(JSON_EXTRACT(params, '$.kind')) = 'streak'`, user).Scan(&params); err != nil {
		t.Fatalf("a 7-day streak: %v", err)
	}
	if n := w.count(`SELECT COUNT(*) FROM notifications WHERE user_id = ? AND JSON_UNQUOTE(JSON_EXTRACT(params, '$.kind')) = 'streak'`, user); n != 1 {
		t.Fatalf("streak milestones: %d", n)
	}

	// An assessment tells the score and the band.
	bus.Publish(ctx, events.AssessmentSubmitted{UserID: user, AttemptID: 77, Score: 62, Band: "developing", At: time.Now()})
	var url string
	if err := w.db.QueryRow(`SELECT url FROM notifications WHERE user_id = ? AND type = 'assessment_result'`, user).Scan(&url); err != nil || url != "/assessment/attempts/77/result" {
		t.Fatalf("%q %v", url, err)
	}
}

func TestNotificationRoutesAndPreferences(t *testing.T) {
	w := curriculumWorld(t)
	c, user := signedIn(t, w)
	other, otherID := signedIn(t, w)
	ctx := context.Background()
	notify := func(id uint64, name string) {
		if _, err := w.svc.Notifications.Notify(ctx, id, "reminder", map[string]any{"streak": 2, "name": name}, "/dashboard", ""); err != nil {
			t.Fatal(err)
		}
		time.Sleep(1100 * time.Millisecond) // created_at has second precision: keep the order unambiguous
	}
	notify(user, "first")
	notify(user, "second")
	notify(otherID, "theirs")

	_, body := get(t, c, "/api/v1/notifications/unread-count")
	if body["data"].(obj)["count"].(float64) != 2 {
		t.Fatalf("%v", body)
	}
	_, body = get(t, c, "/api/v1/notifications?per_page=1")
	items := list(body["data"])
	meta := body["meta"].(obj)
	if len(items) != 1 || items[0].(obj)["params"].(obj)["name"] != "second" || meta["total"].(float64) != 2 || meta["last_page"].(float64) != 2 || meta["page"].(float64) != 1 {
		t.Fatalf("newest first: %v", body)
	}
	id := items[0].(obj)["id"].(string)

	// Read one; the unread filter and count follow; another learner cannot touch it.
	if rec := other.do("POST", "/api/v1/notifications/"+id+"/read", nil); rec.Code != 404 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := other.do("DELETE", "/api/v1/notifications/"+id, nil); rec.Code != 404 {
		t.Fatalf("%d", rec.Code)
	}
	rec := c.do("POST", "/api/v1/notifications/"+id+"/read", nil)
	if rec.Code != 200 || decode[obj](t, rec)["data"].(obj)["read_at"] == nil {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	_, body = get(t, c, "/api/v1/notifications?filter[unread]=1")
	if len(list(body["data"])) != 1 || list(body["data"])[0].(obj)["params"].(obj)["name"] != "first" {
		t.Fatalf("%v", body)
	}
	rec = c.do("POST", "/api/v1/notifications/read-all", nil)
	if decode[obj](t, rec)["data"].(obj)["count"].(float64) != 1 {
		t.Fatalf("%s", rec.Body.String())
	}
	_, body = get(t, c, "/api/v1/notifications/unread-count")
	if body["data"].(obj)["count"].(float64) != 0 {
		t.Fatalf("%v", body)
	}
	if rec := c.do("DELETE", "/api/v1/notifications/"+id, nil); rec.Code != 204 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := c.do("DELETE", "/api/v1/notifications/"+id, nil); rec.Code != 404 {
		t.Fatalf("%d", rec.Code)
	}
	if code, _ := get(t, other, "/api/v1/notifications/unread-count"); code != 200 {
		t.Fatal(code)
	}

	// Preferences: defaults are in the app on and email off; only changed types are stored.
	_, body = get(t, c, "/api/v1/me/notification-preferences")
	prefs := list(body["data"])
	if len(prefs) != 5 || prefs[0].(obj)["type"] != "recommendation" || prefs[3].(obj)["in_app"] != true || prefs[3].(obj)["email"] != false {
		t.Fatalf("%v", prefs)
	}
	rec = c.do("PUT", "/api/v1/me/notification-preferences", obj{"preferences": []obj{{"type": "reminder", "in_app": false, "email": true}}})
	if rec.Code != 200 || w.count(`SELECT COUNT(*) FROM notification_preferences WHERE user_id = ?`, user) != 1 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if rec := c.do("PUT", "/api/v1/me/notification-preferences", obj{"preferences": []obj{{"type": "nope", "in_app": true, "email": true}}}); rec.Code != 422 {
		t.Fatalf("%d", rec.Code)
	}

	// Reminder is now email only: no row in the app, one queued mail in the account's language and no text stored.
	before := w.count(`SELECT COUNT(*) FROM notifications WHERE user_id = ?`, user)
	if sent, err := w.svc.Notifications.Notify(ctx, user, "reminder", map[string]any{"streak": 4}, "/dashboard", ""); err != nil || !sent {
		t.Fatalf("%v %v", sent, err)
	}
	if w.count(`SELECT COUNT(*) FROM notifications WHERE user_id = ?`, user) != before {
		t.Fatal("an email-only type adds no in-app row")
	}
	if n := w.count(`SELECT COUNT(*) FROM jobs WHERE kind = 'mail.send' AND JSON_UNQUOTE(JSON_EXTRACT(payload, '$.template')) = 'notification.reminder' AND JSON_EXTRACT(payload, '$.data.streak') = '4'`); n != 1 {
		t.Fatalf("queued mails: %d", n)
	}

	// Both channels off: nothing is sent and a one-off key is not used up.
	c.do("PUT", "/api/v1/me/notification-preferences", obj{"preferences": []obj{{"type": "reminder", "in_app": false, "email": false}}})
	if sent, _ := w.svc.Notifications.Notify(ctx, user, "reminder", nil, "/dashboard", "reminder:test"); sent {
		t.Fatal("both channels are off")
	}
	c.do("PUT", "/api/v1/me/notification-preferences", obj{"preferences": []obj{{"type": "reminder", "in_app": true, "email": false}}})
	if sent, _ := w.svc.Notifications.Notify(ctx, user, "reminder", nil, "/dashboard", "reminder:test"); !sent {
		t.Fatal("the key was not spent while the channels were off")
	}
	if sent, _ := w.svc.Notifications.Notify(ctx, user, "reminder", nil, "/dashboard", "reminder:test"); sent {
		t.Fatal("a key sends once")
	}

	// A suspended account gets nothing.
	mustExec(t, w, `UPDATE users SET suspended_at = NOW() WHERE id = ?`, otherID)
	if sent, _ := w.svc.Notifications.Notify(ctx, otherID, "reminder", nil, "/dashboard", ""); sent {
		t.Fatal("suspended")
	}
}

func TestANewLessonIsRecommendedOnceToTheLearnersWhoNeedIt(t *testing.T) {
	w := curriculumWorld(t)
	_, enrolled := signedIn(t, w)
	_, done := signedIn(t, w)
	_, stranger := signedIn(t, w)
	f := lessonWith(t, w, false)
	for _, u := range []uint64{enrolled, done} {
		mustExec(t, w, `INSERT INTO enrollments (user_id, course_id, enrolled_at, created_at, updated_at) VALUES (?, ?, NOW(), NOW(), NOW())`, u, f.courseID)
	}
	mustExec(t, w, `INSERT INTO lesson_progress (user_id, lesson_id, status, started_at, completed_at, created_at, updated_at) VALUES (?, ?, 'completed', NOW(), NOW(), NOW(), NOW())`, done, f.id)

	ctx := context.Background()
	w.svc.Events.Publish(ctx, events.LessonPublished{LessonID: f.id})
	if n := w.count(`SELECT COUNT(*) FROM jobs WHERE kind = 'notifications.recommend' AND JSON_EXTRACT(payload, '$.lesson_id') = ?`, f.id); n != 1 {
		t.Fatalf("the fan-out is queued: %d", n)
	}
	payload := []byte(fmt.Sprintf(`{"lesson_id":%d}`, f.id))
	for i := 0; i < 2; i++ { // a second run adds nothing
		if err := w.svc.Notifications.Recommend(ctx, payload); err != nil {
			t.Fatal(err)
		}
	}
	got := notificationsOf(t, w, enrolled)
	if len(got) != 1 || got[0]["type"] != "recommendation" || got[0]["url"] != "/learn/"+f.slug {
		t.Fatalf("%v", got)
	}
	if len(notificationsOf(t, w, done)) != 0 || len(notificationsOf(t, w, stranger)) != 0 {
		t.Fatal("a learner who completed it or is not enrolled is not told")
	}
	// A lesson that is no longer visible is skipped without an error.
	if err := w.svc.Notifications.Recommend(ctx, []byte(`{"lesson_id":999999999}`)); err != nil {
		t.Fatal(err)
	}
}
