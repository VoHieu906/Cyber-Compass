package packages

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// Fingerprint identifies a document's sections (ARCHITECTURE §6.9): the first 16 hex digits of the
// SHA-256 of their canonical JSON. Object keys are sorted (encoding/json does that for maps) and
// nothing is HTML-escaped. sections is a snapshot's `sections` list.
func Fingerprint(sections []any) string {
	canonical := make([]any, len(sections))
	for i, s := range sections {
		m, _ := s.(map[string]any)
		canonical[i] = map[string]any{"uuid": m["uuid"], "type": m["type"], "heading": m["heading"], "payload": m["payload"], "sources": m["sources"]}
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(canonical)
	sum := sha256.Sum256(bytes.TrimRight(b.Bytes(), "\n"))
	return hex.EncodeToString(sum[:])[:16]
}
