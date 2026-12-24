package shell

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"cybercompass/internal/labs/engine"
)

// The simulated system behind a shell (ARCHITECTURE §7.4, D119). A scenario may declare variables
// with named values (`vars`), facts worked out from them and from the files (`facts`), and the
// commands of any tool (`commands`): what a learner types, what it prints in each state and what it
// changes. Nothing here knows ip, systemctl or kubectl: a tool is data, so a new lab needs no Go.

type varDef struct {
	Initial string   `json:"initial"`
	Values  []string `json:"values"`
	Lines   bool     `json:"lines"` // holds NAME=value lines a learner types, instead of one of Values
}

type fact struct {
	ID       string           `json:"id"`
	Any      []map[string]any `json:"any"`
	File     string           `json:"file"`
	Contains []string         `json:"contains"`
	Lacks    []string         `json:"lacks"`
}

type flagDef struct {
	Names []string `json:"names"`
	Arg   string   `json:"arg"` // set when the flag takes a value, which outcomes read as `<arg>`
	Means string   `json:"means"`
}

type argDef struct {
	Values    []string `json:"values"`
	Default   string   `json:"default"`
	Otherwise string   `json:"otherwise"`
	Means     string   `json:"means"`
}

type part struct {
	Text  string `json:"text"`
	Means string `json:"means"`
}

type show struct {
	As      string   `json:"as"`
	Columns []string `json:"columns"`
	Unit    string   `json:"unit"`
}

type outcome struct {
	When        map[string]any    `json:"when"`
	Output      string            `json:"output"`
	Error       bool              `json:"error"`
	Set         map[string]string `json:"set"`
	Add         map[string]string `json:"add"` // a line for a variable with Lines
	Write       map[string]any    `json:"write"`
	Reveals     []string          `json:"reveals"`
	Consequence string            `json:"consequence"`
	Harm        bool              `json:"harm"`
	Show        *show             `json:"show"`
}

type commandDef struct {
	ID       string            `json:"id"`
	Run      []string          `json:"run"`
	Goal     string            `json:"goal"`
	About    string            `json:"about"`
	Parts    []part            `json:"parts"`
	Flags    []flagDef         `json:"flags"`
	Args     map[string]argDef `json:"args"`
	Root     string            `json:"needs_root"`
	Outcomes []outcome         `json:"outcomes"`
}

// tool is the first word of the command; "" for a form without words, which the validator refuses.
func (c commandDef) tool() string {
	if len(c.Run) == 0 {
		return ""
	}
	name, _, _ := strings.Cut(strings.TrimSpace(c.Run[0]), " ")
	return name
}

type toolDef struct {
	Name  string    `json:"name"`
	About string    `json:"about"`
	Flags []flagDef `json:"flags"`
}

type system struct {
	Vars     map[string]varDef `json:"vars"`
	Facts    []fact            `json:"facts"`
	Tools    []toolDef         `json:"tools"`
	Commands []commandDef      `json:"commands"`
}

// isSystem says whether a scenario has more than files to read.
func isSystem(sc engine.Obj) bool {
	return len(engine.Items(sc, "commands")) > 0 || sc["writable"] == true
}

// part of a scenario, decoded into its types.
func decodeInto(sc engine.Obj, into any, keys ...string) {
	picked := engine.Obj{}
	for _, key := range keys {
		if value, ok := sc[key]; ok {
			picked[key] = value
		}
	}
	raw, _ := json.Marshal(picked)
	_ = json.Unmarshal(raw, into)
}

func systemOf(sc engine.Obj) system {
	var declared system
	decodeInto(sc, &declared, "vars", "facts", "tools", "commands")
	return declared
}

// flags are a command's own flags and its tool's.
func (s system) flags(command commandDef) []flagDef {
	out := slices.Clone(command.Flags)
	for _, t := range s.Tools {
		if t.Name == command.tool() {
			out = append(out, t.Flags...)
		}
	}
	return out
}

// toolNames are the names the declared commands answer to, sorted.
func (s system) toolNames() []string {
	var out []string
	for _, command := range s.Commands {
		if !slices.Contains(out, command.tool()) {
			out = append(out, command.tool())
		}
	}
	sort.Strings(out)
	return out
}

