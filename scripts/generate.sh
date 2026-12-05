#!/usr/bin/env bash
# Regenerates every generated file in the right order (run from anywhere, needs the compose stack up):
#   1. sqlc first: the Go code of every module's queries, which the packages below compile against;
#   2. oapi-codegen, the common models and the OpenAPI bundle (backend/api/openapi.json);
#   3. the frontend's API types (frontend/src/lib/api/schema.d.ts).
# A plain `go generate ./...` on a stale store fails in step 2, which is why step 1 runs alone.
set -euo pipefail
cd "$(dirname "$0")/.."
docker compose exec -T api sh -c 'cd migrations && go generate ./...'
docker compose exec -T api go generate ./...
(cd frontend && npm run api:types)
