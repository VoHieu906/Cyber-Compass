package roadmap

// Topic status (ARCHITECTURE §6.3), computed on read and never stored.

// Lesson is a lesson of a topic with the learner's state in it.
type Lesson struct {
	ID               uint64
	Slug, Title      string
	Summary          string
	EstimatedMinutes int
	Required         bool
	Status           string // not_started, started or completed
	HasExercise      bool
	ExercisePassed   bool
}

// Progress is a topic's completion, independent of other topics.
type Progress struct {
	Lessons   []Lesson
	Required  []Lesson
	Completed bool
	Started   bool
	Percent   int
}

// percent is done of n as a whole percent, rounded half up.
func percent(done, n int) int {
	if n == 0 {
		return 0
	}
	return (done*200 + n) / (2 * n)
}

// TopicProgress is the completion of a topic's lessons: the required lessons count (all of them
// when none is marked required). A topic with no lessons left has nothing to do, so it is
// completed at 100% and never blocks the next one.
func TopicProgress(lessons []Lesson) Progress {
	required := make([]Lesson, 0, len(lessons))
	for _, l := range lessons {
		if l.Required {
			required = append(required, l)
		}
	}
	if len(required) == 0 {
		required = lessons
	}
	done := 0
	for _, l := range required {
		if l.Status == "completed" {
			done++
		}
	}
	started := false
	for _, l := range lessons {
		started = started || l.Status != "not_started"
	}
	p := Progress{Lessons: lessons, Required: required, Completed: done == len(required), Started: started, Percent: 100}
	if len(required) > 0 {
		p.Percent = percent(done, len(required))
	}
	return p
}

// Status is completed, in_progress, available or locked; prerequisitesMet is the caller's rule
// (on the roadmap a prerequisite in the path must be completed or marked for review; on the
// knowledge map every prerequisite on the map must be completed).
func Status(p Progress, prerequisitesMet bool) string {
	switch {
	case p.Completed:
		return "completed"
	case p.Started:
		return "in_progress"
	case prerequisitesMet:
		return "available"
	}
	return "locked"
}
