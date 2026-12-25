// Package shell simulates a Linux shell over a virtual file system (ARCHITECTURE §7, §7.1, §7.4).
// Files are a map of absolute path to text in the scenario; nothing touches the real file system
// and no process runs. Supported: pwd, ls, cd, cat, head, tail, grep, wc, sort, uniq, cut, find,
// echo, whoami, id, hostname, help, clear, with up to five `|` stages. A scenario may also declare a
// system whose commands read it and change it (system.go) and let files be changed (edit.go).
//
// Checkpoint kinds: `read`, the learner has read {path} with cat, head, tail, grep or wc;
// `discover`, they have found out what `found` lists; `state`, the system is as `when` says now.
package shell

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"cybercompass/internal/labs/engine"
)

// unavailable are tools people reach for that this lab does not offer, with a reason instead of
// "not found".
var unavailable = []string{"rm", "mv", "cp", "touch", "mkdir", "chmod", "chown", "sudo", "su", "nano", "vi", "vim", "curl", "wget", "ssh", "python", "python3", "bash", "sh", "kill", "awk", "sed", "less", "more"}

var commands = []string{"pwd", "ls", "cd", "cat", "head", "tail", "grep", "wc", "sort", "uniq", "cut", "find", "echo", "whoami", "id", "hostname", "help", "clear"}

const (
	historyKept        = 40
	historyOutputBytes = 4096
	historyBytes       = 160 * 1024 // the whole transcript, of the 256 KB an attempt may hold
	maxFilesBytes      = 128 * 1024
	// maxWork bounds what one stage reads: a file named many times cannot multiply into an hour of work.
	maxWork = 1 << 20
)

// Engine is the linux-shell engine.
type Engine struct{}

// Key implements engine.Engine.
func (Engine) Key() string { return "linux-shell" }

// Description implements engine.Engine.
func (Engine) Description() string {
	return strings.NewReplacer("{chars}", strconv.Itoa(engine.MaxCommandLength), "{stages}", strconv.Itoa(engine.MaxPipeStages), "{edit}", strconv.Itoa(maxEdit)).Replace("A command line over a virtual system. Nothing runs for real. The learner always has `ls`, `cd`, `cat`, `grep`, `head`, `tail`, `wc`, `sort`, `uniq`, `cut`, `find`, `echo` and simple pipes over the scenario's files, which is enough for log analysis and file investigation. A scenario may also declare a **system**: variables with named values, and the commands of any tool (such as `ip`, `systemctl` or `kubectl`) with what they print in each state and what they change. The learner then finds a cause, repairs it and proves it, with a live picture of the system beside the terminal.\n\nTask kinds:\n- `read`: a file was opened. It is met when the learner has named the file to `cat`, `head`, `tail`, `grep`, `wc`, `sort`, `uniq` or `cut` (or piped from one of those): the file counts as read even when the command then shows nothing of it (`head -n 0 file`) or fails on another file (`cat file missing` marks `file`). `ls` and `find` read nothing.\n- `discover`: the learner has found out what `found` lists (ids of `discoveries`), whichever command or file told them; with `any: true`, one of them is enough.\n- `state`: the system is as `when` says at this moment, whichever fix got it there. A later mistake opens the task again.\n\nActions a solution or decoy sends:\n- `{\"type\": \"command\", \"command\": \"cat notes.txt\"}` runs one command (at most {chars} characters, at most {stages} pipe stages).\n- `{\"type\": \"write\", \"path\": \"/etc/hosts\", \"text\": \"the whole new text\", \"sudo\": true}` saves a file as the editor does (only with `writable`; `sudo` for a file outside the home folder and `/tmp`; at most {edit} bytes).\n- `{\"type\": \"answer\", \"checkpoint\": \"id\", \"value\": \"text\"}` answers an `answer` checkpoint.\n- `{\"type\": \"conclude\", \"checkpoint\": \"id\", \"option\": \"option-id\", \"cited\": [\"evidence-id\"]}` answers a `conclusion` checkpoint. The evidence is the ids of `discoveries` the learner has found.")
}

// CheckpointKinds implements engine.Engine.
func (Engine) CheckpointKinds() []string { return []string{"read", "discover", "state"} }

