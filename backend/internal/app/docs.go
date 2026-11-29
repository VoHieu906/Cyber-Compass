package app

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"cybercompass/api"
)

// The API reference viewer, outside production only (it loads its script from a CDN).
const docsPage = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>CyberCompass API</title>
<script src="https://unpkg.com/@stoplight/elements@9.0.30/web-components.min.js"></script>
<link rel="stylesheet" href="https://unpkg.com/@stoplight/elements@9.0.30/styles.min.css">
</head>
<body>
<elements-api apiDescriptionUrl="/docs/api.json" router="hash" layout="responsive"></elements-api>
</body>
</html>`

func mountDocs(r chi.Router) {
	r.Get("/docs/api", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(docsPage))
	})
	r.Get("/docs/api.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(api.OpenAPI)
	})
}
