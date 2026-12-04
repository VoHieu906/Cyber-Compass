package labs

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"cybercompass/internal/labs/engine"
)

// What the Phase 7 review found: bounded work, paths, leaks and mutation, and the checks of a
// conclusion that the lab files do not exercise.

func shellLab(files engine.Obj) Lab {
	return Lab{Engine: "linux-shell", Scenario: engine.Obj{
		"hostname": "h", "user": "ana", "home": "/home/ana", "cwd": "/home/ana", "files": files,
		"checkpoints": engine.List{engine.Obj{"id": "a", "title": "t", "kind": "answer", "answers": engine.List{"x"}}},
	}}
}

func TestFindFromHomeNamesPathsRelativeToIt(t *testing.T) {
	l := shellLab(engine.Obj{"/home/ana/logs/a.log": "x\n", "/home/ana/b.txt": "y\n"})
	for command, want := range map[string]string{
		"find ~ -name '*.log'":   "~/logs/a.log",
		"find ~/logs":            "~/logs\n~/logs/a.log",
		"find /home -name b.txt": "/home/ana/b.txt",
		"find . -name b.txt":     "./b.txt",
	} {
		out, _ := run(t, l, Default(), cmd(command))
		if got := engine.Str(out, "text"); got != want {
			t.Errorf("%q: %q, want %q", command, got, want)
		}
	}
}

func TestAPipelineCannotMultiplyAFileIntoUnboundedWork(t *testing.T) {
	var lines strings.Builder
	for i := 0; i < 20000; i++ {
		fmt.Fprintf(&lines, "line %d\n", i)
	}
	l := shellLab(engine.Obj{"/home/ana/a": lines.String()})
	out, _ := run(t, l, Default(), cmd("cat "+strings.Repeat("a ", 200)+"| sort -u"))
	if out["error"] != true || !strings.Contains(engine.Str(out, "text"), "too much input") {
		t.Errorf("%v", out)
	}
	// One pass over the file is fine, with every flag.
	for _, c := range []string{"sort -u a", "sort -n a | uniq -c", "sort -r a"} {
		if out, _ := run(t, l, Default(), cmd(c)); out["error"] != false {
			t.Errorf("%q: %v", c, out)
		}
	}
}

func TestACountedRepetitionPastTheBoundIsRefused(t *testing.T) {
	l := shellLab(engine.Obj{"/home/ana/a": "aaa\n"})
	for pattern, want := range map[string]string{"a{3}": "aaa", "a{1000}": "invalid pattern", `(\pL{500}){2}`: "invalid pattern", "(a|b)+a": "aaa"} {
		out, _ := run(t, l, Default(), cmd("grep -E '"+pattern+"' a"))
		if !strings.Contains(engine.Str(out, "text"), want) {
			t.Errorf("%s: %v", pattern, out)
		}
	}
}

func TestAnUnknownEngineIsRefusedNotAPanic(t *testing.T) {
	p := Default()
	l := Lab{Engine: "removed-engine", Scenario: engine.Obj{"checkpoints": engine.List{}}}
	state := p.Start(l)
	if _, err := p.Step(l, state, engine.Obj{"type": "x"}); err == nil {
		t.Error("a lab on an engine that is gone must be refused")
	}
	if passed, complete := p.Progress(l, state); passed != nil || complete {
		t.Error("nothing is passed")
	}
	if p.Debrief(l, state) != nil {
		t.Error("no debrief")
	}
}

func TestTheStoredSizeCountsAmpersandsAsOneByte(t *testing.T) {
	if got := engine.Size(map[string]any{"a": "<&>"}); got != len(`{"a":"<&>"}`)+1 { // the encoder ends a line
		t.Errorf("%d", got)
	}
}