// ValidateScenario implements engine.Engine.
func (Engine) ValidateScenario(sc engine.Obj) engine.Errors {
	errs := engine.Errors{}
	files := engine.Map(sc, "files")
	size := 0
	for _, p := range sortedKeys(files) {
		if normalize(p, "/", "/") != p || p == "/" {
			errs.Mismatch("files", "invalid_path", "A file path is not usable.", "an absolute path with no . or .. parts and no trailing slash, such as /etc/hostname", fmt.Sprintf("%q", p))
		}
		text, _ := files[p].(string)
		size += len(text)
	}
	if size > maxFilesBytes {
		errs.Mismatch("files", "too_large", "The files hold too much text in total.", fmt.Sprintf("at most %d KB", maxFilesBytes/1024), fmt.Sprintf("%d KB", (size+1023)/1024))
	}
	dirs := dirsOf(sc)
	for _, field := range []string{"home", "cwd"} {
		if !dirs[engine.Str(sc, field)] {
			errs.Mismatch(field, "unknown_reference", field+" is not a directory of the scenario.", "a directory that is the parent of one of the files", fmt.Sprintf("%q", engine.Str(sc, field)))
		}
	}
	for i, c := range engine.Items(sc, "checkpoints") {
		cp := engine.AsMap(c)
		if known := (&checker{sc: sc}); engine.Str(cp, "kind") == "read" && !known.fileMayExist(engine.Str(cp, "path")) {
			errs.Mismatch(engine.Path("checkpoints", i, "path"), "unknown_reference", "A read checkpoint names a file that is not in the scenario.", "the path of one of the files", fmt.Sprintf("%q", engine.Str(cp, "path")))
		}
	}
	systemProblems(sc, errs)
	return errs
}

// CitableIDs implements engine.Engine: what can be found out in the lab.
func (Engine) CitableIDs(sc engine.Obj) []string { return sortedKeys(engine.Map(sc, "discoveries")) }

// Citable implements engine.Engine: what the learner has found out so far.
func (Engine) Citable(sc, state engine.Obj) []engine.Citable {
	var out []engine.Citable
	labels := engine.Map(sc, "discoveries")
	for _, id := range engine.Strings(state, "found") {
		if label, ok := labels[id].(string); ok {
			out = append(out, engine.Citable{ID: id, Label: label})
		}
	}
	return out
}

// Debrief implements engine.Engine.
func (Engine) Debrief(_, _ engine.Obj) engine.Obj { return nil }

// InitialState implements engine.Engine.
func (Engine) InitialState(sc engine.Obj) engine.Obj {
	state := engine.Obj{"cwd": sc["cwd"], "read": engine.List{}, "history": engine.List{}}
	if isSystem(sc) {
		vars := engine.Obj{}
		for id, def := range engine.Map(sc, "vars") {
			vars[id] = engine.AsMap(def)["initial"]
		}
		state["vars"], state["files"], state["found"] = vars, engine.Obj{}, engine.List{}
	}
	return state
}

// Apply implements engine.Engine.
func (Engine) Apply(sc, state, action engine.Obj) (engine.Result, error) {
	now := withFiles(sc, state)
	if engine.Str(action, "type") == "write" && sc["writable"] == true {
		text, isErr, err := write(now, state, action)
		if err != nil {
			return engine.Result{}, err
		}
		remember(state, engine.Obj{"command": "nano " + engine.Str(action, "path"), "output": text, "error": isErr})
		return engine.Result{State: state, Output: engine.Obj{"text": text, "error": isErr}}, nil
	}
	cmd, isStr := action["command"].(string)
	if engine.Str(action, "type") != "command" || !isStr {
		return engine.Result{}, engine.Reject("Send a command.")
	}
	command := strings.Trim(cmd, " \t\n\r\x00\x0b")
	stages, msg := parse(command)
	r := ran{}
	switch {
	case msg != "":
		r.text, r.failed = msg, true
	case len(stages) == 0:
	case stages[0][0] == "clear" && len(stages) == 1:
		state["history"] = engine.List{}
		return engine.Result{State: state, Output: engine.Obj{"text": "", "error": false, "clear": true}}, nil
	default:
		r = pipeline(now, state, stages)
		r.text = engine.CapOutput(r.text, "[output truncated at 64 KB]")
	}
	output := engine.Obj{"text": r.text, "error": r.failed}
	entry := engine.Obj{"command": cutRunes(command, engine.MaxCommandLength), "output": cutBytes(r.text, historyOutputBytes), "error": r.failed}
	if r.editor != nil {
		output["edit"] = r.editor
	}
	if r.consequence != "" {
		entry["consequence"], entry["harm"] = r.consequence, r.harm
	}
	if len(r.stages) > 1 {
		entry["stages"] = r.stages
	}
	if r.show != nil && !r.failed {
		entry["show"] = engine.Clone(engine.Obj{"as": r.show.As, "unit": r.show.Unit, "columns": engine.ToList(r.show.Columns)})
	}
	remember(state, entry)
	return engine.Result{State: state, Output: output}, nil
}

