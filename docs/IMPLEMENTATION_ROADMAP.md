# Implementation Roadmap

The initial build (v1) is Phases 1 to 7. Work after v1 is the Feature track: each feature has a stable id `F<n>`. Everything below is delivered; the full report of F9 to F16 is in this file as it was at the feature's merge commit (`git show <hash>:docs/IMPLEMENTATION_ROADMAP.md`), and what is still open is in [HANDOFF.md](HANDOFF.md). Deploying to AWS is not roadmap work: the owner runs it on their own schedule with [DEPLOYMENT_AWS.md](DEPLOYMENT_AWS.md) and `infrastructure/aws/` (D54).

## The gate

Every phase and every feature ends with the same gate: tests pass (`go test ./...`, Vitest, the whole Playwright suite), `tsc --noEmit`, ESLint and the Go linter are clean, the UI has been checked in a real browser at 1280px and 390px in both themes, the docs are updated, and a report lists what was done and what remains.

### Deploy-ready gate (every feature, D54)

A feature is done only when all of these hold. Its report has a **Deploy notes** subsection listing each item as done or not applicable, plus anything the owner must do by hand when deploying (normally "nothing").

- **Migrations:** safe while the previous release is still serving (expand first, contract in a later release). No destructive change in the same release as the code that stops using a column.
- **Release task:** `cybercompass cybercompass:release` (preflight, then migrate, then content import, then the content health checks) covers the feature with no manual step. New seed content imports idempotently.
- **Configuration:** every new environment variable goes into `backend/.env.production.example` or `frontend/.env.production.example`, all the task definition templates in `infrastructure/aws/templates/`, and `config.example.sh` when it is an account value. If it is unsafe when wrong, it gets a preflight check. Secrets go to Secrets Manager entries in the templates, never into images.
- **Edge:** new external origins go into `lib/security/csp.ts`. New large request bodies (over 8 KB) or payloads that look like code, XSS or shell get a WAF exclusion in the WAF template (D50). New public routes go onto the public list in `TestOperationsDeclareAccessOnPurpose`. New path prefixes get ALB or CloudFront rules if they don't fall under existing ones.
- **Storage and jobs:** uploads use the one disk (`UPLOADS_DISK`) with re-encoding and no visibility option. New queued jobs or scheduled tasks run on the existing worker and scheduler services and show in the queue metric line if they matter.
- **Budgets:** query budgets for new hot endpoints (`internal/app/budget_test.go`), page weight and API budgets for new important pages (`performance.spec.ts`), and `npx next analyze` for new dependencies. Run `npm run lock:linux` after dependency changes.
- **Production parity:** the feature works on `docker-compose.prod.yml` (production images, SeaweedFS S3, Mailpit), not only the dev stack. CI is green.
- **Docs:** if the feature changes anything the owner does when deploying, update DEPLOYMENT_AWS.md in the same change.

