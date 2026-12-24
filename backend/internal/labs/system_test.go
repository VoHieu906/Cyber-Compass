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

func shellView(provider *Provider, lab Lab, state engine.Obj) engine.Obj {
	eng, _ := provider.Engine(lab.Engine)
	return eng.View(lab.Scenario, engine.Map(state, "engine"))
}

func TestTheSystemExampleWorksAndEveryBrokenCopyIsRefused(t *testing.T) {
	raw, def, _ := systemLab(t)
	validator := NewValidator(Default())
	if report := validator.Check(def, true); !report.OK() {
		t.Fatalf("example:\n%s", strings.Join(report.Messages(), "\n"))
	}
	var cases []invalidCase
	fixture(t, "linux-shell/invalid-system.json", &cases)
	for _, broken := range cases {
		report := validator.Check(FromContent(apply(raw, broken.Set)), false)
		found := false
		for path := range report.Errors {
			found = found || strings.HasPrefix(path, broken.Error)
		}
		if !found {
			t.Errorf("%q should be refused at %s, got %v", broken.Name, broken.Error, report.Messages())
		}
	}
}

func TestACommandReadsTheSystemAndAFixChangesIt(t *testing.T) {
	_, _, lab := systemLab(t)
	provider := Default()
	out, _ := run(t, lab, provider, cmd("ping files.example.test"))
	if out["error"] != true || !strings.Contains(text(out), "4 packets transmitted, 0 received") {
		t.Errorf("before the fix: %v", out)
	}
	fix := []engine.Obj{cmd("sudo sed -i 's/192.0.2.99/192.0.2.20/' /etc/hosts")}
	out, _ = run(t, lab, provider, append(fix, cmd("ping -c 2 files.example.test"))...)
	if out["error"] != false || !strings.Contains(text(out), "2 packets transmitted, 2 received") {
		t.Errorf("after the fix: %v", out)
	}
	// Any way of making the file right counts, and undoing it breaks it again.
	for _, way := range []string{"echo '192.0.2.20 files.example.test' | sudo tee /etc/hosts", "sudo sed -i 's/2\\.99/2.20/g' /etc/hosts"} {
		if out, _ := run(t, lab, provider, cmd(way), cmd("ping files.example.test")); out["error"] != false {
			t.Errorf("%s: %v", way, out)
		}
	}
	out, _ = run(t, lab, provider, cmd("sudo cp /etc/hosts /etc/hosts.bak"), fix[0], cmd("sudo cp /etc/hosts.bak /etc/hosts"), cmd("ping files.example.test"))
	if out["error"] != true {
		t.Errorf("the backup put the old file back: %v", out)
	}
}

func TestOptionsAreReadWhereverTheyStandAndAWrongOneIsExplained(t *testing.T) {
	_, _, lab := systemLab(t)
	provider := Default()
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
		if out, _ := run(t, lab, provider, cmd(command)); !strings.Contains(text(out), want) {
			t.Errorf("%q: %q, want %q", command, text(out), want)
		}
	}
}

