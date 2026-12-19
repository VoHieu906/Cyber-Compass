#!/usr/bin/env bash
# Renders a template from infrastructure/gcp/templates into infrastructure/gcp/build (git-ignored),
# replacing only the ${NAME} placeholders listed below with values from config.sh. Anything else
# that looks like a variable is left as it is.
#   infrastructure/gcp/scripts/render.sh run/api-env.yaml     -> build/run/api-env.yaml
set -euo pipefail
here="$(cd "$(dirname "$0")/.." && pwd)"
# shellcheck source=/dev/null
source "${here}/config.sh"

template="${1:?usage: render.sh <path under templates/>}"
out="${here}/build/${template}"
mkdir -p "$(dirname "${out}")"

vars='${PROJECT_ID} ${PROJECT_NUMBER} ${REGION} ${DOMAIN} ${APP} ${UPLOADS_BUCKET} ${TRANSFERS_BUCKET}
${ASLEEP_BUCKET} ${DB_PRIVATE_IP} ${TRUSTED_PROXIES} ${IMAGE_TAG} ${MAIL_HOST} ${MAIL_USERNAME}
${MAIL_FROM_ADDRESS} ${NOTIFICATION_CHANNEL} ${ALERT_EMAIL}'
envsubst "${vars}" < "${here}/templates/${template}" > "${out}"
echo "${out}"
