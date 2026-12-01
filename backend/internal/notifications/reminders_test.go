package notifications

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"cybercompass/testkit"
)

type streak int

func (s streak) CurrentStreak(context.Context, uint64) (int, error) { return int(s), nil }

func learner(t *testing.T, db *sql.DB, email, zone string, goal, suspended bool) uint64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO users (name, email, password, role, suspended_at, created_at, updated_at) VALUES ('L', ?, 'x', 'learner', ?, NOW(), NOW())`, email, map[bool]any{true: time.Now(), false: nil}[suspended])
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	if _, err := db.Exec(`INSERT INTO user_profiles (user_id, timezone, created_at, updated_at) VALUES (?, ?, NOW(), NOW())`, id, zone); err != nil {
		t.Fatal(err)
	}
	if goal {
		if _, err := db.Exec(`INSERT INTO learning_goals (user_id, created_at, updated_at) VALUES (?, NOW(), NOW())`, id); err != nil {
			t.Fatal(err)
		}
	}
	return uint64(id) //nolint:gosec // an auto-increment id
}

// ARCHITECTURE §6.5: at 18:00 local time, learners with a goal and no activity yet that local day
// get one reminder per local day.
func TestRemindersGoToTheRightLearnersAtTheirOwnSixPM(t *testing.T) {
	db := testkit.NewDB(t)
	s := New(db, "https://app.example.test", streak(3))
	// 11:15 UTC is 18:15 in Ho Chi Minh City (UTC+7) and 06:15 in New York.
	s.now = func() time.Time { return time.Date(2026, 12, 1, 11, 15, 0, 0, time.UTC) }
	tag := fmt.Sprint(time.Now().UnixNano())
	vn := learner(t, db, "vn"+tag+"@example.test", "Asia/Ho_Chi_Minh", true, false)
	vnBusy := learner(t, db, "busy"+tag+"@example.test", "Asia/Ho_Chi_Minh", true, false)
	ny := learner(t, db, "ny"+tag+"@example.test", "America/New_York", true, false)
	noGoal := learner(t, db, "nogoal"+tag+"@example.test", "Asia/Ho_Chi_Minh", false, false)
	gone := learner(t, db, "gone"+tag+"@example.test", "Asia/Ho_Chi_Minh", true, true)
	// Activity at 00:30 Ho Chi Minh time on 1 December (17:30 UTC on 30 November) is activity today.
	if _, err := db.Exec(`INSERT INTO learning_activities (user_id, type, subject_type, subject_id, duration_seconds, occurred_at) VALUES (?, 'study_session', 'lesson', 1, 60, '2026-11-30 17:30:00')`, vnBusy); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	sent, err := s.SendReminders(ctx)
	if err != nil || sent != 1 {
		t.Fatalf("sent %d, %v", sent, err)
	}
	var n int
	for id, want := range map[uint64]int{vn: 1, vnBusy: 0, ny: 0, noGoal: 0, gone: 0} {
		if err := db.QueryRow(`SELECT COUNT(*) FROM notifications WHERE user_id = ? AND type = 'reminder'`, id).Scan(&n); err != nil || n != want {
			t.Errorf("user %d: %d reminders, want %d (%v)", id, n, want, err)
		}
	}
	var params string
	if err := db.QueryRow(`SELECT params FROM notifications WHERE user_id = ?`, vn).Scan(&params); err != nil || params != `{"streak": 3}` {
		t.Fatalf("%q %v", params, err)
	}
	// The hour comes round again with no new activity: still one reminder that local day.
	s.now = func() time.Time { return time.Date(2026, 12, 1, 11, 45, 0, 0, time.UTC) }
	if sent, err := s.SendReminders(ctx); err != nil || sent != 0 {
		t.Fatalf("second run sent %d, %v", sent, err)
	}
	// The next local day is a new key.
	s.now = func() time.Time { return time.Date(2026, 12, 2, 11, 15, 0, 0, time.UTC) }
	if sent, err := s.SendReminders(ctx); err != nil || sent != 2 { // the busy learner has had no activity on the new day either
		t.Fatalf("next day sent %d, %v", sent, err)
	}
}
