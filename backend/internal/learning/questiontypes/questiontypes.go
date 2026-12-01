// Package questiontypes holds everything type-specific about exercise questions, in one place
// (ARCHITECTURE D31): checking a content-file entry, compiling it into what the learner sees
// (payload) and the hidden key (answer), and (from F8 Phase 4) checking and grading responses.
//
// File entry → payload / answer:
//   - single_choice, scenario: options (2 to 6), answer index → {options[, scenario]} / {option}
//   - multi_choice: options (3 to 6), answer indexes → {options} / {options}
//   - true_false: answer bool → [] / {value}
//   - fill_blank: text with one ___ per blank (1 to 4), answers per blank, optional case_sensitive → {text, blanks[, case_sensitive]} / {blanks[, case_sensitive]}
//   - matching: 3 to 6 [left, right] pairs → {left, right (shuffled)} / {matches}
//   - ordering: 3 to 7 items in the right order → {items (shuffled)} / {order}
package questiontypes

import (
	"cmp"
	"fmt"
	"hash/crc32"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	Blank            = "___"
	MaxText          = 300
	MaxBlankResponse = 100
)

// Types lists the question types.
var Types = []string{"single_choice", "multi_choice", "true_false", "fill_blank", "matching", "ordering", "scenario"}

// phpTrim is PHP's trim(): content keeps the Laravel importer's rules.
func phpTrim(s string) string { return strings.Trim(s, " \t\n\r\x00\x0b") }

// Validate lists the problems with one file entry; empty when it is valid.
func Validate(q map[string]any) []string {
	typ, _ := q["type"].(string)
	if !slices.Contains(Types, typ) {
		return []string{"type must be one of: " + strings.Join(Types, ", ")}
	}
	var errs []string
	add := func(s string) {
		if s != "" {
			errs = append(errs, s)
		}
	}
	switch typ {
	case "single_choice", "scenario":
		options, _ := q["options"].([]any)
		add(texts(q["options"], 2, 6, "options"))
		if n, ok := asInt(q["answer"]); !ok || n < 0 || n >= len(options) {
			add("answer must be the index of one of the options")
		}
		if s, ok := q["scenario"].(string); typ == "scenario" && (!ok || phpTrim(s) == "") {
			add("scenario is required")
		}
	case "multi_choice":
		add(texts(q["options"], 3, 6, "options"))
		count := len(asList(q["options"]))
		answer, ok := q["answer"].([]any)
		valid := ok && len(answer) > 0
		seen := map[int]bool{}
		for _, a := range answer {
			n, isInt := asInt(a)
			if !isInt || n < 0 || n >= count || seen[n] {
				valid = false
			}
			seen[n] = true
		}
		if !valid {
			add("answer must be a list of different option indexes")
		}
	case "true_false":
		if _, ok := q["answer"].(bool); !ok {
			add("answer must be true or false")
		}
	case "fill_blank":
		text, _ := q["text"].(string)
		blanks := strings.Count(text, Blank)
		if blanks < 1 || blanks > 4 {
			add("text must contain 1 to 4 blanks written as " + Blank)
		}
		answers, ok := q["answers"].([]any)
		valid := ok && len(answers) == blanks
		for _, a := range answers {
			accepted, isList := a.([]any)
			valid = valid && isList && len(accepted) > 0
			for _, t := range accepted {
				s, isStr := t.(string)
				valid = valid && isStr && phpTrim(s) != "" && utf8.RuneCountInString(s) <= MaxBlankResponse
			}
		}
		if !valid {
			add("answers must list the accepted texts for each blank")
		}
		if v, set := q["case_sensitive"]; set {
			if _, isBool := v.(bool); !isBool {
				add("case_sensitive must be true or false")
			}
		}
	case "matching":
		pairs, ok := q["pairs"].([]any)
		var left, right []any
		for _, p := range pairs {
			pair, isList := p.([]any)
			if !isList || len(pair) != 2 {
				ok = false
				break
			}
			left, right = append(left, pair[0]), append(right, pair[1])
		}
		if !ok {
			add("pairs must be a list of [left, right]")
			break
		}
		add(texts(left, 3, 6, "left items"))
		add(texts(right, 3, 6, "right items"))
	case "ordering":
		add(texts(q["items"], 3, 7, "items"))
	}
	if _, set := q["case_sensitive"]; set && typ != "fill_blank" {
		add("case_sensitive applies to fill_blank questions only")
	}
	return errs
}

