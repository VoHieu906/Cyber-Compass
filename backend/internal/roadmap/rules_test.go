package roadmap

import (
	"fmt"
	"slices"
	"testing"
)

// The cases follow ARCHITECTURE §6.2 (generation) and §6.3 (status).

func topic(id uint64, domain uint64, level int, visible int, pre ...uint64) Topic {
	slug := fmt.Sprintf("d%d", domain)
	return Topic{ID: id, Slug: fmt.Sprintf("t%d", id), Title: fmt.Sprintf("Topic %d", id), Level: level, DomainID: domain, DomainSlug: slug, DomainName: "Domain " + slug, Visible: visible, Prerequisites: pre}
}

// shape is a node as "topic/stage.position recommendation reason".
func shape(nodes []Node) []string {
	var out []string
	for _, n := range nodes {
		out = append(out, fmt.Sprintf("%d/%d.%d %s %s", n.TopicID, n.Stage, n.Position, n.Recommendation, n.ReasonKey))
	}
	return out
}

func entries(stageTopics ...[2]uint64) []Entry {
	var out []Entry
	for _, st := range stageTopics {
		out = append(out, Entry{TopicID: st[1], Stage: int(st[0])})
	}
	return out
}

func TestWithoutAnAssessmentEveryTopicIsRequired(t *testing.T) {
	topics := []Topic{topic(1, 1, 1, 2), topic(2, 1, 2, 1), topic(3, 2, 1, 1)}
	got := shape(Plan("SOC Analyst", entries([2]uint64{1, 1}, [2]uint64{1, 2}, [2]uint64{2, 3}), topics, nil))
	want := []string{"1/1.1 required career", "2/1.2 required career", "3/2.1 required career"}
	if !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
}

func TestStrengthMarksLowLevelTopicsForReviewOnly(t *testing.T) {
	topics := []Topic{topic(1, 1, 1, 1), topic(2, 1, 2, 1), topic(3, 1, 3, 1)}
	scores := map[string]int{"d1": 75}
	got := shape(Plan("c", entries([2]uint64{1, 1}, [2]uint64{1, 2}, [2]uint64{1, 3}), topics, scores))
	want := []string{"1/1.1 review strength", "2/1.2 review strength", "3/1.3 required career"} // level 3 stays required
	if !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
	// 74 is only developing: everything is required for the career.
	got = shape(Plan("c", entries([2]uint64{1, 1}), topics, map[string]int{"d1": 74}))
	if !slices.Equal(got, []string{"1/1.1 required career"}) {
		t.Fatalf("%v", got)
	}
}

func TestAGapInsertsTheDomainsFoundationsBeforeTheTopicThatNeededThem(t *testing.T) {
	// Domain 1 has topics at levels 1 (ids 1 and 2, 2 needs 1... ) and 3 (id 4); the gap topic is 4.
	topics := []Topic{topic(1, 1, 1, 1), topic(2, 1, 1, 1, 1), topic(3, 2, 1, 1), topic(4, 1, 3, 1)}
	scores := map[string]int{"d1": 39}
	got := shape(Plan("c", entries([2]uint64{2, 4}), topics, scores))
	want := []string{"1/2.1 required foundation", "2/2.2 required foundation", "4/2.3 required gap"}
	if !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
	// 40 is developing: no foundations.
	got = shape(Plan("c", entries([2]uint64{2, 4}), topics, map[string]int{"d1": 40}))
	if !slices.Equal(got, []string{"4/2.1 required career"}) {
		t.Fatalf("%v", got)
	}
}

func TestAGapInAFoundationTopicInsertsNothing(t *testing.T) {
	topics := []Topic{topic(1, 1, 1, 1), topic(2, 1, 2, 1)}
	got := shape(Plan("c", entries([2]uint64{1, 1}), topics, map[string]int{"d1": 10}))
	if !slices.Equal(got, []string{"1/1.1 required gap"}) {
		t.Fatalf("%v", got)
	}
}

func TestFoundationsBringTheirMissingPrerequisitesFirstAndNothingIsPlacedTwice(t *testing.T) {
	// Foundation 2 (domain 1, level 1) needs topic 9 of another domain; topic 5 (level 2) is a gap too.
	topics := []Topic{topic(2, 1, 1, 1, 9), topic(5, 1, 2, 1), topic(9, 2, 1, 1), topic(7, 1, 3, 1)}
	scores := map[string]int{"d1": 5}
	got := shape(Plan("c", entries([2]uint64{1, 5}, [2]uint64{1, 7}), topics, scores))
	want := []string{"9/1.1 required foundation", "2/1.2 required foundation", "5/1.3 required gap", "7/1.4 required gap"}
	if !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
	// A topic already placed by the template is not inserted again as a foundation.
	got = shape(Plan("c", entries([2]uint64{1, 2}, [2]uint64{1, 5}), topics, scores))
	want = []string{"2/1.1 required gap", "5/1.2 required gap"}
	if !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
}

