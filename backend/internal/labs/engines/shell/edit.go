package shell

import (
	"fmt"
	"slices"
	"strings"

	"cybercompass/internal/labs/engine"
)

// Changing files (scenarios with `writable`, D119): cp, mv, rm, truncate, tee, sed and an editor.
// Changes live in the attempt's state as path -> text (null once removed), never in the scenario.

// fileCommands exist only in a writable scenario.
var fileCommands = []string{"cp", "mv", "rm", "tee", "truncate", "sed", "nano", "vi", "vim"}

const (
	maxWritten = 32 * 1024 // all changed files together, so an attempt stays far from its cap
	maxEdit    = 6000      // bytes of one file in the editor: it travels inside one action
)

func mayWrite(sc engine.Obj, path string, root bool) bool {
	home := engine.Str(sc, "home")
	return root || engine.Str(sc, "user") == "root" || strings.HasPrefix(path, home+"/") || strings.HasPrefix(path, "/tmp/")
}

// put stores a changed file (nil removes it); a message says why it could not.
func put(sc, state engine.Obj, name, shown, path string, text any, root bool) string {
	if !mayWrite(sc, path, root) {
		msg := name + ": " + shown + ": Permission denied"
		if sc["sudo"] == true {
			msg += ". This file belongs to root: put sudo in front of the command."
		}
		return msg
	}
	if old, exists := engine.Map(sc, "files")[path]; exists && old != text && onlySource(sc, state, path) {
		return keepUnread(name, shown)
	}
	if tooMuchWritten(state, path, text) {
		return name + ": this lab keeps at most 32 KB of changed files"
	}
	engine.Map(state, "files")[path] = text
	return ""
}

func keepUnread(name, shown string) string {
	return name + ": " + shown + ": this lab keeps the file as it is until you have read it"
}

// tooMuchWritten says whether the changed files, names included, would pass maxWritten with this one.
func tooMuchWritten(state engine.Obj, path string, text any) bool {
	size := 0
	for other, body := range engine.Map(state, "files") {
		if other != path {
			written, _ := body.(string)
			size += len(other) + len(written)
		}
	}
	written, _ := text.(string)
	return size+len(path)+len(written) > maxWritten
}

// onlySource says whether losing a file of the scenario now would leave the learner stuck: a task asks
// to read it, or it tells something that nothing else in the lab does.
func onlySource(sc, state engine.Obj, path string) bool {
	if slices.Contains(engine.Strings(state, "read"), path) {
		return false
	}
	for _, item := range engine.Items(sc, "checkpoints") {
		if cp := engine.AsMap(item); engine.Str(cp, "kind") == "read" && engine.Str(cp, "path") == path && isOriginal(state, path) {
			return true
		}
	}
	tells, elsewhere := []string{}, []string{}
	for _, entry := range engine.Items(sc, "reads") {
		if rule := engine.AsMap(entry); engine.Str(rule, "path") == path {
			tells = append(tells, engine.Strings(rule, "reveals")...)
		} else {
			elsewhere = append(elsewhere, engine.Strings(rule, "reveals")...)
		}
	}
	for _, item := range engine.Items(sc, "commands") {
		for _, outcome := range engine.Items(engine.AsMap(item), "outcomes") {
			elsewhere = append(elsewhere, engine.Strings(engine.AsMap(outcome), "reveals")...)
		}
	}
	found := engine.Strings(state, "found")
	return slices.ContainsFunc(tells, func(id string) bool { return !slices.Contains(elsewhere, id) && !slices.Contains(found, id) })
}

// isOriginal says whether the learner has not written the file: one they made, such as a backup, is theirs.
func isOriginal(state engine.Obj, path string) bool {
	_, written := engine.Map(state, "files")[path]
	return !written
}

