package documents

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/jsonschema"
)

// The one issue shape of everything an author can get wrong in content (ARCHITECTURE §6.9): a path,
// a stable code and an English message that is a complete sentence on its own, already containing
// what was expected and what was found, so the line reads the same when it is pasted back to the
// chatbot that wrote the content. The same facts are in the issue's params (`expected`, `found`,
// and `example` where a short valid value helps), so the shared Issue contract is unchanged.

const (
	// MaxFoundText is the longest text echoed back in full; longer text is described by its length.
	MaxFoundText = 120
	// MaxExample is the longest example (compact JSON) attached to an issue.
	MaxExample = 400
)

// Mismatch builds an issue of the form "Expected X; found: Y." with an optional lead sentence and
// example. expected and found are phrases (`one of: a, b`, `"c"`), not sentences.
func Mismatch(path, code, lead, expected, found string, example any) httpx.Issue {
	msg := "Expected " + expected + "; found: " + found + "."
	if lead != "" {
		msg = lead + " " + msg
	}
	is := httpx.Issue{Path: path, Code: code, Message: msg, Params: map[string]any{"expected": expected, "found": found}}
	return WithExample(is, example)
}

// WithExample adds a short valid example to an issue: in the message and in params.example. An
// example that is nil or longer than MaxExample is left out.
func WithExample(is httpx.Issue, example any) httpx.Issue {
	if example == nil {
		return is
	}
	raw, ok := compact(example)
	if !ok || len(raw) > MaxExample {
		return is
	}
	params := map[string]any{}
	for k, v := range is.Params {
		params[k] = v
	}
	params["example"] = example
	is.Params = params
	is.Message += " Example: " + raw + "."
	return is
}

func compact(v any) (string, bool) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if enc.Encode(v) != nil {
		return "", false
	}
	return strings.TrimRight(b.String(), "\n"), true
}

