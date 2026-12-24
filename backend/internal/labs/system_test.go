package labs

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"

	contentfiles "cybercompass/content"
	"cybercompass/internal/labs/engine"
	"cybercompass/internal/labs/engines/evidence"
	"cybercompass/internal/platform/yamlx"
)

// The declared system of a shell (ARCHITECTURE §7.4, D119, D120) and the task map (§7.3, D118),
// on the example authors copy (contracts/labs/fixtures/linux-shell/system.json).

func systemLab(t *testing.T) (map[string]any, Definition, Lab) {
	t.Helper()
	var raw map[string]any
	fixture(t, "linux-shell/system.json", &raw)
	raw["engine"] = "linux-shell"
	def := FromContent(raw)
	return raw, def, Lab{Engine: def.Engine, Scenario: def.Scenario}
}

func text(out engine.Obj) string { return engine.Str(out, "text") }

func shellView(p *Provider, l Lab, state engine.Obj) engine.Obj {
	e, _ := p.Engine(l.Engine)
	return e.View(l.Scenario, engine.Map(state, "engine"))
}

func TestTheSystemExampleWorksAndEveryBrokenCopyIsRefused(t *testing.T) {
	raw, def, _ := systemLab(t)
	v := NewValidator(Default())
	if r := v.Check(def, true); !r.OK() {
		t.Fatalf("example:\n%s", strings.Join(r.Messages(), "\n"))
	}
	var cases []invalidCase
	fixture(t, "linux-shell/invalid-system.json", &cases)
	for _, c := range cases {
		r := v.Check(FromContent(apply(raw, c.Set)), false)
		found := false
		for path := range r.Errors {
			found = found || strings.HasPrefix(path, c.Error)
		}
		if !found {
			t.Errorf("%q should be refused at %s, got %v", c.Name, c.Error, r.Messages())
		}
	}
}

func TestACommandReadsTheSystemAndAFixChangesIt(t *testing.T) {
	_, _, l := systemLab(t)
	p := Default()
	out, _ := run(t, l, p, cmd("ping files.example.test"))
	if out["error"] != true || !strings.Contains(text(out), "4 packets transmitted, 0 received") {
		t.Errorf("before the fix: %v", out)
	}
	fix := []engine.Obj{cmd("sudo sed -i 's/192.0.2.99/192.0.2.20/' /etc/hosts")}
	out, _ = run(t, l, p, append(fix, cmd("ping -c 2 files.example.test"))...)
	if out["error"] != false || !strings.Contains(text(out), "2 packets transmitted, 2 received") {
		t.Errorf("after the fix: %v", out)
	}
	// Any way of making the file right counts, and undoing it breaks it again.
	for _, way := range []string{"echo '192.0.2.20 files.example.test' | sudo tee /etc/hosts", "sudo sed -i 's/2\\.99/2.20/g' /etc/hosts"} {
		if out, _ := run(t, l, p, cmd(way), cmd("ping files.example.test")); out["error"] != false {
			t.Errorf("%s: %v", way, out)
		}
	}
	out, _ = run(t, l, p, cmd("sudo cp /etc/hosts /etc/hosts.bak"), fix[0], cmd("sudo cp /etc/hosts.bak /etc/hosts"), cmd("ping files.example.test"))
	if out["error"] != true {
		t.Errorf("the backup put the old file back: %v", out)
	}
}