// remember adds a command to the transcript. The oldest go first, by number and by size: a long lab
// must never fill the attempt's state and leave the learner stuck.
func remember(state, entry engine.Obj) {
	history := append(engine.Items(state, "history"), entry)
	if len(history) > historyKept {
		history = history[len(history)-historyKept:]
	}
	for len(history) > 1 && engine.Size(history) > historyBytes {
		history = history[1:]
	}
	state["history"] = history
}

// CheckpointPassed implements engine.Engine.
func (Engine) CheckpointPassed(sc, state, cp engine.Obj) bool {
	switch engine.Str(cp, "kind") {
	case "read":
		return slices.Contains(engine.Strings(state, "read"), engine.Str(cp, "path"))
	case "discover":
		found := engine.Strings(state, "found")
		need, have := engine.Strings(cp, "found"), 0
		for _, id := range need {
			if slices.Contains(found, id) {
				have++
			}
		}
		if cp["any"] == true {
			return have > 0
		}
		return have == len(need)
	case "state":
		return holds(engine.Map(cp, "when"), values(sc, state), nil)
	}
	return false
}

// PublicScenario implements engine.Engine.
func (Engine) PublicScenario(sc engine.Obj) engine.Obj {
	names := slices.Clone(commands)
	if sc["writable"] == true {
		names = append(names, fileCommands...)
	}
	names = append(names, systemOf(sc).toolNames()...)
	return engine.Obj{"hostname": sc["hostname"], "user": sc["user"], "commands": engine.ToList(names), "toolbox": toolbox(sc), "changes": isSystem(sc), "sudo": sc["sudo"] == true}
}

// View implements engine.Engine.
func (Engine) View(sc, state engine.Obj) engine.Obj {
	history := engine.List{}
	for _, h := range engine.Items(state, "history") {
		entry := engine.Obj{}
		for k, v := range engine.AsMap(h) {
			entry[k] = v
		}
		delete(entry, "show")
		if table := drawn(engine.AsMap(h)); table != nil {
			entry["table"] = table
		}
		history = append(history, entry)
	}
	view := engine.Obj{"cwd": state["cwd"], "prompt": prompt(sc, engine.Str(state, "cwd")), "history": history}
	if p := picture(sc, state); p != nil {
		view["picture"] = p
	}
	if labels := engine.Map(sc, "discoveries"); labels != nil {
		known := engine.List{}
		for _, id := range engine.Strings(state, "found") {
			if label, ok := labels[id].(string); ok {
				known = append(known, label)
			}
		}
		view["known"] = known
	}
	return view
}

// ran is what a command line did.
type ran struct {
	text        string
	failed      bool
	consequence string
	harm        bool
	show        *show
	stages      engine.List
	editor      engine.Obj
}

const stagePreviewBytes = 240

