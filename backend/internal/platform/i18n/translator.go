package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
)

//go:embed lang/*.json
var langFS embed.FS

// Translator words what the server itself writes: emails and notification text (J2). Strings are
// flat keys with {name} placeholders. A key missing in a language falls back to English, then to
// the key itself; a test keeps the languages in step.
type Translator struct{ msgs map[string]map[string]string }

// NewTranslator loads the embedded languages.
func NewTranslator() (*Translator, error) { return newTranslator(langFS, "lang") }

func newTranslator(fsys fs.FS, dir string) (*Translator, error) {
	t := &Translator{msgs: map[string]map[string]string{}}
	for _, locale := range Supported {
		raw, err := fs.ReadFile(fsys, dir+"/"+locale+".json")
		if err != nil {
			return nil, fmt.Errorf("i18n: %w", err)
		}
		m := map[string]string{}
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, fmt.Errorf("i18n: %s.json: %w", locale, err)
		}
		t.msgs[locale] = m
	}
	return t, nil
}

// T returns the text for key in locale with params substituted ({minutes} from params["minutes"]).
func (t *Translator) T(locale, key string, params map[string]any) string {
	s, ok := t.msgs[locale][key]
	if !ok {
		if s, ok = t.msgs[Supported[0]][key]; !ok {
			return key
		}
	}
	for _, k := range slices.Sorted(maps.Keys(params)) {
		s = strings.ReplaceAll(s, "{"+k+"}", fmt.Sprint(params[k]))
	}
	return s
}

// Keys lists the keys of a language, sorted.
func (t *Translator) Keys(locale string) []string { return slices.Sorted(maps.Keys(t.msgs[locale])) }
