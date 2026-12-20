#!/usr/bin/env bash
# Builds both production images exactly as a deployment does: deploy.sh calls this, so the
# contexts (backend/, frontend/), targets, platform and build args cannot drift. Each image sees
# only its own folder, so a file that reaches outside it fails here, as it would in a deploy.
# Run it from the repository root before tagging a release (DEPLOYMENT_GCP, "Releasing"); CI
# runs it on every push. It needs only Docker: no GCP access, and nothing is pushed.
#   infrastructure/gcp/scripts/build-images.sh [api_image] [web_image]
# DOMAIN (from config.sh in a deployment) only sets NEXT_PUBLIC_API_URL; a check uses example.com.
set -euo pipefail
api_image="${1:-cybercompass-api:release-check}"
web_image="${2:-cybercompass-web:release-check}"
domain="${DOMAIN:-example.com}"
# The release stamp both images report (footer, admin About, /api/v1/health): VERSION and the commit.
app_version="$(tr -d ' \r\n' < VERSION)"
git_sha="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"

echo "Building ${api_image} and ${web_image} for linux/amd64 (version ${app_version}, commit ${git_sha})"
docker build --platform linux/amd64 --target production \
  --build-arg "APP_VERSION=${app_version}" --build-arg "GIT_SHA=${git_sha}" -t "${api_image}" backend
docker build --platform linux/amd64 --target production \
  --build-arg "NEXT_PUBLIC_API_URL=https://api.${domain}" \
  --build-arg "NEXT_PUBLIC_APP_VERSION=${app_version}" --build-arg "NEXT_PUBLIC_GIT_SHA=${git_sha}" \
  -t "${web_image}" frontend
echo "Both production images built."