// pipeline runs the stages, feeding each one's output to the next. The first error stops it.
func pipeline(sc, state engine.Obj, stages [][]string) ran {
	var stdin *string
	var out ran
	var sys *system
	if isSystem(sc) {
		s := systemOf(sc)
		sys = &s
	}
	for i, argv := range stages {
		sc = withFiles(sc, state) // an earlier stage may have changed a file
		root := false
		if sc["sudo"] == true && argv[0] == "sudo" {
			root, argv = true, argv[1:]
			if len(argv) == 0 || isFlag(argv[0]) {
				return ran{text: "sudo: put it in front of one command, for example sudo cat /var/log/syslog", failed: true}
			}
		}
		name, args := argv[0], argv[1:]
		var result *string
		var errText string
		switch {
		case name == "help" && len(args) > 0 && sys != nil:
			result = ptr(helpFor(sc, *sys, args[0]))
		case sys != nil && slices.Contains(sys.toolNames(), name):
			r := runDeclared(*sys, sc, state, argv, root)
			if r.consequence != "" {
				out.consequence, out.harm = r.consequence, r.harm
			}
			if len(stages) == 1 {
				out.show = r.show
			}
			if r.failed {
				errText = r.text
			}
			result = ptr(strings.TrimRight(r.text, "\n") + "\n")
			if r.text == "" {
				result = ptr("")
			}
		case sc["writable"] == true && slices.Contains([]string{"nano", "vi", "vim"}, name) && len(stages) == 1:
			editor, e := openEditor(name, args, sc, state, root)
			if e == "" {
				return ran{editor: editor}
			}
			errText = e
		case sc["writable"] == true && slices.Contains(fileCommands, name):
			result, errText = edit(name, args, stdin, sc, state, root)
		case slices.Contains(unavailable, name):
			errText = name + ": not available in this lab. " + changesText(sc) + " type help for the commands you can use."
		case !slices.Contains(commands, name):
			errText = name + ": command not found." + suggestion(sc, sys, name) + " Type help for the commands this lab supports."
		default:
			result, errText = run(name, args, stdin, sc, state, root)
		}
		if errText != "" {
			out.text, out.failed = errText, true
			out.stages = nil
			return out
		}
		stage := engine.Obj{"command": strings.Join(stages[i], " "), "received": nil, "passed": float64(strings.Count(*result, "\n")), "preview": cutBytes(*result, stagePreviewBytes)}
		if stdin != nil {
			stage["received"] = float64(strings.Count(*stdin, "\n"))
		}
		out.stages = append(out.stages, stage)
		stdin = result
	}
	if stdin != nil {
		out.text = strings.TrimRight(*stdin, "\n")
	}
	return out
}

func changesText(sc engine.Obj) string {
	if isSystem(sc) {
		return "It is one this lab does not simulate;"
	}
	return "The system is read-only here;"
}

func suggestion(sc engine.Obj, sys *system, name string) string {
	names := slices.Clone(commands)
	if sys != nil {
		names = append(names, sys.toolNames()...)
	}
	if sc["writable"] == true {
		names = append(names, fileCommands...)
	}
	if close := didYouMean(name, names); close != "" {
		return " Did you mean " + close + "?"
	}
	return ""
}

func ptr(s string) *string { return &s }

// readFile records that the learner has read a file, for `read` tasks and for what the file tells.
func readFile(sc, state engine.Obj, p string) {
	if r := engine.Strings(state, "read"); !slices.Contains(r, p) {
		state["read"] = engine.ToList(append(r, p))
	}
	revealRead(sc, state, p)
}

