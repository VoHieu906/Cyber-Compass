package labs

import (
	"context"
	"database/sql"
)

// AuditWriter writes an audit entry inside the caller's transaction; the composition root
// implements it over admin.Service.Record (ARCHITECTURE §6.6, §7.2). Entries never hold a
// scenario or a solution.
type AuditWriter interface {
	Record(ctx context.Context, tx *sql.Tx, e AuditEntry) error
}

// AuditEntry is one audit entry. SubjectID 0 means the entry has no single subject (a reorder).
type AuditEntry struct {
	Actor       uint64
	Action      string
	SubjectType string
	SubjectID   uint64
	Changes     map[string]any
}