// ---- state: variables, facts, files, discoveries ----

// values is what every variable and fact is now. Facts come in order, so one may use an earlier one.
func values(sc, state engine.Obj) map[string]any {
	out := map[string]any{}
	vars := engine.Map(state, "vars")
	for id, def := range engine.Map(sc, "vars") {
		out[id] = engine.Str(engine.AsMap(def), "initial")
		if value, ok := vars[id].(string); ok {
			out[id] = value
		}
	}
	var declared system
	decodeInto(sc, &declared, "facts")
	files := engine.Map(withFiles(sc, state), "files")
	for _, fact := range declared.Facts {
		if fact.File != "" {
			text, exists := files[fact.File].(string)
			text = "\n" + text + "\n" // so that "\nListen 80\n" finds a whole line, the first and the last too
			ok := exists
			for _, want := range fact.Contains {
				ok = ok && strings.Contains(text, want)
			}
			for _, not := range fact.Lacks {
				ok = ok && !strings.Contains(text, not)
			}
			out[fact.ID] = ok
			continue
		}
		out[fact.ID] = slices.ContainsFunc(fact.Any, func(when map[string]any) bool { return holds(when, out, nil) })
	}
	return out
}

// holds says whether every condition is met. A key is a variable, a fact or, as `<name>`, what the
// learner typed for an argument; a value is what it must be, a list of alternatives, a range
// {min, max} or {contains}.
func holds(when map[string]any, now map[string]any, args map[string]string) bool {
	for key, want := range when {
		var got any
		if name, isArg := argName(key); isArg {
			got = args[name]
		} else {
			got = now[key]
		}
		if !meets(got, want) {
			return false
		}
	}
	return true
}

func argName(key string) (string, bool) {
	if strings.HasPrefix(key, "<") && strings.HasSuffix(key, ">") {
		return key[1 : len(key)-1], true
	}
	return "", false
}

func meets(got, want any) bool {
	switch wanted := want.(type) {
	case []any:
		return slices.ContainsFunc(wanted, func(one any) bool { return meets(got, one) })
	case map[string]any:
		text := fmt.Sprint(got)
		if part, ok := wanted["contains"].(string); ok && !strings.Contains(text, part) {
			return false
		}
		_, hasMin := wanted["min"]
		_, hasMax := wanted["max"]
		if hasMin || hasMax {
			number, err := strconv.ParseFloat(text, 64)
			if err != nil || math.IsNaN(number) || math.IsInf(number, 0) || (hasMin && number < wanted["min"].(float64)) || (hasMax && number > wanted["max"].(float64)) {
				return false
			}
		}
		return true
	}
	return got == want
}

// withFiles is the scenario with the files as this attempt has left them. The scenario itself is
// returned when nothing was written, so a read-only lab costs nothing.
func withFiles(sc, state engine.Obj) engine.Obj {
	changed := engine.Map(state, "files")
	if len(changed) == 0 {
		return sc
	}
	original := sc["original"]
	if original == nil {
		original = sc["files"]
	}
	files := engine.Obj{}
	for path, text := range engine.Map(sc, "files") {
		files[path] = text
	}
	dirs := slices.Clone(engine.Items(sc, "dirs"))
	for path, text := range changed {
		if text == nil {
			delete(files, path)
			dirs = append(dirs, parentOf(path)) // a directory stays when its last file goes
			continue
		}
		files[path] = text
	}
	out := engine.Obj{}
	for key, value := range sc {
		out[key] = value
	}
	out["files"], out["dirs"], out["original"] = files, dirs, original
	return out
}

func parentOf(path string) string {
	if index := strings.LastIndex(path, "/"); index > 0 {
		return path[:index]
	}
	return "/"
}

// reveal records what the learner has found out, each once, in the order found.
func reveal(state engine.Obj, ids []string) {
	found := engine.Strings(state, "found")
	for _, id := range ids {
		if !slices.Contains(found, id) {
			found = append(found, id)
		}
	}
	state["found"] = engine.ToList(found)
}