// run runs one command; it returns its output, or an error message.
func run(name string, args []string, stdin *string, sc, state engine.Obj, root bool) (*string, string) {
	files := engine.Map(sc, "files")
	cwd := engine.Str(state, "cwd")
	home := engine.Str(sc, "home")
	resolve := func(p string) string { return normalize(p, cwd, home) }
	dirs := dirsOf(sc)
	// read reads a file argument, recording it for `read` checkpoints.
	read := func(arg string) (string, string) {
		p := resolve(arg)
		if content, ok := files[p].(string); ok {
			readFile(sc, state, p)
			return content, ""
		}
		if dirs[p] {
			return "", name + ": " + arg + ": Is a directory"
		}
		return "", name + ": " + arg + ": No such file or directory"
	}
	// input is the text a filter works on: the named files, else the previous stage's output.
	input := func(operands []string) (string, string) {
		if len(operands) == 0 {
			if stdin == nil {
				return "", name + ": give a file, or pipe output into it"
			}
			return *stdin, ""
		}
		var b strings.Builder
		for _, operand := range operands {
			content, e := read(operand)
			if e != "" {
				return "", e
			}
			b.WriteString(strings.TrimRight(content, "\n") + "\n")
			if b.Len() > maxWork {
				return "", name + ": too much input for this lab (at most 1 MB at once)"
			}
		}
		return b.String(), ""
	}
	user, userID := engine.Str(sc, "user"), 1000
	if root || user == "root" {
		user, userID = "root", 0
	}
	switch name {
	case "pwd":
		return ptr(cwd + "\n"), ""
	case "whoami":
		return ptr(user + "\n"), ""
	case "hostname":
		return ptr(engine.Str(sc, "hostname") + "\n"), ""
	case "id":
		return ptr(fmt.Sprintf("uid=%[1]d(%[2]s) gid=%[1]d(%[2]s) groups=%[1]d(%[2]s)\n", userID, user)), ""
	case "echo":
		return ptr(strings.Join(args, " ") + "\n"), ""
	case "help":
		if isSystem(sc) {
			return ptr(helpAll(sc)), ""
		}
		return ptr("Commands: " + strings.Join(commands, ", ") + ".\nPipes work: grep 'Failed' /var/log/auth.log | wc -l\nThe system is read-only; nothing you type changes it.\n"), ""
	case "cd":
		target := home
		if len(args) > 0 {
			target = args[0]
		}
		if !dirs[resolve(target)] {
			return nil, "cd: " + target + ": No such directory"
		}
		state["cwd"] = resolve(target)
		return ptr(""), ""
	case "ls":
		return ls(sc, args, resolve)
	case "cat":
		text, e := input(args)
		return wrap(text, e)
	case "head", "tail":
		count, operands, e := lineCount(name, args)
		if e != "" {
			return nil, e
		}
		text, e := input(operands)
		if e != "" {
			return nil, e
		}
		lines := linesOf(text)
		if name == "head" {
			return ptr(join(lines[:min(count, len(lines))])), ""
		}
		if count == 0 || count >= len(lines) {
			if count == 0 {
				return ptr(""), ""
			}
			return ptr(join(lines)), ""
		}
		return ptr(join(lines[len(lines)-count:])), ""
	case "grep":
		many := 0
		for _, a := range args {
			if !strings.HasPrefix(a, "-") {
				many++
			}
		}
		return grep(args, input, many > 2)
	case "wc":
		flags, operands, e := flagsOf(args, "lwc")
		if e != "" {
			return nil, "wc: " + e
		}
		text, e := input(operands)
		if e != "" {
			return nil, e
		}
		counts := []struct {
			f string
			n int
		}{{"l", strings.Count(text, "\n")}, {"w", len(strings.Fields(text))}, {"c", len(text)}}
		var shown []string
		for _, c := range counts {
			if len(flags) == 0 || slices.Contains(flags, c.f) {
				shown = append(shown, strconv.Itoa(c.n))
			}
		}
		out := strings.Join(shown, " ")
		if len(operands) > 0 {
			out += " " + strings.Join(operands, " ")
		}
		return ptr(out + "\n"), ""
	case "sort":
		flags, operands, e := flagsOf(args, "rnu")
		if e != "" {
			return nil, "sort: " + e
		}
		text, e := input(operands)
		if e != "" {
			return nil, e
		}
		lines := linesOf(text)
		if slices.Contains(flags, "n") {
			nums := make(map[string]float64, len(lines)) // read each number once, not at every comparison
			for _, l := range lines {
				nums[l] = leadingNumber(l)
			}
			sort.SliceStable(lines, func(i, j int) bool {
				a, b := nums[lines[i]], nums[lines[j]]
				if a != b {
					return a < b
				}
				return lines[i] < lines[j]
			})
		} else {
			sort.SliceStable(lines, func(i, j int) bool { return lines[i] < lines[j] })
		}
		if slices.Contains(flags, "r") {
			slices.Reverse(lines)
		}
		if slices.Contains(flags, "u") {
			seen := make(map[string]bool, len(lines))
			var uniq []string
			for _, l := range lines {
				if !seen[l] {
					seen[l] = true
					uniq = append(uniq, l)
				}
			}
			lines = uniq
		}
		return ptr(join(lines)), ""
	case "uniq":
		flags, operands, e := flagsOf(args, "c")
		if e != "" {
			return nil, "uniq: " + e
		}
		text, e := input(operands)
		if e != "" {
			return nil, e
		}
		type runLine struct {
			line string
			n    int
		}
		var runs []runLine
		for _, l := range linesOf(text) {
			if len(runs) > 0 && runs[len(runs)-1].line == l {
				runs[len(runs)-1].n++
			} else {
				runs = append(runs, runLine{l, 1})
			}
		}
		out := make([]string, len(runs))
		for i, r := range runs {
			out[i] = r.line
			if len(flags) > 0 {
				out[i] = fmt.Sprintf("%7d %s", r.n, r.line)
			}
		}
		return ptr(join(out)), ""
	case "cut":
		return cut(args, input)
	case "find":
		return find(sc, args, resolve, cwd)
	}
	return nil, name + ": command not found"
}