func TestOptionsAreReadWhereverTheyStandAndAWrongOneIsExplained(t *testing.T) {
	_, _, l := systemLab(t)
	p := Default()
	for command, want := range map[string]string{
		"ping -c 2 192.0.2.20":            "2 packets transmitted",
		"ping 192.0.2.20 -c 2":            "2 packets transmitted",
		"ping -c2 192.0.2.20":             "2 packets transmitted",
		"ping -c=2 192.0.2.20":            "2 packets transmitted",
		"ping -c 2 -x 192.0.2.20":         `the option -x is not part of this lab. "ping <host>" takes: -c <count>`,
		"ping 192.0.2.20 -c":              "-c needs a value",
		"ping nowhere.example":            "Name or service not known",
		"systemctl list":                  "These work here:\n  systemctl list-units",
		"systemctl":                       "These work here:",
		"pign 192.0.2.20":                 "Did you mean ping?",
		"grpe x /etc/hosts":               "Did you mean grep?",
		"systemctl restart shared.mount":  "Interactive authentication required",
		"sudo systemctl restart nothing":  "Unit nothing not found",
		"sudo":                            "put it in front of one command",
		"help systemctl":                  "systemctl restart <unit>",
		"help":                            "systemctl",
		"ssh somewhere":                   "one this lab does not simulate",
		"cp /etc/hosts /etc/hosts.bak":    "Permission denied. This file belongs to root: put sudo in front",
		"rm nothing.txt":                  "cannot remove 'nothing.txt'",
		"sed -i 's/a/b' notes.txt":        "this lab supports sed 's/old/new/'",
		"truncate -s 10 notes.txt":        "truncate -s 0 FILE",
		"mv notes.txt /nowhere/notes.txt": "No such file or directory",
		"nano /etc":                       "is a directory",
	} {
		if out, _ := run(t, l, p, cmd(command)); !strings.Contains(text(out), want) {
			t.Errorf("%q: %q, want %q", command, text(out), want)
		}
	}
}

func TestAnOptionThatIsADigitWorksOnlyWhereItIsDeclared(t *testing.T) {
	raw, _, _ := systemLab(t)
	declared := apply(raw, map[string]any{"scenario.commands.0.flags": []any{map[string]any{"names": []any{"-4"}, "means": "only IPv4"}}, "scenario.commands.0.args.count": map[string]any{"default": "4"}})
	def := FromContent(declared)
	l := Lab{Engine: def.Engine, Scenario: def.Scenario}
	if out, _ := run(t, l, Default(), cmd("ping -4 192.0.2.20")); out["error"] != false {
		t.Errorf("%v", out)
	}
	_, _, plain := systemLab(t)
	if out, _ := run(t, plain, Default(), cmd("ping -4 192.0.2.20")); out["error"] != true {
		t.Errorf("not declared: %v", out)
	}
}

func TestAnOutcomeCanDependOnSudo(t *testing.T) {
	raw, _, _ := systemLab(t)
	outcomes := []any{map[string]any{"when": map[string]any{"<sudo>": "true"}, "output": "all of it"}, map[string]any{"output": "part of it"}}
	def := FromContent(apply(raw, map[string]any{"scenario.commands.1.outcomes": outcomes, "scenario.commands.1.needs_root": nil}))
	l := Lab{Engine: def.Engine, Scenario: def.Scenario}
	for command, want := range map[string]string{"sudo systemctl list-units": "all of it", "systemctl list-units": "part of it"} {
		if out, _ := run(t, l, Default(), cmd(command)); text(out) != want {
			t.Errorf("%s: %q", command, text(out))
		}
	}
}

func TestThePictureFillsInWhatIsTrueNow(t *testing.T) {
	raw, _, _ := systemLab(t)
	def := FromContent(apply(raw, map[string]any{"scenario.picture.nodes.1.states.1.text": "{{mount}}"}))
	l := Lab{Engine: def.Engine, Scenario: def.Scenario}
	_, state := run(t, l, Default(), cmd("cat notes.txt"), cmd("systemctl list-units"))
	node := engine.AsMap(engine.Items(engine.Map(shellView(Default(), l, state.State), "picture"), "nodes")[1])
	if node["text"] != "failed" {
		t.Errorf("%v", node)
	}
}