// Describe says what a value is, for "found: ...": a short text is quoted, a long one is described
// by its length and start, a list by its size, an object by its field names. Nothing large is ever
// echoed in full.
func Describe(v any) string {
	switch x := v.(type) {
	case nil:
		return "nothing (null)"
	case string:
		n := utf8.RuneCountInString(x)
		if n <= MaxFoundText {
			q, _ := compact(x)
			return q
		}
		start, _ := compact(string([]rune(x)[:40]))
		return fmt.Sprintf("text of %d characters, starting %s", n, strings.TrimSuffix(start, `"`)+`…"`)
	case bool:
		return strconv.FormatBool(x)
	case json.Number:
		return x.String()
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32:
		return fmt.Sprint(x)
	case []any:
		return "a list of " + plural(len(x), "item")
	case map[string]any:
		if len(x) == 0 {
			return "an empty object"
		}
		return "an object with the fields: " + fieldNames(x)
	}
	return fmt.Sprintf("a value of type %T", v)
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func fieldNames(m map[string]any) string {
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	if len(names) > 8 {
		return strings.Join(names[:8], ", ") + fmt.Sprintf(", and %d more", len(names)-8)
	}
	return strings.Join(names, ", ")
}

// ValueAt reads the value a dotted path ("sections.3.payload.items.0") names in decoded JSON.
func ValueAt(root any, path string) (any, bool) {
	if path == "" {
		return root, true
	}
	cur := root
	for _, seg := range strings.Split(path, ".") {
		switch c := cur.(type) {
		case map[string]any:
			v, ok := c[seg]
			if !ok {
				return nil, false
			}
			cur = v
		case []any:
			i, err := strconv.Atoi(seg)
			if err != nil || i < 0 || i >= len(c) {
				return nil, false
			}
			cur = c[i]
		default:
			return nil, false
		}
	}
	return cur, true
}

// Enrich completes issues that name a value of root: it adds `expected` and `found` to params and
// rewrites the message to say both. Issues that already carry `found` are left alone, so enriching
// twice is harmless. redact, when given, hides the found value at paths that hold secrets.
func Enrich(root any, issues []httpx.Issue, redact func(path string) bool) []httpx.Issue {
	out := make([]httpx.Issue, len(issues))
	for i, is := range issues {
		out[i] = enrichOne(root, is, redact)
	}
	return out
}

func enrichOne(root any, is httpx.Issue, redact func(string) bool) httpx.Issue {
	if _, done := is.Params["found"]; done {
		return is
	}
	value, present := ValueAt(root, is.Path)
	hidden := redact != nil && redact(is.Path)
	describe := func() string {
		if hidden {
			return "a hidden value"
		}
		if !present {
			return "nothing"
		}
		return Describe(value)
	}
	p := is.Params
	build := func(lead, expected, found string) httpx.Issue {
		extra := map[string]any{}
		for k, v := range p {
			extra[k] = v
		}
		extra["expected"], extra["found"] = expected, found
		msg := "Expected " + expected + "; found: " + found + "."
		if lead != "" {
			msg = lead + " " + msg
		}
		return httpx.Issue{Path: is.Path, Code: is.Code, Params: extra, Message: msg}
	}
	switch is.Code {
	case "required":
		parent, name := "", is.Path
		if i := strings.LastIndex(is.Path, "."); i >= 0 {
			parent, name = is.Path[:i], is.Path[i+1:]
		}
		found := "nothing"
		if obj, ok := ValueAt(root, parent); ok {
			if m, isMap := obj.(map[string]any); isMap {
				found = `no "` + name + `" field (this object is empty)`
				if len(m) > 0 {
					found = `no "` + name + `" field (this object has: ` + fieldNames(m) + ")"
				}
			}
		}
		return build("This field is required.", `a "`+name+`" field`, found)
	case "type":
		want, _ := p["expected"].(string)
		var names []string
		for _, w := range strings.Split(want, " or ") {
			names = append(names, jsonschema.TypeName(w))
		}
		return build("", strings.Join(names, " or "), describe())
	case "enum":
		var values []string
		if list, ok := p["values"].([]any); ok {
			for _, v := range list {
				values = append(values, fmt.Sprint(v))
			}
		} else if list, ok := p["values"].([]string); ok {
			values = list
		}
		return build("", "one of: "+strings.Join(values, ", "), describe())
	case "min_length":
		n, _ := number(p["min"])
		want, found := "at least "+plural(n, "character"), describe()
		if s, ok := value.(string); ok && present {
			found = lengthOf(s)
			if n <= 1 {
				want = "text that is not empty"
			}
		}
		return build("", want, found)
	case "max_length":
		n, _ := number(p["max"])
		found := describe()
		if s, ok := value.(string); ok && present {
			found = lengthOf(s)
		}
		return build("", "at most "+plural(n, "character"), found)
	case "min_items", "max_items":
		bound, word := "min", "at least "
		if is.Code == "max_items" {
			bound, word = "max", "at most "
		}
		n, _ := number(p[bound])
		if m, ok := value.(map[string]any); ok && present {
			return build("", word+plural(n, "entry"), "an object with "+plural(len(m), "entry"))
		}
		return build("", word+plural(n, "item"), describe())
	case "minimum":
		return build("", fmt.Sprint(p["min"])+" or more", describe())
	case "maximum":
		return build("", fmt.Sprint(p["max"])+" or less", describe())
	case "pattern":
		if pat, ok := p["pattern"].(string); ok {
			return build("", "text matching the pattern "+pat, describe())
		}
	case "format":
		if f, ok := p["format"].(string); ok {
			return build("", "a valid "+f, describe())
		}
	case "unique_items":
		return build("", "each item at most once", describe())
	case "unknown_field":
		unknown := fmt.Sprint(p["fields"])
		if list, ok := p["fields"].([]string); ok {
			unknown = strings.Join(list, ", ")
		}
		want := "only the fields this object defines"
		if list, ok := p["allowed"].([]string); ok && len(list) > 0 {
			want = "only these fields: " + strings.Join(list, ", ")
		}
		return build(is.Message, want, "unknown "+pluralWord(unknown)+": "+unknown)
	case "invalid":
		return build("", "one of the forms this value is allowed to take (see the guide for this block type)", describe())
	}
	// A rule only its own validator knows ("this slug is taken"): its message is the expectation.
	found := describe()
	if !present && !hidden {
		return is
	}
	extra := map[string]any{}
	for k, v := range p {
		extra[k] = v
	}
	extra["expected"], extra["found"] = strings.TrimSuffix(is.Message, "."), found
	return httpx.Issue{Path: is.Path, Code: is.Code, Params: extra, Message: is.Message + " Found: " + found + "."}
}

func pluralWord(list string) string {
	if strings.Contains(list, ",") {
		return "fields"
	}
	return "field"
}

func lengthOf(s string) string {
	n := utf8.RuneCountInString(s)
	if n == 0 {
		return "empty text"
	}
	if n <= MaxFoundText {
		q, _ := compact(s)
		return plural(n, "character") + " (" + q + ")"
	}
	return plural(n, "character")
}

// number reads a bound from params, whatever integer or float type it has.
func number(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	case json.Number:
		i, err := n.Int64()
		return int(i), err == nil
	}
	return 0, false
}
