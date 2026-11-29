// Package migrations embeds the goose SQL migrations, so the binary migrates without files on disk.
// Migrations are additive only (HANDOFF "Configuration and migrations").
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
