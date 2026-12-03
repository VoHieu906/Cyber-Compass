// Package resources embeds the files the running app serves as they were written: the AI authoring
// guides and their examples (content-format/). It holds data only; any package may import it.
package resources

import "embed"

//go:embed content-format
var FS embed.FS
