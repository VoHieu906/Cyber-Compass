package blocks

import "testing"

func TestCalloutHintFlagsARepeatedLabel(t *testing.T) {
	r := New(true)
	for _, c := range []struct {
		tone, text string
		want       bool
	}{
		{"recap", "In other words: a stack.", true},
		{"recap", "  nói cách khác, một ngăn xếp", true},
		{"fun-fact", "Fun fact: 1971.", true},
		{"recap", "In other words", true},
		{"recap", "In other words : a stack", true},
		{"recap", "Nói cách khác — một ngăn xếp", true},
		{"recap", "Nói cách khác là một ngăn xếp.", false},
		{"recap", "In other words more cores help.", false},
		{"recap", "In other wordsmith", false},
		{"recap", "Think of it, in other words, as a stack.", false},
		{"tip", "In other words: x", false},
		{"recap", "Fun fact: wrong tone", false},
	} {
		h := r.Hints("callout", map[string]any{"tone": c.tone, "text": c.text})
		if got := len(h) == 1 && h[0].Code == "label_repeated" && h[0].Path == "text"; got != c.want {
			t.Errorf("%s %q: want hint=%v, got %v", c.tone, c.text, c.want, h)
		}
	}
}
