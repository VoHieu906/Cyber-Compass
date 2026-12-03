package content

import "cybercompass/internal/content/authoring"

// AuditWriter writes an audit entry inside the caller's transaction; the composition root
// implements it over admin.Service.Record (ARCHITECTURE §6.6, §6.7).
type AuditWriter = authoring.Auditor

// AuditEntry is one audit entry: actor, action, subject and changes.
type AuditEntry = authoring.Entry

// Publisher raises domain events after a commit (platform/events.Bus): LessonPublished.
type Publisher = authoring.Publisher
