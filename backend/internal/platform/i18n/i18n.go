// Package i18n picks the language of what the server itself words: emails and notification text
// (go-migration-plan J2). API errors are worded by the frontend, so nothing else here. The email
// strings arrive with the mail package in F8 Phase 2b.
package i18n

import (
	"strings"

	"golang.org/x/text/language"
)

// Supported languages; the first is the default.
var Supported = []string{"en", "vi"}

var matcher = language.NewMatcher([]language.Tag{language.English, language.Vietnamese})

// FromAcceptLanguage returns "en" or "vi" for an Accept-Language header value ("en" when it names
// neither, or is empty or malformed).
func FromAcceptLanguage(header string) string {
	tags, _, err := language.ParseAcceptLanguage(header)
	if err != nil || len(tags) == 0 {
		return Supported[0]
	}
	_, idx, conf := matcher.Match(tags...)
	if conf == language.No {
		return Supported[0]
	}
	return strings.ToLower(Supported[idx])
}

// Valid reports whether l is a supported language.
func Valid(l string) bool {
	for _, s := range Supported {
		if s == l {
			return true
		}
	}
	return false
}
