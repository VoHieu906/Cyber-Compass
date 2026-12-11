package blocks

import (
	"strings"
	"unicode"

	"cybercompass/internal/platform/httpx"
)

// calloutLabels are the names the reader already prints for a named tone (`learn.callout`, both languages).
var calloutLabels = map[string][]string{
	"recap":    {"in other words", "nói cách khác"},
	"fun-fact": {"fun fact", "chuyện thú vị"},
}

// hintCallout suggests, without refusing, dropping a recap or fun fact's own label from its text:
// the page shows the label already, and the renderer hides a repeat.
func hintCallout(p map[string]any) []httpx.Issue {
	tone := str(p["tone"])
	text := strings.ToLower(strings.TrimSpace(str(p["text"])))
	for _, label := range calloutLabels[tone] {
		rest, ok := strings.CutPrefix(text, label)
		if !ok {
			continue
		}
		// The rule (same as the renderer): the label, optional spaces, then ":", "," or "—", or the end.
		rest = strings.TrimLeftFunc(rest, unicode.IsSpace)
		if rest != "" && !strings.HasPrefix(rest, ":") && !strings.HasPrefix(rest, ",") && !strings.HasPrefix(rest, "—") {
			continue
		}
		return []httpx.Issue{issue("text", "label_repeated", "The text starts with the label this tone already shows (\""+label+"\"). Start with the sentence itself; the page adds the label.")}
	}
	return nil
}
