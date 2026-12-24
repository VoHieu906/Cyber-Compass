package shell

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"cybercompass/internal/labs/engine"
)

// What a schema cannot say about a declared system (D119): every name it uses exists, every command
// always has an answer, and what is shown as a table is one.

const maxSystemBytes = 160 * 1024

// digitFlagRe is an option such as ip -4, which counts as one only when a tool declares it: -5 may be a value.
var digitFlagRe = regexp.MustCompile(`^-[0-9]$`)

type checker struct {
	sc          engine.Obj
	errs        engine.Errors
	vars        map[string][]string // variable -> its values
	facts       map[string]bool     // facts defined so far
	discoveries map[string]any
	revealed    map[string]bool
}

func systemProblems(sc engine.Obj, errs engine.Errors) {
	c := checker{sc: sc, errs: errs, vars: map[string][]string{}, facts: map[string]bool{}, discoveries: engine.Map(sc, "discoveries"), revealed: map[string]bool{}}
	size := 0
	for _, part := range []string{"commands", "facts", "tools", "picture", "discoveries", "reads"} {
		if v, ok := sc[part]; ok {
			size += engine.Size(v)
		}
	}
	if size > maxSystemBytes {
		errs.Mismatch("commands", "too_large", "The commands and the picture hold too much text in total.", fmt.Sprintf("at most %d KB", maxSystemBytes/1024), fmt.Sprintf("%d KB", (size+1023)/1024))
	}
	for id, v := range engine.Map(sc, "vars") {
		def := engine.AsMap(v)
		c.vars[id] = engine.Strings(def, "values")
		if initial := engine.Str(def, "initial"); !slices.Contains(c.vars[id], initial) {
			errs.Mismatch(engine.Path("vars", id, "initial"), "unknown_reference", "A variable starts at a value it does not have.", "one of: "+strings.Join(c.vars[id], ", "), fmt.Sprintf("%q", initial))
		}
	}
	c.checkFacts()
	c.checkCommands()
	for i, r := range engine.Items(sc, "reads") {
		rule := engine.AsMap(r)
		at := engine.Path("reads", i)
		if !c.fileMayExist(engine.Str(rule, "path")) {
			errs.Mismatch(at+".path", "unknown_reference", "`reads` names a file that is never there.", "the path of a file of the scenario, or one a command writes", fmt.Sprintf("%q", engine.Str(rule, "path")))
		}
		c.condition(at+".when", engine.Map(rule, "when"), nil)
		c.found(at+".reveals", engine.Strings(rule, "reveals"), true)
	}
	c.checkPicture()
	for i, item := range engine.Items(sc, "checkpoints") {
		cp := engine.AsMap(item)
		switch engine.Str(cp, "kind") {
		case "discover":
			c.found(engine.Path("checkpoints", i, "found"), engine.Strings(cp, "found"), false)
		case "state":
			c.condition(engine.Path("checkpoints", i, "when"), engine.Map(cp, "when"), nil)
		}
	}
	for _, id := range sortedKeys(c.discoveries) {
		if !c.revealed[id] {
			errs.Mismatch(engine.Path("discoveries", id), "unreachable", "Nothing in the lab reveals this discovery.", "a command outcome or a `reads` entry that lists it under `reveals`", "none")
		}
	}
}

func (c *checker) fileMayExist(p string) bool {
	if _, ok := engine.Map(c.sc, "files")[p]; ok || c.sc["writable"] == true && normalize(p, "/", "/") == p {
		return true
	}
	for _, cmd := range engine.Items(c.sc, "commands") {
		for _, o := range engine.Items(engine.AsMap(cmd), "outcomes") {
			if _, ok := engine.Map(engine.AsMap(o), "write")[p]; ok {
				return true
			}
		}
	}
	return false
}

