package content

import (
	"cybercompass/internal/content/authoring"
	"cybercompass/internal/content/packages"
)

// NewPackages builds the content package service (ARCHITECTURE §6.9) over the authoring service,
// so an import goes through the same working-copy rules as the editor.
func (s *Service) NewPackages(audit AuditWriter, auth *authoring.Service) *packages.Service {
	return packages.New(s.db, s.blocks, auth, audit, s.disk)
}