func wrap(text, e string) (*string, string) {
	if e != "" {
		return nil, e
	}
	return &text, ""
}

func grep(args []string, input func([]string) (string, string), manyFiles bool) (*string, string) {
	flags := map[rune]bool{}
	var operands []string
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") && len(operands) == 0 && arg != "-" {
			for _, f := range arg[1:] {
				if !strings.ContainsRune("incvE", f) {
					return nil, fmt.Sprintf("grep: unsupported option -%c (supported: -i -n -c -v -E)", f)
				}
				flags[f] = true
			}
		} else {
			operands = append(operands, arg)
		}
	}
	if len(operands) == 0 {
		return nil, `grep: give a pattern, for example grep "Failed password" /var/log/auth.log`
	}
	pattern, operands := operands[0], operands[1:]
	// Literal matching by default; a regular expression only with -E, through the bounded matcher (§7.1).
	var re *engine.Regex
	if flags['E'] {
		var msg string
		if re, msg = engine.CompileRegex(pattern, flags['i']); msg != "" {
			return nil, "grep: " + msg
		}
	} else if utf8.RuneCountInString(pattern) > engine.MaxPatternLength {
		return nil, fmt.Sprintf("grep: pattern too long (at most %d characters)", engine.MaxPatternLength)
	}
	var out []string
	sources := operands
	if len(sources) == 0 {
		sources = []string{""}
	}
	for _, source := range sources {
		var operand []string
		if source != "" || len(operands) > 0 {
			operand = []string{source}
		}
		text, e := input(operand)
		if e != "" {
			return nil, e
		}
		lines := linesOf(text)
		var keys []int
		if re != nil {
			keys = re.MatchingKeys(lines, flags['v'])
		} else {
			for i, l := range lines {
				hit := strings.Contains(l, pattern)
				if flags['i'] {
					hit = strings.Contains(strings.ToLower(l), strings.ToLower(pattern))
				}
				if hit != flags['v'] {
					keys = append(keys, i)
				}
			}
		}
		prefix := ""
		if manyFiles && len(operands) > 0 {
			prefix = source + ":"
		}
		if flags['c'] {
			out = append(out, prefix+strconv.Itoa(len(keys)))
			continue
		}
		for _, k := range keys {
			n := ""
			if flags['n'] {
				n = strconv.Itoa(k+1) + ":"
			}
			out = append(out, prefix+n+lines[k])
		}
	}
	return ptr(join(out)), ""
}

func cut(args []string, input func([]string) (string, string)) (*string, string) {
	delimiter := "\t"
	var fields []int
	haveFields := false
	var operands []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		var value string
		var hasValue bool
		switch {
		case arg == "-d" || arg == "-f":
			if i+1 < len(args) {
				i++
				value, hasValue = args[i], true
			}
		case strings.HasPrefix(arg, "-d") || strings.HasPrefix(arg, "-f"):
			value, hasValue = arg[2:], true
			arg = arg[:2]
		default:
			operands = append(operands, arg)
			continue
		}
		if !hasValue || value == "" {
			return nil, "cut: " + arg + " needs a value"
		}
		if arg == "-d" {
			if utf8.RuneCountInString(value) != 1 {
				return nil, "cut: the delimiter must be a single character"
			}
			delimiter = value
			continue
		}
		haveFields, fields = true, nil
		for _, f := range strings.Split(value, ",") {
			n, err := strconv.Atoi(f)
			if err != nil || f == "" || f[0] == '+' || f[0] == '-' || n < 1 || n > 100 {
				return nil, "cut: fields are numbers from 1, such as -f 1,3"
			}
			fields = append(fields, n)
		}
	}
	if !haveFields {
		return nil, `cut: give the fields with -f, for example cut -d " " -f 1`
	}
	text, e := input(operands)
	if e != "" {
		return nil, e
	}
	lines := linesOf(text)
	out := make([]string, len(lines))
	for i, line := range lines {
		parts := strings.Split(line, delimiter)
		picked := make([]string, len(fields))
		for j, f := range fields {
			if f-1 < len(parts) {
				picked[j] = parts[f-1]
			}
		}
		out[i] = strings.Join(picked, delimiter)
	}
	return ptr(join(out)), ""
}

