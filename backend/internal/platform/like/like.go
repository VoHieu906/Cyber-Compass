// Package like is the one place that turns a search term into a SQL LIKE pattern: a
// case-insensitive substring match (ARCHITECTURE D15) shared by the catalog and the global search.
// `%`, `_` and `\` in the term are escaped, so they match themselves.
package like

import "strings"

var escaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// Pattern matches rows that contain term anywhere.
func Pattern(term string) string { return "%" + escaper.Replace(term) + "%" }

// Prefix matches rows that start with term (search ranks those first).
func Prefix(term string) string { return escaper.Replace(term) + "%" }
