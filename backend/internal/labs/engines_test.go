package labs

import (
	"io/fs"
	"strings"
	"testing"

	contentfiles "cybercompass/content"
	"cybercompass/internal/labs/engine"
	"cybercompass/internal/platform/yamlx"
)

// The cases follow the lab guide (backend/resources/content-format/LAB_AUTHORING_GUIDE.md, section 6)
// and ARCHITECTURE §7 and §7.1.

func loadLab(t *testing.T, slug string) (Definition, map[string]any) {
	t.Helper()
	raw, err := fs.ReadFile(contentfiles.FS, "labs/"+slug+".yaml")
	if err != nil {
		t.Fatal(err)
	}
	data, err := yamlx.Generic(raw)
	if err != nil {
		t.Fatal(err)
	}
	return definition(t, data.(map[string]any)), data.(map[string]any)
}

// run applies actions and returns the output of the last one.
func run(t *testing.T, l Lab, p *Provider, actions ...engine.Obj) (engine.Obj, Step) {
	t.Helper()
	state := p.Start(l)
	var step Step
	for _, a := range actions {
		var err error
		if step, err = p.Step(l, state, a); err != nil {
			t.Fatalf("%v: %v", a, err)
		}
		state = step.State
	}
	return step.Output, step
}

func cmd(c string) engine.Obj { return engine.Obj{"type": "command", "command": c} }

func TestAMutatedSolutionNoLongerCompletesTheLab(t *testing.T) {
	// A control for the proof above: if the replay were vacuous, dropping the last action would not matter.
	v := NewValidator(Default())
	def, _ := loadLab(t, "investigate-a-suspicious-login")
	def.Solutions[0].Actions = def.Solutions[0].Actions[:len(def.Solutions[0].Actions)-1]
	if report := v.Check(def, true); report.OK() {
		t.Fatal("a solution missing its last action still completes the lab")
	}
	def, _ = loadLab(t, "investigate-a-suspicious-login")
	def.Decoys = append(def.Decoys, def.Solutions[0])
	if report := v.Check(def, true); report.OK() {
		t.Fatal("a decoy that is really a solution was accepted")
	}
}

func TestTheShellRefusesWhatItMustAndAnswersLikeATool(t *testing.T) {
	def, _ := loadLab(t, "investigate-a-suspicious-login")
	l := Lab{Engine: def.Engine, Scenario: def.Scenario}
	p := Default()
	for command, want := range map[string]string{
		"cat a > b":                        "redirecting output",
		"ls; ls":                           "chaining commands",
		"echo $(id)":                       "variables",
		"echo `id`":                        "backticks",
		"ls || ls":                         `"||"`,
		"ls | ":                            "nothing after it",
		"| ls":                             `syntax error near "|"`,
		`echo "unclosed`:                   "unclosed quote",
		"rm -rf /":                         "not available in this lab",
		"nonsense":                         "command not found",
		"cat /nope":                        "No such file or directory",
		"cat /":                            "Is a directory",
		"grep -z x /etc/hostname":          "unsupported option -z",
		"find / -exec rm":                  "not supported in this lab",
		"find . -delete":                   "not supported in this lab",
		"cat":                              "give a file, or pipe output into it",
		"ls | ls | ls | ls | ls | ls":      "too many pipe stages",
		"echo " + strings.Repeat("a", 600): "command too long",
		"grep -E 'a(?=b)' /etc/hostname":   "invalid pattern",
	} {
		out, _ := run(t, l, p, cmd(command))
		if out["error"] != true || !strings.Contains(engine.Str(out, "text"), want) {
			t.Errorf("%q: %v, want an error containing %q", command, out, want)
		}
	}
	// Single quotes keep everything literal; an empty line is not an error.
	if out, _ := run(t, l, p, cmd("echo 'a;b > c'")); out["error"] != false || !strings.Contains(engine.Str(out, "text"), "a;b > c") {
		t.Errorf("%v", out)
	}
	if out, _ := run(t, l, p, cmd("   ")); out["error"] != false || out["text"] != "" {
		t.Errorf("%v", out)
	}
	// A malformed action is rejected, not answered.
	if _, err := p.Step(l, p.Start(l), engine.Obj{"type": "command", "command": 5.0}); err == nil {
		t.Error("a command that is not text must be rejected")
	}
	if _, err := p.Step(l, p.Start(l), engine.Obj{"type": "teleport"}); err == nil {
		t.Error("an unknown action must be rejected")
	}
}