func ls(sc engine.Obj, args []string, resolve func(string) string) (*string, string) {
	long, all := false, false
	var targets []string
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") && len(arg) > 1 {
			for _, f := range arg[1:] {
				switch f {
				case 'l':
					long = true
				case 'a':
					all = true
				default:
					return nil, fmt.Sprintf("ls: unsupported option -%c (supported: -l -a)", f)
				}
			}
		} else {
			targets = append(targets, arg)
		}
	}
	shown := "."
	if len(targets) > 0 {
		shown = targets[0]
	}
	target := resolve(shown)
	files := engine.Map(sc, "files")
	dirs := dirsOf(sc)
	if content, ok := files[target].(string); ok {
		if long {
			return ptr(longLine(path.Base(target), len(content), false) + "\n"), ""
		}
		return ptr(path.Base(target) + "\n"), ""
	}
	if !dirs[target] {
		return nil, "ls: cannot access " + shown + ": No such file or directory"
	}
	entries := map[string]bool{} // name -> is a directory
	prefix := strings.TrimRight(target, "/") + "/"
	for p := range dirs {
		if p != target && strings.HasPrefix(p, prefix) && !strings.Contains(p[len(prefix):], "/") {
			entries[p[len(prefix):]] = true
		}
	}
	for p := range files {
		if p != target && strings.HasPrefix(p, prefix) && !strings.Contains(p[len(prefix):], "/") {
			if _, isDir := entries[p[len(prefix):]]; !isDir {
				entries[p[len(prefix):]] = dirs[p]
			}
		}
	}
	names := make([]string, 0, len(entries))
	for n := range entries {
		names = append(names, n)
	}
	sort.Strings(names)
	var lines []string
	for _, n := range names {
		if !all && strings.HasPrefix(n, ".") {
			continue
		}
		isDir := entries[n]
		switch {
		case long && isDir:
			lines = append(lines, longLine(n, 4096, true))
		case long:
			content, _ := files[prefix+n].(string)
			lines = append(lines, longLine(n, len(content), false))
		case isDir:
			lines = append(lines, n+"/")
		default:
			lines = append(lines, n)
		}
	}
	return ptr(join(lines)), ""
}

func find(sc engine.Obj, args []string, resolve func(string) string, cwd string) (*string, string) {
	var start, name, typ *string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-name" || arg == "-type":
			if i+1 >= len(args) {
				return nil, "find: " + arg + " needs a value"
			}
			i++
			v := args[i]
			if arg == "-type" && v != "f" && v != "d" {
				return nil, "find: -type takes f (files) or d (directories)"
			}
			if arg == "-name" {
				name = &v
			} else {
				typ = &v
			}
		case strings.HasPrefix(arg, "-"):
			// -exec, -delete, -ok and every other action are refused (§7.1).
			return nil, "find: " + arg + " is not supported in this lab (supported: -name, -type)"
		case start == nil:
			a := arg
			start = &a
		default:
			return nil, "find: give one starting directory"
		}
	}
	shown := "."
	if start != nil {
		shown = *start
	}
	root := resolve(shown)
	dirs := dirsOf(sc)
	files := engine.Map(sc, "files")
	if _, isFile := files[root]; !dirs[root] && !isFile {
		return nil, "find: " + shown + ": No such file or directory"
	}
	type entry struct{ p, kind string }
	var all []entry
	for d := range dirs {
		all = append(all, entry{d, "d"})
	}
	for f := range files {
		all = append(all, entry{f, "f"})
	}
	prefix := root + "/"
	if root == "/" {
		prefix = "/"
	}
	var found []string
	for _, e := range all {
		if (e.p != root && !strings.HasPrefix(e.p, prefix)) || (typ != nil && *typ != e.kind) {
			continue
		}
		if name != nil {
			if ok, _ := path.Match(*name, path.Base(e.p)); !ok {
				continue
			}
		}
		if start == nil || !strings.HasPrefix(*start, "/") {
			found = append(found, relative(e.p, cwd, engine.Str(sc, "home"), shown))
		} else {
			found = append(found, e.p)
		}
	}
	sort.Strings(found)
	return ptr(join(found)), ""
}

