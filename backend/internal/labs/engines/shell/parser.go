package shell

import (
	"fmt"
	"unicode"

	"cybercompass/internal/labs/engine"
)

// The parser splits a command line into pipeline stages of words (ARCHITECTURE §7.1). Only words,
// quotes and `|` exist: redirects, `;`, `&&`, `||`, `&`, backticks, `$()`, `${}` and subshells are
// refused with a message a learner can act on, never an error. There is no expansion: `$HOME` and
// globs are plain text (except `find -name`, which matches its own pattern).

// refused are the characters refused outside single quotes, with what they would have done.
var refused = map[rune]string{
	';': `chaining commands with ";"`,
	'&': `background jobs and "&&"`,
	'>': `redirecting output with ">"`,
	'<': `redirecting input with "<"`,
	'`': "command substitution with backticks",
	'$': `variables and "$(...)"`,
	'(': "subshells",
	')': "subshells",
	'{': "brace expansion",
	'}': "brace expansion",
}

func refusal(c rune) string {
	return "this lab shell does not support " + refused[c] + `. Run one command at a time, and use | to pass output to the next command.`
}

// parse returns the stages, or the message saying why the line was refused.
func parse(line string) (stages [][]string, errMsg string) {
	if len(line) > engine.MaxCommandLength {
		return nil, fmt.Sprintf("command too long (at most %d characters)", engine.MaxCommandLength)
	}
	stages = [][]string{{}}
	var word *string
	add := func(r rune) {
		if word == nil {
			s := ""
			word = &s
		}
		*word += string(r)
	}
	flush := func() {
		if word != nil {
			stages[len(stages)-1] = append(stages[len(stages)-1], *word)
			word = nil
		}
	}
	var quote rune
	chars := []rune(line)
	for i, c := range chars {
		switch {
		case quote == '\'':
			if c == '\'' {
				quote = 0
			} else {
				add(c)
			}
		case quote == '"':
			switch c {
			case '"':
				quote = 0
			case '$', '`':
				return nil, refusal(c)
			default:
				add(c)
			}
		case c == '\'' || c == '"':
			quote = c
			if word == nil {
				s := ""
				word = &s
			}
		case c == '|':
			if i+1 < len(chars) && chars[i+1] == '|' {
				return nil, `this lab shell does not support "||". Run one command at a time.`
			}
			flush()
			if len(stages[len(stages)-1]) == 0 {
				return nil, `syntax error near "|"`
			}
			stages = append(stages, []string{})
		case refused[c] != "":
			return nil, refusal(c)
		case unicode.IsSpace(c):
			flush()
		default:
			add(c)
		}
	}
	if quote != 0 {
		return nil, "unclosed quote"
	}
	flush()
	if len(stages) > 1 && len(stages[len(stages)-1]) == 0 {
		return nil, "syntax error: the pipe has nothing after it"
	}
	if len(stages) > engine.MaxPipeStages {
		return nil, fmt.Sprintf("too many pipe stages (at most %d)", engine.MaxPipeStages)
	}
	if len(stages) == 1 && len(stages[0]) == 0 {
		return [][]string{}, ""
	}
	return stages, ""
}