// texts checks a list of min to max distinct, non-empty texts of at most MaxText characters.
func texts(v any, minN, maxN int, name string) string {
	list, ok := v.([]any)
	valid := ok && len(list) >= minN && len(list) <= maxN
	seen := map[string]bool{}
	distinct := true
	for _, t := range list {
		s, isStr := t.(string)
		if !isStr || phpTrim(s) == "" || utf8.RuneCountInString(s) > MaxText {
			valid = false
			continue
		}
		if seen[s] {
			distinct = false
		}
		seen[s] = true
	}
	if !valid {
		return fmt.Sprintf("%s must be a list of %d to %d texts of at most %d characters", name, minN, maxN, MaxText)
	}
	if !distinct {
		return name + " must be different from each other"
	}
	return ""
}

// Compiled is what the learner sees and the hidden key.
type Compiled struct {
	Payload any
	Answer  map[string]any
}

// Compile turns a valid file entry into its payload and answer. key ("lesson/question") seeds the
// order of shuffled items, so re-importing keeps it.
func Compile(key string, q map[string]any) Compiled {
	labels := func(list []any) []any {
		out := make([]any, len(list))
		for i, l := range list {
			out[i] = map[string]any{"id": i, "label": l}
		}
		return out
	}
	switch q["type"] {
	case "single_choice":
		n, _ := asInt(q["answer"])
		return Compiled{map[string]any{"options": labels(asList(q["options"]))}, map[string]any{"option": n}}
	case "scenario":
		n, _ := asInt(q["answer"])
		return Compiled{map[string]any{"scenario": q["scenario"], "options": labels(asList(q["options"]))}, map[string]any{"option": n}}
	case "multi_choice":
		var answer []int
		for _, a := range asList(q["answer"]) {
			n, _ := asInt(a)
			answer = append(answer, n)
		}
		slices.Sort(answer)
		return Compiled{map[string]any{"options": labels(asList(q["options"]))}, map[string]any{"options": answer}}
	case "true_false":
		return Compiled{[]any{}, map[string]any{"value": q["answer"]}}
	case "fill_blank":
		answers := asList(q["answers"])
		payload := map[string]any{"text": q["text"], "blanks": len(answers)}
		answer := map[string]any{"blanks": answers}
		// Shown to the learner too ("case matters"): the rule is not a secret.
		if cs, _ := q["case_sensitive"].(bool); cs {
			payload["case_sensitive"], answer["case_sensitive"] = true, true
		}
		return Compiled{payload, answer}
	case "matching":
		pairs := asList(q["pairs"])
		order := shuffle(key, len(pairs))
		left := make([]any, len(pairs))
		right := make([]any, len(pairs))
		positionOf := make([]int, len(pairs))
		for position, original := range order {
			right[position] = map[string]any{"id": position, "label": asList(pairs[original])[1]}
			positionOf[original] = position
		}
		for i, p := range pairs {
			left[i] = map[string]any{"id": i, "label": asList(p)[0]}
		}
		return Compiled{map[string]any{"left": left, "right": right}, map[string]any{"matches": positionOf}}
	case "ordering":
		items := asList(q["items"])
		order := shuffle(key, len(items))
		shown := make([]any, len(items))
		positionOf := make([]int, len(items))
		for position, original := range order {
			shown[position] = map[string]any{"id": position, "label": items[original]}
			positionOf[original] = position
		}
		return Compiled{map[string]any{"items": shown}, map[string]any{"order": positionOf}}
	}
	return Compiled{}
}

// shuffle is a permutation of 0..n-1 that depends only on key (so re-importing keeps it) and is
// never the identity (so the shown order is never already the answer): order[position] = original.
func shuffle(key string, n int) []int {
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	sum := func(i int) uint32 { return crc32.ChecksumIEEE([]byte(fmt.Sprintf("%s:%d", key, i))) }
	slices.SortFunc(order, func(a, b int) int {
		if c := cmp.Compare(sum(a), sum(b)); c != 0 {
			return c
		}
		return cmp.Compare(a, b)
	})
	identity := true
	for i, v := range order {
		identity = identity && v == i
	}
	if identity && n > 0 {
		order = append(order[1:], order[0])
	}
	return order
}

func asList(v any) []any { l, _ := v.([]any); return l }

// asInt reads a decoded whole number (YAML decodes integers as int64 or uint64).
func asInt(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case uint64:
		return int(x), true //nolint:gosec // small indexes
	}
	return 0, false
}