func (c *checker) checkFacts() {
	for i, f := range engine.Items(c.sc, "facts") {
		fact := engine.AsMap(f)
		id := engine.Str(fact, "id")
		if _, isVar := c.vars[id]; isVar || c.facts[id] {
			c.errs.Mismatch(engine.Path("facts", i, "id"), "duplicate_id", "Two facts, or a fact and a variable, share a name.", "a different name for each", fmt.Sprintf("%q used again", id))
		}
		file, conditions := engine.Str(fact, "file"), engine.Items(fact, "any")
		if (file == "") == (len(conditions) == 0) {
			c.errs.Mismatch(engine.Path("facts", i), "required", "A fact is either about a file or worked out from conditions.", "`file` (with `contains` or `lacks`), or `any` (a list of conditions), not both", "both or neither")
		}
		if file != "" && !c.fileMayExist(file) {
			c.errs.Mismatch(engine.Path("facts", i, "file"), "unknown_reference", "A fact names a file that is never there.", "the path of a file of the scenario, or one a command writes", fmt.Sprintf("%q", file))
		}
		for j, when := range conditions {
			c.condition(engine.Path("facts", i, "any", j), engine.AsMap(when), nil)
		}
		c.facts[id] = true
	}
}

// condition checks the names and values of one `when`; args are the arguments of the command it is in.
func (c *checker) condition(at string, when engine.Obj, args []string) {
	for _, key := range sortedKeys(when) {
		if name, isArg := argName(key); isArg {
			if !slices.Contains(args, name) {
				c.errs.Mismatch(at, "unknown_reference", "A condition names an argument this command does not have.", "`<name>` for one of: "+orNone(args), key)
			}
			if hasBool(when[key]) {
				c.errs.Mismatch(at, "type", "What a learner types is text.", "\"true\" or \"false\" in quotes", "true or false without quotes")
			}
			continue
		}
		wanted := when[key]
		options, isList := wanted.(engine.List)
		if !isList {
			options = engine.List{wanted}
		}
		values, isVar := c.vars[key]
		if !isVar && !c.facts[key] {
			c.errs.Mismatch(at, "unknown_reference", "A condition names something the lab does not have.", "a variable, a fact listed earlier, or `<argument>`", fmt.Sprintf("%q", key))
			continue
		}
		for _, o := range options {
			if text, isText := o.(string); isVar && (!isText || !slices.Contains(values, text)) {
				c.errs.Mismatch(at, "unknown_reference", fmt.Sprintf("A condition wants a value that %q never has.", key), "one of: "+strings.Join(values, ", "), fmt.Sprint(o))
			} else if _, isBool := o.(bool); !isVar && !isBool {
				c.errs.Mismatch(at, "type", fmt.Sprintf("%q is a fact.", key), "true or false", fmt.Sprint(o))
			}
		}
	}
}

func hasBool(wanted any) bool {
	list, isList := wanted.(engine.List)
	if !isList {
		list = engine.List{wanted}
	}
	return slices.ContainsFunc(list, func(one any) bool { _, is := one.(bool); return is })
}

// placeholderRe is a place `fill` puts a value into.
var placeholderRe = regexp.MustCompile(`\{\{([^{}]*)\}\}`)

// places checks that every `{{name}}` of a text has a value: one that has none would be shown as it is.
func (c *checker) places(at, text string, args []string) {
	for _, m := range placeholderRe.FindAllStringSubmatch(text, -1) {
		if _, isVar := c.vars[m[1]]; !isVar && !c.facts[m[1]] && !slices.Contains(args, m[1]) {
			c.errs.Mismatch(at, "unknown_reference", "A text has a place for something this command does not have.", "`{{name}}` for a variable, a fact or one of: "+orNone(args), m[0])
		}
	}
}

func orNone(list []string) string {
	if len(list) == 0 {
		return "none"
	}
	return strings.Join(list, ", ")
}

func (c *checker) found(at string, ids []string, reveals bool) {
	for _, id := range ids {
		if _, ok := c.discoveries[id]; !ok {
			c.errs.Mismatch(at, "unknown_reference", "This names a discovery the lab does not list.", "ids from `discoveries`", fmt.Sprintf("%q", id))
		}
		if reveals {
			c.revealed[id] = true
		}
	}
}

