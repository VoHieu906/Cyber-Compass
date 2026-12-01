package progress

import (
	"testing"
	"time"
)

func TestTheLearnersClock(t *testing.T) {
	// 2026-11-30 18:30 UTC is already Tuesday 1 December in Ho Chi Minh City (UTC+7).
	at := time.Date(2026, 11, 30, 18, 30, 0, 0, time.UTC)
	for zone, want := range map[string]string{
		"": "2026-11-30", "UTC": "2026-11-30", "Not/AZone": "2026-11-30", "Local": "2026-11-30",
		"Asia/Ho_Chi_Minh": "2026-12-01", "Asia/Saigon": "2026-12-01", "America/New_York": "2026-11-30",
		"Pacific/Kiritimati": "2026-12-01",
	} {
		if got := LocalDate(at, zone); got != want {
			t.Errorf("%q: %s, want %s", zone, got, want)
		}
	}
	// Weeks start on Monday: Sunday 2026-11-29 belongs to the week of Monday 2026-11-23.
	if got := WeekStart(time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC), "UTC"); got != "2026-11-23" {
		t.Errorf("Sunday: %s", got)
	}
	if got := WeekStart(time.Date(2026, 11, 30, 18, 30, 0, 0, time.UTC), "Asia/Ho_Chi_Minh"); got != "2026-11-30" {
		t.Errorf("a Tuesday in Vietnam is in the week of Monday 30 November: %s", got)
	}
}
