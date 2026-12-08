// Package contracts embeds the shared JSON contracts: block, course map, document and lab
// schemas with their fixtures (also read by the frontend's Vitest), and the content file schemas
// (content/*.schema.json). It holds data only; any package may import it.
package contracts

import "embed"

//go:embed blocks coursemap documents labs content icons
var FS embed.FS
