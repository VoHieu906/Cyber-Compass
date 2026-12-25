// Package documents is the block-document core shared by lessons and posts (D55): section keys and
// their stable UUIDs, section sources, reading time and the section writer. Every rule here has one
// home; lessons, posts, packages and the importer all call it.
package documents

import (
	"crypto/sha1" //nolint:gosec // part of the media UUID's name, not a security hash (D56)
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"
)

// UUID namespaces. Never change them: every stored section and imported image id derives from them.
var (
	lessonSectionNS = uuid.MustParse("6f1c2a9e-3b7d-4e0a-8c5f-9d2e4b7a1c30")
	postSectionNS   = uuid.MustParse("0c7e5d3a-9f21-4b6e-a8d4-5e2f1b9c7a13")
	fileMediaNS     = uuid.MustParse("b4e2f1d0-7c3a-4f5e-9a8b-1d2c3e4f5a60")
)

// LessonSectionUUID is the id of a lesson's section with the given key: lesson slug + key, UUIDv5.
func LessonSectionUUID(lessonSlug, key string) string {
	return uuid.NewSHA1(lessonSectionNS, []byte(lessonSlug+"/"+key)).String()
}

// PostSectionUUID is the id of a post's section with the given key.
func PostSectionUUID(postSlug, key string) string {
	return uuid.NewSHA1(postSectionNS, []byte(postSlug+"/"+key)).String()
}

// FileMediaUUID is the id of an image named by a content file: its path and the SHA-1 of its
// bytes, so an unchanged file maps to the same media row and a changed one gets a new row (D56).
func FileMediaUUID(path string, data []byte) string {
	sum := sha1.Sum(data) //nolint:gosec // see the import
	return uuid.NewSHA1(fileMediaNS, []byte(path+"#"+hex.EncodeToString(sum[:]))).String()
}

// ContentHash is the SHA-256 a media row keeps of its stored file (D123).
func ContentHash(file []byte) sql.NullString {
	sum := sha256.Sum256(file)
	return sql.NullString{String: hex.EncodeToString(sum[:]), Valid: true}
}

// KeyInput is what a section's key is derived from.
type KeyInput struct {
	Key     string // explicit key, or ""
	Type    string
	Heading *string
}

// SectionKeys gives each section its key: the explicit key, else the heading as a slug, else
// "<type>-<position>" (also when the heading yields no slug), with "-2", "-3" added to repeats, so a
// key is never empty and never repeats within a lesson.
func SectionKeys(sections []KeyInput) []string {
	keys := make([]string, len(sections))
	seen := map[string]bool{}
	// A key or heading of "" or "0" counts as not given (ARCHITECTURE §6.11).
	notGiven := func(s string) bool { return s == "" || s == "0" }
	for i, s := range sections {
		var key string
		switch {
		case !notGiven(s.Key):
			key = s.Key
		case s.Heading != nil && !notGiven(*s.Heading):
			key = Slug(*s.Heading)
		}
		// Guard (owner decision, Phase 1 review): a heading with no usable characters ("!!!", or a
		// script the Latin-only slug drops) gets the deterministic positional key, never an empty one.
		if key == "" {
			key = fmt.Sprintf("%s-%d", s.Type, i+1)
		}
		base := key
		for n := 2; seen[key]; n++ {
			key = fmt.Sprintf("%s-%d", base, n)
		}
		seen[key] = true
		keys[i] = key
	}
	return keys
}

var (
	underscores = regexp.MustCompile(`_+`)
	notSlug     = regexp.MustCompile(`[^-\pL\pN\s]+`)
	separators  = regexp.MustCompile(`[-\s]+`)
)

// Slug turns a title into a section key: transliterate to ASCII, "_" becomes "-", "@" becomes
// "at", lowercase, drop everything but letters, digits, spaces and "-", then collapse runs of
// spaces and "-" into one "-" and trim it from the ends (ARCHITECTURE §6.11). Section UUIDs derive
// from it, so it must keep giving the same keys: the golden import test compares every section UUID.
func Slug(title string) string {
	s := ascii(title)
	s = underscores.ReplaceAllString(s, "-")
	s = strings.ReplaceAll(s, "@", "-at-")
	s = notSlug.ReplaceAllString(strings.ToLower(s), "")
	s = separators.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

// The transliterations that NFKD decomposition does not give (English text).
var special = map[rune]string{
	'‘': "'", '’': "'", '‚': "'", '‛': "'", '′': "'",
	'“': `"`, '”': `"`, '„': `"`, '″': `"`,
	'–': "-", '—': "-", '―': "-", '‒': "-", '−': "-",
	'…': "...", '×': "x", 'ß': "ss", 'æ': "ae", 'Æ': "AE", 'œ': "oe", 'Œ': "OE",
	'ø': "o", 'Ø': "O", 'đ': "d", 'Đ': "D", 'ł': "l", 'Ł': "L", 'þ': "th", 'Þ': "TH", 'ð': "d", 'Ð': "D",
	' ': " ",
}

// ascii transliterates to ASCII and drops what has no ASCII form.
// shortcut: Latin scripts only (NFKD plus the table above): "Привет" slugs to "" here, and the
// section then gets its positional key. Every heading so far is Latin and the golden import test
// checks every section UUID; add the needed table before content in another script gets headings,
// knowing that it changes the keys (and so the section UUIDs) of any heading in that script.
func ascii(s string) string {
	var b strings.Builder
	for _, r := range norm.NFKD.String(s) {
		switch {
		case r < unicode.MaxASCII:
			b.WriteRune(r)
		case unicode.Is(unicode.Mn, r):
			// a combining mark split off by NFKD
		default:
			b.WriteString(special[r])
		}
	}
	return b.String()
}