func TestNothingAnEngineShowsBeforeCompletionHoldsAnAnswer(t *testing.T) {
	v := NewValidator(Default())
	p := v.provider
	for _, key := range p.Keys() {
		var starter map[string]any
		fixture(t, key+"/starter.json", &starter)
		def := FromContent(starter)
		def.Engine = key
		l := Lab{Engine: key, Scenario: def.Scenario}
		e, _ := p.Engine(key)
		// Everything a learner can see before completion, as JSON text.
		seen := []string{}
		for _, v := range []engine.Obj{e.PublicScenario(l.Scenario), e.View(l.Scenario, e.InitialState(l.Scenario))} {
			raw, _ := json.Marshal(v)
			seen = append(seen, string(raw))
		}
		all := strings.Join(seen, "\n")
		for _, c := range engine.Items(l.Scenario, "checkpoints") {
			cp := engine.AsMap(c)
			for _, secret := range append(engine.Strings(cp, "answers"), engine.Str(cp, "explanation")) {
				if secret != "" && secret != engine.Str(l.Scenario, "hostname") && strings.Contains(all, secret) { // a hostname is public by design
					t.Errorf("%s shows %q before completion", key, secret)
				}
			}
		}
		for _, in := range engine.Items(l.Scenario, "indicators") {
			if exp := engine.Str(engine.AsMap(in), "explanation"); exp != "" && strings.Contains(all, exp) {
				t.Errorf("%s shows an indicator explanation before completion", key)
			}
		}
		if key == "firewall-rules" && strings.Contains(all, `"expect"`) {
			t.Errorf("the firewall shows its hidden packets")
		}
		if key == "http-inspector" && strings.Contains(all, `"routes"`) {
			t.Errorf("the HTTP inspector shows its routes")
		}
		if key == "incident-response" && strings.Contains(all, `"tradeoff"`) {
			t.Errorf("the incident shows trade-offs before the debrief")
		}
	}
}

func TestAnActionNeverChangesTheScenario(t *testing.T) {
	v := NewValidator(Default())
	for _, key := range v.provider.Keys() {
		var starter map[string]any
		fixture(t, key+"/starter.json", &starter)
		def := FromContent(starter)
		l := Lab{Engine: key, Scenario: def.Scenario}
		before, _ := json.Marshal(l.Scenario)
		state := v.provider.Start(l)
		for _, a := range def.Solutions[0].Actions {
			step, err := v.provider.Step(l, state, a)
			if err != nil {
				t.Fatalf("%s: %v", key, err)
			}
			if step.Output != nil {
				step.Output["tampered"] = true // a caller may change the output
			}
			state = step.State
		}
		after, _ := json.Marshal(l.Scenario)
		if string(before) != string(after) {
			t.Errorf("%s: the scenario changed while a solution ran", key)
		}
	}
}