func TestTheEditorSavesWhatItIsAllowedTo(t *testing.T) {
	_, _, l := systemLab(t)
	p := Default()
	out, _ := run(t, l, p, cmd("nano /etc/hosts"))
	if edit := engine.Map(out, "edit"); edit["read_only"] != true || !strings.Contains(engine.Str(edit, "text"), "192.0.2.99") {
		t.Errorf("%v", out)
	}
	write := func(path string, sudo bool) engine.Obj {
		return engine.Obj{"type": "write", "path": path, "text": "192.0.2.20 files.example.test\n", "sudo": sudo}
	}
	if out, _ := run(t, l, p, write("/etc/hosts", false)); out["error"] != true || !strings.Contains(text(out), "Permission denied") {
		t.Errorf("%v", out)
	}
	if out, _ := run(t, l, p, write("/etc/hosts", true), cmd("cat /etc/hosts")); text(out) != "192.0.2.20 files.example.test" {
		t.Errorf("%v", out)
	}
	for _, bad := range []engine.Obj{write("etc/hosts", true), write("/etc", true), write("/none/x", true), {"type": "write", "path": "/tmp/x"}, {"type": "write", "path": "/etc/hosts", "text": strings.Repeat("x", 6001), "sudo": true}} {
		if _, err := p.Step(l, p.Start(l), bad); err == nil {
			t.Errorf("%v must be refused", bad["path"])
		}
	}
	// A lab without `writable` keeps its files: the action does not exist there.
	readOnly := shellLab(engine.Obj{"/home/ana/a": "x\n"})
	if _, err := p.Step(readOnly, p.Start(readOnly), engine.Obj{"type": "write", "path": "/home/ana/a", "text": "y"}); err == nil {
		t.Error("a read-only lab must refuse a write")
	}
}

func TestWhatIsWrittenAndRememberedStaysWithinTheAttempt(t *testing.T) {
	_, _, l := systemLab(t)
	p := Default()
	state := p.Start(l)
	refused := false
	for i := range 12 {
		step, err := p.Step(l, state, engine.Obj{"type": "write", "path": "/home/learner/f" + string(rune('a'+i)), "text": strings.Repeat("x", 6000)})
		if err != nil {
			t.Fatal(err)
		}
		refused = refused || strings.Contains(text(step.Output), "at most 32 KB")
		state = step.State
	}
	if !refused {
		t.Error("changed files must be bounded")
	}
	// A transcript of the longest outputs never fills the attempt: the learner can always go on.
	for range 60 {
		step, err := p.Step(l, state, cmd("cat fa | cat | cat | cat | cat"))
		if err != nil {
			t.Fatalf("the learner is stuck: %v", err)
		}
		state = step.State
	}
	if size := engine.Size(state); size > engine.MaxStateBytes*4/5 {
		t.Errorf("%d bytes", size)
	}
	// A replacement cannot multiply a file.
	big := shellLab(engine.Obj{"/home/ana/a": strings.Repeat("a", 100_000)})
	big.Scenario["writable"] = true
	if out, _ := run(t, big, p, cmd("sed 's/a/"+strings.Repeat("b", 400)+"/g' a")); len(text(out)) > engine.MaxOutputBytes+100 {
		t.Errorf("%d bytes", len(text(out)))
	}
}

func TestThePictureShowsOnlyWhatWasFoundAndFollowsAFix(t *testing.T) {
	_, _, l := systemLab(t)
	p := Default()
	state := p.Start(l)
	node := func() engine.Obj {
		return engine.AsMap(engine.Items(engine.Map(shellView(p, l, state), "picture"), "nodes")[1])
	}
	act := func(c string) {
		step, err := p.Step(l, state, cmd(c))
		if err != nil {
			t.Fatal(err)
		}
		state = step.State
	}
	if n := node(); n["label"] != nil || n["icon"] != nil || n["status"] != "unknown" || n["id"] != "n2" {
		t.Errorf("undiscovered: %v", n)
	}
	act("cat notes.txt")
	if n := node(); n["label"] != "File server" || n["status"] != "unknown" || n["text"] != nil {
		t.Errorf("known by name only: %v", n)
	}
	act("systemctl list-units")
	if n := node(); n["status"] != "bad" {
		t.Errorf("found broken: %v", n)
	}
	act("sudo sed -i 's/2.99/2.20/' /etc/hosts")
	act("sudo systemctl restart shared.mount")
	if n := node(); n["status"] != "ok" || n["text"] != "mounted" {
		t.Errorf("after the fix: %v", n)
	}
	view := shellView(p, l, state)
	entry := engine.AsMap(engine.Items(view, "history")[1])
	table := engine.Map(entry, "table")
	if rows := engine.Items(table, "rows"); len(rows) != 2 || entry["show"] != nil {
		t.Errorf("the table of a command: %v", entry)
	}
	if last := engine.AsMap(engine.Items(view, "history")[3]); last["consequence"] == nil {
		t.Errorf("a change says what it did: %v", last)
	}
}

