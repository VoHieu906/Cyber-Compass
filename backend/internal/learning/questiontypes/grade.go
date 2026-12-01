package questiontypes

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"
)

// The learner side of a question (ARCHITECTURE §6.4, API_SPECIFICATION Learning): checking the
// shape of a response against what was shown, and grading it all or nothing against the key.
// Payloads, answers and responses are decoded JSON (numbers are float64).

func ids(payload map[string]any, list string) []float64 {
	var out []float64
	for _, it := range asList(payload[list]) {
		if m, ok := it.(map[string]any); ok {
			if id, ok := m["id"].(float64); ok {
				out = append(out, id)
			}
		}
	}
	return out
}

func number(v any) (float64, bool) { f, ok := v.(float64); return f, ok }

// ResponseError says why a response has the wrong shape for its question, or "" when it is
// fine. A nil response means unanswered and is always allowed.
func ResponseError(typ string, payload map[string]any, response any) string {
	if response == nil {
		return ""
	}
	r, ok := response.(map[string]any)
	if !ok {
		return "must be an object"
	}
	switch typ {
	case "single_choice", "scenario":
		if id, ok := number(r["option"]); ok && slices.Contains(ids(payload, "options"), id) {
			return ""
		}
		return "option must be one of the question's options"
	case "multi_choice":
		list, ok := r["options"].([]any)
		seen := map[float64]bool{}
		for _, v := range list {
			id, isNum := number(v)
			if !isNum || seen[id] || !slices.Contains(ids(payload, "options"), id) {
				ok = false
				break
			}
			seen[id] = true
		}
		if ok {
			return ""
		}
		return "options must be different options of the question"
	case "true_false":
		if _, ok := r["value"].(bool); ok {
			return ""
		}
		return "value must be true or false"
	case "fill_blank":
		list, ok := r["blanks"].([]any)
		want, _ := number(payload["blanks"])
		if ok && float64(len(list)) == want {
			for _, v := range list {
				s, isText := v.(string)
				if !isText || utf8.RuneCountInString(s) > MaxBlankResponse {
					ok = false
				}
			}
			if ok {
				return ""
			}
		}
		return "blanks must be one text of at most 100 characters per blank"
	case "matching":
		list, ok := r["matches"].([]any)
		right := ids(payload, "right")
		if ok && len(list) == len(ids(payload, "left")) {
			for _, v := range list {
				if v == nil {
					continue
				}
				if id, isNum := number(v); !isNum || !slices.Contains(right, id) {
					ok = false
				}
			}
			if ok {
				return ""
			}
		}
		return "matches must give one right item (or null) per left item"
	case "ordering":
		list, ok := r["order"].([]any)
		items := ids(payload, "items")
		if ok && len(list) == len(items) {
			got := make([]float64, 0, len(list))
			for _, v := range list {
				id, isNum := number(v)
				if !isNum {
					ok = false
					break
				}
				got = append(got, id)
			}
			slices.Sort(got)
			slices.Sort(items)
			if ok && slices.Equal(got, items) {
				return ""
			}
		}
		return "order must list every item once"
	}
	return "unknown question type"
}

// Normalize is how blanks are compared: lowercased, trimmed, every run of whitespace one space.
func Normalize(s string) string { return strings.ToLower(squash(s)) }

// squash is Normalize without the lowercasing, for a question marked case_sensitive.
func squash(s string) string { return strings.Join(strings.Fields(s), " ") }

// IsCorrect grades a response that passed ResponseError against the key, all or nothing.
func IsCorrect(typ string, answer map[string]any, response any) bool {
	r, ok := response.(map[string]any)
	if !ok {
		return false
	}
	same := func(a, b any) bool {
		x, _ := json.Marshal(a)
		y, _ := json.Marshal(b)
		return string(x) == string(y)
	}
	switch typ {
	case "single_choice", "scenario":
		return same(r["option"], answer["option"])
	case "true_false":
		return same(r["value"], answer["value"])
	case "multi_choice":
		got := asList(r["options"])
		var sorted []float64
		for _, v := range got {
			f, _ := number(v)
			sorted = append(sorted, f)
		}
		slices.Sort(sorted)
		var want []float64
		for _, v := range asList(answer["options"]) {
			f, _ := number(v)
			want = append(want, f)
		}
		return slices.Equal(sorted, want)
	case "fill_blank":
		got := asList(r["blanks"])
		accepted := asList(answer["blanks"])
		fold := Normalize
		if cs, _ := answer["case_sensitive"].(bool); cs {
			fold = squash
		}
		if len(got) != len(accepted) {
			return false
		}
		for i, texts := range accepted {
			s, _ := got[i].(string)
			if !slices.ContainsFunc(asList(texts), func(a any) bool { t, _ := a.(string); return fold(t) == fold(s) }) {
				return false
			}
		}
		return true
	case "matching":
		return same(r["matches"], answer["matches"])
	case "ordering":
		return same(r["order"], answer["order"])
	}
	return false
}

// CorrectResponse is a response the key marks correct (the first accepted text of each blank),
// so tests and demonstration data never restate the answer formats.
func CorrectResponse(typ string, answer map[string]any) map[string]any {
	if typ != "fill_blank" {
		return answer
	}
	var blanks []any
	for _, texts := range asList(answer["blanks"]) {
		blanks = append(blanks, asList(texts)[0])
	}
	return map[string]any{"blanks": blanks}
}

// Score is the share of correct questions as a whole percent, rounded half up (§6.4).
func Score(correct, total int) int {
	if total == 0 {
		return 0
	}
	return (correct*200 + total) / (2 * total)
}
