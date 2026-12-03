package labs

import (
	"fmt"
	"strings"
	"testing"

	"cybercompass/internal/labs/engine"
)

// longIncident is a loop of `nodes` nodes walked laps+1 times before the ending, so its shortest
// way to finish is (laps+1)*nodes choices.
func longIncident(nodes, laps int) Definition {
	var values engine.List
	for k := 0; k <= laps; k++ {
		values = append(values, engine.Obj{"id": fmt.Sprintf("l%d", k), "label": fmt.Sprintf("Lap %d", k)})
	}
	choice := func(id, next string, requires, effects engine.Obj) engine.Obj {
		c := engine.Obj{"id": id, "label": id, "consequence": "c", "attacker": "a", "tradeoff": "t", "next": next}
		if requires != nil {
			c["requires"] = engine.List{requires}
		}
		if effects != nil {
			c["effects"] = effects
		}
		return c
	}
	var ns engine.List
	for i := 0; i < nodes; i++ {
		n := engine.Obj{"id": fmt.Sprintf("n%d", i), "event": "e"}
		if i < nodes-1 {
			n["choices"] = engine.List{choice("on", fmt.Sprintf("n%d", i+1), nil, nil)}
		} else {
			cs := engine.List{choice("finish", "done", engine.Obj{"lap": fmt.Sprintf("l%d", laps)}, engine.Obj{"over": "yes"})}
			for k := 0; k < laps; k++ {
				cs = append(cs, choice(fmt.Sprintf("again%d", k), "n0", engine.Obj{"lap": fmt.Sprintf("l%d", k)}, engine.Obj{"lap": fmt.Sprintf("l%d", k+1)}))
			}
			n["choices"] = cs
		}
		ns = append(ns, n)
	}
	ns = append(ns, engine.Obj{"id": "done", "event": "e", "ending": true})
	return Definition{Engine: "incident-response", Scenario: engine.Obj{
		"variables": engine.List{
			engine.Obj{"id": "lap", "label": "Lap", "initial": "l0", "values": values},
			engine.Obj{"id": "over", "label": "Over", "initial": "no", "values": engine.List{engine.Obj{"id": "no", "label": "No"}, engine.Obj{"id": "yes", "label": "Yes"}}},
		},
		"start": "n0", "nodes": ns,
		"checkpoints": engine.List{engine.Obj{"id": "finished", "title": "t", "kind": "outcome", "when": engine.Obj{"over": "yes"}, "ending": true}},
	}}
}

func TestAnIncidentWhoseShortestWayToFinishPassesTheChoiceCapIsRefused(t *testing.T) {
	v := NewValidator(Default())
	at := longIncident(20, 2) // (2+1)*20 = 60 choices: exactly the cap
	if report := v.Check(at, false); !report.OK() {
		t.Fatalf("60 choices is allowed: %v", report.Messages())
	}
	over := longIncident(21, 2) // 63 choices
	report := v.Check(over, false)
	var msgs string
	for _, p := range report.Errors["scenario.nodes"] {
		msgs += p.Message + " "
	}
	if report.OK() || !strings.Contains(msgs, "found 63 choices") || !strings.Contains(msgs, "at most 60") {
		t.Fatalf("63 choices must be refused with its length: %v", report.Messages())
	}
	if under := longIncident(10, 2); !v.Check(under, false).OK() {
		t.Fatal("30 choices is allowed")
	}
}