func TestAPipeShowsWhatEachStagePassedOn(t *testing.T) {
	l := shellLab(engine.Obj{"/home/ana/a": "x 1\ny 2\nx 3\n"})
	_, step := run(t, l, Default(), cmd("cat a | grep x | wc -l"))
	entry := engine.AsMap(engine.Items(shellView(Default(), l, step.State), "history")[0])
	stages := engine.Items(entry, "stages")
	if len(stages) != 3 {
		t.Fatalf("%v", entry)
	}
	first, second := engine.AsMap(stages[0]), engine.AsMap(stages[1])
	if first["received"] != nil || first["passed"] != 3.0 || second["received"] != 3.0 || second["passed"] != 2.0 || second["preview"] != "x 1\nx 3\n" {
		t.Errorf("%v", stages)
	}
}

func TestAnOptionalTaskNeverHoldsTheLabBackAndTheReviewKeepsItsSecret(t *testing.T) {
	_, def, l := systemLab(t)
	p := Default()
	state := p.Start(l)
	var step Step
	for _, a := range def.Solutions[1].Actions { // leaves the optional backup out
		var err error
		if step, err = p.Step(l, state, a); err != nil {
			t.Fatal(err)
		}
		state = step.State
	}
	if !step.Complete || engine.Contains(step.Passed, "backup") {
		t.Fatalf("complete=%v passed=%v", step.Complete, step.Passed)
	}
	debrief := p.Debrief(l, state)
	raw, _ := json.Marshal(debrief)
	if strings.Contains(string(raw), "With a backup") {
		t.Error("the review tells why an optional task matters before it is solved")
	}
	review := engine.Items(debrief, "review")
	if len(review) != 4 {
		t.Fatalf("%v", review)
	}
	fix := engine.AsMap(review[2])
	if how := engine.Map(fix, "how"); how["text"] != "sudo systemctl restart shared.mount" || how["by"] != "command" || fix["why"] == nil {
		t.Errorf("%v", fix)
	}
	for _, c := range []string{"sudo cp /etc/hosts /etc/hosts.bak", "cat /etc/hosts.bak"} {
		step, _ = p.Step(l, state, cmd(c))
		state = step.State
	}
	p.refreshReview(l, state, debrief)
	if len(engine.Items(debrief, "review")) != 5 {
		t.Errorf("a task solved later joins the review: %v", debrief["review"])
	}
}

func TestTheTaskMapNeverRestartsAnAttempt(t *testing.T) {
	_, _, l := systemLab(t)
	bare := engine.Clone(l.Scenario)
	delete(bare, "phases")
	for _, c := range engine.Items(bare, "checkpoints") {
		for _, field := range []string{"phase", "type", "optional", "after", "why"} {
			delete(engine.AsMap(c), field)
		}
	}
	if breakingKey(l.Engine, bare) != breakingKey(l.Engine, l.Scenario) {
		t.Error("the task map's fields are words about the tasks, not state (D75, D118)")
	}
	other := engine.Clone(l.Scenario)
	engine.Map(engine.Map(other, "vars"), "mount")["initial"] = "mounted"
	if breakingKey(l.Engine, other) == breakingKey(l.Engine, l.Scenario) {
		t.Error("a changed system restarts")
	}
}