var countRe = regexp.MustCompile(`^-(\d{1,5})$`)

func lineCount(name string, args []string) (int, []string, string) {
	count := 10
	var operands []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "-n" {
			next := ""
			if i+1 < len(args) {
				i++
				next = args[i]
			}
			arg = "-" + next
		}
		if m := countRe.FindStringSubmatch(arg); m != nil {
			count, _ = strconv.Atoi(m[1])
		} else if strings.HasPrefix(arg, "-") {
			return 0, nil, fmt.Sprintf("%s: unsupported option %s (use -n NUMBER)", name, arg)
		} else {
			operands = append(operands, arg)
		}
	}
	return count, operands, ""
}

// flagsOf reads single-letter flags from the allowed set, then the operands.
func flagsOf(args []string, allowed string) ([]string, []string, string) {
	var flags, operands []string
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") && len(arg) > 1 {
			for _, f := range arg[1:] {
				if !strings.ContainsRune(allowed, f) {
					letters := strings.Split(allowed, "")
					return nil, nil, fmt.Sprintf("unsupported option -%c (supported: -%s)", f, strings.Join(letters, " -"))
				}
				if !slices.Contains(flags, string(f)) {
					flags = append(flags, string(f))
				}
			}
		} else {
			operands = append(operands, arg)
		}
	}
	return flags, operands, ""
}

// dirsOf is every directory: "/", the parents of every file, and any listed explicitly.
func dirsOf(sc engine.Obj) map[string]bool {
	dirs := map[string]bool{"/": true}
	var paths []string
	for p := range engine.Map(sc, "files") {
		paths = append(paths, p)
	}
	for _, d := range engine.Strings(sc, "dirs") {
		paths = append(paths, d+"/x")
	}
	for _, p := range paths {
		for d := path.Dir(p); d != "/" && d != "."; d = path.Dir(d) {
			dirs[d] = true
		}
	}
	return dirs
}

// normalize resolves ~, relative paths, "." and ".." to a normalized absolute path.
func normalize(p, cwd, home string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		p = home + p[1:]
	}
	abs := p
	if !strings.HasPrefix(p, "/") {
		abs = strings.TrimRight(cwd, "/") + "/" + p
	}
	var parts []string
	for _, part := range strings.Split(abs, "/") {
		switch part {
		case "", ".":
		case "..":
			if len(parts) > 0 {
				parts = parts[:len(parts)-1]
			}
		default:
			parts = append(parts, part)
		}
	}
	return "/" + strings.Join(parts, "/")
}

func relative(p, cwd, home, start string) string {
	base := normalize(start, cwd, home)
	rest := ""
	if p != base {
		rest = p[len(strings.TrimRight(base, "/"))+1:]
	}
	if rest == "" {
		return strings.TrimRight(start, "/")
	}
	return strings.TrimRight(start, "/") + "/" + rest
}

func longLine(name string, size int, dir bool) string {
	mode := "-rw-r--r--"
	if dir {
		mode = "drwxr-xr-x"
	}
	return fmt.Sprintf("%s %6d %s", mode, size, name)
}

func prompt(sc engine.Obj, cwd string) string {
	home := engine.Str(sc, "home")
	shown := cwd
	switch {
	case cwd == home:
		shown = "~"
	case strings.HasPrefix(cwd, home+"/"):
		shown = "~" + cwd[len(home):]
	}
	return engine.Str(sc, "user") + "@" + engine.Str(sc, "hostname") + ":" + shown + "$"
}

func linesOf(text string) []string {
	text = strings.TrimRight(text, "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

func join(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

var floatRe = regexp.MustCompile(`^\s*[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?`)

// leadingNumber reads the leading number of a line (0 when it has none), as a numeric sort does.
func leadingNumber(s string) float64 {
	m := floatRe.FindString(s)
	f, _ := strconv.ParseFloat(strings.TrimSpace(m), 64)
	return f
}

func cutRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func cutBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
