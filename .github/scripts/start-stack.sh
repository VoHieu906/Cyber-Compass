#!/usr/bin/env bash
# CI only: start the given compose services, wait until the Go API has built and answers, then
# migrate. The api container builds the binary with air on its first start (module downloads
# included), so the first answer can take a minute or two.
#   start-stack.sh service...
set -euo pipefail

docker compose up -d --wait mysql
docker compose up -d "$@"

wait_for() {
  local what="$1"
  shift
  for _ in $(seq 1 60); do
    if "$@" >/dev/null 2>&1; then
      echo "$what: ready."
      return 0
    fi
    sleep 5
  done
  echo "$what: not ready after 5 minutes." >&2
  docker compose logs api --tail=100 >&2
  return 1
}

wait_for "API" curl -fsS http://localhost:8000/up
docker compose exec -T api cybercompass migrate
wait_for "API health" curl -fsS http://localhost:8000/api/v1/health