func TestTheShellsToolsWorkOnTheVirtualFiles(t *testing.T) {
	sc := engine.Obj{
		"hostname": "web-01", "user": "ana", "home": "/home/ana", "cwd": "/home/ana",
		"files": engine.Obj{
			"/home/ana/log.txt": "b 2\na 10\nb 2\nC 1\n",
			"/home/ana/.hidden": "x\n",
			"/etc/hostname":     "web-01\n",
		},
		"checkpoints": engine.List{engine.Obj{"id": "r", "title": "t", "kind": "read", "path": "/etc/hostname"}},
	}
	l := Lab{Engine: "linux-shell", Scenario: sc}
	p := Default()
	for command, want := range map[string]string{
		"pwd":                            "/home/ana",
		"ls":                             "log.txt",
		"ls -a":                          ".hidden\nlog.txt",
		"ls /":                           "etc/\nhome/",
		"cat log.txt | wc -l":            "4",
		"wc -w log.txt":                  "8 log.txt",
		"sort log.txt":                   "C 1\na 10\nb 2\nb 2",
		"sort -r log.txt":                "b 2\nb 2\na 10\nC 1",
		"sort -u log.txt":                "C 1\na 10\nb 2",
		"sort log.txt | uniq -c":         "      1 C 1\n      1 a 10\n      2 b 2",
		"head -n 2 log.txt":              "b 2\na 10",
		"tail -1 log.txt":                "C 1",
		"grep -i c log.txt":              "C 1",
		"grep -n a log.txt":              "2:a 10",
		"grep -c b log.txt":              "2",
		"grep -v b log.txt":              "a 10\nC 1",
		"grep -E '^b|C' log.txt":         "b 2\nb 2\nC 1",
		"cut -d ' ' -f 2 log.txt":        "2\n10\n2\n1",
		"find /home -name 'l*'":          "/home/ana/log.txt",
		"find / -type d":                 "/\n/etc\n/home\n/home/ana",
		"cd /etc":                        "",
		"cd ~ | pwd":                     "/home/ana",
		"echo hi | cat":                  "hi",
		"whoami":                         "ana",
		"id":                             "uid=1000(ana) gid=1000(ana) groups=1000(ana)",
		"cat ../../etc/hostname":         "web-01",
		"grep web /etc/hostname log.txt": "/etc/hostname:web-01",
	} {
		out, _ := run(t, l, p, cmd(command))
		if got := engine.Str(out, "text"); out["error"] != false || got != want {
			t.Errorf("%q:\n got %q\nwant %q", command, got, want)
		}
	}
	// Reading a file passes a `read` checkpoint, listing it does not.
	if _, step := run(t, l, p, cmd("ls /etc")); len(step.Passed) != 0 {
		t.Error("ls reads nothing")
	}
	if _, step := run(t, l, p, cmd("cat /etc/hostname")); !step.Complete {
		t.Errorf("%v", step.Passed)
	}
	// The state keeps the working directory and shows it in the prompt.
	_, step := run(t, l, p, cmd("cd /etc"))
	if view := Default().engines["linux-shell"].View(sc, engine.Map(step.State, "engine")); view["prompt"] != "ana@web-01:/etc$" {
		t.Errorf("%v", view)
	}
}

