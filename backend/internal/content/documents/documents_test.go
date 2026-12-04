package documents

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestSlug(t *testing.T) {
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
	// A key or heading of "0" counts as not given. A heading that slugs to nothing falls back to the positional key.
	got = SectionKeys([]KeyInput{
		{Type: "prose", Heading: h("Only words"), Key: "0"},
		{Type: "prose", Heading: h("0")},
		{Type: "prose", Heading: h("!!!")},
	})
	want = []string{"only-words", "prose-2", "prose-3"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatal(diff)
	}
}

// Keys are never empty and never repeat, whatever the headings are (Latin-only slugs for now).
func TestSectionKeysAreUsableAndUnique(t *testing.T) {
	h := func(s string) *string { return &s }
	got := SectionKeys([]KeyInput{
		{Type: "prose", Heading: h("Привет")}, // no Latin letters: positional key
		{Type: "prose", Heading: h("!!!")},    // punctuation only
		{Type: "prose", Heading: h("   ")},    // spaces only
		{Type: "prose", Key: "prose-1"},       // explicit key that equals a positional one
		{Type: "prose", Heading: h("Привет")},
		{Type: "prose", Key: "prose-1"},
	})
	want := []string{"prose-1", "prose-2", "prose-3", "prose-1-2", "prose-5", "prose-1-3"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatal(diff)
	}
	again := SectionKeys([]KeyInput{{Type: "prose", Heading: h("Привет")}})
	if again[0] != "prose-1" {
		t.Fatalf("not deterministic: %v", again)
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

func TestTrimUsesTheContentSet(t *testing.T) {
	if got := Trim("  x \t\x0b"); got != "  x" {
		t.Fatalf("got %q (a no-break space is not trimmed)", got)
	}
}

func TestDescribeNeverEchoesAnythingLarge(t *testing.T) {
	long := strings.Repeat("a", 500)
	got := Describe(long)
	if len(got) > 200 || !strings.Contains(got, "500 characters") {
		t.Errorf("%q", got)
	}
	if Describe([]any{1, 2}) != "a list of 2 items" || Describe(nil) != "nothing (null)" || Describe("x") != `"x"` {
		t.Error("short values")
	}
	if !strings.HasPrefix(Describe(map[string]any{"b": 1, "a": 2}), "an object with the fields: a, b") {
		t.Error("objects list their fields")
	}
}

func TestMismatchBuildsAFullSentenceWithParams(t *testing.T) {
	is := Mismatch("a.b", "enum", "", "one of: x, y", `"z"`, map[string]any{"a": 1})
	if is.Message != `Expected one of: x, y; found: "z". Example: {"a":1}.` || is.Params["expected"] != "one of: x, y" || is.Params["found"] != `"z"` {
		t.Errorf("%+v", is)
	}
}
