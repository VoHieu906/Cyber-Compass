// Package logging builds the process logger: JSON on stderr for Cloud Logging, text for local reading.
package logging

import (
	"io"
	"log/slog"
)

func New(w io.Writer, format string, level slog.Level) *slog.Logger {
	opts := &slog.HandlerOptions{Level: level}
	if format == "text" {
		return slog.New(slog.NewTextHandler(w, opts))
	}
	return slog.New(slog.NewJSONHandler(w, opts))
}