func (c *checker) checkCommands() {
	sys := systemOf(c.sc)
	seen := map[string]bool{}
	names := sys.toolNames()
	for i, t := range sys.Tools {
		if !slices.Contains(names, t.Name) {
			c.errs.Mismatch(engine.Path("tools", i, "name"), "unknown_reference", "A tool has no command.", "the first word of one of the commands", fmt.Sprintf("%q", t.Name))
		}
	}
	mayBeRoot := c.sc["sudo"] == true || engine.Str(c.sc, "user") == "root"
	for i, cmd := range sys.Commands {
		at := engine.Path("commands", i)
		if seen[cmd.ID] {
			c.errs.Mismatch(at+".id", "duplicate_id", "Two commands share an id.", "a different id for every command", fmt.Sprintf("%q used again", cmd.ID))
		}
		seen[cmd.ID] = true
		var args []string
		for j, form := range cmd.Run {
			words := strings.Fields(form)
			if len(words) == 0 || words[0] != cmd.tool() || strings.ContainsAny(words[0], "<|") {
				c.errs.Mismatch(engine.Path("commands", i, "run", j), "invalid_form", "The forms of a command start with the same tool.", fmt.Sprintf("a form that starts with %q", cmd.tool()), fmt.Sprintf("%q", form))
			}
			for _, w := range words {
				if _, name, ok := strings.Cut(strings.TrimSuffix(w, ">"), "<"); ok && !slices.Contains(args, name) {
					args = append(args, name)
				}
				if isFlag(w) {
					c.errs.Mismatch(engine.Path("commands", i, "run", j), "invalid_form", "Options are listed under `flags`, so a learner may type them in any place.", "a form without options", fmt.Sprintf("%q", w))
				}
			}
		}
		if slices.Contains(commands, cmd.tool()) || cmd.tool() == "sudo" || c.sc["writable"] == true && slices.Contains(fileCommands, cmd.tool()) {
			c.errs.Mismatch(at+".run", "reserved_name", "The shell already has this command.", "a tool the shell does not have itself", fmt.Sprintf("%q", cmd.tool()))
		}
		for _, f := range sys.flags(cmd) {
			for _, n := range f.Names {
				if !isFlag(n) && !digitFlagRe.MatchString(n) {
					c.errs.Mismatch(at+".flags", "invalid_form", "An option starts with - or +.", "names such as -n or --namespace", fmt.Sprintf("%q", n))
				}
			}
			name := f.Arg
			if name == "" {
				name = strings.TrimLeft(f.Names[0], "-+")
			}
			args = append(args, name)
		}
		for _, name := range sortedNames(cmd.Args) {
			if !slices.Contains(args, name) {
				c.errs.Mismatch(engine.Path("commands", i, "args", name), "unknown_reference", "This argument is in no form and no option of the command.", "one of: "+orNone(args), fmt.Sprintf("%q", name))
			}
		}
		if cmd.Root != "" && !mayBeRoot {
			c.errs.Mismatch(at+".needs_root", "unreachable", "Nobody can run this command.", "`sudo: true` in the scenario, or the user root", "neither")
		}
		for j, o := range cmd.Outcomes {
			c.checkOutcome(engine.Path("commands", i, "outcomes", j), cmd, o, append(args[:len(args):len(args)], sudoArg), j == len(cmd.Outcomes)-1)
		}
	}
}

// typedValues checks that a variable can hold whatever the learner may type into it.
func (c *checker) typedValues(at, variable, argument string, allowed []string) {
	if _, isVar := c.vars[argument]; isVar {
		return
	}
	if len(allowed) == 0 {
		c.errs.Mismatch(at, "unknown_reference", "The command would store whatever is typed.", fmt.Sprintf("`values` on the argument %q, or a condition on it, that lists only values of %q", argument, variable), "neither")
	}
	for _, value := range allowed {
		if !slices.Contains(c.vars[variable], value) {
			c.errs.Mismatch(at, "unknown_reference", fmt.Sprintf("The argument %q takes a value that %q never has.", argument, variable), "one of: "+strings.Join(c.vars[variable], ", "), fmt.Sprintf("%q", value))
		}
	}
}

