package shell

import (
	"strings"

	"cybercompass/internal/labs/engine"
)

// The toolbox (D120) is what the "What do you want to do?" helper and Tab completion offer: every
// command this scenario runs, with its parts and options explained, and nothing it would refuse. It
// is the same list for every state, so it cannot say which command solves a task.

type flagHelpText struct{ names, value, means string }

type builtin struct {
	usage, goal, about string
	flags              []flagHelpText
}

var builtins = []builtin{
	{"ls <folder>", "See what is in a folder", "Lists the files and folders. Without a folder, the one you are in.", []flagHelpText{{"-l", "", "one per line, with sizes"}, {"-a", "", "also names that start with a dot"}}},
	{"cd <folder>", "Go to another folder", "Changes the folder you are in. cd alone goes home, cd .. goes up.", nil},
	{"pwd", "See which folder I am in", "Prints the folder you are in.", nil},
	{"cat <file>", "Read a file", "Prints the whole file.", nil},
	{"head <file>", "Read the start of a file", "Prints the first 10 lines.", []flagHelpText{{"-n", "number", "how many lines"}}},
	{"tail <file>", "Read the end of a file", "Prints the last 10 lines: the newest entries of a log.", []flagHelpText{{"-n", "number", "how many lines"}}},
	{"grep <text> <file>", "Find lines that contain a text", "Prints the lines that match. It also filters what another command prints: command | grep text.", []flagHelpText{{"-i", "", "ignore upper and lower case"}, {"-n", "", "show line numbers"}, {"-c", "", "only count the lines"}, {"-v", "", "lines that do not match"}, {"-E", "", "the text is a regular expression"}}},
	{"wc <file>", "Count lines, words or characters", "Counts what is in a file or what another command prints.", []flagHelpText{{"-l", "", "lines"}, {"-w", "", "words"}, {"-c", "", "characters"}}},
	{"sort <file>", "Put lines in order", "Sorts the lines of a file or of another command's output.", []flagHelpText{{"-r", "", "largest or last first"}, {"-n", "", "by number"}, {"-u", "", "each line once"}}},
	{"uniq", "Join repeated lines", "Joins equal lines that follow each other, so sort first: sort | uniq -c.", []flagHelpText{{"-c", "", "say how often each came"}}},
	{"cut -d <character> -f <fields>", "Take columns out of lines", "Keeps the fields you name, split at a character.", []flagHelpText{{"-d", "character", "what separates the fields"}, {"-f", "numbers", "which fields, such as 1,3"}}},
	{"find <folder>", "Find a file by its name", "Lists everything below a folder.", []flagHelpText{{"-name", "pattern", "only names like this, such as '*.log'"}, {"-type", "f or d", "only files, or only folders"}}},
	{"whoami", "See which user I am", "Prints your user name.", nil},
	{"id", "See my user and groups", "Prints your user and group numbers.", nil},
	{"hostname", "See the name of this machine", "Prints the host name.", nil},
	{"echo <text>", "Print a text", "Prints what you give it, for example to pass it to another command.", nil},
}

var editing = []builtin{
	{"nano <file>", "Change a file in an editor", "Opens the file so you can change it and save.", nil},
	{"cp <from> <to>", "Copy a file", "Makes a copy, for example a backup before a change, or puts a backup back.", nil},
	{"mv <from> <to>", "Move or rename a file", "Moves the file to the new place or name.", nil},
	{"rm <file>", "Delete a file", "Removes the file. There is no undo.", nil},
	{"truncate -s 0 <file>", "Empty a file but keep it", "Cuts the file to nothing. A program that writes to it goes on.", nil},
	{"tee -a <file>", "Add a line to a file", `Saves what it receives: echo "text" | tee -a file.`, []flagHelpText{{"-a", "", "add at the end instead of replacing"}}},
	{"sed 's/old/new/' <file>", "Replace a text in a file", "Prints the file with the text replaced; -i saves it.", []flagHelpText{{"-i", "", "save the change in the file"}, {"-E", "", "old is an extended regular expression"}}},
}

func (b builtin) entry(tool string) engine.Obj {
	flags := engine.List{}
	for _, help := range b.flags {
		flags = append(flags, engine.Obj{"names": engine.List{help.names}, "value": help.value, "means": help.means})
	}
	return engine.Obj{"tool": tool, "usage": engine.List{b.usage}, "goal": b.goal, "about": b.about, "parts": engine.List{}, "flags": flags, "root": false}
}

func toolbox(sc engine.Obj) engine.List {
	out := engine.List{}
	sys := systemOf(sc)
	for _, command := range sys.Commands {
		flags := engine.List{}
		for _, flag := range sys.flags(command) {
			flags = append(flags, engine.Obj{"names": engine.ToList(flag.Names), "value": flag.Arg, "means": flag.Means})
		}
		parts := engine.List{}
		for _, part := range command.Parts {
			parts = append(parts, engine.Obj{"text": part.Text, "means": part.Means})
		}
		for _, name := range sortedNames(command.Args) {
			if means := command.Args[name].Means; means != "" && strings.Contains(strings.Join(command.Run, " "), "<"+name+">") {
				parts = append(parts, engine.Obj{"text": "<" + name + ">", "means": means})
			}
		}
		out = append(out, engine.Obj{"tool": command.tool(), "usage": engine.ToList(command.Run), "goal": command.Goal, "about": command.About, "parts": parts, "flags": flags, "root": command.Root != ""})
	}
	own := builtins
	if sc["writable"] == true {
		own = append(own[:len(own):len(own)], editing...)
	}
	for _, builtinTool := range own {
		out = append(out, builtinTool.entry(strings.Fields(builtinTool.usage)[0]))
	}
	return out
}

func helpAll(sc engine.Obj) string {
	var out strings.Builder
	out.WriteString("Commands of this lab:\n")
	seen := map[string]bool{}
	for _, item := range toolbox(sc) {
		entry := engine.AsMap(item)
		tool := engine.Str(entry, "tool")
		if !seen[tool] {
			seen[tool] = true
			out.WriteString("  " + tool + "\n")
		}
	}
	out.WriteString("Type help and a name, such as help " + engine.Str(engine.AsMap(toolbox(sc)[0]), "tool") + ", for its forms. Pipes work: command | grep text\n")
	return out.String()
}

func helpFor(sc engine.Obj, sys system, name string) string {
	var out strings.Builder
	for _, t := range sys.Tools {
		if t.Name == name && t.About != "" {
			out.WriteString(name + ": " + t.About + "\n")
		}
	}
	for _, item := range toolbox(sc) {
		if entry := engine.AsMap(item); engine.Str(entry, "tool") == name {
			out.WriteString("  " + engine.Strings(entry, "usage")[0] + "\n      " + engine.Str(entry, "goal") + "\n")
		}
	}
	if out.Len() == 0 {
		return "This lab has no command named " + name + ". Type help for the list.\n"
	}
	return out.String()
}
