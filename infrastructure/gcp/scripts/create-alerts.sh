#!/usr/bin/env bash
# Monitoring on GCP (as D48, D104; docs/DEPLOYMENT_GCP.md step 13): two log-based metrics from the
# scheduler's queue line and nine alert policies that email the notification channel. The
# dashboard is Cloud Monitoring's built-in Cloud Run, Cloud SQL and load balancer pages.
# Safe to run again: it deletes the policies it made before and creates them anew. Absent data
# never fires an alert, so nothing fires while the demo is asleep.
#   source infrastructure/gcp/config.sh && infrastructure/gcp/scripts/create-alerts.sh
set -euo pipefail
here="$(cd "$(dirname "$0")/.." && pwd)"
# shellcheck source=/dev/null
source "${here}/config.sh"
step() { printf '\n==> %s\n' "$*"; }

: "${NOTIFICATION_CHANNEL:?Set NOTIFICATION_CHANNEL in config.sh (step 13)}"
build="${here}/build/monitoring"
mkdir -p "${build}"

# The scheduler logs {"msg":"queue","pending":N,"reserved":N,"failed":N,...} once a minute (slog JSON).
step "Log-based metrics queue_pending and queue_failed"
for field in pending failed; do
  cat > "${build}/queue-${field}.yaml" <<EOF
description: The queue's ${field} jobs, from the scheduler's minute line
filter: jsonPayload.msg="queue"
metricDescriptor:
  metricKind: DELTA
  valueType: DISTRIBUTION
  unit: "1"
valueExtractor: EXTRACT(jsonPayload.${field})
bucketOptions:
  exponentialBuckets: { numFiniteBuckets: 20, growthFactor: 2, scale: 1 }
EOF
  if gcloud logging metrics describe "queue_${field}" >/dev/null 2>&1; then
    gcloud logging metrics update "queue_${field}" --config-from-file "${build}/queue-${field}.yaml"
  else
    gcloud logging metrics create "queue_${field}" --config-from-file "${build}/queue-${field}.yaml"
  fi
done

step "Remove the alert policies made by an earlier run"
gcloud monitoring policies list --filter="displayName:\"${APP}: \"" --format='value(name)' |
  while read -r name; do gcloud monitoring policies delete "${name}" --quiet; done

# policy <name> <filter> <aligner> <reducer> <comparison> <threshold> <duration>
# The filter is written with plain quotes; they are escaped here for the JSON string.
policy() {
  local file="${build}/policy-$1.json" filter="${2//\"/\\\"}"
  cat > "${file}" <<EOF
{
  "displayName": "${APP}: $1",
  "combiner": "OR",
  "conditions": [{
    "displayName": "$1",
    "conditionThreshold": {
      "filter": "${filter}",
      "aggregations": [{ "alignmentPeriod": "300s", "perSeriesAligner": "$3", "crossSeriesReducer": "$4" }],
      "comparison": "$5",
      "thresholdValue": $6,
      "duration": "$7",
      "trigger": { "count": 1 }
    }
  }],
  "notificationChannels": ["${NOTIFICATION_CHANNEL}"],
  "alertStrategy": { "autoClose": "3600s" }
}
EOF
  gcloud monitoring policies create --policy-from-file "${file}" --format='value(name)'
}

step "Alert policies (they email ${ALERT_EMAIL} through the notification channel)"
lb='resource.type="https_lb_rule"'
api_lb="${lb} AND resource.labels.backend_target_name=\"${APP}-api\""
policy api-5xx "metric.type=\"loadbalancing.googleapis.com/https/request_count\" AND ${api_lb} AND metric.labels.response_code_class=500" \
  ALIGN_SUM REDUCE_SUM COMPARISON_GT 10 0s
policy latency-p95 "metric.type=\"loadbalancing.googleapis.com/https/total_latencies\" AND ${api_lb}" \
  ALIGN_PERCENTILE_95 REDUCE_MAX COMPARISON_GT 1500 900s
run_api='resource.type="cloud_run_revision" AND resource.labels.service_name="'"${APP}"'-api"'
policy api-cpu "metric.type=\"run.googleapis.com/container/cpu/utilizations\" AND ${run_api}" \
  ALIGN_PERCENTILE_95 REDUCE_MAX COMPARISON_GT 0.8 900s
policy api-memory "metric.type=\"run.googleapis.com/container/memory/utilizations\" AND ${run_api}" \
  ALIGN_PERCENTILE_95 REDUCE_MAX COMPARISON_GT 0.85 900s
sql='resource.type="cloudsql_database" AND resource.labels.database_id="'"${PROJECT_ID}:${SQL_INSTANCE}"'"'
policy sql-cpu "metric.type=\"cloudsql.googleapis.com/database/cpu/utilization\" AND ${sql}" \
  ALIGN_MEAN REDUCE_MAX COMPARISON_GT 0.8 900s
policy sql-disk "metric.type=\"cloudsql.googleapis.com/database/disk/utilization\" AND ${sql}" \
  ALIGN_MEAN REDUCE_MAX COMPARISON_GT 0.8 0s
policy sql-connections "metric.type=\"cloudsql.googleapis.com/database/network/connections\" AND ${sql}" \
  ALIGN_MAX REDUCE_MAX COMPARISON_GT 50 600s
policy queue-backlog "metric.type=\"logging.googleapis.com/user/queue_pending\"" \
  ALIGN_PERCENTILE_99 REDUCE_MAX COMPARISON_GT 50 600s
policy queue-failed "metric.type=\"logging.googleapis.com/user/queue_failed\"" \
  ALIGN_PERCENTILE_99 REDUCE_MAX COMPARISON_GT 0 0s

step "Done: Monitoring, Alerting, policies named \"${APP}: ...\""
