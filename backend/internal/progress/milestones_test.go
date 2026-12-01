package progress

import (
	"context"
	"fmt"
	"testing"

	"cybercompass/internal/shared/events"
	"cybercompass/testkit"
)

type fakeRoadmap struct{ percent int }

func (f *fakeRoadmap) Summary(context.Context, uint64, int) (*RoadmapSummary, error) {
	return &RoadmapSummary{Career: "SOC Analyst", CareerSlug: "soc-analyst", CompletionPercent: f.percent}, nil
}

type fakeOnce map[string]bool

func (f fakeOnce) Claim(_ context.Context, user uint64, key string) (bool, error) {
	k := fmt.Sprint(user, key)
	if f[k] {
		return false, nil
	}
	f[k] = true
	return true, nil
}

type recorder struct{ got []events.MilestoneReached }

func (r *recorder) Publish(_ context.Context, e any) {
	if m, ok := e.(events.MilestoneReached); ok {
		r.got = append(r.got, m)
	}
}

// ARCHITECTURE §6.5, "Milestones": every roadmap step reached is claimed, only the highest new
// one is announced, and a step is never announced twice.
func TestRoadmapMilestonesAnnounceTheHighestNewStepOnce(t *testing.T) {
	db := testkit.NewDB(t)
	road, rec := &fakeRoadmap{percent: 10}, &recorder{}
	once := fakeOnce{}
	s := New(db, road, nil, once, rec)
	step := func(percent int) {
		road.percent = percent
		if err := s.lessonMilestones(context.Background(), 1, 999999); err != nil {
			t.Fatal(err)
		}
	}
	step(10)
	if len(rec.got) != 0 {
		t.Fatalf("below the first step: %v", rec.got)
	}
	step(60) // 25 and 50 reached at once: only 50 is announced, and 25 is used up
	if len(rec.got) != 1 || rec.got[0].Params["percent"] != 50 || rec.got[0].Key != "roadmap:soc-analyst:50" || rec.got[0].Params["kind"] != "roadmap" || rec.got[0].URL != "/roadmap" {
		t.Fatalf("%v", rec.got)
	}
	if !once["1roadmap:soc-analyst:25"] || once["1roadmap:soc-analyst:50"] {
		t.Fatalf("the lower step is claimed, the announced one only when it is sent: %v", once)
	}
	step(100) // 75 and 100: only 100
	if len(rec.got) != 2 || rec.got[1].Key != "roadmap:soc-analyst:100" || rec.got[1].Params["title"] != "SOC Analyst" {
		t.Fatalf("%v", rec.got)
	}
}
