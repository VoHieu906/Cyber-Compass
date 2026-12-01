// Package scoring is the published assessment formula (ARCHITECTURE §6.1), pure: no database, no
// clock. The assessment module feeds it counts; the result, the history and the roadmap read the
// same numbers.
package scoring

// Band edges (§6.1): gap below DevelopingFrom, developing up to StrengthFrom - 1, strength from
// StrengthFrom up.
const (
	DevelopingFrom = 40
	StrengthFrom   = 75
)

// Weights are the points a question is worth, by difficulty.
var Weights = map[int]int{1: 1, 2: 2, 3: 3}

// Band names the band a whole-percent score falls in.
func Band(score int) string {
	switch {
	case score >= StrengthFrom:
		return "strength"
	case score >= DevelopingFrom:
		return "developing"
	}
	return "gap"
}

// Tally is what is counted for the whole attempt or one domain.
type Tally struct{ Earned, Possible, Correct, Answered, Total int }

// Score is the tally as a whole percent rounded half up, and its band. Without any question the
// score is 0.
func (t Tally) Score() int {
	if t.Possible <= 0 {
		return 0
	}
	return (t.Earned*200 + t.Possible) / (2 * t.Possible)
}

// Add sums two tallies (the overall tally is the sum of the domains').
func (t Tally) Add(o Tally) Tally {
	return Tally{t.Earned + o.Earned, t.Possible + o.Possible, t.Correct + o.Correct, t.Answered + o.Answered, t.Total + o.Total}
}

// Candidate is a weak domain that could get a "study this" step.
type Candidate struct {
	Slug     string
	Band     string
	Score    int
	Interest bool
	Order    int // curriculum position
}

// MaxCourseSteps is how many "study this domain" steps a result recommends.
const MaxCourseSteps = 3

// NextSteps orders the weak domains for the result's next steps: gap before developing; inside a
// band the learner's areas of interest first, then the lowest score, then curriculum order. It
// returns at most MaxCourseSteps of those that hasCourse accepts. Strength domains get none.
func NextSteps(domains []Candidate, hasCourse func(slug string) bool) []Candidate {
	weak := make([]Candidate, 0, len(domains))
	for _, d := range domains {
		if d.Band != "strength" {
			weak = append(weak, d)
		}
	}
	less := func(a, b Candidate) bool {
		if (a.Band == "gap") != (b.Band == "gap") {
			return a.Band == "gap"
		}
		if a.Interest != b.Interest {
			return a.Interest
		}
		if a.Score != b.Score {
			return a.Score < b.Score
		}
		return a.Order < b.Order
	}
	for i := 1; i < len(weak); i++ { // insertion sort: a handful of domains
		for j := i; j > 0 && less(weak[j], weak[j-1]); j-- {
			weak[j], weak[j-1] = weak[j-1], weak[j]
		}
	}
	var out []Candidate
	for _, d := range weak {
		if hasCourse(d.Slug) && len(out) < MaxCourseSteps {
			out = append(out, d)
		}
	}
	return out
}