**Exception while the app is not deployed (D72):** a feature may finish dev-complete when every AWS step it needs is written on the [Deferred until first deployment](#deferred-until-first-deployment) list.

## Initial build (v1), all delivered

| Phase | What it delivered |
|---|---|
| 1 Foundation (2026-11-19) | Monorepo, Docker dev stack, design system, app shell, typed API client, CI basics |
| 2 Auth and user management (2026-11-20) | Registration, sign-in, profile, preferences, settings, en and vi |
| 3 Learning content and the landing page (2026-11-21) | Domains, courses, lessons, the lesson reader, careers, catalog, search |
| 3.5 Content platform and admin console (2026-11-21) | Typed block documents (19 block types, sandboxed 3D), lesson editor, admin users and audit log |
| 4 Assessment and personalization (2026-11-21) | The 40-question assessment, scoring, learning goal, personal roadmap |
| 5 Interactive learning (2026-11-21) | Roadmap graph and knowledge map, exercises, practical labs |
| 6 Progress and engagement (2026-11-21) | Dashboard, activity and streaks, notifications, reminders, global search |
| 7 Quality and deployment (2026-11-21) | Playwright suite, CI, security review and CSP, performance budgets, production build, AWS documentation and templates |

## Feature track

| Id | What it delivered |
|---|---|
| F1 Compass navigation and keyboard shortcuts (2026-11-22) | The radial compass menu and the shortcut registry (D51 to D53) |
| F2 Blog (2026-11-22) | Posts on the block-document core, reader, admin editor, first post (D55, D56) |
| F3 Course map (2026-11-23 and 24) | Course maps and lesson architectures with validation, layouts and an admin panel (D57 to D66; Part C dropped) |
| F4 Networking Fundamentals, expanded (2026-11-24) | 20 lessons, new topics, map suggestions (D61 to D63) |
| F5 Networking exercises (2026-11-24) | Exercises for all 20 networking lessons (D29 to D31) |
| F6 Content packages (2026-11-24) | Import and export of lessons, posts, labs and courses as JSON or zip, transfers, AI guides (D67 to D72) |
| F7 Lab management and new lab types (2026-11-29) | Lab admin, evidence-review and incident-response engines, lab packages (D73 to D81) |
| F8 Backend in Go (2026-11-29 to 2026-12-04) | The whole API rewritten as one Go binary: Phases 0 to 12, rules written into ARCHITECTURE §6 and §7, release and preflight commands, ECS templates, production-compose parity (D82 to D89) |
| F9 Create courses in the admin and from a package (2026-12-05) | Courses are created, edited, published and imported from the admin and by package, with the same validation (D90). Merged `286ab9f`. |
| F10 Zoom block (2026-12-06) | A lesson and post block for knowledge that repeats at smaller scales: schema, Go and zod checks, renderer with shared-layout zoom, editor, AI guide (D91). Merged `5b52dc5`. |
| F11 Spectrum and tension blocks (2026-12-06) | Two lesson and post blocks built like `zoom`: `spectrum` (markers on a scale, Part A, D92) and `tension` (Part B, D93). Merged `9353926`. |
| F12 Flow loop and cluster (2026-12-07) | Two visual tools: a feedback-loop layout for `flow` (Part A, D94, no new block) and a `cluster` block that groups items under headings and shares topology's vocabulary (Part B, D95). Merged `4bcad0b`. |
| F13 Icon registry (2026-12-08) | An optional `icon` (registry id) on 11 block kinds: one vocabulary in `backend/contracts/icons`, `unknown_icon` check, zod mirror, generated frontend map, editor picker and gallery, guide list (D96). Merged `1f313ef`. |
| F14 Clickable things look clickable (2026-12-08) | A site-wide pointer cursor rule, three visibly different kinds of zoom item with a hint, `ItemHeader`, fixed step arrows and a click-target e2e over five blocks (D97). Merged `00377e0`. |
| F15 Shell syntax colouring (2026-12-09) | Shell code coloured by role in code blocks, assessment code and the lab terminal history: a pure TS tokenizer and `--syntax-*` tokens (D98); the colour legend was built and removed before merge. Merged `20eaa78`. |
| F16 Option explanations (2026-12-09) | Hover or tap an option in a shell block for a one-sentence explanation from the tool's own page, plus a collapsed "Options in this command" list: per-tool dictionaries loaded on use, getopt-style reading, English sentences (D99); on assessment code only after submission. Merged `4570b13`. |
| F17 Reader polish (2026-12-12) | Four reader fixes, one Part each. **A:** a recap or fun-fact text that starts with its own label ("In other words:") is shown without it (`stripOwnLabel`; the label counts only before `:`, `,` or `—`, or alone) and the editor hints `label_repeated`. **B:** spectrum marker cards show the full label and note, sized from wrapped text and the measured content height, re-measured on resize and font load (D92). **C:** titles and item labels in the learner reader one weight step bolder (`font-title` 600, `font-title-strong` 700; Be Vietnam Pro loads 600 and 700, +4 files, +36 KB on every page; D100). **D:** table-driven colouring (comment, string, number, keyword) for python, c, cpp, go, js, ts, java, rust, php, sql, yaml, json, toml, ini, css, dockerfile and asm, no new dependency (narrows D98; D101). Merged A `05d3e05`, B `04d2e3d`, C `8a4c3f9`, D `5a75abf`. |
| F18 Lessons list: block counts and bulk actions (2026-12-12) | **B:** list counts describe the working copy with `live` only when different, one `visual` field in the block registry, posts follow (D102). Merged `6e24502`. **A:** checkbox column and a bulk bar on the admin Lessons list (publish, archive, discard unpublished changes, delete): one `POST /admin/content/lessons/bulk`, max 50, each lesson on its own through the single-lesson methods with its own result and audit entry, a 25 s batch deadline (under the ALB and CloudFront timeouts), `lock_version` on list rows, selection kept across filters, skip list, chunking above 50, focus kept clear of the sticky bar (D103). Merged `5258305`. |
| F19 GCP deployment (2026-12-13, dev-complete; awaiting the owner's review) | Deploy the same architecture on GCP beside AWS (D104). See the feature report below. |
| F20 Recursive layers (2026-12-18, in progress; branch `feature/recursive-layers` from `feature/gcp-deploy`) | One `layer-stack` block for plain and recursive layers replaces `zoom` (converted by one Go converter), a two-tier colour encoding, and broken blocks kept and flagged for every block type (D105, amends D18). See the feature report below. |

## Feature report: F19 GCP deployment

The owner cannot open an AWS account yet, so the §8 architecture gets a second target on GCP (`asia-southeast1`), mapped in ARCHITECTURE §8.1. AWS code, templates and docs stay and keep working. Branch `feature/gcp-deploy`.

**Impact check (§5):** no Duplicate; Conflicts with §8 ("no keys in the configuration": Cloud Storage needs an HMAC key), D39 (an SMTP password exists) and the preflight (it required `ses`); no Shift. The owner chose HMAC keys, a code change for checksums, and one worker pool with two containers (D38 kept). Recorded as D104.

### Part A: code and tests (done)

- `platform/storage`: one `newClient` for the uploads and transfers clients. Any `AWS_ENDPOINT` sends checksums only when an operation requires them. Cloud Storage also keeps `Accept-Encoding` out of the SigV4 signature: Google's front end rewrites that header, which gave 403 `SignatureDoesNotMatch` (aws/aws-sdk-go-v2#1816). Presigned URLs sign `host` only and carry no checksum. AWS requests are unchanged. Tests: `s3_client_test.go` runs the real `S3` and `S3Blobs` methods over a recording HTTP client with the production configuration loader, for Cloud Storage, AWS and SeaweedFS; both new tests fail without the change.
- Preflight: `MAIL_MAILER=smtp` is accepted in production with a provider host, port 587, a username and a password; an https `AWS_ENDPOINT` and `AWS_PUBLIC_ENDPOINT`; messages no longer name only AWS services. Tests: a safe GCP configuration passes, each unsafe SMTP or endpoint value is found by name, the AWS configuration still passes. `TestSMTPNeverSendsThePasswordWithoutTLS`: with no STARTTLS the server never sees AUTH.
- Shutdown (Cloud Run gives about 10 s): `TestAnApplyCutOffByShutdownLeavesNoContent` holds the transfer row so an apply blocks at its last write inside the import transaction, cancels it as the worker's grace does, and finds no lesson, no audit entry, the transfer failed with a reason and the queued job doing nothing afterwards.
- Docs: D104, ARCHITECTURE §8.1, SECURITY_REVIEW S2, CLAUDE.md §3.
- Review (independent, no critical finding). Found and fixed: the cut-off test now waits for a dirty read of the lesson (the apply is inside its transaction) before it cancels, instead of fixed timers; `MAIL_HOST` also refuses a trailing dot and `.local`, `.internal`, `.localhost`, `.lan`, `.home.arpa`; the `docker-compose.prod.yml` comment names the local preflight failures. Open, for the owner: a step cancelled by shutdown tells the admin "took longer than N minutes ... split the package" (`transfers/jobs.go`, any `ctx.Err()`), which is wrong for a restart; `isCloudStorage` matches only `storage.googleapis.com` (a regional or Private Service Connect endpoint is not covered; noted for the guide).
- Checks: `go vet`, `go test ./...` (37 packages), golangci-lint (0 issues), `vitest src/lib/docs`; the binary builds with the Dockerfile's production flags. `docker build --target production` could not finish: the build network timed out reaching the Go module proxy (a network problem, to retry at the end of the feature).

- Owner follow-ups before Part B: a content package step cancelled by a shutdown now says "Processing stopped because the server restarted. Nothing was changed. Try again." (`transfers/jobs.go`; the test asserts it); Cloud SQL tier `db-g1-small`; both production images build (`docker build --target production`, backend 57 MB, frontend 350 MB) now that the network reaches the Go module proxy.

### Part B: `infrastructure/gcp/` (done)

- `infrastructure/gcp/`, mirroring `infrastructure/aws/`: `config.example.sh`; `scripts/render.sh`, `deploy.sh` (build, push to Artifact Registry, the release job with `--execute-now --wait`, then the `api` and `web` services with ingress `internal-and-cloud-load-balancing` and the worker pool; refuses to run while the database is stopped; `ROLLBACK_TAG=<tag>` redeploys an older image without building or releasing), `sleep.sh`, `wake.sh`, `create-alerts.sh` (log-based metrics `queue_pending` and `queue_failed` from the scheduler's `{"msg":"queue",...}` line, nine alert policies); templates for the backend and web environments, the URL maps (app, api, media; asleep; port-80 redirect), the asleep page, the transfers bucket's CORS and lifecycle, the Artifact Registry cleanup policy and the GitHub workflow over Workload Identity Federation (inactive).
- **Worker pool size**, the smallest Cloud Run allows: an instance needs at least 1 vCPU in total, split across its containers, and 512 MiB at 1 vCPU (worker-pool CPU and instance CPU pages). Worker 0.75 vCPU and 384 MiB (`--grace=8s --concurrency=2`), scheduler 0.25 vCPU and 128 MiB. About $37 a month running (1 vCPU and 0.5 GiB all month at the derived Tier 2 rate; the earlier 0.5 vCPU figure is not allowed). **Unverified until the first real deploy:** no page states the per-container split for worker pools specifically; the fallback (worker 1 vCPU and 512 MiB) is in `deploy.sh`. If a large package import runs out of memory, raise the worker's memory (about $2 a month per 512 MiB).
- `backend/.env.production.gcp.example` and a GCP line in `frontend/.env.production.example`; `TestEveryConfigVariableIsInTheProductionExample` now checks both backend examples, each with the variables it does not use. `.gitignore` keeps `*.example` env files and ignores `infrastructure/gcp/config.sh` and `build/`.
- Checks: every script run end to end against stub `gcloud`, `docker` and `git` (deploy, rollback, sleep, wake, alerts); every rendered JSON parses; **the production image's own `cybercompass:preflight` passes on the rendered GCP environment** (placeholder secrets); shellcheck reports only the two deliberate notes the AWS scripts share. Found and fixed during the dry run and the independent review (no critical finding): the alert filters mixed escaped and bare quotes; a rollback tag was overwritten by `config.sh` (now `ROLLBACK_TAG` is read by `config.sh`, so `APP_VERSION` names the image that runs); env values with a placeholder are quoted (a short SHA of digits would be a YAML number, which `--env-vars-file` refuses); `wake.sh` gives up after 10 minutes; the sleep check in `deploy.sh` stops on a failing `gcloud`; the GitHub draft reads `vars.GCP_REGION`; `.gitignore` re-includes only `backend/.env.production*.example`.
- Found, not fixed (AWS, outside F19): `infrastructure/aws/scripts/create-alarms.sh` filters on `$.message = "queue"` and reads `$.context.pending`, but the Go scheduler logs `{"msg":"queue","pending":N,...}` (slog JSON), so the two CloudWatch queue metrics never receive data and the queue alarms never fire. Both the filter patterns (`$.msg`) and the metric values (`$.pending`, `$.failed`) are wrong. Fixed on its own branch from main and merged (PR #1, `31ee5b4`), with the two e2e specs that had kept CI on main red since F18 (`lesson-counts` read a draft only a local database had; `password-reset` followed the emailed `:3000` link while the suite serves `:3100`).

### Part C: DEPLOYMENT_GCP.md, the first-deployment checklist, HANDOFF

- [DEPLOYMENT_GCP.md](DEPLOYMENT_GCP.md), written for an owner new to GCP: what to install (Git Bash, Docker Desktop, the Google Cloud CLI with its beta commands), steps 1 to 15 in order with every command and what to see after each (the step numbers match the references in `config.example.sh` and the scripts), updates and rollback (`ROLLBACK_TAG`, or traffic to an earlier revision), pausing (`sleep.sh` and `wake.sh`, and a long break without the forwarding rules), deleting everything so billing stops (shut down the project, then the budget, the GitHub settings and the domain), the monthly cost and the free-trial verdict, trusted proxies, environment variables, logs and where GCP differs from AWS.
- Step 14 ends in a **blocking checklist before any real user signs up**: `TRUSTED_PROXIES` checked from two networks and with a forged `X-Forwarded-For` (what each failure means and what to change), Cloud CDN on the private uploads bucket, mail delivery with SPF and DKIM, and the worker pool's CPU split. The same items are under "Deferred until first deployment" below.
- Checked against the code: the access log's `ip` and `path` fields, `/up` left out of the log, `cybercompass:make-admin`, the variable names in `config.example.sh` and `render.sh`. Nothing in the guide has run on a real GCP project; the guide says so at the top.

## Feature report: F20 Recursive layers

`zoom` (D91) and `layer-stack` showed one idea two ways. F20 makes `layer-stack` the one block for plain stacks and for recursive layers that span machines (the owner's RINA picture), retires `zoom` through one Go converter, adds a two-tier colour encoding, and keeps content that no longer validates instead of losing or refusing it (D105). Branch `feature/recursive-layers` from `feature/gcp-deploy`: it merges into `main` only after `feature/gcp-deploy` does.

**Impact check (§5), decided by the owner on 2026-12-18:** Conflicts: the brief's `title` and required layer `id` would have invalidated all 14 stored layer stacks (kept `name`, `id` optional); storing invalid blocks contradicts D18 (amended: only `content:upgrade-blocks` and package import may, the editor refuses changed invalid blocks, YAML import stays strict); goose has no Go migrations here (SQL migration plus a release command); D91 superseded. Reuse: the course-map legend pattern, `StepFrame`, `ReportView`. Shift: the broken-block marks extend F18's lists and F6's import report. Overlap outlines use `ink-2`; `attn` stays the broken-block warning only. Publishing with broken blocks is allowed with a warning.

### Part A: contract, converter, storage, release (done, awaiting review)

- **Contract:** `layer-stack.json` is a superset of the stored layer stack (`name` 60 → 80, `description` optional; new `scopes`, `pattern`, `layer_kinds`, `item_kinds`, `overlaps`, and on a layer `id`, `tone`, `kind`, `span`, `uses`, `via`, `repeats`, `open`, `items`). Rules in `blocks.checkLayerStack` and the zod mirror; `layer-stack.cases.json` holds both to the same code at the same path (24 cases); fixtures include the owner's RINA picture (A, B, C `open: start`, D, E `open: end`, F) and a converted zoom. Depth is never stored (the renderer's layout computes it). `zoom` left the registry, both content schemas, the guides and reading time; its schema stays in `contracts/blocks/legacy/`.
- **Converter:** `blocks.Upgrade` (Go only); golden files from the five real zoom blocks of the dev database (`internal/content/blocks/testdata/upgrade`) and four failure inputs, which come back invalid so the caller keeps the original.
- **Broken blocks:** migration `00004_section_issues.sql` (`issues` JSON on `lesson_sections` and `post_sections`; snapshots carry it per section). `blocks.Section.KeepBroken` keeps a failing section exactly as sent, with its issues; the editor sets it only for a section identical to a stored broken one (`authoring.WithStored` over the working copy or revision), so a client cannot mark one. Learners get `broken: true` (never the issues); the admin `ContentSection` has `issues`.
- **`content:upgrade-blocks`** (`--dry-run`, `--report`): live sections, drafts and revisions in one transaction; converts, marks, clears; bumps a changed draft's lock; idempotent. `cybercompass:release` runs it right after `migrate`, so the AWS release task and the GCP release job run it with no script change (DEPLOYMENT_AWS, DEPLOYMENT_GCP and `docker-compose.prod.yml` say so).
- **Dev database run (2026-12-18):** dry run, then the real run: **13 converted, 0 broken, 0 cleared** (live: what-a-computer-really-is #11, everything-is-bits #36, how-cpus-go-fast #20, memory-hierarchy #40, inside-a-file-system #2; drafts: boundaries-hierarchy-and-emergence #8, modularity-interfaces-and-evolution #2, two-pairs-of-glasses #7; revision 1 of the five live lessons). A second run: 0, 0, 0. No `zoom` is left in any table.
- **Frontend in this Part:** the zod mirror and its parity test; the zoom renderer, its editor and their tests removed; `zoom-block.spec.ts` removed and the zoom parts of `block-clicks`, `step-arrows` and `icons-block` taken out (Part B adds the layer-stack equivalents). Until Part B, converted blocks render through the old layer-stack component as a plain stack (name, description, details).
- Tests: `TestLayerStackRules`, `TestUpgradeZoom`, `TestKeepBroken`, `TestBrokenSectionsAreKeptAndCanBeFixed`, `TestUpgradeBlocks` (dry run, live, draft, revision, idempotence, lock bump), the zod rule cases.
- **Review (independent, no critical finding). Found and fixed:** learners still got a broken section's payload (now `{}`, so a broken prose block cannot break the page); a broken section whose payload is not an object could never be saved back (the editor holds it as `{}`; `keptBroken` now compares the same way and keeps the stored payload); a broken `media` block with a missing image blocked the save; issue order restored (heading, block, sources); the rule cases now also fail on any extra issue, on both sides, which showed three fixtures with knock-on issues (made minimal); `span` read with `list`; unused `LayerDepths` and orphan `learn.zoom.*` and zoom editor keys removed. Left: snapshot rewrites decode numbers as float64 (exact below 2^53, which every stored id is); a dry run still locks the rows it reads (said in its help).
- **Found during the e2e run:** the dev `api` container kept serving the code from before F20: every `air` rebuild failed with `bind: address already in use` on :8080 (an older process still holds the port; it was not started in this session, so it was not stopped). The three changed specs ran against that old API: 10 passed, 1 failed with a 500 from a MySQL deadlock between two posts published at the same moment (HANDOFF item 4). After the owner restarted the `api` container (2026-12-18), the same three specs against the F20 API: **13 passed, 0 failed**. A live check through the API: a post with the RINA block saves and publishes (200); a section then marked broken in the database gives the admin its issues and the admin preview and learners `broken: true` with `{}` (learners get no issues); `TestBrokenSectionsAreKeptAndCanBeFixed` now asserts the preview too.
- Checks: `go test ./...`, `go vet`, golangci-lint (0 issues); `tsc`, ESLint, Vitest 1,310 passed in 96 files; generated code current (`scripts/generate.sh`).

### Part B: renderer, palette, broken placeholder (done)

- **Two faces, one block:** a payload as it was before F20 keeps the plain tabbed stack (`isPlainStack`; all 12 legacy lesson blocks and both post blocks look as before). Anything recursive gets the stage, `layer-stack-recursive.tsx`, its own chunk loaded on use.
- **Pure layout** `layer-stack-layout.ts`: depth (1 + the deepest used layer), rows deepest first with lanes in the author's order, scope columns, wires (an item to the items at its scope in each used layer; without scopes the `via` item to the whole band), shared points (owner's rule: only where a layer above uses both; the author's own keep their words), ↻ counts, transitive reach. Tested on the RINA fixture (depths f3 d2 c/e/a/b 1; shared A∩B at the core via D, C∩D at the left edge and D∩E at the right edge via F; wires d1→a2, d1→b1, f1→c1, f1→d2, …) and on the converted memory-hierarchy.
- **Stage and panel** as DESIGN_SYSTEM "Recursive layers": dashed scope frames, `depth n` on each band, open ends fading into the stage edge, wires behind the bands and on top (with a halo) for what is hovered or selected, dashed `ink-2` shared points with buttons, sticky panel (stacks under `@xl`), highlight by transitive `uses` at 15% with a 0.75px heavier border, same-kind siblings outlined, `↻n` markers, legend with one pin, Peel through `StepFrame` (the old zoom level keys reworded for peeling), roving keys, text version.
- **Palette k1..k6** in `tokens.css` with `kind-contrast.test.ts`: 3:1 on every paper and the own tint, 4.5:1 labels, and an OKLab distance ≥ 0.10 for every pair with normal vision and simulated deuteranopia, protanopia and tritanopia. **Brown failed** (0.021 from amber under tritanopia, 0.060 under deuteranopia) and was replaced by olive; lightness is staggered so hue is not the only difference. Closest pair now 0.114 (light, deuteranopia) and 0.136 (dark). Table in DESIGN_SYSTEM.
- **Broken placeholder** `BrokenBlock` and `BlockBoundary` around every section body in `Section` (lessons, posts, the admin preview, the exercise theory panel): a `broken` section, a payload the zod mirror refuses, an unknown diagram key, or a render error shows one sentence (en, vi) under the heading; `learn.diagramUnavailable` is gone.
- **Fixture fix:** the RINA fixture gave C and E no `span` (so they covered all three routers); now `edge-1` and `edge-2` as the owner's picture says.
- Tests: `layer-stack-layout.test.ts` (9), `layer-stack.test.tsx` (11: order and depth labels, hover reach, legend pin and Escape, arrow keys, shared point panel, Peel, text version, converted zoom, plain fallback, broken section, boundary), `kind-contrast.test.ts` (10).
- Checks: `go test ./...`, `go vet`, golangci-lint (0 issues); `tsc`, ESLint, Vitest 1,340 passed in 99 files.

## Deferred until first deployment

The app has not been deployed. Features finish on the development stack and list here what the first deployment must add (D72, an exception to the D54 gate). Do these before or during the first deployment with [DEPLOYMENT_AWS.md](DEPLOYMENT_AWS.md) or [DEPLOYMENT_GCP.md](DEPLOYMENT_GCP.md), and tick them off here.

**F19 GCP** (only if the first deployment is on GCP; DEPLOYMENT_GCP step 14). **The first four block any real user's sign-up:**
- [ ] **Blocking: `TRUSTED_PROXIES`.** From two networks and with a forged `X-Forwarded-For`, the API's access log shows each caller's own address, never a Google address, the load balancer's or the forged one.
- [ ] **Blocking: Cloud CDN reads the private uploads bucket** (the `service-<number>@https-lb.iam.gserviceaccount.com` grant; the account name is unverified) and the bucket answers 403 or 401 directly.
- [ ] **Blocking: mail** reaches a real inbox through the SMTP provider, SPF and DKIM passing.
- [ ] **Blocking: the worker pool** deploys with worker 0.75 vCPU and 384 MiB plus scheduler 0.25 vCPU and 128 MiB (or the fallback in step 12), and failed jobs stay at zero for a day.
- [ ] Content packages through the browser on Cloud Storage (presigned multipart PUTs, CORS, `CSP_TRANSFERS_ORIGIN`), apply, export and download; the S3 signing fix (`Accept-Encoding`, checksums only when required) on the real service.
- [ ] The alert policies and the two log-based queue metrics receive data; the release job's duration.
- [ ] `CSP_REPORT_ONLY` set to `"false"` after a clean browse.

**F6 content packages** (done in the repository by F8 Phase 12; what is left needs a real AWS account):
- [x] **Templates in the repository:** the transfers bucket's CORS (`PUT` and `GET`, `ExposeHeaders: ETag`) and lifecycle (`infrastructure/aws/templates/s3/transfers-*.json`), the task role's statements (`iam/api-task-policy.json`), `TRANSFERS_DISK`, `AWS_TRANSFERS_BUCKET` and the other variables in the api, worker and release templates, the preflight refusing production without them, the web task's `CSP_TRANSFERS_ORIGIN` (the browser's `connect-src`), and DEPLOYMENT_AWS step 8.
- [x] **Production parity on `docker-compose.prod.yml`:** an S3 export end to end (queued, written to SeaweedFS, downloaded through the presigned URL, a valid zip) and `content:package validate|import` from the CLI (stdin, as an admin) for a lesson and a lab package.
- [x] **Browser upload on the production compose:** a multi-part package upload from the browser to SeaweedFS (presigned PUTs, CORS, CSP), apply and export pass in `content-packages.spec.ts` and `lab-packages.spec.ts` (`AWS_PUBLIC_ENDPOINT`, the `s3-cors` service).
- [ ] **On real AWS, after the first deployment:** create the transfers bucket with the CORS and lifecycle templates; repeat that upload from the admin in a browser (real S3 CORS, the `CSP_TRANSFERS_ORIGIN` of the bucket's regional host; leave `AWS_PUBLIC_ENDPOINT` unset); apply it; export a course and download it.
- [ ] **413 check:** a body past the API's limit is refused with 413 through the ALB and CloudFront (the Go API enforces the limit itself; check that nothing in front of it lowers it).
- [ ] **WAF:** nothing expected (package bytes go straight to S3; JSON calls sit under the `/api/v1/admin/content/` exclusion); confirm during the Count-mode trial (D50).

**F7 lab management** (nothing AWS-specific yet; the parts below add to this list as they land):
- [ ] **WAF Count-mode trial:** confirm that lab authoring bodies under `/api/v1/admin/content/labs` (shell commands, firewall rules, HTTP responses, and from Part D phishing-style text) are not blocked; they sit under the `/api/v1/admin/content/` exclusion.
- [ ] **Release task:** `cybercompass:release` now replays every lab's solutions through `content:check-labs --warn-only`; watch its duration on the first deployment.

## Follow-ups (not scheduled in a phase)

- **Larger assessment question pool with random selection per attempt** (content task). The Phase 4 bank is fixed at 40 questions, so a retake asks the same questions; D26 limits answer reveals to wrong answers until the pool grows. Scoring and the attempt schema already support it: an attempt would record which questions it drew.
- **Question bank admin area** (D24). Phase 4 keeps the bank in a seed file; an admin area follows the CLAUDE.md §3 admin recipe when needed.

## Decisions made

| # | Decision | Outcome (2026-11-19) |
|---|---|---|
| O1 | Local toolchain | **Docker Desktop.** Go, MySQL and Mailpit run in containers. The host needs only Node and Docker. |
| O2 | Learning content language | **English content.** The UI is bilingual (en/vi). Translatable content columns can be added later without changing the API shape. |
| O3 | Production domain layout | **Closed 2026-11-21 (D41):** a Route 53 domain; `api.<domain>` on the ALB, `app.<domain>` through CloudFront to the same ALB, uploads through CloudFront from a private bucket. |

## Open decisions
| O4 | **Email verification required before learning?** | Not required in the MVP. No verification email yet. | Auth flow |