func (c *checker) checkOutcome(at string, command commandDef, o outcome, args []string, last bool) {
	switch {
	case last && len(o.When) > 0:
		c.errs.Mismatch(at+".when", "no_default", "A command must always answer.", "a last outcome without `when`", "a condition on the last outcome")
	case !last && len(o.When) == 0:
		c.errs.Mismatch(at, "unreachable", "The outcomes after this one can never happen.", "`when` on every outcome but the last", "none")
	}
	c.condition(at+".when", o.When, args)
	c.places(at+".output", o.Output, args)
	c.places(at+".consequence", o.Consequence, args)
	for _, id := range sortedNames(o.Set) {
		values, ok := c.vars[id]
		if !ok || !strings.Contains(o.Set[id], "{{") && !slices.Contains(values, o.Set[id]) {
			c.errs.Mismatch(at+".set", "unknown_reference", "The command sets something the lab does not have.", "a variable and one of its values", fmt.Sprintf("%s: %s", id, o.Set[id]))
		}
		c.places(at+".set", o.Set[id], args)
		if name, isArg := strings.CutPrefix(strings.TrimSuffix(o.Set[id], "}}"), "{{"); ok && isArg {
			allowed := command.Args[name].Values
			switch typed := o.When["<"+name+">"].(type) { // the outcome may take only some of them
			case string:
				allowed = []string{typed}
			case []any:
				allowed = engine.Strings(engine.Obj{"typed": typed}, "typed")
			}
			c.typedValues(at+".set", id, name, allowed)
		}
	}
	for _, p := range sortedNames(o.Write) {
		if normalize(p, "/", "/") != p {
			c.errs.Mismatch(at+".write", "invalid_path", "A file path is not usable.", "an absolute path such as /etc/hosts", fmt.Sprintf("%q", p))
		}
	}
	c.found(at+".reveals", o.Reveals, true)
	if o.Harm && o.Consequence == "" {
		c.errs.Mismatch(at+".consequence", "required", "A harmful outcome says what it did.", "a sentence the learner reads", "nothing")
	}
	if o.Show == nil {
		return
	}
	rows := tableOf(o.Output, o.Show.Columns)
	if rows == nil {
		c.errs.Mismatch(at+".show", "not_a_table", "The output cannot be read as this table.", fmt.Sprintf("%d columns in every line, two or more spaces apart: %s", len(o.Show.Columns), strings.Join(o.Show.Columns, ", ")), "a line that does not fit, or no rows")
		return
	}
	if o.Show.As != "chart" {
		return
	}
	for _, r := range rows {
		for _, cell := range r.(engine.List)[1:] {
			if floatRe.FindString(cell.(string)) == "" && !strings.Contains(cell.(string), "{{") {
				c.errs.Mismatch(at+".show", "not_a_number", "A chart draws numbers against its first column.", "a number in every other column", fmt.Sprintf("%q", cell))
				return
			}
		}
	}
}

func (c *checker) checkPicture() {
	source := engine.Map(c.sc, "picture")
	if source == nil {
		return
	}
	ids := map[string]bool{}
	item := func(at string, it engine.Obj) {
		c.found(at+".status_after", engine.Strings(it, "status_after"), false)
		c.found(at+".hidden_until", engine.Strings(it, "hidden_until"), false)
		for j, s := range engine.Items(it, "states") {
			c.condition(at+".states."+strconv.Itoa(j)+".when", engine.Map(engine.AsMap(s), "when"), nil)
		}
	}
	for i, n := range engine.Items(source, "nodes") {
		node := engine.AsMap(n)
		at := engine.Path("picture.nodes", i)
		if id := engine.Str(node, "id"); ids[id] {
			c.errs.Mismatch(at+".id", "duplicate_id", "Two parts of the picture share an id.", "a different id for every part", fmt.Sprintf("%q used again", id))
		} else {
			ids[id] = true
		}
		item(at, node)
	}
	for i, l := range engine.Items(source, "links") {
		link := engine.AsMap(l)
		at := engine.Path("picture.links", i)
		for _, end := range []string{"from", "to"} {
			if !ids[engine.Str(link, end)] {
				c.errs.Mismatch(at+"."+end, "unknown_reference", "A connection ends at a part the picture does not have.", "the id of one of the picture's nodes", fmt.Sprintf("%q", engine.Str(link, end)))
			}
		}
		item(at, link)
	}
}
