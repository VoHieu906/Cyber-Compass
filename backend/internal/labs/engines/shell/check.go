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
var digitFlagRe = regexp.MustCompile(`^-[0-9]{1,2}$`)

type checker struct {
	sc          engine.Obj
	errs        engine.Errors
	vars        map[string][]string // variable -> its values
	lines       map[string]bool     // variables that hold lines a learner types
	facts       map[string]bool     // facts defined so far
	discoveries map[string]any
	revealed    map[string]bool
}

func systemProblems(sc engine.Obj, errs engine.Errors) {
	checking := checker{sc: sc, errs: errs, vars: map[string][]string{}, lines: map[string]bool{}, facts: map[string]bool{}, discoveries: engine.Map(sc, "discoveries"), revealed: map[string]bool{}}
	size := 0
	for _, part := range []string{"commands", "facts", "tools", "picture", "discoveries", "reads"} {
		if value, ok := sc[part]; ok {
			size += engine.Size(value)
		}
	}
	if size > maxSystemBytes {
		errs.Mismatch("commands", "too_large", "The commands and the picture hold too much text in total.", fmt.Sprintf("at most %d KB", maxSystemBytes/1024), fmt.Sprintf("%d KB", (size+1023)/1024))
	}
	for id, value := range engine.Map(sc, "vars") {
		def := engine.AsMap(value)
		checking.vars[id] = engine.Strings(def, "values")
		if checking.lines[id] = def["lines"] == true; checking.lines[id] == (len(checking.vars[id]) > 0) {
			errs.Mismatch(engine.Path("vars", id), "required", "A variable has named values, or holds the lines a learner types.", "`values`, or `lines: true`, not both", "both or neither")
		}
		if checking.lines[id] {
			for _, line := range strings.Split(engine.Str(def, "initial"), "\n") {
				if !lineRe.MatchString(line) {
					errs.Mismatch(engine.Path("vars", id, "initial"), "invalid_form", "A variable with lines starts with lines.", "one or more lines of NAME=value", fmt.Sprintf("%q", line))
				}
			}
			continue
		}
		if initial := engine.Str(def, "initial"); !slices.Contains(checking.vars[id], initial) {
			errs.Mismatch(engine.Path("vars", id, "initial"), "unknown_reference", "A variable starts at a value it does not have.", "one of: "+strings.Join(checking.vars[id], ", "), fmt.Sprintf("%q", initial))
		}
	}
	checking.checkFacts()
	checking.checkCommands()
	for index, entry := range engine.Items(sc, "reads") {
		rule := engine.AsMap(entry)
		at := engine.Path("reads", index)
		if !checking.fileMayExist(engine.Str(rule, "path")) {
			errs.Mismatch(at+".path", "unknown_reference", "`reads` names a file that is never there.", "the path of a file of the scenario, or one a command writes", fmt.Sprintf("%q", engine.Str(rule, "path")))
		}
		checking.condition(at+".when", engine.Map(rule, "when"), nil)
		checking.found(at+".reveals", engine.Strings(rule, "reveals"), true)
	}
	checking.checkPicture()
	for index, item := range engine.Items(sc, "checkpoints") {
		cp := engine.AsMap(item)
		switch engine.Str(cp, "kind") {
		case "discover":
			checking.found(engine.Path("checkpoints", index, "found"), engine.Strings(cp, "found"), false)
		case "state":
			checking.condition(engine.Path("checkpoints", index, "when"), engine.Map(cp, "when"), nil)
		}
	}
	for _, id := range sortedKeys(checking.discoveries) {
		if !checking.revealed[id] {
			errs.Mismatch(engine.Path("discoveries", id), "unreachable", "Nothing in the lab reveals this discovery.", "a command outcome or a `reads` entry that lists it under `reveals`", "none")
		}
	}
}

func (c *checker) fileMayExist(path string) bool {
	if _, ok := engine.Map(c.sc, "files")[path]; ok || c.sc["writable"] == true && normalize(path, "/", "/") == path {
		return true
	}
	for _, cmd := range engine.Items(c.sc, "commands") {
		for _, outcome := range engine.Items(engine.AsMap(cmd), "outcomes") {
			if _, ok := engine.Map(engine.AsMap(outcome), "write")[path]; ok {
				return true
			}
		}
	}
	return false
}

