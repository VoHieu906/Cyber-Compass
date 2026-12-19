# infrastructure/gcp

Everything needed to run CyberCompass on Google Cloud, as `gcloud` commands and templates (D104), beside [infrastructure/aws](../aws/README.md), which stays as it is. The step-by-step guide that uses these files is [docs/DEPLOYMENT_GCP.md](../../docs/DEPLOYMENT_GCP.md); start there. ARCHITECTURE §8.1 maps every AWS piece to its GCP one.

| Path | What it is |
|---|---|
| `config.example.sh` | Every value the steps and scripts read. Copy it to `config.sh` (git-ignored) and fill it in as the guide goes. |
| `scripts/render.sh` | Fills a template's `${NAME}` placeholders from `config.sh` into `build/` (git-ignored) and prints the file's path. |
| `scripts/deploy.sh` | One deployment: build, push to Artifact Registry, run the release job, then deploy the `api` and `web` services and the worker pool. `ROLLBACK_TAG=<older tag>` redeploys an image without building or releasing. Used by hand and by GitHub Actions. |
| `scripts/create-alerts.sh` | Two log-based queue metrics and nine alert policies (as D48). |
| `scripts/sleep.sh`, `scripts/wake.sh` | Between demos: the asleep page, the worker pool at zero, the database stopped; and back (as D49). |
| `templates/run/` | The environment of the backend (api, worker pool containers, release job) and of the web service; secrets are passed from Secret Manager by `deploy.sh`. |
| `templates/lb/` | The HTTPS URL map (app, api, media hosts), its asleep variant, the port-80 redirect, and the asleep page. |
| `templates/storage/` | The transfers bucket's CORS rule (PUT and GET from the app, `ETag` exposed) and its 8-day lifecycle. |
| `templates/artifact-registry/` | Keep the last ten versions of each image (api and web); a cleanup policy only reports until it is set with `--no-dry-run`. |
| `templates/github/deploy.yml` | The deployment workflow over Workload Identity Federation, inactive until copied into `.github/workflows/`. |

Nothing here holds a secret: those live in Secret Manager, and ids and names in `config.sh`. Change GCP resources through these files, not only in the console, so the repository keeps describing what runs.
