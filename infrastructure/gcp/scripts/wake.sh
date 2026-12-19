#!/usr/bin/env bash
# Wakes the demo (as D49, on GCP: D104), in the order that keeps it working: the database first (the
# services need it as they start), then the worker pool, then the real routes replace the asleep
# page. The api and web services start on the first request. Takes a few minutes, most of it the
# database starting.
#   source infrastructure/gcp/config.sh && infrastructure/gcp/scripts/wake.sh
set -euo pipefail
here="$(cd "$(dirname "$0")/.." && pwd)"
# shellcheck source=/dev/null
source "${here}/config.sh"
step() { printf '\n==> %s\n' "$*"; }

step "Start the database and wait until it is running"
gcloud sql instances patch "${SQL_INSTANCE}" --activation-policy=ALWAYS --quiet
for try in $(seq 1 60); do # up to 10 minutes
  state="$(gcloud sql instances describe "${SQL_INSTANCE}" --format='value(state)')"
  [ "${state}" = "RUNNABLE" ] && break
  if [ "${try}" = 60 ]; then
    echo "The database is still ${state} after 10 minutes; check it in the console. Nothing else was changed." >&2
    exit 1
  fi
  sleep 10
done

step "Start one worker pool instance (the queue worker and the scheduler)"
gcloud run worker-pools update "${APP}-worker" --region "${REGION}" --instances=1

step "Route the hosts to the app again"
gcloud compute url-maps import "${APP}" --global --quiet --source "$("${here}/scripts/render.sh" lb/url-map.yaml)"

step "Awake: https://app.${DOMAIN}"
