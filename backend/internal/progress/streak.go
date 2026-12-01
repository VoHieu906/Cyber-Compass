package progress

import (
	"sort"
	"time"
)

// Streak is the learner's run of active days (ARCHITECTURE §6.5).
type Streak struct {
	Current, Longest int
	ActiveToday      bool
	LastActiveOn     string // YYYY-MM-DD, empty before the first activity
}

// StreakOf is the pure rule on local dates (YYYY-MM-DD, any order, duplicates allowed): longest is
// the longest run of consecutive days; current is the run ending today, or, with nothing yet
// today, the run ending yesterday.
func StreakOf(days []string, today string) Streak {
	set := map[string]bool{}
	for _, d := range days {
		set[d] = true
	}
	sorted := make([]string, 0, len(set))
	for d := range set {
		sorted = append(sorted, d)
	}
	sort.Strings(sorted)
	out := Streak{ActiveToday: set[today]}
	run, prev := 0, ""
	for _, d := range sorted {
		if prev != "" && shift(prev, 1) == d {
			run++
		} else {
			run = 1
		}
		out.Longest = max(out.Longest, run)
		prev = d
	}
	if len(sorted) > 0 {
		out.LastActiveOn = sorted[len(sorted)-1]
	}
	day := today
	if !out.ActiveToday {
		day = shift(today, -1)
	}
	for set[day] {
		out.Current++
		day = shift(day, -1)
	}
	return out
}

func shift(day string, n int) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, n).Format(time.DateOnly)
}
