# CyberCompass API

The Go REST API for CyberCompass: one binary (`cybercompass`) with the server and the maintenance commands. Setup, commands and architecture are documented at the repository root:

- [../README.md](../README.md): local setup with Docker
- [../docs/ARCHITECTURE.md](../docs/ARCHITECTURE.md): modules, auth, deployment
- [../docs/migration/go-migration-plan.md](../docs/migration/go-migration-plan.md): the migration from the PHP version, phase by phase
- [api/openapi.json](api/openapi.json): the API contract (generated from `api/common.yaml` and `internal/*/openapi.yaml`)
- [CLAUDE.md](CLAUDE.md): day-to-day commands and code rules
