#!/usr/bin/env bash
# One deployment on GCP (docs/DEPLOYMENT_GCP.md, step 12; D104): build both images, push them to
# Artifact Registry, run the release job (preflight, migrations, content) and, only if it
# succeeded, roll the api and web services and the worker pool onto the new images.
# Run from the repository root:
#   source infrastructure/gcp/config.sh && infrastructure/gcp/scripts/deploy.sh
# Roll back to an image that is already pushed (no build, no release job; migrations are additive,
# so older code runs on the newer schema):
#   ROLLBACK_TAG=<older tag> infrastructure/gcp/scripts/deploy.sh
# Do not deploy while a content package import or export is running: Cloud Run stops the old
# worker within about 10 seconds, and the transfer fails ("the server restarted") and must be run again.
# The GitHub Actions deployment (step 15) runs this same script.
set -euo pipefail
here="$(cd "$(dirname "$0")/.." && pwd)"
# shellcheck source=/dev/null
source "${here}/config.sh"
step() { printf '\n==> %s\n' "$*"; }

: "${LB_IP:?Set LB_IP in config.sh (step 4): TRUSTED_PROXIES needs it}"
: "${DB_PRIVATE_IP:?Set DB_PRIVATE_IP in config.sh (step 6)}"
: "${MAIL_USERNAME:?Set MAIL_USERNAME in config.sh}"
: "${IMAGE_TAG:?IMAGE_TAG is empty (config.sh sets it from git)}"
api_image="${REGISTRY}/api:${IMAGE_TAG}"
web_image="${REGISTRY}/web:${IMAGE_TAG}"

# An assignment, so a failing gcloud (no auth, wrong project) stops the script here (set -e).
activation="$(gcloud sql instances describe "${SQL_INSTANCE}" --format='value(settings.activationPolicy)')"
if [ "${activation}" = "NEVER" ]; then
  echo "The database is stopped (the demo is asleep): run infrastructure/gcp/scripts/wake.sh first." >&2
  exit 1
fi

if [ -z "${ROLLBACK_TAG:-}" ]; then
  if [ -n "$(git status --porcelain 2>/dev/null)" ]; then
    echo "Warning: uncommitted changes are included in this build (tag ${IMAGE_TAG})." >&2
  fi

  step "Log Docker in to Artifact Registry (${REGION}-docker.pkg.dev)"
  gcloud auth configure-docker "${REGION}-docker.pkg.dev" --quiet

  # The release stamp both images report (footer, admin About, /api/v1/health): VERSION and the commit.
  app_version="$(tr -d ' \r\n' < VERSION)"
  git_sha="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
  step "Build the images for linux/amd64, tagged ${IMAGE_TAG} (version ${app_version}, commit ${git_sha})"
  docker build --platform linux/amd64 --target production \
    --build-arg "APP_VERSION=${app_version}" --build-arg "GIT_SHA=${git_sha}" -t "${api_image}" backend
  docker build --platform linux/amd64 --target production \
    --build-arg "NEXT_PUBLIC_API_URL=https://api.${DOMAIN}" \
    --build-arg "NEXT_PUBLIC_APP_VERSION=${app_version}" --build-arg "NEXT_PUBLIC_GIT_SHA=${git_sha}" \
    -t "${web_image}" frontend

  step "Push them"
  docker push "${api_image}"
  docker push "${web_image}"
fi

api_env="$("${here}/scripts/render.sh" run/api-env.yaml)"
web_env="$("${here}/scripts/render.sh" run/web-env.yaml)"
# Secret Manager secrets (step 7), as environment variables; :latest is read when an instance starts.
backend_secrets="DB_PASSWORD=${APP}-db-password:latest,INTERNAL_API_TOKEN=${APP}-internal-api-token:latest"
backend_secrets+=",MAIL_PASSWORD=${APP}-mail-password:latest"
backend_secrets+=",AWS_ACCESS_KEY_ID=${APP}-hmac-access-id:latest,AWS_SECRET_ACCESS_KEY=${APP}-hmac-secret:latest"
# Direct VPC egress: only private ranges (Cloud SQL's private IP) go through the VPC; Cloud Storage,
# the mail provider and Google's APIs are reached directly, so no NAT is needed (as D40).
vpc_args=(--network="${NETWORK}" --subnet="${SUBNET}" --vpc-egress=private-ranges-only)

if [ -z "${ROLLBACK_TAG:-}" ]; then
  step "Run the release job and wait for it (preflight, migrations, content, course maps, labs)"
  if ! gcloud run jobs deploy "${APP}-release" --region "${REGION}" --image "${api_image}" \
      --args=cybercompass:release --env-vars-file "${api_env}" --set-secrets "${backend_secrets}" \
      --service-account "${RUN_SA}" "${vpc_args[@]}" --cpu=1 --memory=1Gi \
      --max-retries=0 --task-timeout=30m --execute-now --wait; then
    echo "The release job failed; the services were not changed." >&2
    echo "Its log: gcloud logging read 'resource.type=\"cloud_run_job\" AND resource.labels.job_name=\"${APP}-release\"' --limit 100 --freshness 1h" >&2
    exit 1
  fi
fi

step "Deploy the api service (only the load balancer may reach it)"
gcloud run deploy "${APP}-api" --region "${REGION}" --image "${api_image}" --args=serve --port=8080 \
  --env-vars-file "${api_env}" --set-secrets "${backend_secrets}" --service-account "${RUN_SA}" "${vpc_args[@]}" \
  --ingress=internal-and-cloud-load-balancing --allow-unauthenticated \
  --cpu=1 --memory=512Mi --min-instances=0 --max-instances=3 --concurrency=80 --timeout=120 \
  --startup-probe=httpGet.path=/up,httpGet.port=8080,periodSeconds=2,failureThreshold=15 \
  --liveness-probe=httpGet.path=/up,httpGet.port=8080,periodSeconds=30

step "Deploy the web service (only the load balancer may reach it)"
gcloud run deploy "${APP}-web" --region "${REGION}" --image "${web_image}" --port=3000 \
  --env-vars-file "${web_env}" --set-secrets "INTERNAL_API_TOKEN=${APP}-internal-api-token:latest" \
  --service-account "${WEB_SA}" --ingress=internal-and-cloud-load-balancing --allow-unauthenticated \
  --cpu=1 --memory=512Mi --min-instances=0 --max-instances=3 --concurrency=80 --timeout=60

# One instance, two containers (D38, D104). Cloud Run's smallest instance is 1 vCPU with 512 MiB in
# total, which the containers share. NOT YET RUN ON REAL GCP: if the split is refused, use
# --cpu=1 --memory=512Mi for the worker and the smallest values accepted for the scheduler. The worker's grace (8 s) fits inside Cloud Run's ~10 s
# between SIGTERM and SIGKILL. If package imports run short of memory, raise the worker's memory.
step "Deploy the worker pool: the queue worker and the scheduler"
gcloud run worker-pools deploy "${APP}-worker" --region "${REGION}" --service-account "${RUN_SA}" \
  "${vpc_args[@]}" --instances=1 \
  --container=worker --image "${api_image}" --args="worker,--grace=8s,--concurrency=2" \
  --cpu=0.75 --memory=384Mi --env-vars-file "${api_env}" --set-secrets "${backend_secrets}" \
  --container=scheduler --image "${api_image}" --args=scheduler \
  --cpu=0.25 --memory=128Mi --env-vars-file "${api_env}" --set-secrets "${backend_secrets}"

step "Deployed ${IMAGE_TAG}"
