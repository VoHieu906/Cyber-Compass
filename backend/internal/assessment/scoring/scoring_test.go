package scoring

import (
	"slices"
	"testing"
)

// Cases follow ARCHITECTURE §6.1 (and its worked example: 5 of 9 is 56, 44 of 72 is 61).
func TestScoreIsEarnedOverPossibleRoundedHalfUp(t *testing.T) {
	for _, c := range []struct{ earned, possible, want int }{
		{5, 9, 56}, {44, 72, 61}, {0, 9, 0}, {9, 9, 100}, {1, 8, 13}, {3, 8, 38}, {1, 3, 33}, {2, 3, 67}, {0, 0, 0}, {1, 200, 1}, {1, 400, 0},
	} {
		if got := (Tally{Earned: c.earned, Possible: c.possible}).Score(); got != c.want {
			t.Errorf("%d of %d = %d, want %d", c.earned, c.possible, got, c.want)
		}
	}
}

func TestBandsFromTheEdges(t *testing.T) {
	for score, want := range map[int]string{0: "gap", 39: "gap", 40: "developing", 74: "developing", 75: "strength", 100: "strength"} {
		if got := Band(score); got != want {
			t.Errorf("Band(%d) = %s, want %s", score, got, want)
		}
	}
}

func TestTheOverallTallyIsTheSumNotAnAverage(t *testing.T) {
	// Two domains: 1 of 1 (100%) and 0 of 9 (0%): the average is 50, the weighted overall is 10.
	sum := (Tally{Earned: 1, Possible: 1, Correct: 1, Answered: 1, Total: 1}).Add(Tally{Possible: 9, Total: 5})
	if sum.Score() != 10 || sum.Total != 6 || sum.Answered != 1 {
		t.Fatalf("%+v %d", sum, sum.Score())
	}
}

func TestNextSteps(t *testing.T) {
	all := func(string) bool { return true }
	domains := []Candidate{
		{Slug: "net", Band: "developing", Score: 60, Order: 1},
		{Slug: "linux", Band: "gap", Score: 30, Order: 2},
		{Slug: "crypto", Band: "gap", Score: 10, Order: 3},
		{Slug: "web", Band: "gap", Score: 10, Order: 4, Interest: true},
		{Slug: "os", Band: "strength", Score: 90, Order: 5},
		{Slug: "py", Band: "developing", Score: 45, Order: 6, Interest: true},
	}
	slugs := func(c []Candidate) []string {
		var out []string
		for _, d := range c {
			out = append(out, d.Slug)
		}
		return out
	}
	// Gaps before developing; interests first inside a band, then the lowest score; at most three.
	if got := slugs(NextSteps(domains, all)); !slices.Equal(got, []string{"web", "crypto", "linux"}) {
		t.Fatalf("%v", got)
	}
	// A domain without a course is skipped and the next weakest takes its place.
	noWeb := func(s string) bool { return s != "web" }
	if got := slugs(NextSteps(domains, noWeb)); !slices.Equal(got, []string{"crypto", "linux", "py"}) {
		t.Fatalf("%v", got)
	}
	// Ties on score fall back to curriculum order; strengths never appear.
	tie := []Candidate{{Slug: "b", Band: "gap", Score: 5, Order: 2}, {Slug: "a", Band: "gap", Score: 5, Order: 1}, {Slug: "s", Band: "strength", Score: 99}}
	if got := slugs(NextSteps(tie, all)); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("%v", got)
	}
}
