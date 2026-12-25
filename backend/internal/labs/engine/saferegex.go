package engine

import (
	"fmt"
	"regexp"
	"regexp/syntax"
	"strings"
	"unicode/utf8"
)

// Regex is a learner-supplied pattern, bounded so it cannot hang a worker (ARCHITECTURE §7.1,
// ReDoS): at most MaxPatternLength characters, and matching runs on Go's RE2 engine, which takes
// time linear in the subject whatever the pattern. RE2 has no backreferences or lookaround: such a
// pattern is refused as invalid, with the same message as any other pattern that does not compile.
type Regex struct{ re *regexp.Regexp }

// CompileRegex compiles a pattern, or says why it was refused.
func CompileRegex(pattern string, ignoreCase bool) (*Regex, string) {
	if utf8.RuneCountInString(pattern) > MaxPatternLength {
		return nil, fmt.Sprintf("pattern too long (at most %d characters)", MaxPatternLength)
	}
	if ignoreCase {
		pattern = "(?i)" + pattern
	}
	parsed, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil || tooBig(parsed) {
		return nil, "invalid pattern"
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, "invalid pattern"
	}
	return &Regex{re}, ""
}

// MatchingKeys are the indexes of the lines that match (or, inverted, that do not).
func (r *Regex) MatchingKeys(lines []string, invert bool) []int {
	var keys []int
	for i, l := range lines {
		if r.re.MatchString(l) != invert {
			keys = append(keys, i)
		}
	}
	return keys
}

// maxReplaced bounds how many matches of one line are replaced: a pattern that matches everywhere
// must not multiply a line by the length of the replacement.
const maxReplaced = 1000

// Replace puts a literal text in place of the first match in a line, or of every match.
func (r *Regex) Replace(line, with string, everywhere bool) string {
	limit := 1
	if everywhere {
		limit = maxReplaced
	}
	var out strings.Builder
	at := 0
	for _, m := range r.re.FindAllStringIndex(line, limit) {
		out.WriteString(line[at:m[0]] + with)
		at = m[1]
	}
	return out.String() + line[at:]
}

// maxRepeat bounds counted repetition: `x{1000}` inside a 100 character pattern would compile to a
// program thousands of times its size, and matching costs input length times program size.
const maxRepeat = 20

func tooBig(re *syntax.Regexp) bool {
	if re.Op == syntax.OpRepeat && (re.Min > maxRepeat || re.Max > maxRepeat) {
		return true
	}
	for _, sub := range re.Sub {
		if tooBig(sub) {
			return true
		}
	}
	return false
}