// A learner's attempt from before the task map has no `solved`: it goes on, and its review says what it can.
func TestAnAttemptFromBeforeTheTaskMapGoesOn(t *testing.T) {
	def, _ := loadLab(t, "investigate-a-suspicious-login")
	l := Lab{Engine: def.Engine, Scenario: def.Scenario}
	p := Default()
	state := engine.Obj{"engine": engine.Obj{"cwd": "/home/analyst", "read": engine.List{"/var/log/auth.log"}, "history": engine.List{engine.Obj{"command": "pwd", "output": "/home/analyst", "error": false}}}, "answers": engine.Obj{}, "tries": engine.Obj{}}
	step, err := p.Step(l, state, engine.Obj{"type": "answer", "checkpoint": "account", "value": "deploy"})
	if err != nil || len(step.Passed) != 2 {
		t.Fatalf("%v %v", step.Passed, err)
	}
	first := engine.AsMap(engine.Items(p.Debrief(l, step.State), "review")[0])
	if first["checkpoint"] != "read-auth-log" || first["how"] != nil {
		t.Errorf("%v", first)
	}
}

// Every lab with a system, played through each solution: until it is complete no response holds a
// discovery not made, a consequence not caused, a `why`, or anything of the definition itself. A
// decoy can be undone: after it, a solution still completes the lab.
func TestNoLabTellsWhatTheLearnerHasNotFoundAndEveryDecoyCanBeUndone(t *testing.T) {
	p := Default()
	svc := &Service{provider: p}
	defs := map[string]Definition{}
	_, defs["the example"], _ = systemLab(t)
	files, _ := fs.Glob(contentfiles.FS, "labs/*.yaml")
	for _, f := range files {
		raw, _ := fs.ReadFile(contentfiles.FS, f)
		data, err := yamlx.Generic(raw)
		if err != nil {
			t.Fatal(err)
		}
		if def := FromContent(data.(map[string]any)); len(engine.Items(def.Scenario, "commands")) > 0 {
			defs[f] = def
		}
	}
	for name, def := range defs {
		l := lab{scenario: def.Scenario}
		l.Engine = def.Engine
		labels := engine.Map(def.Scenario, "discoveries")
		play := func(state engine.Obj, actions []engine.Obj, each func(state engine.Obj, step Step)) (engine.Obj, bool) {
			done := false
			for _, a := range actions {
				step, err := p.Step(l.run(), state, a)
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				state, done = step.State, done || step.Complete
				if each != nil && !done {
					each(state, step)
				}
			}
			return state, done
		}
		look := func(state engine.Obj, step Step) {
			at := attempt{ID: 1, State: state, Passed: step.Passed, ActionCount: 1}
			raw, _ := json.Marshal([]any{svc.detail(l, &at), step.Output})
			seen := string(raw)
			found := engine.Strings(engine.Map(state, "engine"), "found")
			for id, label := range labels {
				if engine.Contains(found, id) {
					continue
				}
				quoted, _ := json.Marshal(label)
				if strings.Contains(seen, strings.Trim(string(quoted), `"`)) {
					t.Errorf("%s: a response tells %q before it is found", name, id)
				}
			}
			for _, c := range engine.Items(def.Scenario, "checkpoints") {
				cp := engine.AsMap(c)
				for _, secret := range []string{engine.Str(cp, "why"), engine.Str(cp, "explanation")} {
					quoted, _ := json.Marshal(secret)
					if secret != "" && strings.Contains(seen, strings.Trim(string(quoted), `"`)) {
						t.Errorf("%s: a response tells why %s matters before completion", name, cp["id"])
					}
				}
			}
			for _, field := range []string{`"outcomes"`, `"vars"`, `"facts"`, `"hidden_until"`, `"status_after"`, `"discoveries"`, `"reveals"`, `"when"`, `"solved"`, `"values"`} {
				if strings.Contains(seen, field) {
					t.Errorf("%s: a response holds %s", name, field)
				}
			}
		}
		look(p.Start(l.run()), Step{})
		for _, s := range def.Solutions {
			if _, done := play(p.Start(l.run()), s.Actions, look); !done {
				t.Errorf("%s: %q does not complete the lab", name, s.Name)
			}
		}
		// Whoever repairs first and looks afterwards can still find everything out.
		for _, s := range def.Solutions {
			state := p.Start(l.run())
			for _, a := range s.Actions {
				step, err := p.Step(l.run(), engine.Clone(state), a)
				if err != nil {
					t.Fatal(err)
				}
				before, after := engine.Map(state, "engine"), engine.Map(step.State, "engine")
				if !reflect.DeepEqual(before["vars"], after["vars"]) || !reflect.DeepEqual(before["files"], after["files"]) {
					state = step.State
				}
			}
			completed := false
			for _, other := range def.Solutions {
				_, done := play(engine.Clone(state), other.Actions, nil)
				completed = completed || done
			}
			if !completed {
				t.Errorf("%s: after only the repairs of %q, no solution completes the lab", name, s.Name)
			}
		}
		for _, d := range def.Decoys {
			state, _ := play(p.Start(l.run()), d.Actions, look)
			undone := false
			for _, s := range def.Solutions {
				_, done := play(engine.Clone(state), s.Actions, nil)
				undone = undone || done
			}
			if !undone {
				t.Errorf("%s: after the decoy %q no solution completes the lab", name, d.Name)
			}
		}
	}
}

