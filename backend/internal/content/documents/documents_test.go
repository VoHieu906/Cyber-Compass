package documents

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestSlugMatchesLaravel(t *testing.T) {
	for in, want := range map[string]string{
		"What a network is":                 "what-a-network-is",
		"TCP vs. UDP: which one?":           "tcp-vs-udp-which-one",
		"Layer 2 — the data link":           "layer-2-the-data-link",
		"Don’t trust user_input @ the edge": "dont-trust-user-input-at-the-edge",
		"Café résumé":                       "cafe-resume",
		"  --Leading and trailing--  ":      "leading-and-trailing",
		"IPv4 / IPv6 (and NAT)":             "ipv4-ipv6-and-nat",
		"Việt Nam đẹp":                      "viet-nam-dep",
		"100% safe? No.":                    "100-safe-no",
		"":                                  "",
	} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSectionKeys(t *testing.T) {
	h := func(s string) *string { return &s }
	got := SectionKeys([]KeyInput{
		{Type: "prose", Heading: h("Overview")},
		{Type: "prose", Heading: h("Overview")},
		{Type: "code"},
		{Type: "prose", Heading: h("Ignored"), Key: "pinned"},
		{Type: "prose", Heading: h("Overview")},
	})
	want := []string{"overview", "overview-2", "code-3", "pinned", "overview-3"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatal(diff)
	}
	// PHP's `?:`: "0" is empty, and a heading that slugs to nothing keeps the empty key.
	got = SectionKeys([]KeyInput{
		{Type: "prose", Heading: h("Only words"), Key: "0"},
		{Type: "prose", Heading: h("0")},
		{Type: "prose", Heading: h("!!!")},
	})
	want = []string{"only-words", "prose-2", ""}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatal(diff)
	}
}

func TestReadingMinutes(t *testing.T) {
	h := "Twenty words"
	long := ""
	for range 390 {
		long += "word "
	}
	got := ReadingMinutes([]ReadingSection{
		{Type: "prose", Heading: &h, Payload: map[string]any{"text": long}},
		{Type: "code", Payload: map[string]any{"code": "a\nb\nc", "language": "bash"}},
		{Type: "knowledge-check", Payload: map[string]any{"questions": []any{}}},
	})
	// 2 + 390 words, 3 code lines: 395 / 200 = 1.975, plus half a minute for the check: 2.475 -> 3
	if got != 3 {
		t.Fatalf("got %d", got)
	}
}

func TestTrimIsPHPs(t *testing.T) {
	if got := Trim("  x \t\x0b"); got != "  x" {
		t.Fatalf("got %q (a no-break space is not trimmed by PHP)", got)
	}
}
