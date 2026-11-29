// Package api holds the API contract: the shared components (common.yaml) and the bundled document
// (openapi.json) built from them and every module's openapi.yaml. Both are generated or edited here
// and embedded, so the server validates requests against exactly what the frontend's types come from.
package api

import _ "embed"

//go:generate go tool oapi-codegen -config oapi-codegen.yaml common.yaml
//go:generate go run ../cmd/cybercompass openapi:bundle --root ..

//go:embed openapi.json
var OpenAPI []byte

//go:embed common.yaml
var Common []byte
