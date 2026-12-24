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
	maxEdit    = 6000      // one file in the editor: it travels inside one action
)

func mayWrite(sc engine.Obj, p string, root bool) bool {
	home := engine.Str(sc, "home")
	return root || engine.Str(sc, "user") == "root" || strings.HasPrefix(p, home+"/") || strings.HasPrefix(p, "/tmp/")
}

// put stores a changed file (nil removes it); a message says why it could not.
func put(sc, state engine.Obj, name, shown, p string, text any, root bool) string {
	if !mayWrite(sc, p, root) {
		msg := name + ": " + shown + ": Permission denied"
		if sc["sudo"] == true {
			msg += ". This file belongs to root: put sudo in front of the command."
		}
		return msg
	}
	if s, ok := text.(string); ok {
		size := len(s)
		for other, t := range engine.Map(state, "files") {
			if o, isText := t.(string); isText && other != p {
				size += len(o)
			}
		}
		if size > maxWritten {
			return name + ": this lab keeps at most 32 KB of changed files"
		}
	}
	engine.Map(state, "files")[p] = text
	return ""
}

// edit runs one of fileCommands. sc has the files as they are now.
func edit(name string, args []string, stdin *string, sc, state engine.Obj, root bool) (*string, string) {
	files, dirs := engine.Map(sc, "files"), dirsOf(sc)
	resolve := func(p string) string { return normalize(p, engine.Str(state, "cwd"), engine.Str(sc, "home")) }
	var operands []string
	given := map[string]bool{}
	allowed := map[string]string{"cp": "-p -f", "mv": "-f", "rm": "-f", "tee": "-a", "truncate": "-s", "sed": "-i -E -n"}[name]
	size := ""
	backup := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case !isFlag(a):
			operands = append(operands, a)
		case name == "truncate" && a == "-s" && i+1 < len(args):
			i++
			size = args[i]
		case name == "truncate" && strings.HasPrefix(a, "-s"):
			size = a[2:]
		case name == "sed" && strings.HasPrefix(a, "-i"):
			given["-i"], backup = true, a[2:]
		case slices.Contains(strings.Fields(allowed), a):
			given[a] = true
		default:
			return nil, fmt.Sprintf("%s: unsupported option %s (supported: %s)", name, a, allowed)
		}
	}
	text := func(arg string) (string, string) {
		p := resolve(arg)
		if t, ok := files[p].(string); ok {
			return t, ""
		}
		if dirs[p] {
			return "", name + ": " + arg + ": Is a directory. This lab works on single files."
		}
		return "", name + ": cannot stat '" + arg + "': No such file or directory"
	}
	switch name {
	case "cp", "mv":
		if len(operands) != 2 {
			return nil, name + ": give one file and where to put it, for example " + name + " notes.txt notes.bak"
		}
		body, e := text(operands[0])
		if e != "" {
			return nil, e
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
		if name == "mv" && !mayWrite(sc, from, root) {
			return nil, put(sc, state, name, operands[0], from, nil, root)
		}
		if e := put(sc, state, name, operands[1], to, body, root); e != "" {
			return nil, e
		}
		if name == "mv" {
			return ptr(""), put(sc, state, name, operands[0], from, nil, root)
		}
		return ptr(""), ""
	case "rm":
		if len(operands) == 0 {
			return nil, "rm: missing operand"
		}
		for _, o := range operands {
			if _, e := text(o); e != "" {
				return nil, strings.Replace(e, "cannot stat", "cannot remove", 1)
			}
			if e := put(sc, state, name, o, resolve(o), nil, root); e != "" {
				return nil, e
			}
		}
		return ptr(""), ""
	case "truncate":
		if size != "0" || len(operands) != 1 {
			return nil, "truncate: this lab empties one file: truncate -s 0 FILE"
		}
		if _, e := text(operands[0]); e != "" {
			return nil, e
		}
		return ptr(""), put(sc, state, name, operands[0], resolve(operands[0]), "", root)
	case "tee":
		if stdin == nil || len(operands) != 1 {
			return nil, `tee: pipe text into it and name one file, for example echo "text" | tee -a FILE`
		}
		p := resolve(operands[0])
		if dirs[p] || !dirs[parentOf(p)] {
			return nil, "tee: " + operands[0] + ": No such file, or it is a directory"
		}
		body := *stdin
		if old, ok := files[p].(string); ok && given["-a"] {
			body = strings.TrimRight(old, "\n") + "\n" + body
		}
		return stdin, put(sc, state, name, operands[0], p, body, root)
	case "sed":
		return sed(operands, given, backup, stdin, text, func(shown, p, body string) string {
			return put(sc, state, name, shown, p, body, root)
		}, resolve)
	}
	return nil, name + ": open one file on its own, for example nano /etc/hosts"
}

