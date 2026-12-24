package shell

import (
	"encoding/json"
	"fmt"
	"math"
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
	for _, k := range keys {
		if v, ok := sc[k]; ok {
			picked[k] = v
		}
	}
	raw, _ := json.Marshal(picked)
	_ = json.Unmarshal(raw, into)
}

func systemOf(sc engine.Obj) system {
	var s system
	decodeInto(sc, &s, "vars", "facts", "tools", "commands")
	return s
}

// flags are a command's own flags and its tool's.
func (s system) flags(c commandDef) []flagDef {
	out := slices.Clone(c.Flags)
	for _, t := range s.Tools {
		if t.Name == c.tool() {
			out = append(out, t.Flags...)
		}
	}
	return out
}

// toolNames are the names the declared commands answer to, sorted.
func (s system) toolNames() []string {
	var out []string
	for _, c := range s.Commands {
		if !slices.Contains(out, c.tool()) {
			out = append(out, c.tool())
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
		if v, ok := vars[id].(string); ok {
			out[id] = v
		}
	}
	var s system
	decodeInto(sc, &s, "facts")
	files := engine.Map(withFiles(sc, state), "files")
	for _, f := range s.Facts {
		if f.File != "" {
			text, exists := files[f.File].(string)
			ok := exists
			for _, want := range f.Contains {
				ok = ok && strings.Contains(text, want)
			}
			for _, not := range f.Lacks {
				ok = ok && !strings.Contains(text, not)
			}
			out[f.ID] = ok
			continue
		}
		out[f.ID] = slices.ContainsFunc(f.Any, func(when map[string]any) bool { return holds(when, out, nil) })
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
	switch w := want.(type) {
	case []any:
		return slices.ContainsFunc(w, func(one any) bool { return meets(got, one) })
	case map[string]any:
		text := fmt.Sprint(got)
		if part, ok := w["contains"].(string); ok && !strings.Contains(text, part) {
			return false
		}
		_, hasMin := w["min"]
		_, hasMax := w["max"]
		if hasMin || hasMax {
			n, err := strconv.ParseFloat(text, 64)
			if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || (hasMin && n < w["min"].(float64)) || (hasMax && n > w["max"].(float64)) {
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
	for p, text := range engine.Map(sc, "files") {
		files[p] = text
	}
	dirs := slices.Clone(engine.Items(sc, "dirs"))
	for p, text := range changed {
		if text == nil {
			delete(files, p)
			dirs = append(dirs, parentOf(p)) // a directory stays when its last file goes
			continue
		}
		files[p] = text
	}
	out := engine.Obj{}
	for k, v := range sc {
		out[k] = v
	}
	out["files"], out["dirs"], out["original"] = files, dirs, original
	return out
}

func parentOf(p string) string {
	if i := strings.LastIndex(p, "/"); i > 0 {
		return p[:i]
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
func revealRead(sc, state engine.Obj, p string) {
	if len(engine.Items(sc, "reads")) == 0 {
		return
	}
	now := values(sc, state)
	text := engine.Str(engine.Map(sc, "files"), p)
	for _, r := range engine.Items(sc, "reads") {
		rule := engine.AsMap(r)
		// A copy of the file tells the same.
		same := text != "" && engine.Str(engine.Map(sc, "original"), engine.Str(rule, "path")) == text
		if (engine.Str(rule, "path") == p || same) && holds(engine.Map(rule, "when"), now, nil) {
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
	for _, c := range sys.Commands {
		if c.tool() != argv[0] {
			continue
		}
		flags := sys.flags(c)
		words, args, badFlag, problem := splitFlags(argv, flags)
		if !matchWords(c.Run, words, args) {
			continue
		}
		if badFlag != "" {
			problem = "the option " + badFlag + " is not part of this lab"
		}
		if problem == "" {
			return outcomeOf(c, sc, state, args, root)
		}
		if hint == "" {
			hint = argv[0] + ": " + problem + ". " + flagHelp(c, flags)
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

func outcomeOf(c commandDef, sc, state engine.Obj, args map[string]string, root bool) result {
	for _, name := range sortedNames(c.Args) {
		def := c.Args[name]
		if args[name] == "" {
			args[name] = def.Default
		}
		if len(def.Values) > 0 && args[name] != "" && !slices.Contains(def.Values, args[name]) {
			text := def.Otherwise
			if text == "" {
				text = c.tool() + ": \"{{" + name + "}}\" is not known here."
			}
			return result{text: fill(text, args, values(sc, state)), failed: true}
		}
	}
	if c.Root != "" && !root {
		return result{text: fill(c.Root, args, values(sc, state)), failed: true}
	}
	args[sudoArg] = strconv.FormatBool(root || engine.Str(sc, "user") == "root")
	now := values(sc, state)
	for _, o := range c.Outcomes {
		if !holds(o.When, now, args) {
			continue
		}
		text := fill(o.Output, args, now)
		consequence := fill(o.Consequence, args, now)
		for p, body := range o.Write {
			if tooMuchWritten(state, p, body) {
				return result{text: c.tool() + ": this lab keeps at most 32 KB of changed files", failed: true}
			}
		}
		for id, value := range o.Set {
			engine.Map(state, "vars")[id] = fill(value, args, now)
		}
		for p, body := range o.Write {
			if s, ok := body.(string); ok {
				body = fill(s, args, now)
			}
			engine.Map(state, "files")[p] = body
		}
		reveal(state, o.Reveals)
		return result{text: text, failed: o.Error, consequence: consequence, harm: o.Harm, show: o.Show}
	}
	return result{text: c.tool() + ": nothing to show.", failed: true} // the validator requires a last outcome without conditions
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

func sortedNames[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func isFlag(word string) bool {
	return len(word) > 1 && (word[0] == '-' || word[0] == '+') && word != "--" && (word[1] < '0' || word[1] > '9')
}

func findFlag(flags []flagDef, name string) *flagDef {
	for i := range flags {
		if slices.Contains(flags[i].Names, name) {
			return &flags[i]
		}
	}
	return nil
}

// splitFlags takes the options out of a command line, wherever they stand, as getopt does: `-n shop`,
// `--namespace=shop`, `-tulpn` for five letters and `-n50`. A flag without a value reads as "true".
// badFlag is the first option nobody declared; problem says that a declared one lacks its value.
func splitFlags(argv []string, flags []flagDef) (words []string, args map[string]string, badFlag, problem string) {
	args = map[string]string{}
	take := func(f *flagDef, name string, i *int) {
		if *i+1 >= len(argv) {
			problem = name + " needs a value"
			return
		}
		*i++
		args[f.Arg] = argv[*i]
	}
	for i := 0; i < len(argv) && problem == ""; i++ {
		word := argv[i]
		if i == 0 || !isFlag(word) && findFlag(flags, word) == nil {
			words = append(words, word)
			continue
		}
		name, value, hasValue := strings.Cut(word, "=")
		if f := findFlag(flags, name); f != nil {
			switch {
			case f.Arg == "":
				args[strings.TrimLeft(f.Names[0], "-+")] = "true"
				if hasValue {
					problem = name + " takes no value"
				}
			case hasValue:
				args[f.Arg] = value
			default:
				take(f, name, &i)
			}
			continue
		}
		// Letters joined behind one hyphen; the last may take a value, joined or as the next word.
		joined := strings.HasPrefix(word, "-") && !strings.HasPrefix(word, "--")
		letters := []rune(word[1:])
		for k := 0; joined && k < len(letters); k++ {
			f := findFlag(flags, "-"+string(letters[k]))
			switch {
			case f == nil:
				joined = false
			case f.Arg == "":
				args[strings.TrimLeft(f.Names[0], "-+")] = "true"
			case k+1 < len(letters):
				args[f.Arg] = string(letters[k+1:])
				k = len(letters)
			default:
				take(f, "-"+string(letters[k]), &i)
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
		for i, p := range parts {
			before, name, isArg := strings.Cut(strings.TrimSuffix(p, ">"), "<")
			switch {
			case isArg && strings.HasPrefix(words[i], before) && len(words[i]) > len(before):
				got[name] = words[i][len(before):]
			case !isArg && slices.Contains(strings.Split(p, "|"), words[i]):
			default:
				ok = false
			}
		}
		if ok {
			for k, v := range got {
				args[k] = v
			}
			return true
		}
	}
	return false
}

func flagHelp(c commandDef, flags []flagDef) string {
	if len(flags) == 0 {
		return `"` + c.Run[0] + `" takes no options here.`
	}
	var list []string
	for _, f := range flags {
		name := f.Names[0]
		if f.Arg != "" {
			name += " <" + f.Arg + ">"
		}
		list = append(list, name)
	}
	return `"` + c.Run[0] + `" takes: ` + strings.Join(list, ", ") + "."
}

// nearest names the forms of a tool closest to what was typed, so an unknown form is never a dead end.
func nearest(sys system, argv []string) string {
	typed := strings.Join(argv, " ")
	type near struct {
		form string
		cost int
	}
	var forms []near
	for _, c := range sys.Commands {
		if c.tool() == argv[0] {
			forms = append(forms, near{c.Run[0], distance(typed, c.Run[0])})
		}
	}
	sort.SliceStable(forms, func(i, j int) bool { return forms[i].cost < forms[j].cost })
	out := " These work here:"
	for _, f := range forms[:min(6, len(forms))] {
		out += "\n  " + f.form
	}
	if len(forms) > 6 {
		out += "\n  … and more: type help " + argv[0]
	}
	return out
}

// distance is the edit distance between two short texts (Levenshtein).
func distance(a, b string) int {
	from, to := []rune(cutRunes(a, 80)), []rune(cutRunes(b, 80))
	row := make([]int, len(to)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(from); i++ {
		diagonal := row[0]
		row[0] = i
		for j := 1; j <= len(to); j++ {
			cost := diagonal
			if from[i-1] != to[j-1] {
				cost++
			}
			diagonal = row[j]
			row[j] = min(cost, row[j]+1, row[j-1]+1)
		}
	}
	return row[len(to)]
}

// didYouMean is the closest name within two edits, or "".
func didYouMean(name string, names []string) string {
	best, cost := "", 3
	for _, n := range names {
		if d := distance(name, n); d < cost && d < len(name) {
			best, cost = n, d
		}
	}
	return best
}