func TestAConclusionNeedsTheRightOptionAndEnoughEvidenceThatIsAvailable(t *testing.T) {
	var fx map[string]any
	fixture(t, "evidence-review/code-review.json", &fx)
	def := FromContent(fx)
	l := Lab{Engine: "evidence-review", Scenario: def.Scenario}
	p := Default()
	var cp engine.Obj
	for _, c := range engine.Items(l.Scenario, "checkpoints") {
		if m := engine.AsMap(c); engine.Str(m, "kind") == "conclusion" {
			cp = m
		}
	}
	if cp == nil {
		t.Fatal("the fixture has a conclusion")
	}
	evidence := engine.Strings(cp, "evidence")
	mark := func(key string) engine.Obj {
		parts := strings.Split(key, ":")
		n := 0
		_, _ = fmt.Sscan(parts[2], &n)
		return engine.Obj{"type": "mark", "artifact": parts[0], "view": parts[1], "line": float64(n), "on": true}
	}
	conclude := func(option string, cited ...string) engine.Obj {
		return engine.Obj{"type": "conclude", "checkpoint": cp["id"], "option": option, "cited": engine.ToList(cited)}
	}
	var marks []engine.Obj
	for _, e := range evidence {
		marks = append(marks, mark(e))
	}
	right := engine.Str(cp, "answer")
	wrong := ""
	for _, o := range engine.Items(cp, "options") {
		if id := engine.Str(engine.AsMap(o), "id"); id != right {
			wrong = id
		}
	}
	last := func(actions ...engine.Obj) engine.Obj { out, _ := run(t, l, p, actions...); return out }
	if out := last(append(marks, conclude(right, evidence...))...); out["correct"] != true {
		t.Errorf("the right option citing marked evidence: %v", out)
	}
	if out := last(append(marks, conclude(wrong, evidence...))...); out["correct"] != false {
		t.Errorf("a wrong option: %v", out)
	}
	if out := last(conclude(right, evidence...)); out["correct"] != false {
		t.Errorf("citing lines that are not marked: %v", out)
	}
	if out := last(append(marks, conclude(right))...); out["correct"] != false {
		t.Errorf("no evidence cited: %v", out)
	}
	if _, err := p.Step(l, p.Start(l), conclude("nope", evidence...)); err == nil {
		t.Error("an option that is not one of the options is rejected")
	}
	// Every submission is counted until it is right.
	state := p.Start(l)
	for _, a := range append(append([]engine.Obj{}, marks...), conclude(wrong), conclude(wrong), conclude(right, evidence...), conclude(right, evidence...)) {
		step, err := p.Step(l, state, a)
		if err != nil {
			t.Fatal(err)
		}
		state = step.State
	}
	if tries := engine.AsInt(engine.Map(state, "tries")[engine.Str(cp, "id")]); tries != 3 {
		t.Errorf("two wrong tries and the right one, nothing counted after: %d", tries)
	}
}

func TestADecoyIsCheckedEvenWithoutSolutionsAndAnActionMustBeAnObject(t *testing.T) {
	v := NewValidator(Default())
	var starter map[string]any
	fixture(t, "firewall-rules/starter.json", &starter)
	def := FromContent(starter)
	def.Engine = "firewall-rules"
	def.Solutions = nil
	def.Decoys = []Solution{{Name: "", Actions: nil}}
	if report := v.Check(def, false); report.Errors["solutions.decoys.0.name"] == nil || report.Errors["solutions.decoys.0.actions"] == nil {
		t.Errorf("%v", report.Errors)
	}
	def = FromContent(starter)
	def.Engine = "firewall-rules"
	def.Solutions = []Solution{{Name: "bad", Actions: []engine.Obj{{"type": ""}}}}
	if report := v.Check(def, true); report.OK() {
		t.Error("an action that is not an object is refused at replay")
	}
}

// The guide says a lab may set `max_cited` (the schema allows up to 30): citing more than the
// default of six is then accepted, and one over the lab's own limit is refused.
func TestAConclusionMayAllowMoreCitationsThanTheDefault(t *testing.T) {
	var fx map[string]any
	fixture(t, "evidence-review/code-review.json", &fx)
	def := FromContent(fx)
	l := Lab{Engine: "evidence-review", Scenario: def.Scenario}
	p := Default()
	var cp engine.Obj
	for _, c := range engine.Items(l.Scenario, "checkpoints") {
		if m := engine.AsMap(c); engine.Str(m, "kind") == "conclusion" {
			cp = m
		}
	}
	if cp == nil {
		t.Fatal("the fixture has a conclusion")
	}
	cite := func(n int) engine.Obj {
		var ids []string
		for i := range n {
			ids = append(ids, fmt.Sprintf("nothing:here:%d", i+1))
		}
		return engine.Obj{"type": "conclude", "checkpoint": cp["id"], "option": cp["answer"], "cited": engine.ToList(ids)}
	}
	if _, err := p.Step(l, p.Start(l), cite(MaxCited+1)); err == nil {
		t.Fatal("seven citations are over the default of six")
	}
	cp["max_cited"] = float64(10)
	defer delete(cp, "max_cited")
	if _, err := p.Step(l, p.Start(l), cite(7)); err != nil {
		t.Errorf("the lab allows ten: %v", err)
	}
	if _, err := p.Step(l, p.Start(l), cite(11)); err == nil {
		t.Error("eleven is over the lab's own limit")
	}
}
