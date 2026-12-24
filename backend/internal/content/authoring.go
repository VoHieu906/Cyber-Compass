package content

import (
	"context"
	"database/sql"
	"encoding/json"

	"cybercompass/internal/content/authoring"
	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/store"
)

// NewAuthoring builds the admin authoring service (lessons now, posts in Phase 10b) over the
// content module: audit entries and announcements come from the composition root (deps.go).
func (s *Service) NewAuthoring(audit AuditWriter, announcer Announcer) *authoring.Service {
	return authoring.New(s.db, s.blocks, s, audit, announcer, s.disk)
}

// Preview serializes sections of a working copy exactly as readers receive them.
func (s *Service) Preview(ctx context.Context, sections []documents.SectionRow) ([]map[string]any, error) {
	rows := make([]readerRow, len(sections))
	for i, sec := range sections {
		payload, err := json.Marshal(sec.Payload)
		if err != nil {
			return nil, err
		}
		r := readerRow{Uuid: sec.UUID, Type: sec.Type, HeadingLevel: uint8(documents.LevelOf(sec.HeadingLevel)), Payload: payload} //nolint:gosec // 1 to 3
		if sec.Heading != nil {
			r.Heading = sql.NullString{String: *sec.Heading, Valid: true}
		}
		if sec.Sources != nil {
			if r.Sources, err = json.Marshal(sec.Sources); err != nil {
				return nil, err
			}
		}
		if len(sec.Issues) > 0 {
			if r.Issues, err = json.Marshal(sec.Issues); err != nil {
				return nil, err
			}
		}
		rows[i] = r
	}
	return s.forReaders(ctx, store.New(s.db), rows)
}