func (c *checker) checkFacts() {
	for index, entry := range engine.Items(c.sc, "facts") {
		fact := engine.AsMap(entry)
		id := engine.Str(fact, "id")
		if _, isVar := c.vars[id]; isVar || c.facts[id] {
			c.errs.Mismatch(engine.Path("facts", index, "id"), "duplicate_id", "Two facts, or a fact and a variable, share a name.", "a different name for each", fmt.Sprintf("%q used again", id))
		}
		file, conditions := engine.Str(fact, "file"), engine.Items(fact, "any")
		if (file == "") == (len(conditions) == 0) {
			c.errs.Mismatch(engine.Path("facts", index), "required", "A fact is either about a file or worked out from conditions.", "`file` (with `contains` or `lacks`), or `any` (a list of conditions), not both", "both or neither")
		}
		if file != "" && !c.fileMayExist(file) {
			c.errs.Mismatch(engine.Path("facts", index, "file"), "unknown_reference", "A fact names a file that is never there.", "the path of a file of the scenario, or one a command writes", fmt.Sprintf("%q", file))
		}
		for inner, when := range conditions {
			c.condition(engine.Path("facts", index, "any", inner), engine.AsMap(when), nil)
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
		for _, outcome := range options {
			if text, isText := outcome.(string); isVar && (!isText || !slices.Contains(values, text)) {
				c.errs.Mismatch(at, "unknown_reference", fmt.Sprintf("A condition wants a value that %q never has.", key), "one of: "+strings.Join(values, ", "), fmt.Sprint(outcome))
			} else if _, isBool := outcome.(bool); !isVar && !isBool {
				c.errs.Mismatch(at, "type", fmt.Sprintf("%q is a fact.", key), "true or false", fmt.Sprint(outcome))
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
	for _, match := range placeholderRe.FindAllStringSubmatch(text, -1) {
		if _, isVar := c.vars[match[1]]; !isVar && !c.facts[match[1]] && !slices.Contains(args, match[1]) {
			c.errs.Mismatch(at, "unknown_reference", "A text has a place for something this command does not have.", "`{{name}}` for a variable, a fact or one of: "+orNone(args), match[0])
		}
	}
}

// withoutSpread checks the places that make a line stand for several, and leaves the others.
func (c *checker) withoutSpread(at string, command commandDef, text string) string {
	for _, line := range strings.Split(text, "\n") {
		id := ""
		for _, place := range spreadRe.FindAllStringSubmatch(line, -1) {
			isCount := place[2] == "" && command.Args[place[1]].Default != "" && len(command.Args[place[1]].Values) > 0 && !slices.ContainsFunc(command.Args[place[1]].Values, func(value string) bool {
				number, err := strconv.Atoi(value)
				return err != nil || number < 1 || number > maxLines
			})
			if !isCount && !c.lines[place[1]] || id != "" && id != place[1] {
				c.errs.Mismatch(at, "unknown_reference", "A line can stand for several of one thing only.", fmt.Sprintf("`{{#name}}` for one argument with a `default` whose `values` are numbers from 1 to %d, or one variable with `lines`", maxLines), place[0])
			}
			id = place[1]
		}
	}
	return spreadRe.ReplaceAllString(text, "")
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
	for index, t := range sys.Tools {
		if !slices.Contains(names, t.Name) {
			c.errs.Mismatch(engine.Path("tools", index, "name"), "unknown_reference", "A tool has no command.", "the first word of one of the commands", fmt.Sprintf("%q", t.Name))
		}
	}
	mayBeRoot := c.sc["sudo"] == true || engine.Str(c.sc, "user") == "root"
	for index, cmd := range sys.Commands {
		at := engine.Path("commands", index)
		if seen[cmd.ID] {
			c.errs.Mismatch(at+".id", "duplicate_id", "Two commands share an id.", "a different id for every command", fmt.Sprintf("%q used again", cmd.ID))
		}
		seen[cmd.ID] = true
		var args []string
		for inner, form := range cmd.Run {
			words := strings.Fields(form)
			if len(words) == 0 || words[0] != cmd.tool() || strings.ContainsAny(words[0], "<|") {
				c.errs.Mismatch(engine.Path("commands", index, "run", inner), "invalid_form", "The forms of a command start with the same tool.", fmt.Sprintf("a form that starts with %q", cmd.tool()), fmt.Sprintf("%q", form))
			}
			for _, word := range words {
				if _, name, ok := strings.Cut(strings.TrimSuffix(word, ">"), "<"); ok && !slices.Contains(args, name) {
					args = append(args, name)
				}
				if isFlag(word) {
					c.errs.Mismatch(engine.Path("commands", index, "run", inner), "invalid_form", "Options are listed under `flags`, so a learner may type them in any place.", "a form without options", fmt.Sprintf("%q", word))
				}
			}
		}
		if slices.Contains(commands, cmd.tool()) || cmd.tool() == "sudo" || c.sc["writable"] == true && slices.Contains(fileCommands, cmd.tool()) {
			c.errs.Mismatch(at+".run", "reserved_name", "The shell already has this command.", "a tool the shell does not have itself", fmt.Sprintf("%q", cmd.tool()))
		}
		for _, flag := range sys.flags(cmd) {
			for _, flagName := range flag.Names {
				if !isFlag(flagName) && !digitFlagRe.MatchString(flagName) {
					c.errs.Mismatch(at+".flags", "invalid_form", "An option starts with - or +.", "names such as -n or --namespace", fmt.Sprintf("%q", flagName))
				}
			}
			name := flag.Arg
			if name == "" {
				name = strings.TrimLeft(flag.Names[0], "-+")
			}
			args = append(args, name)
		}
		if at, text := engine.Path("commands", index, "needs_root"), cmd.Root; spreadRe.MatchString(text) {
			c.errs.Mismatch(at, "unknown_reference", "Only a line of an `output` can stand for several.", "a text without `{{#...}}`", text)
		}
		for _, name := range sortedNames(cmd.Args) {
			if c.lines[name] {
				c.errs.Mismatch(engine.Path("commands", index, "args", name), "duplicate_id", "An argument and a variable with lines share a name.", "two different names", fmt.Sprintf("%q", name))
			}
			if text := cmd.Args[name].Otherwise; spreadRe.MatchString(text) {
				c.errs.Mismatch(engine.Path("commands", index, "args", name, "otherwise"), "unknown_reference", "Only a line of an `output` can stand for several.", "a text without `{{#...}}`", text)
			}
			if !slices.Contains(args, name) {
				c.errs.Mismatch(engine.Path("commands", index, "args", name), "unknown_reference", "This argument is in no form and no option of the command.", "one of: "+orNone(args), fmt.Sprintf("%q", name))
			}
		}
		if cmd.Root != "" && !mayBeRoot {
			c.errs.Mismatch(at+".needs_root", "unreachable", "Nobody can run this command.", "`sudo: true` in the scenario, or the user root", "neither")
		}
		for inner, outcome := range cmd.Outcomes {
			c.checkOutcome(engine.Path("commands", index, "outcomes", inner), cmd, outcome, append(args[:len(args):len(args)], sudoArg), inner == len(cmd.Outcomes)-1)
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

func (c *checker) checkOutcome(at string, command commandDef, answer outcome, args []string, last bool) {
	switch {
	case last && len(answer.When) > 0:
		c.errs.Mismatch(at+".when", "no_default", "A command must always answer.", "a last outcome without `when`", "a condition on the last outcome")
	case !last && len(answer.When) == 0:
		c.errs.Mismatch(at, "unreachable", "The outcomes after this one can never happen.", "`when` on every outcome but the last", "none")
	}
	c.condition(at+".when", answer.When, args)
	c.places(at+".output", c.withoutSpread(at+".output", command, answer.Output), args)
	c.places(at+".consequence", answer.Consequence, args)
	for _, id := range sortedNames(answer.Set) {
		if c.lines[id] {
			c.places(at+".set", answer.Set[id], nil)
			continue
		}
		values, ok := c.vars[id]
		if !ok || !strings.Contains(answer.Set[id], "{{") && !slices.Contains(values, answer.Set[id]) {
			c.errs.Mismatch(at+".set", "unknown_reference", "The command sets something the lab does not have.", "a variable and one of its values", fmt.Sprintf("%s: %s", id, answer.Set[id]))
		}
		c.places(at+".set", answer.Set[id], args)
		if name := strings.Trim(answer.Set[id], "{}"); c.lines[name] {
			c.errs.Mismatch(at+".set", "type", "Lines do not fit in a variable with named values.", "a value of this variable", fmt.Sprintf("%s: %s", id, answer.Set[id]))
		}
		if name, isArg := strings.CutPrefix(strings.TrimSuffix(answer.Set[id], "}}"), "{{"); ok && isArg {
			allowed := command.Args[name].Values
			switch typed := answer.When["<"+name+">"].(type) { // the outcome may take only some of them
			case string:
				allowed = []string{typed}
			case []any:
				allowed = engine.Strings(engine.Obj{"typed": typed}, "typed")
			}
			c.typedValues(at+".set", id, name, allowed)
		}
	}
	for _, id := range sortedNames(answer.Add) {
		if !c.lines[id] {
			c.errs.Mismatch(at+".add", "unknown_reference", "The command adds a line to something that holds none.", "a variable with `lines: true`", fmt.Sprintf("%q", id))
		}
		if _, both := answer.Set[id]; both {
			c.errs.Mismatch(at+".add", "duplicate_id", "One outcome sets a variable and adds to it.", "`set` or `add` for one variable", fmt.Sprintf("%q", id))
		}
		c.places(at+".add", answer.Add[id], args)
	}
	for _, path := range sortedNames(answer.Write) {
		if normalize(path, "/", "/") != path {
			c.errs.Mismatch(at+".write", "invalid_path", "A file path is not usable.", "an absolute path such as /etc/hosts", fmt.Sprintf("%q", path))
		}
	}
	c.found(at+".reveals", answer.Reveals, true)
	if answer.Harm && answer.Consequence == "" {
		c.errs.Mismatch(at+".consequence", "required", "A harmful outcome says what it did.", "a sentence the learner reads", "nothing")
	}
	if answer.Show == nil {
		return
	}
	rows := tableOf(answer.Output, answer.Show.Columns)
	if rows == nil {
		c.errs.Mismatch(at+".show", "not_a_table", "The output cannot be read as this table.", fmt.Sprintf("%d columns in every line, two or more spaces apart: %s", len(answer.Show.Columns), strings.Join(answer.Show.Columns, ", ")), "a line that does not fit, or no rows")
		return
	}
	if answer.Show.As != "chart" {
		return
	}
	for _, rule := range rows {
		for _, cell := range rule.(engine.List)[1:] {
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
		for inner, entry := range engine.Items(it, "states") {
			c.condition(at+".states."+strconv.Itoa(inner)+".when", engine.Map(engine.AsMap(entry), "when"), nil)
		}
	}
	for index, one := range engine.Items(source, "nodes") {
		node := engine.AsMap(one)
		at := engine.Path("picture.nodes", index)
		if id := engine.Str(node, "id"); ids[id] {
			c.errs.Mismatch(at+".id", "duplicate_id", "Two parts of the picture share an id.", "a different id for every part", fmt.Sprintf("%q used again", id))
		} else {
			ids[id] = true
		}
		item(at, node)
	}
	for index, line := range engine.Items(source, "links") {
		link := engine.AsMap(line)
		at := engine.Path("picture.links", index)
		for _, end := range []string{"from", "to"} {
			if !ids[engine.Str(link, end)] {
				c.errs.Mismatch(at+"."+end, "unknown_reference", "A connection ends at a part the picture does not have.", "the id of one of the picture's nodes", fmt.Sprintf("%q", engine.Str(link, end)))
			}
		}
		item(at, link)
	}
}