func TestTopicsWithoutVisibleLessonsAreLeftOutAndDoNotCountAsFoundations(t *testing.T) {
	// Topic 1 is the domain's lowest level but has no lesson a learner can see; the lowest visible level is 2.
	topics := []Topic{topic(1, 1, 1, 0), topic(2, 1, 2, 1), topic(3, 1, 3, 1)}
	got := shape(Plan("c", entries([2]uint64{1, 1}, [2]uint64{1, 3}), topics, map[string]int{"d1": 0}))
	// 1 is left out; 3 is a gap above the lowest visible level (2), so 2 is inserted as its foundation.
	want := []string{"2/1.1 required foundation", "3/1.2 required gap"}
	if !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
}

func TestStagesAscendAndPositionsCountPerStage(t *testing.T) {
	topics := []Topic{topic(1, 1, 1, 1), topic(2, 1, 1, 1), topic(3, 1, 1, 1)}
	got := shape(Plan("c", entries([2]uint64{3, 1}, [2]uint64{1, 2}, [2]uint64{3, 3}), topics, nil))
	want := []string{"2/1.1 required career", "1/3.1 required career", "3/3.2 required career"}
	if !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
}

func TestReasonParams(t *testing.T) {
	topics := []Topic{topic(1, 1, 1, 1), topic(2, 1, 2, 1)}
	nodes := Plan("SOC Analyst", entries([2]uint64{1, 2}), topics, map[string]int{"d1": 31})
	if nodes[0].ReasonKey != "foundation" || nodes[0].ReasonParams["topic"] != "Topic 2" || nodes[0].ReasonParams["domain"] != "Domain d1" {
		t.Fatalf("%+v", nodes[0])
	}
	if nodes[1].ReasonKey != "gap" || nodes[1].ReasonParams["score"] != 31 {
		t.Fatalf("%+v", nodes[1])
	}
	career := Plan("SOC Analyst", entries([2]uint64{1, 1}), topics, nil)
	if career[0].ReasonParams["career"] != "SOC Analyst" {
		t.Fatalf("%+v", career[0])
	}
}

func lessons(statuses ...string) []Lesson {
	out := make([]Lesson, len(statuses))
	for i, s := range statuses {
		out[i] = Lesson{Slug: fmt.Sprintf("l%d", i), Status: s}
	}
	return out
}

func TestTopicStatus(t *testing.T) {
	for _, c := range []struct {
		name    string
		lessons []Lesson
		met     bool
		want    string
		percent int
	}{
		{"all completed", lessons("completed", "completed"), false, "completed", 100},
		{"some completed", lessons("completed", "not_started"), false, "in_progress", 50},
		{"one started", lessons("started", "not_started", "not_started"), false, "in_progress", 0},
		{"untouched and open", lessons("not_started", "not_started"), true, "available", 0},
		{"untouched and blocked", lessons("not_started"), false, "locked", 0},
		{"no lessons left counts as completed", nil, false, "completed", 100},
		{"one third rounds half up", lessons("completed", "not_started", "not_started"), true, "in_progress", 33},
		{"two thirds", lessons("completed", "completed", "not_started"), true, "in_progress", 67},
	} {
		p := TopicProgress(c.lessons)
		if got := Status(p, c.met); got != c.want || p.Percent != c.percent {
			t.Errorf("%s: %s %d%%, want %s %d%%", c.name, got, p.Percent, c.want, c.percent)
		}
	}
}

func TestOnlyRequiredLessonsCountWhenAnyIsMarked(t *testing.T) {
	ls := []Lesson{{Slug: "a", Required: true, Status: "completed"}, {Slug: "b", Required: false, Status: "not_started"}}
	p := TopicProgress(ls)
	if !p.Completed || len(p.Required) != 1 || p.Percent != 100 {
		t.Fatalf("%+v", p)
	}
	// Nothing marked: all of them count.
	ls = []Lesson{{Slug: "a", Status: "completed"}, {Slug: "b", Status: "not_started"}}
	if p := TopicProgress(ls); p.Completed || len(p.Required) != 2 || p.Percent != 50 {
		t.Fatalf("%+v", p)
	}
}

func TestAGapTopicThatIsLeftOutInsertsNoFoundations(t *testing.T) {
	topics := []Topic{topic(1, 1, 1, 1), topic(2, 1, 3, 0)}
	if got := shape(Plan("c", entries([2]uint64{1, 2}), topics, map[string]int{"d1": 0})); len(got) != 0 {
		t.Fatalf("%v", got)
	}
}
