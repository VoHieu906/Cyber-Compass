# Deploying CyberCompass to Google Cloud (GCP)

This guide takes you from no Google Cloud account to CyberCompass running at `https://app.<domain>`, and back to nothing. It assumes you have never used GCP. Every command is given in order. Run them yourself: nothing in this repository creates cloud resources on its own.

The architecture is in [ARCHITECTURE §8](ARCHITECTURE.md) (D104). GCP is the only deployment target: the AWS setup was removed (D108) and is kept only at the git tag `pre-remove-aws`.

> **What has been checked and what has not.** The scripts in [`infrastructure/gcp/`](../infrastructure/gcp/README.md) were run end to end against stand-in `gcloud` and `docker` commands. The rendered environment passes the production image's own preflight. The flags were checked against Google's reference pages in December 2026. **The owner has deployed with it since 1.0.0, and 1.2.0 is live.** What nobody has confirmed on the real project yet is the roadmap's [Deployment checks not confirmed yet](IMPLEMENTATION_ROADMAP.md#deployment-checks-not-confirmed-yet). If a command fails, read its message: it usually names the flag or permission that is wrong. Then fix this guide in the same pull request.

## Contents

- [What you will build](#what-you-will-build)
- [Monthly cost](#monthly-cost)
- [Before you start: install these](#before-you-start-install-these)
- [Step 1. Account, project and a budget](#step-1-account-project-and-a-budget)
- [Step 2. Turn on the services](#step-2-turn-on-the-services)
- [Step 3. The domain and its DNS zone](#step-3-the-domain-and-its-dns-zone)
- [Step 4. The load balancer's address](#step-4-the-load-balancers-address)
- [Step 5. The private network for the database](#step-5-the-private-network-for-the-database)
- [Step 6. The database (Cloud SQL for MySQL 8.4)](#step-6-the-database-cloud-sql-for-mysql-84)
- [Step 7. Service accounts and secrets](#step-7-service-accounts-and-secrets)
- [Step 8. The buckets](#step-8-the-buckets)
- [Step 9. The image repository](#step-9-the-image-repository)
- [Step 10. The load balancer, its certificate and DNS](#step-10-the-load-balancer-its-certificate-and-dns)
- [Step 11. Mail](#step-11-mail)
- [Step 12. The first deployment](#step-12-the-first-deployment)
- [Step 13. Monitoring and alerts](#step-13-monitoring-and-alerts)
- [Step 14. Check it works (and the blocking checks)](#step-14-check-it-works-and-the-blocking-checks)
- [Step 15. Deploying from GitHub](#step-15-deploying-from-github)
- [Releasing](#releasing)
- [Deploying F20 (recursive layers)](#deploying-f20-recursive-layers)
- [Deploying 1.2.0](#deploying-120)
- [Deploying 1.3.0](#deploying-130)
- [Deploying 1.4.0](#deploying-140)
- [See what the new text styles change (F28)](#see-what-the-new-text-styles-change-f28)
- [List the hidden lessons that count as announced (F30)](#list-the-hidden-lessons-that-count-as-announced-f30)
- [Test uploads locally before deploying](#test-uploads-locally-before-deploying)
- [Updates and rollback](#updates-and-rollback)
- [Pausing to save money](#pausing-to-save-money)
- [Deleting everything so billing stops](#deleting-everything-so-billing-stops)
- [Trusted proxies (`TRUSTED_PROXIES`)](#trusted-proxies-trusted_proxies)
- [Environment variables](#environment-variables)
- [Logs](#logs)
- [Design notes](#design-notes)
- [Future work](#future-work)

## What you will build

| Piece | On GCP |
|---|---|
| `web` (Next.js) | Cloud Run service `cybercompass-web`, reached only through the load balancer, cached by Cloud CDN |
| `api` (Go) | Cloud Run service `cybercompass-api`, reached only through the load balancer (no CDN) |
| Queue worker and scheduler | One Cloud Run **worker pool**, `cybercompass-worker`: one instance, two containers |
| Migrations and content import | Cloud Run **job** `cybercompass-release`, run by every deployment |
| Database | Cloud SQL for MySQL 8.4, `db-g1-small`, private IP only |
| Uploads (avatars, lesson images) | A private Cloud Storage bucket served at `media.<domain>` by Cloud CDN |
| Content packages | A second private bucket, uploaded to by the browser through presigned URLs |
| `app.`, `api.`, `media.` | One global external Application Load Balancer, one IP, one Google-managed certificate |
| Secrets | Secret Manager |
| Mail | An external SMTP provider on port 587 |
| Logs, alerts, budget | Cloud Logging, Cloud Monitoring, a billing budget |

Region: `asia-southeast1` (Singapore).

## Monthly cost

Estimated in December 2026, in USD. The worker-pool rate is derived: a third-party Tier 1 rate × 1.2 for Singapore. The Cloud SQL figure is a third-party figure for Singapore. **Check both in the [GCP pricing calculator](https://cloud.google.com/products/calculator) before step 1.**

| Resource | Size | Running | Paused |
|---|---|---|---|
| Worker pool (worker and scheduler) | 1 instance, 1 vCPU and 512 MiB in total, all month | ~$37 | $0 |
| Cloud SQL MySQL 8.4 | `db-g1-small` (1.7 GB), 10 GB SSD, daily backups | ~$39 | ~$3 (storage) |
| Load balancer | forwarding rules for 443 and 80 | ~$18 | ~$18 |
| Cloud Run `web`, `api`, release job | scale to zero; billed per request | $0 to $3 | $0 |
| Cloud DNS, Secret Manager, Artifact Registry, Cloud Storage, Cloud CDN, Logging | little traffic | ~$3 | ~$3 |
| SMTP provider | a free tier | $0 | $0 |
| **Total** | | **~$100** | **~$25** |
| Long break ([Pausing](#pausing-to-save-money)): forwarding rules deleted | | | ~$13 |
| One-off: a domain | per year, from any registrar | ~$10 to $15 | |

**The $300, 90-day free trial** covers about three months running all the time (~$300, right at the limit), or much longer when the demo is paused between presentations. A free-trial account is not charged automatically when the credit runs out: resources stop until you upgrade. The budget in step 1 warns you well before that.

## Before you start: install these

On Windows, run **every command in this guide in Git Bash**, not in PowerShell or cmd. The scripts are bash.

| Tool | Why | Install | Check it works |
|---|---|---|---|
| Git for Windows (includes Git Bash, `openssl`, `envsubst`) | the shell, the repository, random secrets | https://git-scm.com/download/win | `git --version` and `envsubst --version` in Git Bash |
| Docker Desktop | builds the two images | https://www.docker.com/products/docker-desktop/ | `docker run --rm hello-world` |
| Google Cloud CLI (`gcloud`) | every GCP command | https://cloud.google.com/sdk/docs/install (the Windows installer; tick "Bundled Python") | `gcloud version` |
| `gcloud` beta commands | the email notification channel (step 13) | `gcloud components install beta` | `gcloud beta --help` |
| `curl` | the checks in step 14 | already in Git Bash | `curl --version` |

On macOS or Linux, use the same tools with your normal terminal.

**Two Windows traps in Git Bash:**

- **gcloud must use its bundled Python.** With the system Python first on `PATH`, `gcloud run worker-pools` fails (that Python has no `grpcio`). Point gcloud at its own Python in every Git Bash terminal, for example in `~/.bashrc` (the path is under `C:\Program Files (x86)\Google\Cloud SDK\` for an all-users install):

  ```bash
  export CLOUDSDK_PYTHON="$LOCALAPPDATA/Google/Cloud SDK/google-cloud-sdk/platform/bundledpython/python.exe"
  gcloud info --format='value(basic.python_location)'   # ends in bundledpython\python.exe
  ```

- **Git Bash rewrites arguments that start with `/`** into Windows paths before gcloud sees them (`httpGet.path=/up` became `C:/Program Files/Git/up` in the 1.1.2 deploy). `deploy.sh` excludes its two probe options itself (`MSYS2_ARG_CONV_EXCL`). When you type a gcloud command with such a value by hand, prefix it the same way: `MSYS2_ARG_CONV_EXCL='--<option>=' gcloud ...`. File paths (`--env-vars-file`, `--config-from-file`) must still be converted, so never exclude everything with `MSYS_NO_PATHCONV=1` for the scripts.

Then, in Git Bash, from the repository root:

```bash
gcloud auth login                       # opens the browser; sign in with the Google account you will use
cp infrastructure/gcp/config.example.sh infrastructure/gcp/config.sh
```

Open `infrastructure/gcp/config.sh` in your editor. You fill it in as the guide goes. It is git-ignored, and it never holds a secret. **Every terminal you open must load it first:**

```bash
source infrastructure/gcp/config.sh
```

## Step 1. Account, project and a budget

1. Open https://console.cloud.google.com and accept the terms. Start the free trial: it asks for a card for identity, but **does not charge it during the trial**.
2. Create a project. Pick a globally unique id (lowercase letters, digits and hyphens), for example `cybercompass-demo-4821`:

   ```bash
   gcloud projects create cybercompass-demo-4821 --name="CyberCompass"
   gcloud config set project cybercompass-demo-4821
   gcloud billing accounts list
   gcloud billing projects link cybercompass-demo-4821 --billing-account=<ACCOUNT_ID from the list>
   gcloud projects describe cybercompass-demo-4821 --format='value(projectNumber)'
   ```

3. In `config.sh` set `PROJECT_ID`, `PROJECT_NUMBER`, `BILLING_ACCOUNT`, `DOMAIN` (step 3 if you have none yet), `ALERT_EMAIL`, then `source` it again.
4. A budget, before anything costs money. It emails the billing account's admins (you) at 50 %, 90 % and 100 % of $100 a month. **A budget only warns; it never stops spending.** Pausing and deleting do that.

   ```bash
   gcloud services enable billingbudgets.googleapis.com
   gcloud billing budgets create --billing-account="$BILLING_ACCOUNT" --display-name="${APP} monthly" \
     --budget-amount=100USD --filter-projects="projects/${PROJECT_ID}" \
     --threshold-rule=percent=0.5 --threshold-rule=percent=0.9 --threshold-rule=percent=1.0
   ```

If the budget command complains about a missing quota project, run it again with `--billing-project="$PROJECT_ID"` added.

**You should see:** `gcloud config get project` prints your id. `gcloud billing budgets list --billing-account="$BILLING_ACCOUNT"` shows `cybercompass monthly`.

## Step 2. Turn on the services

```bash
gcloud services enable run.googleapis.com sqladmin.googleapis.com compute.googleapis.com \
  servicenetworking.googleapis.com secretmanager.googleapis.com artifactregistry.googleapis.com \
  dns.googleapis.com monitoring.googleapis.com logging.googleapis.com storage.googleapis.com \
  iam.googleapis.com iamcredentials.googleapis.com sts.googleapis.com cloudresourcemanager.googleapis.com
```

This takes a minute or two and costs nothing. **You should see:** `Operation ... finished successfully.`

## Step 3. The domain and its DNS zone

You need a domain, for example `example.com`. CyberCompass uses three names under it: `app.`, `api.` and `media.`. Buy one from any registrar, then let Cloud DNS answer for it:

```bash
gcloud dns managed-zones create "$APP" --dns-name="${DOMAIN}." --description="CyberCompass"
gcloud dns managed-zones describe "$APP" --format='value(nameServers)'
```

At your registrar, replace the domain's name servers with the four printed (`ns-cloud-xN.googledomains.com.`). The change can take from minutes to a day.

**You should see:** after a while, `nslookup -type=NS $DOMAIN 8.8.8.8` lists the Google name servers.

## Step 4. The load balancer's address

One global IPv4 address for all three hosts. It is free while the load balancer uses it, and about $7 a month when nothing does.

```bash
gcloud compute addresses create "${APP}-ip" --global --ip-version=IPV4
gcloud compute addresses describe "${APP}-ip" --global --format='value(address)'
```

Put the address in `config.sh` as `LB_IP`, then `source` it again. `TRUSTED_PROXIES` is built from it.

## Step 5. The private network for the database

The database gets only a private address, inside the project's `default` network. Check that the network exists. A new project has it, unless an organisation policy removed it:

```bash
gcloud compute networks list            # expect: default  AUTO
```

Then reserve a range for Google's managed services and connect it ("Private Services Access", free):

```bash
gcloud compute addresses create google-managed-services-default --global --purpose=VPC_PEERING \
  --prefix-length=20 --network="$NETWORK"
gcloud services vpc-peerings connect --service=servicenetworking.googleapis.com \
  --ranges=google-managed-services-default --network="$NETWORK"
```

**You should see:** `gcloud services vpc-peerings list --network="$NETWORK"` shows `servicenetworking-googleapis-com`.

## Step 6. The database (Cloud SQL for MySQL 8.4)

About 10 minutes. From here on it costs about $1.30 a day until you pause or delete it.

```bash
gcloud sql instances create "$SQL_INSTANCE" --database-version=MYSQL_8_4 --edition=enterprise \
  --tier="$SQL_TIER" --region="$REGION" --availability-type=zonal \
  --network="projects/${PROJECT_ID}/global/networks/${NETWORK}" --no-assign-ip \
  --storage-type=SSD --storage-size=10 --storage-auto-increase \
  --backup-start-time=19:00 --deletion-protection \
  --root-password="$(openssl rand -hex 24)"
gcloud sql databases create cybercompass --instance="$SQL_INSTANCE" --charset=utf8mb4 --collation=utf8mb4_0900_ai_ci
DB_PASSWORD="$(openssl rand -hex 24)"     # kept in this terminal for step 7 only
gcloud sql users create cybercompass --instance="$SQL_INSTANCE" --host=% --password="$DB_PASSWORD"
gcloud sql instances describe "$SQL_INSTANCE" --format='value(ipAddresses[0].ipAddress)'
```

Put the printed address (`10.x.x.x`) in `config.sh` as `DB_PRIVATE_IP`. The root password is thrown away on purpose: reset it with `gcloud sql users set-password root` if you ever need it.

**You should see:** `gcloud sql instances list` shows `cybercompass  MYSQL_8_4  asia-southeast1-x  db-g1-small  -  10.x.x.x  RUNNABLE`. The `-` means there is no public address.

## Step 7. Service accounts and secrets

Two runtime identities:

- `cybercompass-run` runs the api, the worker pool and the release job.
- `cybercompass-web` runs the web service and may read one secret only.

```bash
gcloud iam service-accounts create "${APP}-run" --display-name="CyberCompass api, worker, release"
gcloud iam service-accounts create "${APP}-web" --display-name="CyberCompass web"
```

**The Cloud Storage key (HMAC).** The Go API talks to Cloud Storage through its S3-compatible API, which needs an access key pair tied to `cybercompass-run` (D104). The secret is shown once, so it goes straight into Secret Manager:

```bash
read -r HMAC_ID HMAC_SECRET < <(gcloud storage hmac create "$RUN_SA" --format='value(metadata.accessId,secret)')
```

**The mail password.** Create the SMTP provider account now, as described in the first paragraph and item 1 of [step 11](#step-11-mail). Put its host in `config.sh` as `MAIL_HOST` and its login as `MAIL_USERNAME`, `source` it again, then type the SMTP password where nobody sees it and shell history keeps nothing:

```bash
read -rs -p 'SMTP password: ' MAIL_PASSWORD; echo
```

**The secrets.** Five values; Secret Manager's free tier covers six.

```bash
put_secret() { printf '%s' "$2" | gcloud secrets create "$1" --data-file=- --replication-policy=automatic; }
put_secret "${APP}-db-password" "$DB_PASSWORD"
put_secret "${APP}-internal-api-token" "$(openssl rand -hex 32)"
put_secret "${APP}-mail-password" "$MAIL_PASSWORD"
put_secret "${APP}-hmac-access-id" "$HMAC_ID"
put_secret "${APP}-hmac-secret" "$HMAC_SECRET"
unset DB_PASSWORD MAIL_PASSWORD HMAC_ID HMAC_SECRET

for s in db-password internal-api-token mail-password hmac-access-id hmac-secret; do
  gcloud secrets add-iam-policy-binding "${APP}-${s}" --member="serviceAccount:${RUN_SA}" \
    --role=roles/secretmanager.secretAccessor --format=none
done
gcloud secrets add-iam-policy-binding "${APP}-internal-api-token" --member="serviceAccount:${WEB_SA}" \
  --role=roles/secretmanager.secretAccessor --format=none
```

**You should see:** `gcloud secrets list` shows the five names. The values never appear on screen.

**Rotating the storage key.** Create a new key and store it as new versions of the two secrets, then deploy again:

```bash
read -r HMAC_ID HMAC_SECRET < <(gcloud storage hmac create "$RUN_SA" --format='value(metadata.accessId,secret)')
printf '%s' "$HMAC_ID" | gcloud secrets versions add "${APP}-hmac-access-id" --data-file=-
printf '%s' "$HMAC_SECRET" | gcloud secrets versions add "${APP}-hmac-secret" --data-file=-
unset HMAC_ID HMAC_SECRET
```

Then deactivate and delete the old key: `gcloud storage hmac update <old id> --deactivate`, then `gcloud storage hmac delete <old id>`.

## Step 8. The buckets

Three private buckets (public access prevention on):

| Bucket | Holds |
|---|---|
| uploads | avatars and lesson images, served by Cloud CDN |
| transfers | content packages; objects expire after 8 days |
| asleep | the one-page "asleep" site |

```bash
for b in "$UPLOADS_BUCKET" "$TRANSFERS_BUCKET" "$ASLEEP_BUCKET"; do
  gcloud storage buckets create "gs://${b}" --location="$REGION" --uniform-bucket-level-access --public-access-prevention
done

# The api and worker read and write uploads and transfers (through the HMAC key of this account).
for b in "$UPLOADS_BUCKET" "$TRANSFERS_BUCKET"; do
  gcloud storage buckets add-iam-policy-binding "gs://${b}" --member="serviceAccount:${RUN_SA}" --role=roles/storage.objectUser --format=none
done

# Transfers: the browser PUTs package parts from the app (CORS, ETag exposed); objects expire after 8 days.
gcloud storage buckets update "gs://${TRANSFERS_BUCKET}" \
  --cors-file="$(infrastructure/gcp/scripts/render.sh storage/transfers-cors.json)" \
  --lifecycle-file="$(infrastructure/gcp/scripts/render.sh storage/transfers-lifecycle.json)"

# The asleep page: its index page is also its 404 page, so every path shows it.
gcloud storage cp infrastructure/gcp/templates/lb/asleep/index.html "gs://${ASLEEP_BUCKET}/index.html"
gcloud storage buckets update "gs://${ASLEEP_BUCKET}" --web-main-page-suffix=index.html --web-error-page=index.html
```

The load balancer gets read access to the uploads and asleep buckets in step 10: the account it reads with exists only once it has a backend bucket.

**You should see:** `gcloud storage buckets list --format='value(name)'` lists the three buckets.

## Step 9. The image repository

```bash
gcloud artifacts repositories create "$AR_REPO" --repository-format=docker --location="$REGION"
gcloud artifacts repositories set-cleanup-policies "$AR_REPO" --location="$REGION" \
  --policy="$(infrastructure/gcp/scripts/render.sh artifact-registry/cleanup-policy.json)" --no-dry-run
```

The policy keeps the last ten versions of each image (`api` and `web`) and deletes older ones after 7 days. Without `--no-dry-run` it would only report.

## Step 10. The load balancer, its certificate and DNS

The load balancer is where the ~$18 a month starts. The two Cloud Run services do not exist yet: the endpoint groups name them, and the load balancer answers 503 until step 12 creates them.

```bash
# Cloud Run behind the load balancer (serverless network endpoint groups)
for s in api web; do
  gcloud compute network-endpoint-groups create "${APP}-${s}-neg" --region="$REGION" \
    --network-endpoint-type=serverless --cloud-run-service="${APP}-${s}"
done
gcloud compute backend-services create "${APP}-api" --global --load-balancing-scheme=EXTERNAL_MANAGED
gcloud compute backend-services create "${APP}-web" --global --load-balancing-scheme=EXTERNAL_MANAGED \
  --enable-cdn --cache-mode=USE_ORIGIN_HEADERS
for s in api web; do
  gcloud compute backend-services add-backend "${APP}-${s}" --global \
    --network-endpoint-group="${APP}-${s}-neg" --network-endpoint-group-region="$REGION"
done

# The buckets behind it: uploads with Cloud CDN, and the asleep page
gcloud compute backend-buckets create "${APP}-media" --gcs-bucket-name="$UPLOADS_BUCKET" --enable-cdn --cache-mode=FORCE_CACHE_ALL --max-ttl=86400
gcloud compute backend-buckets create "${APP}-asleep" --gcs-bucket-name="$ASLEEP_BUCKET" --enable-cdn --cache-mode=FORCE_CACHE_ALL --max-ttl=300

# Cloud CDN reads both private buckets through the load balancer's own service account, which
# Google creates with the first backend bucket (above). The buckets stay private.
for b in "$UPLOADS_BUCKET" "$ASLEEP_BUCKET"; do
  gcloud storage buckets add-iam-policy-binding "gs://${b}" \
    --member="serviceAccount:service-${PROJECT_NUMBER}@https-lb.iam.gserviceaccount.com" \
    --role=roles/storage.objectViewer --format=none
done
# If this says the account does not exist, wait a minute and run it again; if it still fails, read
# Google's "Configure private bucket access" page for the account name. Never grant allUsers instead.

# Routes (app, api, media), the certificate, HTTPS on 443
gcloud compute url-maps import "$APP" --global --quiet --source="$(infrastructure/gcp/scripts/render.sh lb/url-map.yaml)"
gcloud compute ssl-certificates create "${APP}-cert" --global --domains="app.${DOMAIN},api.${DOMAIN},media.${DOMAIN}"
gcloud compute target-https-proxies create "${APP}-https" --url-map="$APP" --ssl-certificates="${APP}-cert" --global
gcloud compute forwarding-rules create "${APP}-https" --global --load-balancing-scheme=EXTERNAL_MANAGED \
  --address="${APP}-ip" --target-https-proxy="${APP}-https" --ports=443

# Port 80 redirects to https
gcloud compute url-maps import "${APP}-http-redirect" --global --quiet --source="$(infrastructure/gcp/scripts/render.sh lb/http-redirect.yaml)"
gcloud compute target-http-proxies create "${APP}-http" --url-map="${APP}-http-redirect" --global
gcloud compute forwarding-rules create "${APP}-http" --global --load-balancing-scheme=EXTERNAL_MANAGED \
  --address="${APP}-ip" --target-http-proxy="${APP}-http" --ports=80

# DNS: the three names point at the address
for h in app api media; do
  gcloud dns record-sets create "${h}.${DOMAIN}." --zone="$APP" --type=A --ttl=300 --rrdatas="$LB_IP"
done
```

Google issues the certificate only once the three names resolve to `LB_IP`. That takes 15 to 60 minutes after DNS works.

```bash
gcloud compute ssl-certificates describe "${APP}-cert" --global --format='value(managed.status,managed.domainStatus)'
```

**You should see:** first `PROVISIONING`, later `ACTIVE` with each domain `ACTIVE`. Until then, browsers show a certificate error; that is expected.

## Step 11. Mail

Pick an SMTP provider with a free tier and **SMTP submission on port 587 with STARTTLS** (for example Brevo, Mailjet or SMTP2GO). Port 25 is blocked on Google Cloud, and the app does not support implicit TLS on 465.

1. Create the account and an SMTP key. Put the host in `config.sh` as `MAIL_HOST` and the login as `MAIL_USERNAME`; the password went into Secret Manager in step 7.
2. Verify your domain with the provider. It gives you DNS records (SPF as a TXT record, DKIM as TXT or CNAME, sometimes a return-path CNAME). Add each one in Cloud DNS, for example:

   ```bash
   gcloud dns record-sets create "${DOMAIN}." --zone="$APP" --type=TXT --ttl=300 --rrdatas='"v=spf1 include:<provider's SPF host> ~all"'
   gcloud dns record-sets create "<selector>._domainkey.${DOMAIN}." --zone="$APP" --type=TXT --ttl=300 --rrdatas='"<the DKIM value from the provider>"'
   ```

   If `record-sets create` says a TXT record already exists at the domain itself, there can be only one: use `gcloud dns record-sets update` with every value in one `--rrdatas` list (the old ones and the SPF record).
3. Wait until the provider shows the domain as verified.

The preflight refuses a production configuration that sends mail anywhere else. It requires a real host, port 587, a username and a password. The app sends the password only after STARTTLS.

## Step 12. The first deployment

From the repository root, on a commit that passed CI, with Docker Desktop running:

```bash
source infrastructure/gcp/config.sh
infrastructure/gcp/scripts/deploy.sh
```

[`deploy.sh`](../infrastructure/gcp/scripts/deploy.sh) prints each step as it goes:

1. Logs Docker in to Artifact Registry. Builds both production images for `linux/amd64`, tagged with the commit, and pushes them. `NEXT_PUBLIC_API_URL=https://api.<domain>` is built into the web image.
2. Runs the **release job**, `cybercompass:release`: the production preflight, the migrations, the upgrade of stored blocks (`content:upgrade-blocks`: retired block types converted, sections that no longer validate kept and marked broken, D105; its report is in the job's log), the hashes of images stored without one (`content:hash-media`, D123; an image uploaded while the release runs gets its hash at the next release, or by running the job with `--args=content:hash-media`), the content import, the course map check and the lab replay. If the preflight finds an unsafe setting, the job stops before anything changes, and so does the script.
3. Deploys `cybercompass-api` and `cybercompass-web`. Both have ingress `internal-and-cloud-load-balancing`, so only the load balancer reaches them.
4. Deploys the worker pool `cybercompass-worker`: one instance with the queue worker (0.75 vCPU, 384 MiB, `--grace=8s`) and the scheduler (0.25 vCPU, 128 MiB).

The first run takes 10 to 20 minutes, most of it building the images.

**If the worker pool is refused** because of how its CPU is split (Cloud Run requires at least 1 vCPU per instance in total, and splitting it between containers has not been tried on a real project), change the worker to `--cpu=1 --memory=512Mi` in `deploy.sh`, give the scheduler the smallest values accepted, and note it in this guide.

**You should see:** `==> Deployed <tag>`, and:

```bash
gcloud run services list --region="$REGION"        # cybercompass-api and cybercompass-web, both with a green tick
gcloud run worker-pools list --region="$REGION"    # cybercompass-worker
curl -s "https://api.${DOMAIN}/api/v1/health"      # {"status":"ok", ... "version":"<tag>" ...}
```

**The first admin account.** Register through the app, then promote yourself with a one-off run of the release job's image:

```bash
gcloud run jobs execute "${APP}-release" --region="$REGION" --args=cybercompass:make-admin,you@example.com --wait
```

## Step 13. Monitoring and alerts

```bash
gcloud beta monitoring channels create --display-name="CyberCompass alerts" --type=email \
  --channel-labels=email_address="$ALERT_EMAIL" --format='value(name)'
```

Put the printed `projects/.../notificationChannels/...` in `config.sh` as `NOTIFICATION_CHANNEL`. Then:

```bash
source infrastructure/gcp/config.sh
infrastructure/gcp/scripts/create-alerts.sh
```

This creates:

- two log-based metrics, `queue_pending` and `queue_failed`, from the scheduler's once-a-minute `{"msg":"queue",...}` line;
- nine alert policies named `cybercompass: ...`: api 5xx, latency p95, api CPU and memory, Cloud SQL CPU, disk and connections, queue backlog, failed jobs.

No data means no alert, so nothing fires while the demo is asleep. For graphs, use Cloud Monitoring's built-in Cloud Run, Cloud SQL and load balancer pages.

**You should see:** `gcloud monitoring policies list --format='value(displayName)'` lists the nine.

## Step 14. Check it works (and the blocking checks)

| Check | How | Expected |
|---|---|---|
| Health | `curl -s https://api.$DOMAIN/api/v1/health` | API and database `ok`, `version` is the release in `VERSION` and `sha` the deployed commit; the site's footer shows the same `v<version>` |
| TLS and redirect | `curl -sI http://app.$DOMAIN` | `301` to `https://app.<domain>/` |
| Services cannot be skipped | `curl -s -o /dev/null -w '%{http_code}\n' "$(gcloud run services describe ${APP}-api --region=$REGION --format='value(status.url)')/up"` | `404` or `403`, never `200` (ingress refuses the direct `run.app` address) |
| Buckets are private | `curl -s -o /dev/null -w '%{http_code}\n' https://storage.googleapis.com/$UPLOADS_BUCKET/` | `403` or `401` |
| Learning | In the browser: sign up (a test address), a lesson, an exercise, the dashboard | Each works |
| Mail | "Forgot password" for your own address | The email arrives |
| Uploads through the CDN | Upload an avatar | Its image address starts with `https://media.<domain>/` and loads |
| Content packages | As admin, upload a package in the browser, apply it, export a course and download it | Each works. The upload exercises the transfers bucket's CORS and `CSP_TRANSFERS_ORIGIN` |
| The queue and the scheduler | Complete a lesson | The bell shows it; `gcloud logging read 'jsonPayload.msg="queue"' --limit=3 --freshness=5m` shows a line every minute |
| CSP | Browse every area with the browser console open | No violation is reported. Then set `CSP_REPORT_ONLY: "false"` in `templates/run/web-env.yaml` and deploy again (D42) |

### Blocking: before any real user signs up

**Do not let anyone but you sign up until every item below passes.**

- [ ] **`TRUSTED_PROXIES` gives each person their own address.** If it is wrong, the login lockout and the sign-up limit count every visitor as one person, so a few failed logins lock everybody out. A wrong list can also let a caller choose their own address. Steps:
  1. On network A (for example home Wi-Fi), run `curl -s https://api.ipify.org; echo` and note address A. Then run `curl -s -H 'X-Forwarded-For: 198.51.100.7' https://api.$DOMAIN/api/v1/health >/dev/null`.
  2. On network B (for example a phone hotspot), do the same and note address B.
  3. Read what the API recorded:

     ```bash
     gcloud logging read "resource.type=\"cloud_run_revision\" AND resource.labels.service_name=\"${APP}-api\" AND jsonPayload.path=\"/api/v1/health\"" \
       --limit=10 --freshness=15m --format='table(timestamp,jsonPayload.ip)'
     ```

  - **Pass:** the `ip` values are exactly A and B.
  - **Fail, address shown is a Google address that is not in the list:** the API stopped at that hop. Add its range to `TRUSTED_PROXIES` in `config.sh` (and in the GitHub variable, step 15), deploy again and repeat.
  - **Fail, address shown is already in the list (`169.254.x.x`, `35.191.x.x`, `130.211.x.x` or `LB_IP`):** the `X-Forwarded-For` header did not arrive, or an entry in it was not a plain address (for example with a port). Compare with what the load balancer saw: `gcloud logging read 'resource.type="http_load_balancer"' --limit=5 --freshness=15m --format='value(httpRequest.remoteIp)'`, and ask for help before going further.
  - **Fail, address shown is `198.51.100.7`:** a forged header was trusted. Stop. The list holds an address it must not; find which one and remove it.
  - **Fail, A and B show the same address:** every visitor would share one limit. Treat it like the first failure.
- [ ] **Cloud CDN serves uploads from the private bucket.** The avatar check above passes, and the bucket check answers 403 or 401.
- [ ] **Mail reaches a real inbox** and is not marked as spam (SPF and DKIM pass in the message's headers).
- [ ] **The worker pool runs**, with its CPU split or the fallback from step 12, and failed jobs stay at zero for a day.

Tick these off in the roadmap's "Deployment checks not confirmed yet" list too.

## Step 15. Deploying from GitHub

Optional. After CI passes on `main`, GitHub Actions waits for your approval, then runs `deploy.sh`. It authenticates with **Workload Identity Federation**, so no key is stored in GitHub.

```bash
gcloud iam service-accounts create "${APP}-deploy" --display-name="CyberCompass GitHub deploy"
for r in roles/run.admin roles/artifactregistry.writer roles/cloudsql.viewer roles/compute.networkUser; do
  gcloud projects add-iam-policy-binding "$PROJECT_ID" --member="serviceAccount:${DEPLOY_SA}" --role="$r" --format=none
done
for sa in "$RUN_SA" "$WEB_SA"; do   # it may deploy services that run as these two, nothing more
  gcloud iam service-accounts add-iam-policy-binding "$sa" --member="serviceAccount:${DEPLOY_SA}" --role=roles/iam.serviceAccountUser --format=none
done

gcloud iam workload-identity-pools create github --location=global --display-name="GitHub"
gcloud iam workload-identity-pools providers create-oidc github --location=global --workload-identity-pool=github \
  --issuer-uri="https://token.actions.githubusercontent.com" \
  --attribute-mapping="google.subject=assertion.sub,attribute.repository=assertion.repository,attribute.environment=assertion.environment" \
  --attribute-condition="assertion.repository=='${GITHUB_REPO}' && assertion.environment=='production'"
gcloud iam service-accounts add-iam-policy-binding "$DEPLOY_SA" --role=roles/iam.workloadIdentityUser \
  --member="principalSet://iam.googleapis.com/projects/${PROJECT_NUMBER}/locations/global/workloadIdentityPools/github/attribute.repository/${GITHUB_REPO}"
```

In GitHub, under **Settings, Environments**, create `production` with yourself as the required reviewer. Add these environment variables (not secrets; they are ids): `GCP_PROJECT_ID`, `GCP_PROJECT_NUMBER`, `GCP_REGION` (if not `asia-southeast1`), `DOMAIN`, `MAIL_HOST`, `MAIL_USERNAME`, `DB_PRIVATE_IP`, `LB_IP`, and `TRUSTED_PROXIES` if step 14 made you change it (the workflow uses the default list otherwise). Then copy [`templates/github/deploy.yml`](../infrastructure/gcp/templates/github/deploy.yml) to `.github/workflows/deploy-gcp.yml`.

## Releasing

Every deployment carries a version (Semantic Versioning, D109). The repository's `VERSION` file is the only place the number is written; `deploy.sh` stamps it and the commit into both images, so the footer, the admin About panel and `/api/v1/health` all show it, and the release job's preflight refuses an image without a release version.

1. **Bump `VERSION`** on the feature branch: patch (`1.1.1`) for fixes only, minor (`1.2.0`) for backward-compatible features, major (`2.0.0`) for a breaking change to content files, packages or the API.
2. **Update [CHANGELOG.md](../CHANGELOG.md)**: a `## [x.y.z] - <date>` entry written for readers of the project (what changed for them, not a commit list) and its compare link. A Vitest check fails when `VERSION` is not valid SemVer or has no entry.
3. **Merge** the branch into main (no squash) and push main.
4. **Build both production images exactly as a deployment does**, from a clean checkout of the merge commit (`git status` empty): `infrastructure/gcp/scripts/build-images.sh` (Docker only, nothing is pushed; `deploy.sh` runs the same script, and so does CI's "Production images" job). Each image is built from its own folder, so this is the only check that catches a file reaching outside `backend/` or `frontend/`; `npm run build` and the e2e build run in the whole checkout and cannot. Do not tag until it passes.
5. **Tag the merge commit:** `git tag -a vx.y.z -m "CyberCompass x.y.z" <merge commit>` and `git push origin vx.y.z`.
6. **Deploy from that commit** with a clean tree (`git checkout vx.y.z`, then `deploy.sh`). Check that `/api/v1/health` reports `x.y.z` and the commit, and that the admin About panel shows no "different builds" warning.

## Deploying F20 (recursive layers)

F20 ships in **1.1.2** (1.1.0, the flow diagram accessibility fix of 1.1.1, and the web image build fix of 1.1.2). Before step 1, follow [Releasing](#releasing): `VERSION` says `1.1.2`, CHANGELOG has its entry, the tag `v1.1.2` is on the merge commit and you deploy from it (`git checkout v1.1.2`).

F20 adds a migration (`issues` on `lesson_sections` and `post_sections`) and rewrites stored blocks: `content:upgrade-blocks` converts every `zoom` block to `layer-stack` and keeps any section that no longer validates as a marked broken block (D105). The release job runs both, but do it in this order the first time, from the repository root with `source infrastructure/gcp/config.sh`:

1. **Back up the database.** An on-demand Cloud SQL backup (kept until you delete it):

   ```bash
   gcloud sql backups create --instance="$SQL_INSTANCE" --description="before F20"
   gcloud sql backups list --instance="$SQL_INSTANCE" --limit=1      # STATUS: SUCCESSFUL
   ```

   (Or an export to a bucket with `gcloud sql export sql`.) To go back: `gcloud sql backups restore <id> --restore-instance="$SQL_INSTANCE"`.

2. **Dry run against production first.** The release job still has the old image, which has no `content:upgrade-blocks`, and the dry run reads the new `issues` column, so push the new api image, point the job at it, run the migration (additive: the running old version keeps working), then the dry run. Its report goes to the job's log:

   ```bash
   api_image="${REGISTRY}/api:${IMAGE_TAG}"
   gcloud auth configure-docker "${REGION}-docker.pkg.dev" --quiet
   DOMAIN="$DOMAIN" infrastructure/gcp/scripts/build-images.sh "$api_image" "${REGISTRY}/web:${IMAGE_TAG}"
   docker push "$api_image"
   gcloud run jobs update "${APP}-release" --region="$REGION" --image="$api_image"
   gcloud run jobs execute "${APP}-release" --region="$REGION" --args=migrate --wait
   gcloud run jobs execute "${APP}-release" --region="$REGION" --args=content:upgrade-blocks,--dry-run,--report,/dev/stdout --wait
   gcloud logging read 'resource.type="cloud_run_job" AND resource.labels.job_name="'"${APP}"'-release"' --limit 200 --freshness 15m --format='value(textPayload)'
   ```

   Read the report: **expected, the zoom blocks converted and 0 broken** ("Dry run, nothing changed: N converted, 0 broken, 0 cleared.", after one line per section, then the JSON report). If anything shows as broken, stop and send the report before deploying; nothing has changed yet except the additive migration.

3. **Deploy:** `infrastructure/gcp/scripts/deploy.sh` (step 12). Its release job runs `cybercompass:release`: the migrations (already applied, so nothing), `content:upgrade-blocks` for real, the content import and the checks; then the services roll.

4. **Check on the live site:**
   - one converted lesson (for example the lesson `memory-hierarchy` in Computer Architecture 101): the former zoom block shows as a layer stack, with no "this block could not be shown" placeholder;
   - a recursive layer stack such as the RINA picture: bands, lines, the popover, and the open sides reaching the drawing's edge;
   - a package import as admin: upload a package in the browser, apply it, export and download (the content package row of step 14);
   - the version: the footer shows `v1.1.2`, `/api/v1/health` reports `"version":"1.1.2"` with the tagged commit, and the admin overview's About panel shows no "different builds" warning.

## Deploying 1.2.0

1.2.0 ships the reader polish (F23), node popovers (F24), diagram colours (F25), heading levels (F26) and the Git Bash fix of `deploy.sh`. Before step 1, follow [Releasing](#releasing): `VERSION` says `1.2.0`, CHANGELOG has its `## [1.2.0]` entry, `build-images.sh` passed on a clean checkout of the merge commit, and the tag `v1.2.0` is on that commit.

It adds one migration, `00005_heading_levels.sql`: a `heading_level` column (`NOT NULL DEFAULT 1`) on `lesson_sections` and `post_sections`, the two tables every lesson and post reads. It is additive (every existing section becomes level 1, no row is rewritten, and 1.1.2 runs on the new schema, so a rollback needs no database change), but back up first all the same. From the repository root, in Git Bash with `CLOUDSDK_PYTHON` set (see "Two Windows traps in Git Bash"):

1. **Back up the database** (an on-demand backup, kept until you delete it):

   ```bash
   source infrastructure/gcp/config.sh
   gcloud sql backups create --instance="$SQL_INSTANCE" --description="before 1.2.0"
   gcloud sql backups list --instance="$SQL_INSTANCE" --limit=1      # STATUS: SUCCESSFUL
   ```

   To go back: `gcloud sql backups restore <id> --restore-instance="$SQL_INSTANCE"`.

2. **Deploy from the tag**, with a clean tree:

   ```bash
   git checkout v1.2.0 && git status --short     # prints nothing
   source infrastructure/gcp/config.sh && infrastructure/gcp/scripts/deploy.sh
   ```

   The release job runs `cybercompass:release`: preflight, the migration, the content import and the checks; only then do the services and the worker pool roll. `deploy.sh` now keeps the probe path `/up` from Git Bash's path conversion itself, so `MSYS2_ARG_CONV_EXCL` is no longer needed on the command line.

3. **Give the lessons edited in the admin their heading levels.** The release job's `content:import` sets the levels of every lesson it owns, but skips the ones edited in the admin (its log lists them after "Skipped (edited in the admin"). `content:apply-heading-levels` does those: it takes the levels from the content files, matches each heading by section and exact text, changes nothing but the level, and publishes one new revision per lesson in the name of the admin you give ([ARCHITECTURE §6.7](ARCHITECTURE.md), "Heading levels of admin-owned lessons"). The backup of step 1 covers it. Run it after step 2: it needs the new image and the new column.

   **Dry run** (changes nothing), with your admin account's email:

   ```bash
   ADMIN_EMAIL=you@example.com
   gcloud run jobs execute "${APP}-release" --region="$REGION" --args="content:apply-heading-levels,--as,${ADMIN_EMAIL},--dry-run" --wait
   ```

   **Read its log** (the lines of the latest run; wait a few seconds and repeat if the last line is missing):

   ```bash
   run=$(gcloud run jobs executions list --job="${APP}-release" --region="$REGION" --sort-by='~metadata.creationTimestamp' --limit=1 --format='value(metadata.name)')
   gcloud logging read "resource.type=\"cloud_run_job\" AND labels.\"run.googleapis.com/execution_name\"=\"${run}\"" --order=asc --limit=1000 --format='value(textPayload)'
   ```

   Every line starts with the lesson:
   - `processes  level 2  "Reading the counters"`: this heading would get this level.
   - `processes  20 headings, would publish revision 5`: the lesson would be published again with them.
   - `processes  nothing to set`: it already has its levels, for example from the import.
   - `processes  SKIPPED  "...": <why>`: this heading keeps its level: you changed its text, it is not in the content file, it is missing here, or it would end up under another heading. After the real run, set it by hand in the editor if you want it.
   - `processes  LESSON SKIPPED, nothing written ...: <why>`: usually unpublished changes. Publish or discard that draft in the admin, then repeat the dry run.
   - The last line is `Dry run, nothing changed: N headings in M lessons; ...; 9 lessons looked at.` If no lesson was edited in the admin, N is 0 and you can skip the real run. With all nine edited and every heading unchanged, N is 169.

   **Real run**, when you agree with the log; then read its log with the same two commands (the last line starts with `Done:`):

   ```bash
   gcloud run jobs execute "${APP}-release" --region="$REGION" --args="content:apply-heading-levels,--as,${ADMIN_EMAIL}" --wait
   ```

   It is safe to run again: lessons that are done say `nothing to set`, and nothing is written for them. To undo one lesson, restore its previous revision in the admin and publish it; a lesson the log shows as `revision 1` has no earlier one, so set its headings back to level 1 in the editor.

4. **Check on the live site** (signed in as a learner where a lesson needs it; both themes where colour is involved):
   - **Version:** `curl -s "https://api.$DOMAIN/api/v1/health"` reports `"version":"1.2.0"` and the tagged commit; the footer shows `v1.2.0`; the admin overview's About panel shows no "different builds" warning.
   - **Heading colours on an existing lesson** (for example `what-a-computer-really-is` in Computer Architecture 101): every section heading is level 1, in the new heading colour (orchid, bolder than before), clearly apart from the body text in the light and the dark theme; "On this page" lists them as before.
   - **Collapse and expand:** fold one heading with its arrow (its block disappears, the next heading stays), then "Collapse all" and "Expand all"; fold one, reload: it stays folded. **Deep link:** with everything collapsed, open the address of a section further down (a course map link, or a blog post section's "copy link") in a new tab: the section is open and scrolled to. **Thread rails:** a line runs from each heading's arrow to the end of its part and ends in a rounded corner; clicking it folds the part.
   - **Heading levels:** the lesson `processes` (and any other of the nine from step 3) shows headings in three sizes and colours (orchid, orange, lime), and "On this page" is a tree with the same parts.
   - **Node popovers:** in the same lesson as the heading colours, click a node of the tree and an item of the grouping: the details open beside it, Escape closes them; on a phone they rise from the bottom.
   - **Diagram colours:** no published content uses colours yet, so check that every diagram of that lesson looks as it did; then, as admin, add a colour and a legend to a flow block in a draft and look at the preview (do not publish it, or discard the draft afterwards).
   - **Tension gradient:** the trade-off slider in `what-a-computer-really-is`: side A blue, side B orange, the track blending through a neutral middle, in both themes.
   - **Command tooltips:** a lesson with shell commands (for example `hashing-and-passwords` in Applied Cryptography): point at, tap or Tab to an option such as `-n`: its meaning shows straight away, with its source; Escape closes it.

If a check fails, roll back with `ROLLBACK_TAG=<the 1.1.2 image tag> infrastructure/gcp/scripts/deploy.sh` ([Updates and rollback](#updates-and-rollback)); the new column stays and does no harm.

## Deploying 1.3.0

**1.4.0 is ready, so this section is needed only if you decide to release 1.3.0 first** ([Deploying 1.4.0](#deploying-140) goes straight from 1.2.0 and recommends that). `main` is now at 1.4.0 and the tag `v1.3.0` belongs on `240a1ba`: in step 1 use `git checkout v1.3.0` instead of `main`, and leave out the tag command of step 6.

1.3.0 ships text styles (F28), the wider reading column (F29), publishing a whole course (F30) and the new AI authoring guides (F31). It has **one migration**, `00006_lesson_announced_at.sql` (one new column on `lessons`), and no new environment variable. Do the steps in order, in Git Bash, from the repository root, with `CLOUDSDK_PYTHON` set ([Before you start](#before-you-start-install-these)). Publish nothing in the admin from step 3 until step 7 is done, and let no package import or export run.

- [ ] **1. Take the merged commit, clean, with CI green.** Then build both images from it, before you touch production:

  ```bash
  git checkout main && git pull --ff-only && git status --short      # prints nothing
  gh run list --branch main --limit 1                                # completed, success
  infrastructure/gcp/scripts/build-images.sh                         # ends with "Both production images built."
  source infrastructure/gcp/config.sh
  ```

- [ ] **2. Wake the app,** if it is asleep ([Pausing](#pausing-to-save-money)), and note what runs now. `sha` is the tag you would roll back to:

  ```bash
  infrastructure/gcp/scripts/wake.sh
  curl -s "https://api.${DOMAIN}/api/v1/health"      # "version":"1.2.0","sha":"8d9cb6d"
  ```

- [ ] **3. Back up the database:**

  ```bash
  gcloud sql backups create --instance="$SQL_INSTANCE" --description="before 1.3.0"
  gcloud sql backups list --instance="$SQL_INSTANCE" --limit=1      # STATUS: SUCCESSFUL; note its ID
  ```

- [ ] **4. Hidden lessons:** run the query of [List the hidden lessons that count as announced](#list-the-hidden-lessons-that-count-as-announced-f30). No rows: go on. A listed lesson will never be announced to learners. If one of them should be, stop here and decide first.
- [ ] **5. Markup check:** run the commands of [See what the new text styles change](#see-what-the-new-text-styles-change-f28) and read `markup-production.txt`. A text that would look wrong can be fixed in the editor now or after the release.
- [ ] **6. Clean up and tag.** The two files hold production text and must not stay:

  ```bash
  rm -f hidden-lessons.sql markup-production.txt && git status --short      # prints nothing
  git tag -a v1.3.0 -m "CyberCompass 1.3.0" && git push origin v1.3.0
  ```

- [ ] **7. Deploy from the tag** ([what the script does](#step-12-the-first-deployment)):

  ```bash
  git checkout v1.3.0
  source infrastructure/gcp/config.sh && infrastructure/gcp/scripts/deploy.sh      # ends with "Deployed <commit>"
  ```

  If the release job fails, the script stops and 1.2.0 keeps running: read the job's log (the script prints the command) before trying again.

- [ ] **8. Check the live site:**
  - **Version:** `curl -s "https://api.${DOMAIN}/api/v1/health"` says `"version":"1.3.0"` and the tagged commit; the footer says `v1.3.0`; the admin overview's About panel shows no "different builds" warning.
  - **Worker:** `gcloud logging read 'jsonPayload.msg="queue"' --limit=3 --freshness=5m` shows a line every minute with no failed jobs.
  - **Reading:** a long lesson and a blog post on a computer and on a phone: drawings and tables end at the same right edge, the text stops before it, and nothing scrolls sideways. Bold words are clearly bold.
  - **Text styles:** in a lesson draft, mark a word with the B, I and U buttons and open the preview; then discard the draft.
  - **Whole course:** on the Courses page, open "Publish course and lessons" on a live course. The preview lists what is pending; close it without publishing.
  - **AI guide:** "Download AI guide" and "Export course overview" both download, and the overview's section tables have a `level` column.
  - **Notifications,** the next time you really publish a new lesson: an enrolled learner gets one message, and publishing it again sends none.

- [ ] **9. If a check fails, roll back** ([Updates and rollback](#updates-and-rollback)):

  ```bash
  ROLLBACK_TAG=8d9cb6d infrastructure/gcp/scripts/deploy.sh      # the sha of step 2
  ```

  The database stays as it is: 1.2.0 was tested on the schema of 1.3.0. Restore the backup of step 3 only if data was damaged, because everything written since is lost: `gcloud sql backups restore <ID> --restore-instance="$SQL_INSTANCE"`. While 1.2.0 runs again, do not publish new lessons (it does not record that they were announced, so 1.3.0 could announce them a second time later), and expect `*italic*` and `++underline++` to show their markers.

- [ ] **10. Optional: heading levels of lessons edited in the admin.** Needed only if step 3 of [Deploying 1.2.0](#deploying-120) was never run; if you are not sure, the dry run tells you and changes nothing. Do it only when the live checks of step 8 pass.
  1. Run the **dry run** from that step 3, with your admin account's email, and read its log with the commands there.
  2. If the last line says `Dry run, nothing changed: 0 headings in 0 lessons`, there is nothing to do: go to step 11. Look first for `LESSON SKIPPED` lines: a lesson with unpublished changes is not counted.
  3. If it lists lessons to change and you agree with them, do the **real run** from the same step; its log ends with a line that starts with `Done:`. It publishes one new revision of each of those lessons and notifies no learner. The backup of step 3 above covers it, unless you have published since: then make a new one first.

- [ ] **11. Sleep,** when you are done:

  ```bash
  infrastructure/gcp/scripts/sleep.sh
  git checkout main
  ```

## Deploying 1.4.0

1.4.0 ships Computer Networking 101 with three labs (F34), four command line labs and the task map (F33), the overview of one chapter (F32) and reused images (F21). It has two migrations, `00007_media_content_hash.sql` and `00008_sync_outline_folding.sql` (one new column each, additive), 68 new images and **no new environment variable or secret**. Do the steps in order, in Git Bash, from the repository root, with `CLOUDSDK_PYTHON` set ([Before you start](#before-you-start-install-these)). Publish nothing in the admin from step 4 until step 9 is done, and let no package import or export run.

**Two starting points.** Both were tested on copies of a real database (see "What was tested" below):

| Live now | What is different |
|---|---|
| **1.2.0** (`8d9cb6d`), recommended: go straight to 1.4.0 | Do every step. The release job also runs `00006` of 1.3.0. Do not follow "Deploying 1.3.0" as well. |
| **1.3.0** (`240a1ba`) | Skip steps 5 and 6: they belong to 1.3.0 and were done then. |

- [ ] **1. Take the merged commit, clean, with CI green,** and build both images from it before you touch production:

  ```bash
  git checkout main && git pull --ff-only && git status --short      # prints nothing
  cat VERSION                                                        # 1.4.0
  gh run list --branch main --limit 3                                # the latest run: completed, success
  infrastructure/gcp/scripts/build-images.sh                         # ends with "Both production images built."
  source infrastructure/gcp/config.sh
  ```

  CI does not run for a push that changes only documentation, so the latest run can belong to an earlier commit: `git diff --stat <its commit> HEAD` must then list only files in `docs/` and `*.md`.

- [ ] **2. Wake the app,** if it is asleep ([Pausing](#pausing-to-save-money)), and write down what runs now. `sha` is your rollback tag:

  ```bash
  infrastructure/gcp/scripts/wake.sh
  curl -s "https://api.${DOMAIN}/api/v1/health"      # "version":"1.2.0","sha":"8d9cb6d", or "1.3.0","240a1ba"
  gcloud artifacts docker tags list "${REGISTRY}/api" | grep <that sha>      # the image to go back to is still there
  ```

- [ ] **3. Tag the commit:**

  ```bash
  git tag -a v1.4.0 -m "CyberCompass 1.4.0" && git push origin v1.4.0
  ```

- [ ] **4. Back up the database:**

  ```bash
  gcloud sql backups create --instance="$SQL_INSTANCE" --description="before 1.4.0"
  gcloud sql backups list --instance="$SQL_INSTANCE" --limit=1      # STATUS: SUCCESSFUL; note its ID
  ```

- [ ] **5. Hidden lessons (only from 1.2.0):** run the query of [List the hidden lessons that count as announced](#list-the-hidden-lessons-that-count-as-announced-f30). No rows: go on. A listed lesson will never be announced to learners: if one of them should be, stop here and decide first.
- [ ] **6. Markup check (only from 1.2.0):** run the commands of [See what the new text styles change](#see-what-the-new-text-styles-change-f28) and read `markup-production.txt`. A text that would look wrong can be fixed in the editor now or after the release. Then remove the files, which hold production text:

  ```bash
  rm -f hidden-lessons.sql markup-production.txt && git status --short      # prints nothing
  ```

- [ ] **7. Deploy from the tag** ([what the script does](#step-12-the-first-deployment)):

  ```bash
  git checkout v1.4.0
  source infrastructure/gcp/config.sh && infrastructure/gcp/scripts/deploy.sh      # ends with "Deployed <commit>"
  ```

  The release job should need **about 1 to 3 minutes**; its limit is 30 minutes. If it fails, the script stops and the old version keeps running on the new columns, which it ignores: read the job's log (the script prints the command) before you try again. Running the job again is safe.

- [ ] **8. Read the job's log** (the two commands of "Read its log" in [Deploying 1.2.0](#deploying-120), step 3). It should say `Image hashes: N filled, 0 without a file.` (another number at the end means images whose file is missing in the bucket: they still work as before, but note them), `Labs: 12 written.`, and end with `Release 1.4.0 (<commit>) complete.` A lab or lesson after "skipped" was edited in the admin and keeps your version.

- [ ] **9. Check the live site,** signed in as a learner:
  - **Version:** `curl -s "https://api.${DOMAIN}/api/v1/health"` says `"version":"1.4.0"` and the tagged commit; the footer says `v1.4.0`; the admin overview's About panel shows no "different builds" warning.
  - **Worker:** `gcloud logging read 'jsonPayload.msg="queue"' --limit=3 --freshness=5m` shows a line every minute with no failed jobs.
  - **The new course:** Computer Networking 101 is on the Courses page with 35 lessons and its map. Open lesson 1 and lesson 17 on a computer and on a phone: the pictures load, nothing scrolls sideways.
  - **"On this page":** fold a heading in the list and it folds in the text; Settings, Preferences has the switch that turns this off.
  - **A new lab:** Labs lists 12. Start "Your laptop cannot reach the internet": the task map and the system picture appear; run `ip route`; "What do you want to do?" opens; reload the page: the command is still there.
  - **An old lab:** one you had begun before the release still shows your progress.
  - **Admin:** "Overview" beside a chapter on the Courses page downloads. Export a course with an image as a zip and open the import dialog with it: the plan reports no new images. Cancel it there.
  - **From 1.2.0 also:** the checks "Reading", "Text styles" and "Whole course" of step 8 in [Deploying 1.3.0](#deploying-130).

- [ ] **10. If a check fails, roll back** ([Updates and rollback](#updates-and-rollback)):

  ```bash
  ROLLBACK_TAG=<the sha of step 2> infrastructure/gcp/scripts/deploy.sh
  ```

  The database stays as it is. **Then hide the seven new labs**, because the older versions list them but cannot run them: their commands answer "command not found" and no learner can finish one. In Cloud SQL Studio (see [where to run it](#list-the-hidden-lessons-that-count-as-announced-f30)):

  ```sql
  UPDATE labs SET is_archived = 1 WHERE slug IN (
    'a-release-breaks-the-orders-service', 'a-sale-or-a-flood', 'a-web-shop-is-down', 'it-fails-only-sometimes',
    'laptop-cannot-reach-the-internet', 'small-pages-load-large-ones-hang', 'some-desks-see-each-other');
  ```

  Use this statement, not "Archive" in the admin: the admin's button makes the lab yours, and later releases would then skip it. The next deployment of 1.4.0 (or later) shows the labs again by itself, with every attempt.

  While the older version runs:
  - **Attempts started in 1.4.0 are not lost.** Looking at one changes nothing. Running a command in one makes the older version show fewer finished tasks; the first command after you are back on 1.4.0 counts them all again. A finished lab stays finished.
  - The new course works; it needs nothing from 1.4.0.
  - Images uploaded meanwhile have no hash; the next release adds it.
  - On **1.2.0**, publish no new lessons (it does not record that they were announced), and `*italic*` and `++underline++` show their markers.

  Restore the backup of step 4 only if data was damaged, because everything written since is lost: `gcloud sql backups restore <ID> --restore-instance="$SQL_INSTANCE"`.

- [ ] **11. Optional: heading levels of lessons edited in the admin.** Step 10 of [Deploying 1.3.0](#deploying-130), if you never did it. Its backup is the one of step 4 here.
- [ ] **12. Sleep,** when you are done:

  ```bash
  infrastructure/gcp/scripts/sleep.sh
  git checkout main
  ```

**What was tested** (2026-12-25, on `e4d5135`, with the production images of all three versions, in an isolated network with its own database and object store; the release job had production's limits, 1 CPU and 1 GiB):

| Starting point | Release job | Hashes | Content and images |
|---|---|---|---|
| A copy of the real development database on the 1.2.0 schema (10 courses, 276 stored images, lessons edited in the admin) | 56 s | 276 images, 3 s | 43 s |
| The same content on 1.3.0 | 42 s | 276 images, 2 s | 34 s |
| A database made by 1.2.0's own release job, with 80 ms of delay added to the storage's answers and 1 ms to the database's | 78 s | 76 images, 7 s | 67 s, with the 68 new images |
| The job a second time (1.3.0 start, same delays) | 31 s | nothing left to do | 25 s |

With about 0.1 s per image, 276 images on Cloud Storage need about half a minute, so expect 1 to 3 minutes in total. Not measured on Google Cloud: its CPU may be slower, but the limit leaves room for ten times as long.

- **Up:** lab attempts begun on 1.2.0 and 1.3.0 kept their version, tasks and completion. The seven new labs ran; two were played to the end. Every lesson counted as announced, no learner was notified. The hidden-lessons query and the markup check ran on both starting points before any migration (from 1.2.0: no hidden lesson, 65 lines that look different, in the development content).
- **Back:** the API, worker and website of 1.2.0 and of 1.3.0 ran on the 1.4.0 database without a server error; the course, a lesson, the dashboard, the lab list and nine labs opened without an error in the browser. The old lab engine sends no hidden part of a new lab. Played with their own solutions on 1.2.0, the new labs reached 0 or 1 finished tasks. An attempt with 5 of 10 tasks showed 1 of 10 after one command there, and 5 of 10 again after one command back on 1.4.0.
- **Not tested:** Google Cloud itself, and the production database (its content may differ from the development copy).

## See what the new text styles change (F28)

`content:check-markup` lists every string of the lessons and posts in the database, live and draft, that is drawn differently after F28 (`*italic*`, `++underline++`, bold around code; D114). Exercises, assessment questions and lab briefings follow the same rule but are not in the list (the shipped ones have no change); check a lab whose briefing was edited in the admin by eye. It opens a read-only transaction, needs no migration and changes nothing. Run it once, just **before** the release: it needs an image that has the command, so the commands build one from the commit to be released, lend it to the release job and give the job its own image back, also when a step fails. They stop by themselves when the job's image cannot be read. The services are not touched. The database must be awake. From the repository root in Git Bash, on a clean checkout of that commit:

```bash
(
  source infrastructure/gcp/config.sh
  job="${APP}-release"
  check_image="${REGISTRY}/api:markup-check"
  old_image=$(gcloud run jobs describe "$job" --region="$REGION" --format='value(spec.template.spec.template.spec.containers[0].image)')
  if [ -z "$old_image" ]; then echo "Stopped: the job's current image could not be read. Nothing was changed." >&2; exit 1; fi
  echo "The job will get this image back: $old_image"

  gcloud auth configure-docker "${REGION}-docker.pkg.dev" --quiet &&
    docker build --platform linux/amd64 --target production -t "$check_image" backend &&
    docker push "$check_image" || exit 1

  trap 'gcloud run jobs update "$job" --region="$REGION" --image="$old_image"' EXIT   # also after a failure or Ctrl+C
  gcloud run jobs update "$job" --region="$REGION" --image="$check_image" &&
    gcloud run jobs execute "$job" --region="$REGION" --args=content:check-markup --wait || exit 1
)

source infrastructure/gcp/config.sh
run=$(gcloud run jobs executions list --job="${APP}-release" --region="$REGION" --sort-by='~metadata.creationTimestamp' --limit=1 --format='value(metadata.name)')
gcloud logging read "resource.type=\"cloud_run_job\" AND labels.\"run.googleapis.com/execution_name\"=\"${run}\"" --order=asc --limit=20000 --format='value(textPayload)' > markup-production.txt
tail -1 markup-production.txt
```

The last line reads `N line(s) in M document(s) render differently. Nothing was changed.`; if it is missing, wait a few seconds and run the `gcloud logging read` line again. Each entry says where the string is, and how it looked `before:` and looks `now:` (`<b>`, `<i>`, `<u>` and `<code>` stand for the styles). A string that should keep its literal `*` goes into `` `code` `` in the editor. `--args` on `execute` holds for that one run, so the job keeps its own command. Delete `markup-production.txt` afterwards: it holds draft text. The same lines stay in Cloud Logging for its 30 days, readable by whoever can read the project's logs.

## List the hidden lessons that count as announced (F30)

Migration `00006_lesson_announced_at.sql` marks lessons that learners were already told about, so publishing them again notifies nobody (ARCHITECTURE §6.5). It also marks a lesson that is **hidden now** when both the lesson and its course were published before. This query lists those lessons (slug, course, lesson status, course status). It only reads and works on the 1.2.0 schema. Run it once, just **before** the release, with the database awake:

```sql
SELECT lessons.slug, courses.slug AS course, lessons.status AS lesson_status,
       IF(courses.is_published = 1, 'published', 'hidden') AS course_status
FROM lessons
JOIN course_chapters ON course_chapters.id = lessons.course_chapter_id
JOIN courses ON courses.id = course_chapters.course_id
WHERE lessons.published_at IS NOT NULL AND courses.published_at IS NOT NULL
  AND NOT (lessons.status = 'published' AND courses.is_published = 1)
ORDER BY courses.slug, course_chapters.position, lessons.position;
```

No rows means that no hidden lesson is affected. A listed lesson that learners never saw would be published later without a notification; decide about it before the release. Publish nothing while `deploy.sh` runs: a new lesson published before the worker pool is updated may not be announced.

**Where to run it:** the instance's **Cloud SQL Studio** page in the Google Cloud console, database `cybercompass`, user `cybercompass`, with the password from Secret Manager (`gcloud secrets versions access latest --secret="${APP}-db-password"`). Your account needs the role Cloud SQL Studio User. It has not been checked that Studio reaches this instance, which has no public address. If it does not, save the query as `hidden-lessons.sql` and run it through a temporary Cloud Run job in the private network, from the repository root in Git Bash:

```bash
(
  source infrastructure/gcp/config.sh
  job="${APP}-hidden-lessons"
  trap 'gcloud run jobs delete "$job" --region="$REGION" --quiet' EXIT
  gcloud run jobs deploy "$job" --region="$REGION" --image=mysql:8.4 --service-account="$RUN_SA" --max-retries=0 \
    --network="$NETWORK" --subnet="$SUBNET" --vpc-egress=private-ranges-only --set-secrets="MYSQL_PWD=${APP}-db-password:latest" \
    --args="^@^mysql@--host=${DB_PRIVATE_IP}@--user=cybercompass@--table@--execute=$(tr '\n' ' ' < hidden-lessons.sql)@cybercompass" &&
    gcloud run jobs execute "$job" --region="$REGION" --wait && sleep 15 &&
    gcloud logging read "resource.type=\"cloud_run_job\" AND resource.labels.job_name=\"${job}\"" --freshness=1h --order=asc --format='value(textPayload)'
)
```

No table in the output means no rows, provided that the job finished without an error.

## Test uploads locally before deploying

In production, avatars, lesson images and content packages go to Cloud Storage through its S3 API: the API signs presigned URLs, the browser PUTs package parts straight to the bucket (CORS, the CSP's `connect-src`) and loads images from it (`img-src`). The development stack uses a local folder, so none of that runs there. Before deploying a change that touches uploads, transfers, `platform/storage` or the CSP, run the same path against local S3-compatible storage (SeaweedFS, the compose `storage` profile; dev only, never in the production images):

```bash
cp backend/.env.storage.example backend/.env.storage          # the s3 disks, pointed at the local storage
docker compose --profile storage up -d --force-recreate storage storage-setup api worker scheduler
cd frontend
E2E_STORAGE=1 E2E_CHANNEL=msedge npx playwright test storage content-packages lab-packages uploads
```

(PowerShell: `$env:E2E_STORAGE=1` before `npx playwright test ...`.) `storage.spec.ts` checks that an avatar is written to the uploads bucket and read back from it, and that a package file goes from the browser to the transfers bucket in a presigned PUT (the ETag readable under CORS) and is read back by the worker; the other three run the full import, export and avatar flows on it. Without `E2E_STORAGE` the spec is skipped.

Go back to the local folder afterwards (the normal suite expects it):

```bash
rm backend/.env.storage
docker compose --profile storage stop storage
docker compose up -d --force-recreate api worker scheduler
```

What this does not cover: Cloud Storage's own signing quirks (the `Accept-Encoding` header, checked by `s3_client_test.go`), the CDN, and the real bucket's CORS and IAM, which step 14 checks on GCP.

## Updates and rollback

**Every update** is step 12 again: `source infrastructure/gcp/config.sh && infrastructure/gcp/scripts/deploy.sh` on a commit that passed CI.

- `deploy.sh` refuses to run while the demo is asleep (the release job needs the database), so run `wake.sh` first.
- **Do not deploy while a content package import or export is running.** Cloud Run stops the old worker within about 10 seconds. The transfer then fails with "Processing stopped because the server restarted. Nothing was changed. Try again." Nothing is lost: run it again.

**Rolling back** to an image that is already in Artifact Registry. List the tags with `gcloud artifacts docker tags list "${REGISTRY}/api"`, then:

```bash
ROLLBACK_TAG=<older tag> infrastructure/gcp/scripts/deploy.sh
```

This deploys that tag to api, web and the worker pool. It does not build, and it does not run the release job. Migrations are additive only, so older code runs on the newer schema; `/api/v1/health` then shows the older tag.

For an instant rollback of one service, without the script, send its traffic to a previous revision:

```bash
gcloud run revisions list --service="${APP}-api" --region="$REGION"
gcloud run services update-traffic "${APP}-api" --region="$REGION" --to-revisions=<revision>=100
```

The next `deploy.sh` sends traffic to the newest revision again.

## Pausing to save money

Between presentations:

```bash
source infrastructure/gcp/config.sh
infrastructure/gcp/scripts/sleep.sh     # about 2 minutes
infrastructure/gcp/scripts/wake.sh      # about 5 to 10 minutes, mostly the database starting
```

[`sleep.sh`](../infrastructure/gcp/scripts/sleep.sh) does three things:

- points every host at the asleep page;
- sets the worker pool to 0 instances;
- stops the database (its data stays).

The api and web services need nothing: with no traffic they cost nothing. Asleep it costs about **$25 a month**: the forwarding rules (~$18) plus storage. A stopped Cloud SQL instance stays stopped until you start it.

**Long breaks (about $13 a month).** After `sleep.sh`, also delete the two forwarding rules. The address, certificate and everything else stay:

```bash
gcloud compute forwarding-rules delete "${APP}-https" "${APP}-http" --global --quiet
```

Before `wake.sh`, create them again with the two `forwarding-rules create` commands from step 10. Nothing answers on the domain while they are gone.

## Deleting everything so billing stops

**The complete way: shut down the project.** This deletes every resource in it: database, buckets and their files, images, secrets, the load balancer and the address. Billing for it stops at once.

```bash
gcloud projects delete "$PROJECT_ID"
```

Then check:

1. `gcloud projects list` no longer shows it as `ACTIVE`. It stays recoverable for 30 days, during which nothing is billed: `gcloud projects undelete "$PROJECT_ID"` brings it back.
2. In the console, **Billing, Reports**: no new costs appear after a day. Costs already used are still billed (or taken from the trial credit).
3. Optionally close the billing account (**Billing, Account management, Close billing account**) if you will not use GCP again.
4. Delete the budget: `gcloud billing budgets list` / `delete`. It belongs to the billing account, not to the project.
5. Remove the GitHub workflow (`.github/workflows/deploy-gcp.yml`) and the `production` environment's variables, if you added them.
6. Your domain renews yearly at the registrar until you turn off auto-renew there. Remove the provider's mail records with it.

**Removing only the app** but keeping the project: delete in this order, each command once.

1. The forwarding rules, proxies, URL maps and certificate (`gcloud compute forwarding-rules delete`, `target-https-proxies delete`, `target-http-proxies delete`, `url-maps delete`, `ssl-certificates delete`).
2. The backend services and buckets and the endpoint groups (`backend-services delete`, `backend-buckets delete`, `network-endpoint-groups delete`).
3. The address (`gcloud compute addresses delete "${APP}-ip" --global`).
4. The Cloud Run services, worker pool and job (`gcloud run services delete`, `worker-pools delete`, `jobs delete`).
5. The database: `gcloud sql instances patch "$SQL_INSTANCE" --no-deletion-protection`, then `gcloud sql instances delete "$SQL_INSTANCE"`.
6. The buckets with their files: `gcloud storage rm --recursive gs://<bucket>`.
7. The Artifact Registry repository.
8. The secrets, the HMAC key (`gcloud storage hmac list`, deactivate, delete), the service accounts, the workload identity pool.
9. The alert policies, the log-based metrics and the notification channel.
10. The DNS records and zone.
11. The private services peering and its range (`gcloud services vpc-peerings delete`, then `gcloud compute addresses delete google-managed-services-default --global`; both free), and the budget.

The project shutdown above is safer: nothing is forgotten.

## Trusted proxies (`TRUSTED_PROXIES`)

The login, registration and password limits count per client address (SECURITY_REVIEW S9). The API reads `X-Forwarded-For` only when the connection comes from an address in `TRUSTED_PROXIES`. It then takes the **rightmost address that is not itself trusted**. Addresses to its left are whatever the caller sent and are never used.

On GCP, every request reaches Cloud Run through Google's own front end, never straight from the load balancer's subnet. So the list holds:

- `169.254.0.0/16`: where Cloud Run's front end connects from, as the container sees it;
- `35.191.0.0/16` and `130.211.0.0/22`: Google's front-end ranges;
- `LB_IP/32`: the load balancer appends `<client>, <load balancer IP>` to the header.

Trusting these is safe only because the services accept traffic from the load balancer alone (ingress `internal-and-cloud-load-balancing`). That is why the direct-address check in step 14 matters. **The exact layout has not been seen on a real project yet: the blocking check in step 14 confirms it.**

## Environment variables

Every backend variable, its value and whether it is a secret: [`backend/.env.production.gcp.example`](../backend/.env.production.gcp.example). For the web app: [`frontend/.env.production.example`](../frontend/.env.production.example), with `CSP_TRANSFERS_ORIGIN` on the transfers bucket's Cloud Storage host.

- **Plain values** live in [`templates/run/api-env.yaml`](../infrastructure/gcp/templates/run/api-env.yaml) (api, both worker pool containers, release job) and [`web-env.yaml`](../infrastructure/gcp/templates/run/web-env.yaml), filled from `config.sh`. A new backend variable goes into `api-env.yaml` and `backend/.env.production.gcp.example`; a test checks the example.
- **Secrets** (`DB_PASSWORD`, `INTERNAL_API_TOKEN`, `MAIL_PASSWORD`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`) are in Secret Manager (step 7). `deploy.sh` passes them with `--set-secrets`.
- **Cloud Storage** is reached through its S3-compatible API: `AWS_ENDPOINT=https://storage.googleapis.com`, `AWS_DEFAULT_REGION=auto`, virtual-hosted URLs.
  - The client sends checksums only where an operation needs them, and keeps `Accept-Encoding` out of the request signature (D104).
  - Only the endpoint `storage.googleapis.com` gets that signature handling. A regional or Private Service Connect endpoint of Cloud Storage would get `403 SignatureDoesNotMatch` again.
- `cybercompass cybercompass:preflight` runs in every release job and refuses an unsafe configuration ([SECURITY_REVIEW](SECURITY_REVIEW.md) S2).

## Logs

Every container logs JSON to Cloud Logging, kept 30 days by default; the first 50 GiB a month are free. The API logs at `info` and never includes request bodies.

```bash
gcloud logging read "resource.type=\"cloud_run_revision\" AND resource.labels.service_name=\"${APP}-api\"" --limit=50 --freshness=1h
gcloud logging read 'jsonPayload.level="ERROR"' --limit=50 --freshness=1d                 # recent errors, every part
gcloud logging read "resource.type=\"cloud_run_job\" AND resource.labels.job_name=\"${APP}-release\"" --limit=100 --freshness=1h
gcloud beta run services logs tail "${APP}-api" --region="$REGION"                       # live
```

The app's JSON carries `level`, not Cloud Logging's `severity`, so filter on `jsonPayload.level`. The console shows its entries with severity "Default".

## Design notes

ARCHITECTURE §8 has the full table. In short:

- **A storage key exists.** Cloud Storage is reached through its S3-compatible API with an HMAC key (step 7).
- **A mail password exists.** Mail goes through an SMTP provider on port 587.
- **Shutdown is fast.** Cloud Run gives about 10 seconds after SIGTERM, so the worker runs with an 8-second grace. A mail or notification job cut off is retried. A content package step is failed with a clear message and run again by the admin. An import is one transaction, so nothing partial remains.
- **No origin secret header.** The Cloud Run ingress setting lets nothing reach a service except through the load balancer, so there is no `origin-app` host.
- **WAF:** Cloud Armor is not set up.

## Future work

- **Cloud Armor** in front of the load balancer (a policy and a few rules, about $5 to $10 a month), first in preview mode.
- **Infrastructure as code** (Terraform): the same resources, created and destroyed by one command.
- **A highly available Cloud SQL instance** (about twice the database cost) and a dedicated-core tier when the shared core runs short.
- **Map `level` to `severity`** in the JSON logs, so the console colours entries by severity.
- **Keyless Cloud Storage access** with a native client, if the HMAC key ever needs to go (D104 explains why it was not done).
