#!/usr/bin/env bash
# Puts the demo to sleep between presentations (as D49, on GCP: D104): the load balancer answers
# every request with the one-page "asleep" site, the worker pool goes to zero instances and the
# database stops. The api and web services need nothing: with no traffic they scale to zero.
# Asleep it costs about $25 a month (the load balancer's forwarding rule and storage keep billing);
# docs/DEPLOYMENT_GCP.md, "Pausing", has the cheaper long-break option.
#   source infrastructure/gcp/config.sh && infrastructure/gcp/scripts/sleep.sh
# Unlike RDS, a stopped Cloud SQL instance stays stopped until it is started again.
set -euo pipefail
here="$(cd "$(dirname "$0")/.." && pwd)"
# shellcheck source=/dev/null
source "${here}/config.sh"
step() { printf '\n==> %s\n' "$*"; }

step "Show the asleep page on every host"
gcloud compute url-maps import "${APP}" --global --quiet --source "$("${here}/scripts/render.sh" lb/url-map-asleep.yaml)"

step "Scale the worker pool to zero instances"
gcloud run worker-pools update "${APP}-worker" --region "${REGION}" --instances=0

step "Stop the database (it keeps its data; storage is still billed)"
if [ "$(gcloud sql instances describe "${SQL_INSTANCE}" --format='value(settings.activationPolicy)')" != "NEVER" ]; then
  gcloud sql instances patch "${SQL_INSTANCE}" --activation-policy=NEVER --quiet
else
  echo "already stopped"
fi

step "Asleep. Wake it with infrastructure/gcp/scripts/wake.sh"