// revealRead records what reading a file tells, for the scenario's `reads`.
func revealRead(sc, state engine.Obj, path string) {
	if len(engine.Items(sc, "reads")) == 0 {
		return
	}
	now := values(sc, state)
	text := engine.Str(engine.Map(sc, "files"), path)
	for _, entry := range engine.Items(sc, "reads") {
		rule := engine.AsMap(entry)
		// A copy of the file tells the same.
		same := text != "" && engine.Str(engine.Map(sc, "original"), engine.Str(rule, "path")) == text
		if (engine.Str(rule, "path") == path || same) && holds(engine.Map(rule, "when"), now, nil) {
			reveal(state, engine.Strings(rule, "reveals"))
		}
	}
}

// ---- running a declared command ----

// result is what one declared command did.
type result struct {
	text        string
	failed      bool
	consequence string
	harm        bool
	show        *show
}

// runDeclared runs a command of the scenario: the first one whose words match, then its first
// outcome whose conditions hold. What it cannot run gets an answer that says what would.
func runDeclared(sys system, sc, state engine.Obj, argv []string, root bool) result {
	hint := ""
	for _, command := range sys.Commands {
		if command.tool() != argv[0] {
			continue
		}
		flags := sys.flags(command)
		words, args, badFlag, problem := splitFlags(argv, flags)
		if !matchWords(command.Run, words, args) {
			continue
		}
		if badFlag != "" {
			problem = "the option " + badFlag + " is not part of this lab"
		}
		if problem == "" {
			return outcomeOf(command, sc, state, args, root)
		}
		if hint == "" {
			hint = argv[0] + ": " + problem + ". " + flagHelp(command, flags)
		}
	}
	if hint == "" {
		hint = argv[0] + ": this lab does not simulate that form of the command." + nearest(sys, argv)
	}
	return result{text: hint, failed: true}
}

// sudoArg is what a condition reads as `<sudo>`: "true" when the command ran as root. Some tools, such
// as ss -p, answer everyone and tell root more.
const sudoArg = "sudo"

func outcomeOf(command commandDef, sc, state engine.Obj, args map[string]string, root bool) result {
	for _, name := range sortedNames(command.Args) {
		def := command.Args[name]
		if args[name] == "" {
			args[name] = def.Default
		}
		if len(def.Values) > 0 && args[name] != "" && !slices.Contains(def.Values, args[name]) {
			text := def.Otherwise
			if text == "" {
				text = command.tool() + ": \"{{" + name + "}}\" is not known here."
			}
			return result{text: fill(text, args, values(sc, state)), failed: true}
		}
	}
	if command.Root != "" && !root {
		return result{text: fill(command.Root, args, values(sc, state)), failed: true}
	}
	args[sudoArg] = strconv.FormatBool(root || engine.Str(sc, "user") == "root")
	now := values(sc, state)
	for _, outcome := range command.Outcomes {
		if !holds(outcome.When, now, args) {
			continue
		}
		text := spread(outcome.Output, args, now)
		consequence := fill(outcome.Consequence, args, now)
		for path, body := range outcome.Write {
			if tooMuchWritten(state, path, body) {
				return result{text: command.tool() + ": this lab keeps at most 32 KB of changed files", failed: true}
			}
		}
		added, same := map[string]string{}, len(outcome.Add) > 0
		for id, line := range outcome.Add {
			typed := fill(line, args, now)
			if !lineRe.MatchString(typed) {
				return result{text: command.tool() + ": this needs a name without spaces, an equals sign and a value, on one line.", failed: true}
			}
			lines, ok := addLine(fmt.Sprint(now[id]), typed)
			if !ok {
				return result{text: fmt.Sprintf("%s: this lab keeps at most %d of these.", command.tool(), maxLines), failed: true}
			}
			added[id] = lines
			same = same && lines == now[id]
		}
		if same { // it was like that already, so there is no change to undo either
			reveal(state, outcome.Reveals)
			return result{text: text, failed: outcome.Error, show: outcome.Show}
		}
		for id, value := range outcome.Set {
			engine.Map(state, "vars")[id] = fill(value, args, now)
		}
		for id, lines := range added {
			engine.Map(state, "vars")[id] = lines
		}
		for path, body := range outcome.Write {
			if line, ok := body.(string); ok {
				body = fill(line, args, now)
			}
			engine.Map(state, "files")[path] = body
		}
		reveal(state, outcome.Reveals)
		return result{text: text, failed: outcome.Error, consequence: consequence, harm: outcome.Harm, show: outcome.Show}
	}
	return result{text: command.tool() + ": nothing to show.", failed: true} // the validator requires a last outcome without conditions
}

