package importer

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"time"
)

// jsonOf encodes a value for a JSON column; nil slices become [] (the columns are lists).
func jsonOf(v any) ([]byte, error) {
	if s, ok := v.([]string); ok && s == nil {
		v = []string{}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

func nullString(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

// date reads a content file date (YYYY-MM-DD) as midnight UTC, as Laravel stored it.
func date(s string) (sql.NullTime, error) {
	if s == "" {
		return sql.NullTime{}, nil
	}
	t, err := time.ParseInLocation("2006-01-02", s, time.UTC)
	if err != nil {
		return sql.NullTime{}, err
	}
	return sql.NullTime{Time: t, Valid: true}, nil
}
