package progress

import "testing"

// The rule is ARCHITECTURE §6.5 ("Streaks").
func TestStreaks(t *testing.T) {
	for _, c := range []struct {
		name        string
		days        []string
		today       string
		cur, longst int
		active      bool
		last        string
	}{
		{"no activity", nil, "2026-12-01", 0, 0, false, ""},
		{"only today", []string{"2026-12-01"}, "2026-12-01", 1, 1, true, "2026-12-01"},
		{"a run ending today", []string{"2026-11-29", "2026-11-30", "2026-12-01"}, "2026-12-01", 3, 3, true, "2026-12-01"},
		{"today does not break it until it ends", []string{"2026-11-29", "2026-11-30"}, "2026-12-01", 2, 2, false, "2026-11-30"},
		{"a missed day ends it", []string{"2026-11-28", "2026-11-29"}, "2026-12-01", 0, 2, false, "2026-11-29"},
		{"longest is kept past a break", []string{"2026-11-01", "2026-11-02", "2026-11-03", "2026-11-10", "2026-12-01"}, "2026-12-01", 1, 3, true, "2026-12-01"},
		{"duplicates and any order", []string{"2026-12-01", "2026-11-30", "2026-12-01", "2026-11-30"}, "2026-12-01", 2, 2, true, "2026-12-01"},
		{"across a month and a year", []string{"2026-12-30", "2026-12-31", "2027-01-01"}, "2027-01-01", 3, 3, true, "2027-01-01"},
		{"a leap day", []string{"2028-02-28", "2028-02-29", "2028-03-01"}, "2028-03-01", 3, 3, true, "2028-03-01"},
	} {
		got := StreakOf(c.days, c.today)
		if got.Current != c.cur || got.Longest != c.longst || got.ActiveToday != c.active || got.LastActiveOn != c.last {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}