func TestAnOptionThatIsADigitWorksOnlyWhereItIsDeclared(t *testing.T) {
	raw, _, _ := systemLab(t)
	declared := apply(raw, map[string]any{"scenario.commands.0.flags": []any{map[string]any{"names": []any{"-4"}, "means": "only IPv4"}}, "scenario.commands.0.args.count": map[string]any{"default": "4"}})
	def := FromContent(declared)
	lab := Lab{Engine: def.Engine, Scenario: def.Scenario}
	if out, _ := run(t, lab, Default(), cmd("ping -4 192.0.2.20")); out["error"] != false {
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
	lab := Lab{Engine: def.Engine, Scenario: def.Scenario}
	for command, want := range map[string]string{"sudo systemctl list-units": "all of it", "systemctl list-units": "part of it"} {
		if out, _ := run(t, lab, Default(), cmd(command)); text(out) != want {
			t.Errorf("%s: %q", command, text(out))
		}
	}
}

func TestThePictureFillsInWhatIsTrueNow(t *testing.T) {
	raw, _, _ := systemLab(t)
	def := FromContent(apply(raw, map[string]any{"scenario.picture.nodes.1.states.1.text": "{{mount}}"}))
	lab := Lab{Engine: def.Engine, Scenario: def.Scenario}
	_, state := run(t, lab, Default(), cmd("cat notes.txt"), cmd("systemctl list-units"))
	node := engine.AsMap(engine.Items(engine.Map(shellView(Default(), lab, state.State), "picture"), "nodes")[1])
	if node["text"] != "failed" {
		t.Errorf("%v", node)
	}
}

func TestTheEditorSavesWhatItIsAllowedTo(t *testing.T) {
	_, _, lab := systemLab(t)
	provider := Default()
	out, _ := run(t, lab, provider, cmd("nano /etc/hosts"))
	if edit := engine.Map(out, "edit"); edit["read_only"] != true || !strings.Contains(engine.Str(edit, "text"), "192.0.2.99") {
		t.Errorf("%v", out)
	}
	write := func(path string, sudo bool) engine.Obj {
		return engine.Obj{"type": "write", "path": path, "text": "192.0.2.20 files.example.test\n", "sudo": sudo}
	}
	if out, _ := run(t, lab, provider, write("/etc/hosts", false)); out["error"] != true || !strings.Contains(text(out), "Permission denied") {
		t.Errorf("%v", out)
	}
	if out, _ := run(t, lab, provider, write("/etc/hosts", true), cmd("cat /etc/hosts")); text(out) != "192.0.2.20 files.example.test" {
		t.Errorf("%v", out)
	}
	for _, bad := range []engine.Obj{write("etc/hosts", true), write("/etc", true), write("/none/x", true), {"type": "write", "path": "/tmp/x"}, {"type": "write", "path": "/etc/hosts", "text": strings.Repeat("x", 6001), "sudo": true}} {
		if _, err := provider.Step(lab, provider.Start(lab), bad); err == nil {
			t.Errorf("%v must be refused", bad["path"])
		}
	}
	// A lab without `writable` keeps its files: the action does not exist there.
	readOnly := shellLab(engine.Obj{"/home/ana/a": "x\n"})
	if _, err := provider.Step(readOnly, provider.Start(readOnly), engine.Obj{"type": "write", "path": "/home/ana/a", "text": "y"}); err == nil {
		t.Error("a read-only lab must refuse a write")
	}
}

func TestWhatIsWrittenAndRememberedStaysWithinTheAttempt(t *testing.T) {
	_, _, lab := systemLab(t)
	provider := Default()
	state := provider.Start(lab)
	refused := false
	for index := range 12 {
		step, err := provider.Step(lab, state, engine.Obj{"type": "write", "path": "/home/learner/f" + string(rune('a'+index)), "text": strings.Repeat("x", 6000)})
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
		step, err := provider.Step(lab, state, cmd("cat fa | cat | cat | cat | cat"))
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
	if out, _ := run(t, big, provider, cmd("sed 's/a/"+strings.Repeat("b", 400)+"/g' a")); len(text(out)) > engine.MaxOutputBytes+100 {
		t.Errorf("%d bytes", len(text(out)))
	}
}

func TestThePictureShowsOnlyWhatWasFoundAndFollowsAFix(t *testing.T) {
	_, _, lab := systemLab(t)
	provider := Default()
	state := provider.Start(lab)
	node := func() engine.Obj {
		return engine.AsMap(engine.Items(engine.Map(shellView(provider, lab, state), "picture"), "nodes")[1])
	}
	act := func(command string) {
		step, err := provider.Step(lab, state, cmd(command))
		if err != nil {
			t.Fatal(err)
		}
		state = step.State
	}
	if shown := node(); shown["label"] != nil || shown["icon"] != nil || shown["status"] != "unknown" || shown["id"] != "n2" {
		t.Errorf("undiscovered: %v", shown)
	}
	act("cat notes.txt")
	if shown := node(); shown["label"] != "File server" || shown["status"] != "unknown" || shown["text"] != nil {
		t.Errorf("known by name only: %v", shown)
	}
	act("systemctl list-units")
	if shown := node(); shown["status"] != "bad" {
		t.Errorf("found broken: %v", shown)
	}
	act("sudo sed -i 's/2.99/2.20/' /etc/hosts")
	act("sudo systemctl restart shared.mount")
	if shown := node(); shown["status"] != "ok" || shown["text"] != "mounted" {
		t.Errorf("after the fix: %v", shown)
	}
	view := shellView(provider, lab, state)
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
	lab := shellLab(engine.Obj{"/home/ana/a": "x 1\ny 2\nx 3\n"})
	_, step := run(t, lab, Default(), cmd("cat a | grep x | wc -l"))
	entry := engine.AsMap(engine.Items(shellView(Default(), lab, step.State), "history")[0])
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
	_, def, lab := systemLab(t)
	provider := Default()
	state := provider.Start(lab)
	var step Step
	for _, action := range def.Solutions[1].Actions { // leaves the optional backup out
		var err error
		if step, err = provider.Step(lab, state, action); err != nil {
			t.Fatal(err)
		}
		state = step.State
	}
	if !step.Complete || engine.Contains(step.Passed, "backup") {
		t.Fatalf("complete=%v passed=%v", step.Complete, step.Passed)
	}
	debrief := provider.Debrief(lab, state)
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
	for _, command := range []string{"sudo cp /etc/hosts /etc/hosts.bak", "cat /etc/hosts.bak"} {
		step, _ = provider.Step(lab, state, cmd(command))
		state = step.State
	}
	provider.refreshReview(lab, state, debrief)
	if len(engine.Items(debrief, "review")) != 5 {
		t.Errorf("a task solved later joins the review: %v", debrief["review"])
	}
}

func TestTheTaskMapNeverRestartsAnAttempt(t *testing.T) {
	_, _, lab := systemLab(t)
	bare := engine.Clone(lab.Scenario)
	delete(bare, "phases")
	for _, item := range engine.Items(bare, "checkpoints") {
		for _, field := range []string{"phase", "type", "optional", "after", "why"} {
			delete(engine.AsMap(item), field)
		}
	}
	if breakingKey(lab.Engine, bare) != breakingKey(lab.Engine, lab.Scenario) {
		t.Error("the task map's fields are words about the tasks, not state (D75, D118)")
	}
	other := engine.Clone(lab.Scenario)
	engine.Map(engine.Map(other, "vars"), "mount")["initial"] = "mounted"
	if breakingKey(lab.Engine, other) == breakingKey(lab.Engine, lab.Scenario) {
		t.Error("a changed system restarts")
	}
}

// A learner's attempt from before the task map has no `solved`: it goes on, and its review says what it can.
func TestAnAttemptFromBeforeTheTaskMapGoesOn(t *testing.T) {
	def, _ := loadLab(t, "investigate-a-suspicious-login")
	lab := Lab{Engine: def.Engine, Scenario: def.Scenario}
	provider := Default()
	state := engine.Obj{"engine": engine.Obj{"cwd": "/home/analyst", "read": engine.List{"/var/log/auth.log"}, "history": engine.List{engine.Obj{"command": "pwd", "output": "/home/analyst", "error": false}}}, "answers": engine.Obj{}, "tries": engine.Obj{}}
	step, err := provider.Step(lab, state, engine.Obj{"type": "answer", "checkpoint": "account", "value": "deploy"})
	if err != nil || len(step.Passed) != 2 {
		t.Fatalf("%v %v", step.Passed, err)
	}
	first := engine.AsMap(engine.Items(provider.Debrief(lab, step.State), "review")[0])
	if first["checkpoint"] != "read-auth-log" || first["how"] != nil {
		t.Errorf("%v", first)
	}
}

// Every lab with a system, played through each solution: until it is complete no response holds a
// discovery not made, a consequence not caused, a `why`, or anything of the definition itself. A
// decoy can be undone: after it, a solution still completes the lab.
func TestNoLabTellsWhatTheLearnerHasNotFoundAndEveryDecoyCanBeUndone(t *testing.T) {
	provider := Default()
	svc := &Service{provider: provider}
	defs := map[string]Definition{}
	_, defs["the example"], _ = systemLab(t)
	files, _ := fs.Glob(contentfiles.FS, "labs/*.yaml")
	for _, file := range files {
		raw, _ := fs.ReadFile(contentfiles.FS, file)
		data, err := yamlx.Generic(raw)
		if err != nil {
			t.Fatal(err)
		}
		if def := FromContent(data.(map[string]any)); len(engine.Items(def.Scenario, "commands")) > 0 {
			defs[file] = def
		}
	}
	for name, def := range defs {
		stored := lab{scenario: def.Scenario}
		stored.Engine = def.Engine
		labels := engine.Map(def.Scenario, "discoveries")
		play := func(state engine.Obj, actions []engine.Obj, each func(state engine.Obj, step Step)) (engine.Obj, bool) {
			done := false
			for _, action := range actions {
				step, err := provider.Step(stored.run(), state, action)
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
			raw, _ := json.Marshal([]any{svc.detail(stored, &at), step.Output})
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
			for _, item := range engine.Items(def.Scenario, "checkpoints") {
				cp := engine.AsMap(item)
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
		look(provider.Start(stored.run()), Step{})
		for _, solution := range def.Solutions {
			if _, done := play(provider.Start(stored.run()), solution.Actions, look); !done {
				t.Errorf("%s: %q does not complete the lab", name, solution.Name)
			}
		}
		// Whoever repairs first and looks afterwards can still find everything out.
		for _, solution := range def.Solutions {
			state := provider.Start(stored.run())
			for _, action := range solution.Actions {
				step, err := provider.Step(stored.run(), engine.Clone(state), action)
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
				t.Errorf("%s: after only the repairs of %q, no solution completes the lab", name, solution.Name)
			}
		}
		for _, decoy := range def.Decoys {
			state, _ := play(provider.Start(stored.run()), decoy.Actions, look)
			undone := false
			for _, solution := range def.Solutions {
				_, done := play(engine.Clone(state), solution.Actions, nil)
				undone = undone || done
			}
			if !undone {
				t.Errorf("%s: after the decoy %q no solution completes the lab", name, decoy.Name)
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
	lab := labOfFile(t, "a-web-shop-is-down")
	provider := Default()
	for _, command := range []string{"rm handover.txt", "mv handover.txt x", "truncate -s 0 handover.txt", "echo gone | tee handover.txt", "cp /var/backups/shop.conf handover.txt", "sed -i 's/a/b/' handover.txt"} {
		out, _ := run(t, lab, provider, cmd(command))
		if out["error"] != true || !strings.Contains(text(out), "until you have read it") {
			t.Errorf("%s: %v", command, out)
		}
	}
	if out, _ := run(t, lab, provider, cmd("cat handover.txt"), cmd("rm handover.txt")); out["error"] != false {
		t.Errorf("a file that was read is the learner's to remove: %v", out)
	}
	// Reading it in any way counts, also as a copy.
	for _, way := range [][]engine.Obj{{cmd("sed 's/a/b/' handover.txt")}, {cmd("cp handover.txt x"), cmd("cat x")}, {cmd("nano handover.txt")}} {
		if _, step := run(t, lab, provider, way...); !strings.Contains(fmt.Sprint(step.State), "test-over") {
			t.Errorf("%v did not count as reading the file", way)
		}
	}
}

func TestEditingKeepsLinesAndUnderstandsBasicExpressions(t *testing.T) {
	_, _, lab := systemLab(t)
	provider := Default()
	for command, want := range map[string]string{
		"sed 's/^/# /' /etc/hosts":                          "# 127.0.0.1 localhost\n# 192.0.2.99 files.example.test",
		"sed 's/\\(local\\)host/x/' /etc/hosts | head -n 1": "127.0.0.1 x",
		"sed 's/9\\+ files/9 x/' /etc/hosts | tail -n 1":    "192.0.2.9 x.example.test",
		"sed -E 's/9+ files/9 x/' /etc/hosts | tail -n 1":   "192.0.2.9 x.example.test",
		"sudo whoami": "root",
		"whoami":      "learner",
		"sudo id":     "uid=0(root) gid=0(root) groups=0(root)",
	} {
		if out, _ := run(t, lab, provider, cmd(command)); text(out) != want {
			t.Errorf("%s: %q, want %q", command, text(out), want)
		}
	}
	if out, _ := run(t, lab, provider, cmd("cat notes.txt"), cmd("truncate -s 0 notes.txt"), cmd("echo one | tee -a notes.txt"), cmd("cat notes.txt")); text(out) != "one" {
		t.Errorf("tee -a on an empty file: %q", text(out))
	}
}

func TestALimitThatIsNotANumberMeetsNoRange(t *testing.T) {
	lab := labOfFile(t, "a-sale-or-a-flood")
	provider := Default()
	command := `gcloud compute security-policies rules create 1000 --security-policy=shop-policy --expression="request.path.startsWith('/search')" --action=throttle --rate-limit-threshold-count=%s --rate-limit-threshold-interval-sec=60 --exceed-action=deny-429 --enforce-on-key=IP`
	for _, count := range []string{"NaN", "Inf", "many"} {
		if out, _ := run(t, lab, provider, cmd(fmt.Sprintf(command, count))); out["error"] != true {
			t.Errorf("%s: %v", count, out)
		}
	}
}

// Which limits are right follows from the lab's own table: a customer sends 25 requests a minute, 2 of
// them searches, and the flood 508.
func TestTheFloodLabJudgesALimitByItsOwnNumbers(t *testing.T) {
	lab := labOfFile(t, "a-sale-or-a-flood")
	provider := Default()
	limit := func(match, count string) engine.Obj {
		return cmd("gcloud compute security-policies rules create 1000 --security-policy=shop-policy " + match + " --action=throttle --rate-limit-threshold-count=" + count + " --rate-limit-threshold-interval-sec=60 --exceed-action=deny-429 --enforce-on-key=IP")
	}
	const search, all = `--expression="request.path.startsWith('/search')"`, `--src-ip-ranges='*'`
	for _, example := range []struct {
		match, count string
		protects     bool
	}{
		{search, "5", false}, {search, "10", true}, {search, "450", true}, {search, "600", false},
		{all, "30", false}, {all, "100", true}, {all, "450", true}, {all, "600", false},
	} {
		_, step := run(t, lab, provider, limit(example.match, example.count))
		if slices.Contains(step.Passed, "protect-shop") != example.protects {
			t.Errorf("%s %s: passed %v", example.match, example.count, step.Passed)
		}
		// Changing the limit judges it in the same way.
		_, step = run(t, lab, provider, limit(example.match, "20"), cmd("gcloud compute security-policies rules update 1000 --security-policy=shop-policy --rate-limit-threshold-count="+example.count))
		if slices.Contains(step.Passed, "protect-shop") != example.protects {
			t.Errorf("update %s %s: passed %v", example.match, example.count, step.Passed)
		}
	}
}

// An evidence lab that is complete still keeps what an open optional task asks for.
func TestTheEvidenceReviewKeepsTheIndicatorsOfAnOpenOptionalTask(t *testing.T) {
	lab := Lab{Engine: "evidence-review", Scenario: engine.Obj{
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
		for _, item := range engine.Items(eng.Debrief(lab.Scenario, engine.Obj{"marks": marks}), "indicators") {
			out = append(out, engine.Str(engine.AsMap(item), "id"))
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
	lab, provider := Lab{Engine: def.Engine, Scenario: def.Scenario}, Default()
	state := provider.Start(lab)
	for _, action := range def.Solutions[0].Actions {
		step, err := provider.Step(lab, state, action)
		if err != nil {
			b.Fatal(err)
		}
		state = step.State
	}
	for b.Loop() {
		if _, err := provider.Step(lab, state, def.Solutions[0].Actions[0]); err != nil {
			b.Fatal(err)
		}
	}
}
