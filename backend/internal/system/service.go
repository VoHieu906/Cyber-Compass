// Package system answers the liveness and health checks.
package system

import (
	"context"
	"log/slog"
	"time"
)

type Service struct {
	db      Database
	version string
}

func NewService(db Database, version string) *Service { return &Service{db: db, version: version} }

// Health is the service's own view of its dependencies.
type Health struct {
	DatabaseUp bool
	Version    string
}

// Health reports whether the database answers within two seconds. A failure is logged and reported
// as degraded, never returned: the API stays up so a client can tell "down" from "degraded".
func (s *Service) Health(ctx context.Context) Health {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	err := s.db.PingContext(ctx)
	if err != nil {
		slog.WarnContext(ctx, "health: database unreachable", "error", err)
	}
	return Health{DatabaseUp: err == nil, Version: s.version}
}
