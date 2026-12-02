package admin

import (
	"encoding/json"
	"testing"
)

// ARCHITECTURE §6.6: whatever a caller passes, a secret never reaches the log, at any depth.
func TestSecretsNeverReachTheLog(t *testing.T) {
	in := map[string]any{
		"role":     []string{"admin", "learner"},
		"Password": "x",
		"nested":   map[string]any{"token": "t", "keep": "k", "list": []any{map[string]any{"secret": "s", "ok": 1}}},
		"reason":   "a reason",
		"headers":  map[string]string{"token": "x", "ok": "y"},
	}
	clean, err := redactAny(in)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(clean)
	var got map[string]any
	_ = json.Unmarshal(raw, &got)
	if _, ok := got["Password"]; ok {
		t.Fatal("the key is matched ignoring case")
	}
	nested := got["nested"].(map[string]any)
	if _, ok := nested["token"]; ok || nested["keep"] != "k" {
		t.Fatalf("%v", nested)
	}
	if item := nested["list"].([]any)[0].(map[string]any); item["secret"] != nil || item["ok"] != float64(1) {
		t.Fatalf("%v", item)
	}
	if h := got["headers"].(map[string]any); h["token"] != nil || h["ok"] != "y" {
		t.Fatalf("a typed map is redacted too: %v", h)
	}
	if got["reason"] != "a reason" || got["role"] == nil {
		t.Fatalf("%v", got)
	}
}