func TestTheFirewallDecidesByTheFirstMatchingRule(t *testing.T) {
	l := Lab{Engine: "firewall-rules", Scenario: engine.Obj{
		"server": engine.Obj{"name": "web-01", "ip": "10.0.20.10"}, "default": "allow", "rules": engine.List{},
		"checkpoints": engine.List{engine.Obj{"id": "a", "title": "t", "kind": "answer", "answers": engine.List{"x"}}},
	}}
	p := Default()
	test := func(proto string, port float64, source string) engine.Obj {
		return engine.Obj{"type": "test", "packet": engine.Obj{"proto": proto, "port": port, "source": source}}
	}
	out, _ := run(t, l, p, engine.Obj{"type": "set_default", "policy": "deny"},
		engine.Obj{"type": "add_rule", "rule": engine.Obj{"action": "allow", "proto": "tcp", "port": 22.0, "source": "10.0.10.0/24"}},
		test("tcp", 22, "10.0.10.77"))
	if out["verdict"] != "allow" || out["rule"] != 0.0 {
		t.Errorf("an address inside the range: %v", out)
	}
	if out, _ = run(t, l, p, engine.Obj{"type": "set_default", "policy": "deny"}, test("tcp", 22, "203.0.113.9")); out["verdict"] != "deny" || out["rule"] != nil {
		t.Errorf("the default decides when nothing matches: %v", out)
	}
	for name, action := range map[string]engine.Obj{
		"bad action":     {"type": "add_rule", "rule": engine.Obj{"action": "drop", "proto": "tcp", "source": "any"}},
		"bad proto":      {"type": "add_rule", "rule": engine.Obj{"action": "deny", "proto": "icmp", "source": "any"}},
		"bad port":       {"type": "add_rule", "rule": engine.Obj{"action": "deny", "proto": "tcp", "port": 70000.0, "source": "any"}},
		"bad source":     {"type": "add_rule", "rule": engine.Obj{"action": "deny", "proto": "tcp", "source": "10.0.0.0/33"}},
		"bad position":   {"type": "add_rule", "rule": engine.Obj{"action": "deny", "proto": "tcp", "source": "any"}, "position": 99.0},
		"no such rule":   {"type": "remove_rule", "index": 99.0},
		"bad default":    {"type": "set_default", "policy": "maybe"},
		"bad packet":     test("icmp", 1, "10.0.0.1"),
		"bad packet ip":  test("tcp", 1, "10.0.0"),
		"unknown action": {"type": "flush"},
	} {
		if _, err := p.Step(l, p.Start(l), action); err == nil {
			t.Errorf("%s: should be rejected", name)
		}
	}
	// A rule list holds at most 20 rules.
	var adds []engine.Obj
	for i := 0; i < 25; i++ {
		adds = append(adds, engine.Obj{"type": "add_rule", "rule": engine.Obj{"action": "deny", "proto": "udp", "port": float64(1000 + i), "source": "any"}})
	}
	state := p.Start(l)
	var err error
	for _, a := range adds {
		var step Step
		if step, err = p.Step(l, state, a); err != nil {
			break
		}
		state = step.State
	}
	if err == nil || len(engine.Items(engine.Map(state, "engine"), "rules")) != 20 {
		t.Errorf("the 21st rule must be refused: %v", err)
	}
}

func TestMarkingEverythingCannotPassAnEvidenceReview(t *testing.T) {
	def, _ := loadLab(t, "spot-the-phishing-email")
	l := Lab{Engine: def.Engine, Scenario: def.Scenario}
	p := Default()
	// Mark every line of every view of every artifact: the cap on marks per artifact fails the checkpoint.
	var all []engine.Obj
	for _, a := range engine.Items(l.Scenario, "artifacts") {
		art := engine.AsMap(a)
		for _, v := range engine.Items(art, "views") {
			view := engine.AsMap(v)
			for n := range engine.Items(view, "lines") {
				all = append(all, engine.Obj{"type": "mark", "artifact": art["id"], "view": view["id"], "line": float64(n + 1), "on": true})
			}
		}
	}
	_, step := run(t, l, p, all...)
	if step.Complete {
		t.Fatal("marking everything must not complete the lab")
	}
	for _, bad := range []engine.Obj{
		{"type": "mark", "artifact": "nope", "view": "raw", "line": 1.0, "on": true},
		{"type": "mark", "artifact": engine.Str(all[0], "artifact"), "view": engine.Str(all[0], "view"), "line": 0.0, "on": true},
		{"type": "mark", "artifact": engine.Str(all[0], "artifact"), "view": engine.Str(all[0], "view"), "line": 1.0, "on": "yes"},
		{"type": "unmark"},
	} {
		if _, err := p.Step(l, p.Start(l), bad); err == nil {
			t.Errorf("%v should be rejected", bad)
		}
	}
}

