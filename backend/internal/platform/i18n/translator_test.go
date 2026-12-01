package i18n

import (
	"slices"
	"strings"
	"testing"
)

func TestLanguagesHaveTheSameKeysAndPlaceholders(t *testing.T) {
	tr, err := NewTranslator()
	if err != nil {
		t.Fatal(err)
	}
	en, vi := tr.Keys("en"), tr.Keys("vi")
	if !slices.Equal(en, vi) {
		t.Fatalf("keys differ\n en: %v\n vi: %v", en, vi)
	}
	for _, key := range en {
		for _, ph := range []string{"{minutes}", "{action}"} {
			if strings.Contains(tr.msgs["en"][key], ph) != strings.Contains(tr.msgs["vi"][key], ph) {
				t.Errorf("%s: placeholder %s is in one language only", key, ph)
			}
		}
	}
}

func TestTranslate(t *testing.T) {
	tr, _ := NewTranslator()
	if got := tr.T("en", "mail.password_reset.expires", map[string]any{"minutes": 60}); got != "This password reset link will expire in 60 minutes." {
		t.Error(got)
	}
	if got := tr.T("vi", "mail.password_reset.expires", map[string]any{"minutes": 60}); got != "Liên kết đặt lại mật khẩu sẽ hết hạn sau 60 phút." {
		t.Error(got)
	}
	if got := tr.T("fr", "mail.layout.regards", nil); got != "Regards," {
		t.Errorf("an unknown language falls back to English: %q", got)
	}
	if got := tr.T("en", "no.such.key", nil); got != "no.such.key" {
		t.Errorf("a missing key shows itself: %q", got)
	}
}
