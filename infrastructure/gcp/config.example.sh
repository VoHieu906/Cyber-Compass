# CyberCompass on GCP: the values every step and script reads (docs/DEPLOYMENT_GCP.md, D104).
# Copy to config.sh (git-ignored), fill it in as the guide goes, and load it in each terminal:
#   cp infrastructure/gcp/config.example.sh infrastructure/gcp/config.sh
#   source infrastructure/gcp/config.sh
# Values marked "from step N" are printed by that step of the guide. No secret goes in this file:
# secrets live in Secret Manager (step 7).

# --- Project and place ----------------------------------------------------------------------
export PROJECT_ID=my-project-id                  # gcloud projects list
export PROJECT_NUMBER=123456789012               # gcloud projects describe "$PROJECT_ID" --format='value(projectNumber)'
export BILLING_ACCOUNT=000000-000000-000000      # gcloud billing accounts list (the budget, step 1)
export REGION=asia-southeast1                    # Singapore
export DOMAIN=example.com                        # the project's domain (app., api., media.)
export ALERT_EMAIL=you@example.com               # budget and alert emails
export GITHUB_REPO=VoHieu906/Cyber-Compass       # for Workload Identity Federation (step 15)

# --- Names (change only to run a second copy) -----------------------------------------------
export APP=cybercompass
export AR_REPO=${APP}                                     # Artifact Registry repository
export REGISTRY=${REGION}-docker.pkg.dev/${PROJECT_ID}/${AR_REPO}
export UPLOADS_BUCKET=${PROJECT_ID}-${APP}-uploads        # bucket names are global
export TRANSFERS_BUCKET=${PROJECT_ID}-${APP}-transfers    # private: content package uploads and exports
export ASLEEP_BUCKET=${PROJECT_ID}-${APP}-asleep          # the one-page "asleep" site (sleep.sh)
export SQL_INSTANCE=${APP}
export SQL_TIER=db-g1-small                               # 1.7 GB; db-f1-micro (0.6 GB) is too small for MySQL 8.4
export NETWORK=default
export SUBNET=default                                     # the region's subnet of the default network
export RUN_SA=${APP}-run@${PROJECT_ID}.iam.gserviceaccount.com   # api, worker pool, release job
export WEB_SA=${APP}-web@${PROJECT_ID}.iam.gserviceaccount.com   # web: reads one secret, nothing else
export DEPLOY_SA=${APP}-deploy@${PROJECT_ID}.iam.gserviceaccount.com  # GitHub Actions (step 15)

# --- Mail (an external SMTP provider on port 587; the password is a secret, step 7) ----------
export MAIL_HOST=smtp.provider.example
export MAIL_USERNAME=                            # the provider's SMTP login (often "apikey" or an address)
export MAIL_FROM_ADDRESS=no-reply@${DOMAIN}

# --- Filled in while following the guide ----------------------------------------------------
export DB_PRIVATE_IP=                            # from step 6
export LB_IP=                                    # from step 4 (the reserved global address)
export NOTIFICATION_CHANNEL=                      # from step 13 (projects/.../notificationChannels/...)
# Every address a request can reach the API from behind the load balancer (step 14 checks it on
# real GCP BEFORE ANY REAL USER SIGNS UP). Cloud Run's front end, Google's front ends, the LB.
export TRUSTED_PROXIES="169.254.0.0/16,35.191.0.0/16,130.211.0.0/22,${LB_IP}/32"

# --- Per deployment -------------------------------------------------------------------------
# A rollback names an older tag (ROLLBACK_TAG=<tag> scripts/deploy.sh); every script that sources
# this file then sees that tag. The version the app reports is stamped into the image itself (VERSION).
export IMAGE_TAG=${ROLLBACK_TAG:-$(git rev-parse --short HEAD 2>/dev/null || echo manual)}
