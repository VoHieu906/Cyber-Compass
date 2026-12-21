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
		c := map[string]any{"uuid": m["uuid"], "type": m["type"], "heading": m["heading"], "payload": m["payload"], "sources": m["sources"]}
		if level := m["heading_level"]; level != nil {
			c["heading_level"] = level // only levels 2 and 3 are in a snapshot: a document without them keeps its fingerprint (D113)
		}
		canonical[i] = c
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(canonical)
	sum := sha256.Sum256(bytes.TrimRight(b.Bytes(), "\n"))
	return hex.EncodeToString(sum[:])[:16]
}
