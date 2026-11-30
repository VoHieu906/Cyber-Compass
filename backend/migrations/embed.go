// Package migrations embeds the goose SQL migrations, so the binary migrates without files on disk.
// Migrations are additive only (HANDOFF "Configuration and migrations"). sqlc reads them as the
// schema of every module's queries (sqlc.yaml).
package migrations

//go:generate go tool sqlc generate -f ../sqlc.yaml

import "embed"

//go:embed *.sql
var FS embed.FS