// Words and the drawing of a declared system are not part of an attempt's state, so changing them
// restarts nobody (D75); what a command prints or does still does.
func TestRewordingADeclaredSystemRestartsNobody(t *testing.T) {
	var original struct {
		Scenario engine.Obj `json:"scenario"`
	}
	fixture(t, "linux-shell/system.json", &original)
	key := func(change func(sc engine.Obj)) string {
		sc := engine.Clone(original.Scenario)
		change(sc)
		return breakingKey("linux-shell", sc)
	}
	before := key(func(engine.Obj) {})
	command := func(sc engine.Obj, index int) engine.Obj { return engine.AsMap(engine.Items(sc, "commands")[index]) }
	for name, change := range map[string]func(sc engine.Obj){
		"goal":      func(sc engine.Obj) { command(sc, 0)["goal"] = "Other words" },
		"about":     func(sc engine.Obj) { command(sc, 0)["about"] = "Other words" },
		"option":    func(sc engine.Obj) { engine.AsMap(engine.Items(command(sc, 0), "flags")[0])["means"] = "Other words" },
		"argument":  func(sc engine.Obj) { engine.Map(engine.Map(command(sc, 0), "args"), "host")["means"] = "Other words" },
		"tool":      func(sc engine.Obj) { engine.AsMap(engine.Items(sc, "tools")[0])["about"] = "Other words" },
		"discovery": func(sc engine.Obj) { engine.Map(sc, "discoveries")["mount-failed"] = "Other words" },
		"consequence": func(sc engine.Obj) {
			engine.AsMap(engine.Items(command(sc, 2), "outcomes")[0])["consequence"] = "Other words"
		},
		"picture": func(sc engine.Obj) { delete(sc, "picture") },
	} {
		if key(change) != before {
			t.Errorf("%s: a change of words restarts attempts", name)
		}
	}
	for name, change := range map[string]func(sc engine.Obj){
		"output":    func(sc engine.Obj) { engine.AsMap(engine.Items(command(sc, 0), "outcomes")[0])["output"] = "other" },
		"discovery": func(sc engine.Obj) { engine.Map(sc, "discoveries")["one-more"] = "New" },
		"variable":  func(sc engine.Obj) { engine.Map(engine.Map(sc, "vars"), "mount")["initial"] = "mounted" },
	} {
		if key(change) == before {
			t.Errorf("%s: a real change must restart attempts", name)
		}
	}
}

