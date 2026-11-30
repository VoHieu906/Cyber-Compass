package i18n

import "testing"

func TestFromAcceptLanguage(t *testing.T) {
	for in, want := range map[string]string{
		"":                        "en",
		"vi":                      "vi",
		"vi-VN,vi;q=0.9,en;q=0.8": "vi",
		"en-US,en;q=0.9":          "en",
		"fr-FR,fr;q=0.9":          "en",
		"fr, vi;q=0.5":            "vi",
		"not a header ;;;":        "en",
		"*":                       "en",
	} {
		if got := FromAcceptLanguage(in); got != want {
			t.Errorf("%q: got %s, want %s", in, got, want)
		}
	}
	if !Valid("vi") || Valid("fr") {
		t.Error("Valid")
	}
}