// fill puts what the learner typed and what a variable holds into `{{name}}` places.
func fill(text string, args map[string]string, now map[string]any) string {
	if !strings.Contains(text, "{{") {
		return text
	}
	var pairs []string
	for _, name := range sortedNames(args) {
		pairs = append(pairs, "{{"+name+"}}", args[name])
	}
	for _, name := range sortedNames(now) {
		if _, typed := args[name]; !typed {
			pairs = append(pairs, "{{"+name+"}}", fmt.Sprint(now[name]))
		}
	}
	return strings.NewReplacer(pairs...).Replace(text)
}

const maxLines = 40

// lineRe is what a variable with Lines takes: a break in it would add lines past maxLines.
var lineRe = regexp.MustCompile(`^[^\s=]+=[^\r\n]*$`)

// addLine puts a NAME=value line in the place of the line with the same name, or at the end.
func addLine(text, line string) (string, bool) {
	lines := strings.Split(text, "\n")
	name, _, _ := strings.Cut(line, "=")
	at := slices.IndexFunc(lines, func(old string) bool { return strings.HasPrefix(old, name+"=") })
	if at >= 0 {
		lines[at] = line
		return strings.Join(lines, "\n"), true
	}
	return strings.Join(append(lines, line), "\n"), len(lines) < maxLines
}

// spreadRe is a place that makes its line stand for several: `{{#count}}` for 1 to the number typed,
// `{{#settings}}`, `{{#settings:name}}` and `{{#settings:value}}` for each line of a variable.
var spreadRe = regexp.MustCompile(`\{\{#([a-z][a-z0-9-]*)(:name|:value)?\}\}`)

// spread is fill for an output, whose lines may stand for several.
func spread(text string, args map[string]string, now map[string]any) string {
	if !strings.Contains(text, "{{#") {
		return fill(text, args, now)
	}
	var out []string
	for _, line := range strings.Split(text, "\n") {
		place := spreadRe.FindStringSubmatch(line)
		if place == nil {
			out = append(out, fill(line, args, now))
			continue
		}
		id := place[1]
		one := maps.Clone(args)
		if typed, isArg := args[id]; isArg {
			times, _ := strconv.Atoi(typed)
			for number := range min(times, maxLines) {
				one["#"+id] = strconv.Itoa(number + 1)
				out = append(out, fill(line, one, now))
			}
			continue
		}
		for _, entry := range strings.Split(fmt.Sprint(now[id]), "\n") {
			one["#"+id] = entry
			one["#"+id+":name"], one["#"+id+":value"], _ = strings.Cut(entry, "=")
			out = append(out, fill(line, one, now))
		}
	}
	return strings.Join(out, "\n")
}