// edit runs one of fileCommands. sc has the files as they are now.
func edit(name string, args []string, stdin *string, sc, state engine.Obj, root bool) (*string, string) {
	files, dirs := engine.Map(sc, "files"), dirsOf(sc)
	resolve := func(path string) string { return normalize(path, engine.Str(state, "cwd"), engine.Str(sc, "home")) }
	var operands []string
	given := map[string]bool{}
	allowed := map[string]string{"cp": "-p -f", "mv": "-f", "rm": "-f", "tee": "-a", "truncate": "-s", "sed": "-i -E"}[name]
	size := ""
	backup := ""
	for index := 0; index < len(args); index++ {
		first := args[index]
		switch {
		case !isFlag(first):
			operands = append(operands, first)
		case name == "truncate" && first == "-s" && index+1 < len(args):
			index++
			size = args[index]
		case name == "truncate" && strings.HasPrefix(first, "-s"):
			size = first[2:]
		case name == "sed" && strings.HasPrefix(first, "-i"):
			given["-i"], backup = true, first[2:]
		case slices.Contains(strings.Fields(allowed), first):
			given[first] = true
		default:
			return nil, fmt.Sprintf("%s: unsupported option %s (supported: %s)", name, first, allowed)
		}
	}
	text := func(arg string) (string, string) {
		path := resolve(arg)
		if t, ok := files[path].(string); ok {
			return t, ""
		}
		if dirs[path] {
			return "", name + ": " + arg + ": Is a directory. This lab works on single files."
		}
		return "", name + ": cannot stat '" + arg + "': No such file or directory"
	}
	switch name {
	case "cp", "mv":
		if len(operands) != 2 {
			return nil, name + ": give one file and where to put it, for example " + name + " notes.txt notes.bak"
		}
		body, problem := text(operands[0])
		if problem != "" {
			return nil, problem
		}
		from, to := resolve(operands[0]), resolve(operands[1])
		if dirs[to] {
			to = strings.TrimRight(to, "/") + from[strings.LastIndex(from, "/"):]
		}
		if !dirs[parentOf(to)] {
			return nil, name + ": cannot create '" + operands[1] + "': No such file or directory"
		}
		if from == to {
			return nil, name + ": '" + operands[0] + "' and '" + operands[1] + "' are the same file"
		}
		if name == "mv" && onlySource(sc, state, from) {
			return nil, keepUnread(name, operands[0])
		}
		if name == "mv" && !mayWrite(sc, from, root) {
			return nil, put(sc, state, name, operands[0], from, nil, root)
		}
		if problem := put(sc, state, name, operands[1], to, body, root); problem != "" {
			return nil, problem
		}
		if name == "mv" {
			return ptr(""), put(sc, state, name, operands[0], from, nil, root)
		}
		return ptr(""), ""
	case "rm":
		if len(operands) == 0 {
			return nil, "rm: missing operand"
		}
		for _, operand := range operands {
			if _, problem := text(operand); problem != "" {
				return nil, strings.Replace(problem, "cannot stat", "cannot remove", 1)
			}
			if problem := put(sc, state, name, operand, resolve(operand), nil, root); problem != "" {
				return nil, problem
			}
		}
		return ptr(""), ""
	case "truncate":
		if size != "0" || len(operands) != 1 {
			return nil, "truncate: this lab empties one file: truncate -s 0 FILE"
		}
		if _, problem := text(operands[0]); problem != "" {
			return nil, problem
		}
		return ptr(""), put(sc, state, name, operands[0], resolve(operands[0]), "", root)
	case "tee":
		if stdin == nil || len(operands) != 1 {
			return nil, `tee: pipe text into it and name one file, for example echo "text" | tee -a FILE`
		}
		path := resolve(operands[0])
		if dirs[path] || !dirs[parentOf(path)] {
			return nil, "tee: " + operands[0] + ": No such file, or it is a directory"
		}
		body := *stdin
		if old, ok := files[path].(string); ok && given["-a"] {
			if old != "" && !strings.HasSuffix(old, "\n") {
				old += "\n"
			}
			body = old + body
		}
		return stdin, put(sc, state, name, operands[0], path, body, root)
	case "sed":
		return sed(operands, given, backup, stdin, text, func(shown, path, body string) string {
			return put(sc, state, name, shown, path, body, root)
		}, resolve, func(path string) { readFile(sc, state, path) })
	}
	return nil, name + ": open one file on its own, for example nano /etc/hosts"
}