func labOfFile(t *testing.T, slug string) Lab {
	t.Helper()
	raw, err := fs.ReadFile(contentfiles.FS, "labs/"+slug+".yaml")
	if err != nil {
		t.Fatal(err)
	}
	data, err := yamlx.Generic(raw)
	if err != nil {
		t.Fatal(err)
	}
	def := FromContent(data.(map[string]any))
	return Lab{Engine: def.Engine, Scenario: def.Scenario}
}

// Losing a file must not lose the lab: the shop's handover file is the only place that says whether
// anybody still needs the other web server.
func TestAFileOnlyItTellsIsKeptUntilItWasRead(t *testing.T) {
	l := labOfFile(t, "a-web-shop-is-down")
	p := Default()
	for _, command := range []string{"rm handover.txt", "mv handover.txt x", "truncate -s 0 handover.txt", "echo gone | tee handover.txt", "cp /var/backups/shop.conf handover.txt", "sed -i 's/a/b/' handover.txt"} {
		out, _ := run(t, l, p, cmd(command))
		if out["error"] != true || !strings.Contains(text(out), "until you have read it") {
			t.Errorf("%s: %v", command, out)
		}
	}
	if out, _ := run(t, l, p, cmd("cat handover.txt"), cmd("rm handover.txt")); out["error"] != false {
		t.Errorf("a file that was read is the learner's to remove: %v", out)
	}
	// Reading it in any way counts, also as a copy.
	for _, way := range [][]engine.Obj{{cmd("sed 's/a/b/' handover.txt")}, {cmd("cp handover.txt x"), cmd("cat x")}, {cmd("nano handover.txt")}} {
		if _, step := run(t, l, p, way...); !strings.Contains(fmt.Sprint(step.State), "test-over") {
			t.Errorf("%v did not count as reading the file", way)
		}
	}
}

func TestEditingKeepsLinesAndUnderstandsBasicExpressions(t *testing.T) {
	_, _, l := systemLab(t)
	p := Default()
	for command, want := range map[string]string{
		"sed 's/^/# /' /etc/hosts":                          "# 127.0.0.1 localhost\n# 192.0.2.99 files.example.test",
		"sed 's/\\(local\\)host/x/' /etc/hosts | head -n 1": "127.0.0.1 x",
		"sed 's/9\\+ files/9 x/' /etc/hosts | tail -n 1":    "192.0.2.9 x.example.test",
		"sed -E 's/9+ files/9 x/' /etc/hosts | tail -n 1":   "192.0.2.9 x.example.test",
		"sudo whoami": "root",
		"whoami":      "learner",
		"sudo id":     "uid=0(root) gid=0(root) groups=0(root)",
	} {
		if out, _ := run(t, l, p, cmd(command)); text(out) != want {
			t.Errorf("%s: %q, want %q", command, text(out), want)
		}
	}
	if out, _ := run(t, l, p, cmd("cat notes.txt"), cmd("truncate -s 0 notes.txt"), cmd("echo one | tee -a notes.txt"), cmd("cat notes.txt")); text(out) != "one" {
		t.Errorf("tee -a on an empty file: %q", text(out))
	}
}

func TestALimitThatIsNotANumberMeetsNoRange(t *testing.T) {
	l := labOfFile(t, "a-sale-or-a-flood")
	p := Default()
	command := `gcloud compute security-policies rules create 1000 --security-policy=shop-policy --expression="request.path.startsWith('/search')" --action=throttle --rate-limit-threshold-count=%s --rate-limit-threshold-interval-sec=60 --exceed-action=deny-429 --enforce-on-key=IP`
	for _, count := range []string{"NaN", "Inf", "many"} {
		if out, _ := run(t, l, p, cmd(fmt.Sprintf(command, count))); out["error"] != true {
			t.Errorf("%s: %v", count, out)
		}
	}
}