func sortedNames[Value any](entries map[string]Value) []string {
	out := make([]string, 0, len(entries))
	for key := range entries {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

func isFlag(word string) bool {
	return len(word) > 1 && (word[0] == '-' || word[0] == '+') && word != "--" && (word[1] < '0' || word[1] > '9')
}

func findFlag(flags []flagDef, name string) *flagDef {
	for index := range flags {
		if slices.Contains(flags[index].Names, name) {
			return &flags[index]
		}
	}
	return nil
}

// splitFlags takes the options out of a command line, wherever they stand, as getopt does: `-n shop`,
// `--namespace=shop`, `-tulpn` for five letters and `-n50`. A flag without a value reads as "true".
// badFlag is the first option nobody declared; problem says that a declared one lacks its value.
func splitFlags(argv []string, flags []flagDef) (words []string, args map[string]string, badFlag, problem string) {
	args = map[string]string{}
	take := func(flag *flagDef, name string, index *int) {
		if *index+1 >= len(argv) {
			problem = name + " needs a value"
			return
		}
		*index++
		args[flag.Arg] = argv[*index]
	}
	for position := 0; position < len(argv) && problem == ""; position++ {
		word := argv[position]
		if position == 0 || !isFlag(word) && findFlag(flags, word) == nil {
			words = append(words, word)
			continue
		}
		name, value, hasValue := strings.Cut(word, "=")
		if flag := findFlag(flags, name); flag != nil {
			switch {
			case flag.Arg == "":
				args[strings.TrimLeft(flag.Names[0], "-+")] = "true"
				if hasValue {
					problem = name + " takes no value"
				}
			case hasValue:
				args[flag.Arg] = value
			default:
				take(flag, name, &position)
			}
			continue
		}
		// Letters joined behind one hyphen; the last may take a value, joined or as the next word.
		joined := strings.HasPrefix(word, "-") && !strings.HasPrefix(word, "--")
		letters := []rune(word[1:])
		for at := 0; joined && at < len(letters); at++ {
			flag := findFlag(flags, "-"+string(letters[at]))
			switch {
			case flag == nil:
				joined = false
			case flag.Arg == "":
				args[strings.TrimLeft(flag.Names[0], "-+")] = "true"
			case at+1 < len(letters):
				args[flag.Arg] = string(letters[at+1:])
				at = len(letters)
			default:
				take(flag, "-"+string(letters[at]), &position)
			}
		}
		if !joined && badFlag == "" {
			badFlag = word
		}
	}
	return words, args, badFlag, problem
}

// matchWords fits the words that are not options to one of a command's forms. In a form, `a|b` is
// either word, `<name>` any one word, and `deployment/<name>` a word that starts like that.
func matchWords(forms, words []string, args map[string]string) bool {
	for _, form := range forms {
		parts := strings.Fields(form)
		if len(parts) != len(words) {
			continue
		}
		got := map[string]string{}
		ok := true
		for index, path := range parts {
			before, name, isArg := strings.Cut(strings.TrimSuffix(path, ">"), "<")
			switch {
			case isArg && strings.HasPrefix(words[index], before) && len(words[index]) > len(before):
				got[name] = words[index][len(before):]
			case !isArg && slices.Contains(strings.Split(path, "|"), words[index]):
			default:
				ok = false
			}
		}
		if ok {
			for key, value := range got {
				args[key] = value
			}
			return true
		}
	}
	return false
}

func flagHelp(command commandDef, flags []flagDef) string {
	if len(flags) == 0 {
		return `"` + command.Run[0] + `" takes no options here.`
	}
	var list []string
	for _, flag := range flags {
		name := flag.Names[0]
		if flag.Arg != "" {
			name += " <" + flag.Arg + ">"
		}
		list = append(list, name)
	}
	return `"` + command.Run[0] + `" takes: ` + strings.Join(list, ", ") + "."
}

// nearest names the forms of a tool closest to what was typed, so an unknown form is never a dead end.
func nearest(sys system, argv []string) string {
	typed := strings.Join(argv, " ")
	type near struct {
		form string
		cost int
	}
	var forms []near
	for _, command := range sys.Commands {
		if command.tool() == argv[0] {
			forms = append(forms, near{command.Run[0], distance(typed, command.Run[0])})
		}
	}
	sort.SliceStable(forms, func(index, inner int) bool { return forms[index].cost < forms[inner].cost })
	out := " These work here:"
	for _, candidate := range forms[:min(6, len(forms))] {
		out += "\n  " + candidate.form
	}
	if len(forms) > 6 {
		out += "\n  … and more: type help " + argv[0]
	}
	return out
}

// distance is the edit distance between two short texts (Levenshtein).
func distance(arg, second string) int {
	from, to := []rune(cutRunes(arg, 80)), []rune(cutRunes(second, 80))
	row := make([]int, len(to)+1)
	for inner := range row {
		row[inner] = inner
	}
	for index := 1; index <= len(from); index++ {
		diagonal := row[0]
		row[0] = index
		for inner := 1; inner <= len(to); inner++ {
			cost := diagonal
			if from[index-1] != to[inner-1] {
				cost++
			}
			diagonal = row[inner]
			row[inner] = min(cost, row[inner]+1, row[inner-1]+1)
		}
	}
	return row[len(to)]
}

// didYouMean is the closest name within two edits, or "".
func didYouMean(name string, names []string) string {
	best, cost := "", 3
	for _, flagName := range names {
		if gap := distance(name, flagName); gap < cost && gap < len(name) {
			best, cost = flagName, gap
		}
	}
	return best
}
