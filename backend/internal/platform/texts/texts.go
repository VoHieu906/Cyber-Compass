// Package texts holds the text rules content shares (ARCHITECTURE §6.11): what counts as
// whitespace around authored text.
package texts

import "strings"

// trimSet is the content trim set: space, tab, line feed, carriage return, NUL and vertical tab.
// Other Unicode spaces (a no-break space, for example) are text and are kept; every stored section
// and answer was written with this set, so it never changes, and strings.TrimSpace is never used
// on content.
const trimSet = " \t\n\r\x00\x0b"

// Trim removes the content trim set from both ends of s.
func Trim(s string) string { return strings.Trim(s, trimSet) }

// TrimRight removes the content trim set from the end of s (code keeps its leading indentation).
func TrimRight(s string) string { return strings.TrimRight(s, trimSet) }

// Blank reports whether s holds nothing but the content trim set.
func Blank(s string) bool { return Trim(s) == "" }
