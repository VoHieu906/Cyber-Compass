// Package contentfiles embeds the learning content (YAML files and their images), so a release
// imports exactly what was built (owner decision J6). `content:import --dir` reads a directory
// instead, and `content:export` writes YAML files back into backend/content in development.
// It holds data only; any package may import it.
package contentfiles

import "embed"

//go:embed *.yaml courses exercises posts labs
var FS embed.FS