// sed supports the one form people reach for, `s/old/new/` with the flags g and i, printed or saved
// with -i (-i.bak keeps the old file).
func sed(operands []string, given map[string]bool, backup string, stdin *string, read func(string) (string, string), write func(shown, path, body string) string, resolve func(string) string, wasRead func(path string)) (*string, string) {
	const usage = `sed: this lab supports sed 's/old/new/' FILE, with -i to save the change. Or open the file with nano.`
	if len(operands) == 0 || len(operands[0]) < 4 || operands[0][0] != 's' {
		return nil, usage
	}
	delimiter := operands[0][1]
	var fields []string
	var field strings.Builder
	script := operands[0][2:]
	for index := 0; index < len(script); index++ {
		switch {
		case script[index] == '\\' && index+1 < len(script) && script[index+1] == delimiter:
			field.WriteByte(delimiter)
			index++
		case script[index] == delimiter:
			fields = append(fields, field.String())
			field.Reset()
		default:
			field.WriteByte(script[index])
		}
	}
	if len(fields) != 2 || strings.Trim(field.String(), "gi") != "" || delimiter >= 0x80 {
		return nil, usage
	}
	pattern, replacement := fields[0], fields[1]
	if strings.ContainsAny(replacement, `&\`) {
		return nil, `sed: & and \1 in the replacement are not supported in this lab`
	}
	if !given["-E"] {
		pattern = basicPattern(pattern)
	}
	re, msg := engine.CompileRegex(pattern, strings.Contains(field.String(), "i"))
	if msg != "" {
		return nil, "sed: " + msg
	}
	everywhere := strings.Contains(field.String(), "g")
	change := func(text string) (string, string) {
		text, ending := strings.CutSuffix(text, "\n")
		if text == "" && !ending {
			return "", ""
		}
		lines := strings.Split(text, "\n")
		size := 0
		for index := range lines {
			lines[index] = re.Replace(lines[index], replacement, everywhere)
			if size += len(lines[index]) + 1; size > maxWork {
				return "", "sed: too much output for this lab"
			}
		}
		if ending {
			lines = append(lines, "")
		}
		return strings.Join(lines, "\n"), ""
	}
	if len(operands) == 1 {
		if stdin == nil || given["-i"] {
			return nil, usage
		}
		return wrap(change(*stdin))
	}
	if len(operands) != 2 {
		return nil, usage
	}
	body, problem := read(operands[1])
	if problem != "" {
		return nil, problem
	}
	changed, problem := change(body)
	if problem != "" {
		return nil, problem
	}
	path := resolve(operands[1])
	if !given["-i"] {
		wasRead(path)
		return &changed, ""
	}
	if backup != "" {
		if problem := write(operands[1]+backup, path+backup, body); problem != "" {
			return nil, problem
		}
	}
	return ptr(""), write(operands[1], path, changed)
}

// basicPattern turns GNU sed's basic expression into the extended form: there `(` is a character and
// `\(` a group, and the other way round without -E.
func basicPattern(pattern string) string {
	const swapped = "+?(){}|"
	var out strings.Builder
	for index := 0; index < len(pattern); index++ {
		switch {
		case pattern[index] == '\\' && index+1 < len(pattern):
			index++
			if !strings.ContainsRune(swapped, rune(pattern[index])) {
				out.WriteByte('\\')
			}
			out.WriteByte(pattern[index])
		case strings.ContainsRune(swapped, rune(pattern[index])):
			out.WriteString(`\` + pattern[index:index+1])
		default:
			out.WriteByte(pattern[index])
		}
	}
	return out.String()
}

// openEditor answers `nano FILE`: the browser shows the text and sends a `write` action to save it.
func openEditor(name string, args []string, sc, state engine.Obj, root bool) (engine.Obj, string) {
	if len(args) != 1 || isFlag(args[0]) {
		return nil, name + ": open one file, for example " + name + " /etc/hosts"
	}
	path := normalize(args[0], engine.Str(state, "cwd"), engine.Str(sc, "home"))
	dirs := dirsOf(sc)
	if dirs[path] || !dirs[parentOf(path)] {
		return nil, name + ": " + args[0] + " is a directory, or its directory does not exist"
	}
	text, _ := engine.Map(sc, "files")[path].(string)
	if len(text) > maxEdit {
		return nil, name + ": the file is too large for this lab's editor (at most 6,000 bytes). Use sed, head or grep."
	}
	readFile(sc, state, path)
	return engine.Obj{"path": path, "text": text, "sudo": root, "read_only": !mayWrite(sc, path, root)}, ""
}

// write saves what the editor sends.
func write(sc, state, action engine.Obj) (string, bool, error) {
	path, text := engine.Str(action, "path"), engine.Str(action, "text")
	_, isText := action["text"].(string)
	if !strings.HasPrefix(path, "/") || normalize(path, "/", "/") != path || !isText || len(text) > maxEdit {
		return "", false, engine.Reject("Save a file by its full path, with at most 6,000 bytes.")
	}
	if dirs := dirsOf(sc); dirs[path] || !dirs[parentOf(path)] {
		return "", false, engine.Reject("There is no such place in this lab.")
	}
	root := action["sudo"] == true && sc["sudo"] == true
	if problem := put(sc, state, "nano", path, path, text, root); problem != "" {
		return problem, true, nil
	}
	return fmt.Sprintf("[ Wrote %d lines ]", len(linesOf(text))), false, nil
}