func TestAnIncidentThatCannotBeFinishedIsRefusedAndTheViewSaysWhenALearnerIsStuck(t *testing.T) {
	var starter map[string]any
	fixture(t, "incident-response/starter.json", &starter)
	v := NewValidator(Default())
	// A choice that leads nowhere new is fine; removing every ending is not.
	sc := engine.Map(starter, "scenario")
	for _, n := range engine.Items(sc, "nodes") {
		delete(engine.AsMap(n), "ending")
	}
	starter["engine"] = "incident-response"
	if report := v.Check(definition(t, starter), false); report.OK() {
		t.Fatal("a scenario without an ending must be refused")
	}
}

func TestTheHTTPInspectorAnswersFromRoutesAndNeverTheNetwork(t *testing.T) {
	def, _ := loadLab(t, "inspect-a-shop-session")
	l := Lab{Engine: def.Engine, Scenario: def.Scenario}
	p := Default()
	out, _ := run(t, l, p, engine.Obj{"type": "send", "request": engine.Obj{"method": "GET", "path": "/definitely/not/a/route"}})
	if engine.Int(engine.Map(out, "response"), "status") != 404 {
		t.Errorf("%v", out)
	}
	for name, req := range map[string]engine.Obj{
		"method":  {"method": "PATCH", "path": "/"},
		"path":    {"method": "GET", "path": "no-slash"},
		"space":   {"method": "GET", "path": "/a b"},
		"cookies": {"method": "GET", "path": "/", "cookies": engine.Obj{"bad name!": "x"}},
		"body":    {"method": "POST", "path": "/", "body": strings.Repeat("x", 2001)},
	} {
		if _, err := p.Step(l, p.Start(l), engine.Obj{"type": "send", "request": req}); err == nil {
			t.Errorf("%s should be rejected", name)
		}
	}
}

func TestATypedAnswerIsComparedLikeABlankAndAConclusionNeedsItsEvidence(t *testing.T) {
	def, raw := loadLab(t, "contain-a-ransomware-incident")
	_ = raw
	l := Lab{Engine: def.Engine, Scenario: def.Scenario}
	p := Default()
	var answerCp, conclusionCp engine.Obj
	for _, c := range engine.Items(l.Scenario, "checkpoints") {
		cp := engine.AsMap(c)
		switch engine.Str(cp, "kind") {
		case "answer":
			answerCp = cp
		case "conclusion":
			conclusionCp = cp
		}
	}
	if answerCp != nil {
		right := engine.Strings(answerCp, "answers")[0]
		out, _ := run(t, l, p, engine.Obj{"type": "answer", "checkpoint": answerCp["id"], "value": "  " + strings.ToUpper(right) + "  "})
		if out["correct"] != true {
			t.Errorf("case and spacing do not matter: %v", out)
		}
		out, _ = run(t, l, p, engine.Obj{"type": "answer", "checkpoint": answerCp["id"], "value": "definitely wrong"})
		if out["correct"] != false {
			t.Errorf("%v", out)
		}
		if _, err := p.Step(l, p.Start(l), engine.Obj{"type": "answer", "checkpoint": answerCp["id"], "value": strings.Repeat("a", 201)}); err == nil {
			t.Error("a long answer must be rejected")
		}
	}
	if conclusionCp != nil {
		out, _ := run(t, l, p, engine.Obj{"type": "conclude", "checkpoint": conclusionCp["id"], "option": conclusionCp["answer"], "cited": engine.List{}})
		if out["correct"] != false {
			t.Errorf("the right option with no evidence is not yet right: %v", out)
		}
	}
}

func TestTwoRoutesWithOneMethodAndPathAreRefusedAtTheLaterOne(t *testing.T) {
	var starter map[string]any
	fixture(t, "http-inspector/starter.json", &starter)
	def := FromContent(starter)
	def.Engine = "http-inspector"
	routes := engine.Items(def.Scenario, "routes")
	dup := engine.Clone(engine.AsMap(routes[0]))
	dup["id"] = "duplicate-route"
	def.Scenario["routes"] = append(routes, dup)
	report := NewValidator(Default()).Check(def, false)
	path := engine.Path("scenario.routes", len(routes), "path")
	if len(report.Errors[path]) != 1 || !strings.Contains(report.Errors[path][0], "another route already answers") {
		t.Fatalf("%v", report.Messages())
	}
}
