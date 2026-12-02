package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Str reads a string field ("" when it is missing or not a string).
func Str(o Obj, key string) string { s, _ := o[key].(string); return s }

// Items reads an array field (nil when missing).
func Items(o Obj, key string) List { l, _ := o[key].(List); return l }

// Map reads an object field (nil when missing).
func Map(o Obj, key string) Obj { m, _ := o[key].(Obj); return m }

// AsMap casts an array element.
func AsMap(v any) Obj { m, _ := v.(Obj); return m }

// Int reads a number field (JSON numbers decode as float64).
func Int(o Obj, key string) int { return AsInt(o[key]) }

// AsInt reads a number.
func AsInt(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return 0
}

// Strings reads an array of strings.
func Strings(o Obj, key string) []string {
	var out []string
	for _, v := range Items(o, key) {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// Clone copies a decoded JSON value deeply.
func Clone[T any](v T) T {
	raw, _ := json.Marshal(v)
	var out T
	_ = json.Unmarshal(raw, &out)
	return out
}

// Size is the stored size of a value, in bytes.
func Size(v any) int {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false) // < > & stay one byte, as the text is kept
	_ = enc.Encode(v)
	return b.Len()
}

// ToList turns strings into an array of decoded JSON.
func ToList(ss []string) List {
	out := make(List, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}

// CapOutput cuts text to the output limit, on a character boundary, saying so.
func CapOutput(text, notice string) string {
	if len(text) <= MaxOutputBytes {
		return text
	}
	cut := MaxOutputBytes
	for cut > 0 && (text[cut]&0xC0) == 0x80 {
		cut--
	}
	return text[:cut] + "\n" + notice
}

// Path joins a message path ("checkpoints", 2, "route" → "checkpoints.2.route").
func Path(parts ...any) string {
	s := make([]string, len(parts))
	for i, p := range parts {
		s[i] = fmt.Sprint(p)
	}
	return strings.Join(s, ".")
}

// Errors collects validation messages by path.
type Errors map[string][]string

// Add records a message.
func (e Errors) Add(path, message string) { e[path] = append(e[path], message) }

// Contains reports whether list holds s.
func Contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// IsInt reads a whole number (a JSON number without a fraction).
func IsInt(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		if n == float64(int(n)) {
			return int(n), true
		}
	case int:
		return n, true
	}
	return 0, false
}
