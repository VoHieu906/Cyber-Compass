package packages

import (
	"slices"
	"testing"
)

// D114: what a chatbot reads about a lesson holds no markup, and code keeps its characters.
func TestGistHasNoMarkup(t *testing.T) {
	got := gist(map[string]any{"text": "A **page *table*** maps ++pages++, see [RFC 1](https://a.test) and `__init__`; 2 * 3."})
	if want := "A page table maps pages, see RFC 1 and __init__; 2 * 3."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestBoldTermsAreReadWithoutTheirInnerMarkup(t *testing.T) {
	got := boldTerms(map[string]any{"items": []any{"**`fork()`** and the **page *table***", "**x**", "*not a term*", "**page table**"}})
	if want := []string{"fork()", "page table"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