// Which limits are right follows from the lab's own table: a customer sends 25 requests a minute, 2 of
// them searches, and the flood 508.
func TestTheFloodLabJudgesALimitByItsOwnNumbers(t *testing.T) {
	l := labOfFile(t, "a-sale-or-a-flood")
	p := Default()
	limit := func(match, count string) engine.Obj {
		return cmd("gcloud compute security-policies rules create 1000 --security-policy=shop-policy " + match + " --action=throttle --rate-limit-threshold-count=" + count + " --rate-limit-threshold-interval-sec=60 --exceed-action=deny-429 --enforce-on-key=IP")
	}
	const search, all = `--expression="request.path.startsWith('/search')"`, `--src-ip-ranges='*'`
	for _, c := range []struct {
		match, count string
		protects     bool
	}{
		{search, "5", false}, {search, "10", true}, {search, "450", true}, {search, "600", false},
		{all, "30", false}, {all, "100", true}, {all, "450", true}, {all, "600", false},
	} {
		_, step := run(t, l, p, limit(c.match, c.count))
		if slices.Contains(step.Passed, "protect-shop") != c.protects {
			t.Errorf("%s %s: passed %v", c.match, c.count, step.Passed)
		}
		// Changing the limit judges it in the same way.
		_, step = run(t, l, p, limit(c.match, "20"), cmd("gcloud compute security-policies rules update 1000 --security-policy=shop-policy --rate-limit-threshold-count="+c.count))
		if slices.Contains(step.Passed, "protect-shop") != c.protects {
			t.Errorf("update %s %s: passed %v", c.match, c.count, step.Passed)
		}
	}
}

// An evidence lab that is complete still keeps what an open optional task asks for.
func TestTheEvidenceReviewKeepsTheIndicatorsOfAnOpenOptionalTask(t *testing.T) {
	l := Lab{Engine: "evidence-review", Scenario: engine.Obj{
		"indicators": engine.List{
			engine.Obj{"id": "sender", "title": "A false sender", "explanation": "The domain is wrong.", "lines": engine.List{engine.Obj{"artifact": "mail", "view": "text", "line": float64(1)}}},
			engine.Obj{"id": "link", "title": "A false link", "explanation": "It leads elsewhere.", "lines": engine.List{engine.Obj{"artifact": "mail", "view": "text", "line": float64(2)}}},
		},
		"checkpoints": engine.List{
			engine.Obj{"id": "first", "kind": "findings", "indicators": engine.List{"sender"}},
			engine.Obj{"id": "second", "kind": "findings", "indicators": engine.List{"link"}, "optional": true},
		},
	}}
	eng := evidence.Engine{}
	ids := func(marks ...any) string {
		out := []string{}
		for _, i := range engine.Items(eng.Debrief(l.Scenario, engine.Obj{"marks": marks}), "indicators") {
			out = append(out, engine.Str(engine.AsMap(i), "id"))
		}
		return strings.Join(out, " ")
	}
	if got := ids("mail:text:1"); got != "sender" {
		t.Errorf("with the optional task open: %q", got)
	}
	if got := ids("mail:text:1", "mail:text:2"); got != "sender link" {
		t.Errorf("with both solved: %q", got)
	}
}

func BenchmarkACommandInTheLargestLab(b *testing.B) {
	raw, _ := fs.ReadFile(contentfiles.FS, "labs/a-sale-or-a-flood.yaml")
	data, _ := yamlx.Generic(raw)
	def := FromContent(data.(map[string]any))
	l, p := Lab{Engine: def.Engine, Scenario: def.Scenario}, Default()
	state := p.Start(l)
	for _, a := range def.Solutions[0].Actions {
		step, err := p.Step(l, state, a)
		if err != nil {
			b.Fatal(err)
		}
		state = step.State
	}
	for b.Loop() {
		if _, err := p.Step(l, state, def.Solutions[0].Actions[0]); err != nil {
			b.Fatal(err)
		}
	}
}
