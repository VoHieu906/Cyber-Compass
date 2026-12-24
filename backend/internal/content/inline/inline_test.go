package inline

import (
	"encoding/json"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"cybercompass/contracts"
)

// D114: the cases the reader's own parser also passes (documents/fixtures/inline-markup.cases.json).
func TestParseSharedCases(t *testing.T) {
	data, err := fs.ReadFile(contracts.FS, "documents/fixtures/inline-markup.cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Name, Text, Rendered string }
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, sample := range cases {
		t.Run(sample.Name, func(t *testing.T) {
			if got := Rendered(Parse(sample.Text)); got != sample.Rendered {
				t.Errorf("%s\n got %s\nwant %s", sample.Text, got, sample.Rendered)
			}
		})
	}
}

func TestPlainDropsOnlyMarkup(t *testing.T) {
	got := Plain("**The `*p` pointer**, *read* ++this++: [RFC 791](https://a.test) 2 * 3 and `__init__`")
	if want := "The *p pointer, read this: RFC 791 2 * 3 and __init__"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestBoldListsEachBoldRunAsPlainText(t *testing.T) {
	got := Bold("A **page table** and **the *TLB***, *not **swap***, then **`fork()`**")
	if want := []string{"page table", "the TLB", "swap", "fork()"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLinesAreWhatTheReaderRendersOneByOne(t *testing.T) {
	got := Lines("One line\ncontinues.\n\n- *first*\n- second\n\n1. one\n2) two\n\nIntro:\n- not a list")
	want := []string{"One line continues.", "*first*", "second", "one", "two", "Intro: - not a list"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestParseIsQuickOnManyUnmatchedMarkers(t *testing.T) {
	Parse(strings.Repeat("**a *b ", 5000) + strings.Repeat("c+ d* ++e ", 5000))
}

func TestParseIsQuickOnUnclosedBrackets(t *testing.T) {
	start := time.Now()
	Parse(strings.Repeat("[", 20_000))
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("20,000 brackets took %s", elapsed)
	}
}