// sed supports the one form people reach for, `s/old/new/` with the flags g and i, printed or saved
// with -i (-i.bak keeps the old file).
func sed(operands []string, given map[string]bool, backup string, stdin *string, read func(string) (string, string), write func(shown, p, body string) string, resolve func(string) string) (*string, string) {
	const usage = `sed: this lab supports sed 's/old/new/' FILE, with -i to save the change. Or open the file with nano.`
	if len(operands) == 0 || len(operands[0]) < 4 || operands[0][0] != 's' || given["-n"] {
		return nil, usage
	}
	delimiter := operands[0][1]
	var fields []string
	var field strings.Builder
	script := operands[0][2:]
	for i := 0; i < len(script); i++ {
		switch {
		case script[i] == '\\' && i+1 < len(script) && script[i+1] == delimiter:
			field.WriteByte(delimiter)
			i++
		case script[i] == delimiter:
			fields = append(fields, field.String())
			field.Reset()
		default:
			field.WriteByte(script[i])
		}
	}
	if len(fields) != 2 || strings.Trim(field.String(), "gi") != "" || delimiter >= 0x80 {
		return nil, usage
	}
	pattern, replacement := fields[0], fields[1]
	if strings.ContainsAny(replacement, `&\`) {
		return nil, `sed: & and \1 in the replacement are not supported in this lab`
	}
	if !given["-E"] { // in a basic expression these are ordinary characters
		pattern = strings.NewReplacer("+", `\+`, "?", `\?`, "(", `\(`, ")", `\)`, "{", `\{`, "}", `\}`, "|", `\|`).Replace(pattern)
	}
	re, msg := engine.CompileRegex(pattern, strings.Contains(field.String(), "i"))
	if msg != "" {
		return nil, "sed: " + msg
	}
	everywhere := strings.Contains(field.String(), "g")
	change := func(text string) (string, string) {
		lines := strings.Split(text, "\n")
		size := 0
		for i := range lines {
			lines[i] = re.Replace(lines[i], replacement, everywhere)
			if size += len(lines[i]) + 1; size > maxWork {
				return "", "sed: too much output for this lab"
			}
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
	body, e := read(operands[1])
	if e != "" {
		return nil, e
	}
	changed, e := change(body)
	if e != "" {
		return nil, e
	}
	if !given["-i"] {
		return &changed, ""
	}
	p := resolve(operands[1])
	if backup != "" {
		if e := write(operands[1]+backup, p+backup, body); e != "" {
			return nil, e
		}
	}
	return ptr(""), write(operands[1], p, changed)
}

// openEditor answers `nano FILE`: the browser shows the text and sends a `write` action to save it.
func openEditor(name string, args []string, sc, state engine.Obj, root bool) (engine.Obj, string) {
	if len(args) != 1 || isFlag(args[0]) {
		return nil, name + ": open one file, for example " + name + " /etc/hosts"
	}
	p := normalize(args[0], engine.Str(state, "cwd"), engine.Str(sc, "home"))
	dirs := dirsOf(sc)
	if dirs[p] || !dirs[parentOf(p)] {
		return nil, name + ": " + args[0] + " is a directory, or its directory does not exist"
	}
	text, _ := engine.Map(sc, "files")[p].(string)
	if len(text) > maxEdit {
		return nil, name + ": the file is too large for this lab's editor (at most 6,000 characters). Use sed, head or grep."
	}
	readFile(sc, state, p)
	return engine.Obj{"path": p, "text": text, "sudo": root, "read_only": !mayWrite(sc, p, root)}, ""
}

// write saves what the editor sends.
func write(sc, state, action engine.Obj) (string, bool, error) {
	p, text := engine.Str(action, "path"), engine.Str(action, "text")
	_, isText := action["text"].(string)
	if !strings.HasPrefix(p, "/") || normalize(p, "/", "/") != p || !isText || len(text) > maxEdit {
		return "", false, engine.Reject("Save a file by its full path, with at most 6,000 characters.")
	}
	if dirs := dirsOf(sc); dirs[p] || !dirs[parentOf(p)] {
		return "", false, engine.Reject("There is no such place in this lab.")
	}
	root := action["sudo"] == true && sc["sudo"] == true
	if e := put(sc, state, "nano", p, p, text, root); e != "" {
		return e, true, nil
	}
	return fmt.Sprintf("[ Wrote %d lines ]", len(linesOf(text))), false, nil
}
