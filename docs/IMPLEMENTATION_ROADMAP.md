# Implementation Roadmap

The initial build (v1) is Phases 1 to 7. Work after v1 is the Feature track: each feature has a stable id `F<n>`. Everything below is delivered; the full report of F9 to F16 is in this file as it was at the feature's merge commit (`git show <hash>:docs/IMPLEMENTATION_ROADMAP.md`), and what is still open is in [HANDOFF.md](HANDOFF.md). Deploying is not roadmap work: the owner runs it on their own schedule with [DEPLOYMENT_GCP.md](DEPLOYMENT_GCP.md) and `infrastructure/gcp/` (D54; GCP is the only target, D108).

## The gate

Every phase and every feature ends with the same gate: tests pass (`go test ./...`, Vitest, the whole Playwright suite), `tsc --noEmit`, ESLint and the Go linter are clean, the UI has been checked in a real browser at 1280px and 390px in both themes, the docs are updated, and a report lists what was done and what remains.

### Deploy-ready gate (every feature, D54)

A feature is done only when all of these hold. Its report has a **Deploy notes** subsection listing each item as done or not applicable, plus anything the owner must do by hand when deploying (normally "nothing").

- **Migrations:** safe while the previous release is still serving (expand first, contract in a later release). No destructive change in the same release as the code that stops using a column.
- **Release task:** `cybercompass cybercompass:release` (preflight, then migrate, then content import, then the content health checks) covers the feature with no manual step. New seed content imports idempotently.
- **Configuration:** every new environment variable goes into `backend/.env.production.gcp.example` or `frontend/.env.production.example`, the Cloud Run templates in `infrastructure/gcp/templates/run/`, and `infrastructure/gcp/config.example.sh` when it is a project value. If it is unsafe when wrong, it gets a preflight check. Secrets go to Secret Manager (`deploy.sh` passes them), never into images.
- **Edge:** new external origins go into `lib/security/csp.ts`. New large request bodies (over 8 KB) or payloads that look like code, XSS or shell are noted for the Cloud Armor rules when they are set up (future work). New public routes go onto the public list in `TestOperationsDeclareAccessOnPurpose`. New hosts or path prefixes get load balancer rules if they don't fall under existing ones.
- **Storage and jobs:** uploads use the one disk (`UPLOADS_DISK`) with re-encoding and no visibility option. New queued jobs or scheduled tasks run on the existing worker and scheduler services and show in the queue metric line if they matter.
- **Budgets:** query budgets for new hot endpoints (`internal/app/budget_test.go`), page weight and API budgets for new important pages (`performance.spec.ts`), and `npx next analyze` for new dependencies. Run `npm run lock:linux` after dependency changes.
- **Production build:** both production images build (`backend/Dockerfile`, `frontend/Dockerfile`) and CI is green. A change to uploads, transfers, `platform/storage` or the CSP also passes the local storage run (DEPLOYMENT_GCP "Test uploads locally before deploying"); behaviour on real Cloud Storage and mail is checked on the GCP deployment.
- **Docs:** if the feature changes anything the owner does when deploying, update DEPLOYMENT_GCP.md in the same change.

**Exception while the app is not deployed (D72):** a feature may finish dev-complete when every deployment step it needs is written on the [Deferred until first deployment](#deferred-until-first-deployment) list.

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
| 7 Quality and deployment (2026-11-21) | Playwright suite, CI, security review and CSP, performance budgets, production build, deployment documentation and templates (replaced by GCP, D108) |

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
| F8 Backend in Go (2026-11-29 to 2026-12-04) | The whole API rewritten as one Go binary: Phases 0 to 12, rules written into ARCHITECTURE §6 and §7, release and preflight commands, deployment templates (D82 to D89) |
| F9 Create courses in the admin and from a package (2026-12-05) | Courses are created, edited, published and imported from the admin and by package, with the same validation (D90). Merged `286ab9f`. |
| F10 Zoom block (2026-12-06) | A lesson and post block for knowledge that repeats at smaller scales: schema, Go and zod checks, renderer with shared-layout zoom, editor, AI guide (D91). Merged `5b52dc5`. |
| F11 Spectrum and tension blocks (2026-12-06) | Two lesson and post blocks built like `zoom`: `spectrum` (markers on a scale, Part A, D92) and `tension` (Part B, D93). Merged `9353926`. |
| F12 Flow loop and cluster (2026-12-07) | Two visual tools: a feedback-loop layout for `flow` (Part A, D94, no new block) and a `cluster` block that groups items under headings and shares topology's vocabulary (Part B, D95). Merged `4bcad0b`. |
| F13 Icon registry (2026-12-08) | An optional `icon` (registry id) on 11 block kinds: one vocabulary in `backend/contracts/icons`, `unknown_icon` check, zod mirror, generated frontend map, editor picker and gallery, guide list (D96). Merged `1f313ef`. |
| F14 Clickable things look clickable (2026-12-08) | A site-wide pointer cursor rule, three visibly different kinds of zoom item with a hint, `ItemHeader`, fixed step arrows and a click-target e2e over five blocks (D97). Merged `00377e0`. |
| F15 Shell syntax colouring (2026-12-09) | Shell code coloured by role in code blocks, assessment code and the lab terminal history: a pure TS tokenizer and `--syntax-*` tokens (D98); the colour legend was built and removed before merge. Merged `20eaa78`. |
| F16 Option explanations (2026-12-09) | Hover or tap an option in a shell block for a one-sentence explanation from the tool's own page, plus a collapsed "Options in this command" list: per-tool dictionaries loaded on use, getopt-style reading, English sentences (D99); on assessment code only after submission. Merged `4570b13`. |
| F17 Reader polish (2026-12-12) | Four reader fixes, one Part each. **A:** a recap or fun-fact text that starts with its own label ("In other words:") is shown without it (`stripOwnLabel`; the label counts only before `:`, `,` or `—`, or alone) and the editor hints `label_repeated`. **B:** spectrum marker cards show the full label and note, sized from wrapped text and the measured content height, re-measured on resize and font load (D92). **C:** titles and item labels in the learner reader one weight step bolder (`font-title` 600, `font-title-strong` 700; Be Vietnam Pro loads 600 and 700, +4 files, +36 KB on every page; D100). **D:** table-driven colouring (comment, string, number, keyword) for python, c, cpp, go, js, ts, java, rust, php, sql, yaml, json, toml, ini, css, dockerfile and asm, no new dependency (narrows D98; D101). Merged A `05d3e05`, B `04d2e3d`, C `8a4c3f9`, D `5a75abf`. |
| F18 Lessons list: block counts and bulk actions (2026-12-12) | **B:** list counts describe the working copy with `live` only when different, one `visual` field in the block registry, posts follow (D102). Merged `6e24502`. **A:** checkbox column and a bulk bar on the admin Lessons list (publish, archive, discard unpublished changes, delete): one `POST /admin/content/lessons/bulk`, max 50, each lesson on its own through the single-lesson methods with its own result and audit entry, a 25 s batch deadline (under the timeouts in front of the API), `lock_version` on list rows, selection kept across filters, skip list, chunking above 50, focus kept clear of the sticky bar (D103). Merged `5258305`. |
| F19 GCP deployment (2026-12-13) | The deployment on GCP (`asia-southeast1`, D104, ARCHITECTURE §8; the only target since D108): one `newClient` for S3-compatible storage (checksums only when required, `Accept-Encoding` unsigned for Cloud Storage), SMTP on 587 accepted by the preflight, a shutdown-safe content apply; `infrastructure/gcp/` (deploy, rollback, sleep, wake, alerts), `backend/.env.production.gcp.example`, [DEPLOYMENT_GCP.md](DEPLOYMENT_GCP.md) with its blocking checklist before real sign-ups. Deployed by the owner. Merged `c80695b`; the full report is in git history. |
| F20 Recursive layers (2026-12-18 to 19) | One `layer-stack` block for plain stacks and for recursive layers across machines replaces `zoom` (one Go converter, `content:upgrade-blocks` run by `cybercompass:release`); broken blocks of every type are kept with their issues, shown to learners as a placeholder and flagged in the admin lists and package reports (D105, amends D18); the k1..k6 kind palette; the recursive stage pans and zooms, opens an anchored popover and is laid out by tested pure geometry, with authored connections and open sides that run to the drawing's edge (`open_label`) (D106, D107). Merged `5ccf9c3`; the full report is in git history. Deploying it: DEPLOYMENT_GCP "Deploying F20". |
| F21 Reuse identical images on zip import (planned 2026-12-19, not started; owner decision 2026-12-19) | A bundle image whose bytes are identical (SHA-256) to an existing media row reuses that row's id; only new content gets a new id. Plan below. |

| F22 App version (2026-12-20) | One version in the root `VERSION` file (SemVer; 1.1.0), stamped into the API (`platform/buildinfo`, `-ldflags -X`) and the frontend (`NEXT_PUBLIC_*`) at build time; dev builds are `<VERSION>-dev+<sha>` timed by their commit. `/api/v1/health` adds `sha` and `built_at`; the footer shows `v<version>`; the admin About panel warns on a frontend/API mismatch; `CHANGELOG.md`; tags `v1.0.0` and `v1.1.0`; DEPLOYMENT_GCP "Releasing" (D109). Merged `900e486`; the full report is in git history. |
| F23 Reader polish (2026-12-20) | "On this page" as a bordered panel that fits the screen and scrolls its own list; option tooltips show the meaning directly, are reached by Tab, tap and focus, with no list under the block; comparison columns and tension sides get their own colours, the tension track the one gradient (D110). Merged `45b73b6`; the full report is in git history. Ships in 1.2.0 (CHANGELOG "Unreleased"). |
| F24 Node popovers (2026-12-20, branch `feature/node-popover`, awaiting the owner's review) | A clicked node's details in tree, flow (and its loop), topology and cluster open beside the node in the layer stack's popover instead of a panel under the drawing; text versions print in full (D111). Report below. |

## Feature report: F24 Node popovers (D111)

Branch `feature/node-popover` from `main` (`016c899`); not merged, not deployed.

**Impact check (CLAUDE.md §5).**
- **Duplicate:** the popover the brief asked to extract was already shared: `AnchoredPopover` in `components/shared`, with its placement in `lib/view/popover`. It is reused, not copied. Its only change is three optional props, which the layer stack does not pass: `scope`, `closeWithoutAnchor` and an SVG anchor type. It also no longer prints.
- **Conflict:** none. D106 is extended by D111; D23 (no pan or zoom outside the layer stack) still holds.
- **Shift:** none.

**Blocks with details under the drawing.**
- Converted: `tree` and `flow` (`GraphView`), `flow` with `layout: loop` (the ring and the stacked list), `topology` and `cluster` (groups and items).
- Not that pattern, so left as they are:
  - `spectrum`: its panel compares one or two chosen markers. A popover beside one marker would mislead. It could get its own decision.
  - Plain `layer-stack` and the CIA triad: tab panels.
  - `sequence` and step-through: stepper narration.

**Delivered.**
1. `NodePopover` and `useNodeAnchor` (`blocks/node-popover.tsx`). The popover shows the node's name and the same content the panel showed:
   - topology: address, then detail;
   - cluster group: what its members share, then who they are;
   - cluster item: detail, groups and reference link.
2. Behaviour:
   - It opens beside the node: right, left, top, then bottom, never over the node, fixed to the viewport.
   - Below 640 px it is a bottom sheet.
   - Escape, a click outside or the close button closes it, and focus returns to the node.
   - Tab on the open node moves into it, and Shift+Tab goes back.
   - One popover is open at a time, across blocks.
   - It closes if its node is gone after a change of layout, or when the node scrolls out of its drawing.
3. Accessibility: the selection and its detail are announced in a live region. The loop's walk already names the step, so there only the detail is announced. Nodes that open details carry `aria-haspopup="dialog"`.
4. A one-line hint stays under each drawing. Text versions print in full (`TextVersion print`); cluster keeps its print list.
5. Cluster's chips and group labels are render functions now, no longer components defined inside the render. Before, every selection remounted their buttons and dropped keyboard focus. Only the chosen copy of an item looks selected.
6. `data-block` on each lesson section, a hook for tests.

**Tests.**
- Vitest:
  - `anchored-popover.test.tsx`: dialog, placement right or left, bottom sheet, Escape returns focus, click outside, close button.
  - `node-popover.test.tsx`: title and detail, live region, move and close, Tab handoff, Escape, one popover across blocks, closes when the node is gone.
  - Print copies of flow and tree; the updated cluster and flow tests.
  - Layer-stack tests are unchanged and pass.
- `e2e/node-popover.spec.ts` (own account `nodePopover`, `--learners=22`):
  - For tree, flow, loop, topology and cluster at 320, 768 and 1280 px: popover beside the node, fully on screen, no page scroll, no horizontal overflow, Escape returns focus.
  - The keyboard path.
  - Click outside and click on another node.
- `cluster-block.spec.ts` reads the dialog instead of the panel.

**Found and fixed (independent review).**
- Two popovers could be open at once. Any node anywhere counted as "selecting", so clicking a node in another block left the first popover open. Now that only applies within `scope`, the popover's own block.
- A cluster popover could stay with no node after the venn layout turned into cards. The anchor now falls back to the item's first copy, and the popover closes if its node is gone.
- Screen readers heard only the name: the old panel was a live region with the detail.
- The loop's walk was announced twice.
- Both copies of a cluster item looked selected.

**Gate (2026-12-21, after the review fixes).**
- `tsc` and ESLint are clean.
- Vitest: 1,472 passed in 110 files.
- Go: `go test ./...` ok.
- Playwright, the whole suite on the production build (Edge): 160 passed, 2 skipped.
- Screenshots, light and dark, before and after, are in `docs/private/node-popover/{before,after}/`.

**Left open:** HANDOFF items 20 to 22.

## Feature plan: F21 Reuse identical images on zip import

**Why:** exporting a course as `.ccpkg.zip` and importing it back gives every image a new media id. `zipexport.go` writes each image as `media/<uuid>.webp` with the stored bytes, and `packages/media.go` derives the id from the zip path plus the bytes (`documents.FileMediaUUID`). The lessons then differ only in media ids, so every lesson gets a draft and the images are stored twice (F20 round trip: 19 drafts). **Owner decision (2026-12-19):** reuse an existing image when its content hash (SHA-256) is identical; only new content gets a new id.

**Plan (one Part, about a day):**
1. Migration (additive): `lesson_media.content_sha256 CHAR(64) NULL` with an index (named explicitly), the SHA-256 of the stored file's bytes. Set it on every write: `authoring.UploadMedia` and `mediaPlan.store`.
2. Backfill: a command `content:hash-media`, idempotent, that reads each row's file through the one disk (`app.Disk`, local or S3) and fills the column. `cybercompass:release` runs it after the migration. Rows whose file is missing are left NULL and listed, as `content:check-media` does.
3. Import: in `mediaPlan.resolve`, hash the zip entry's raw bytes before conversion. If a row with that `content_sha256` exists, use its uuid and store nothing; otherwise keep today's `FileMediaUUID`. When several rows match, take the oldest (lowest id), so the choice is deterministic. A different `alt` on a reused row follows today's rule (the package's `alt` wins, `UpdateMediaAlt`).
4. Tests (Go, written first): export a course with uploaded images as a zip and import it back, which must write no draft and no media row; an image with the same bytes under another name reuses the row; changed bytes get a new row; the backfill fills old rows and leaves missing files NULL. The golden content test stays green.
5. Docs: ARCHITECTURE §6.9 (image identity in packages), API_SPECIFICATION (no contract change expected: the report already lists the images stored), HANDOFF.

**Not included:** de-duplicating images that already exist twice (a separate clean-up command if wanted); comparing images by look rather than bytes (a re-encoded copy is a new image).

## Deferred until first deployment

The app has not been deployed. Features finish on the development stack and list here what the first deployment must add (D72, an exception to the D54 gate). Do these before or during the first deployment with [DEPLOYMENT_GCP.md](DEPLOYMENT_GCP.md), and tick them off here.

**F19 GCP** (DEPLOYMENT_GCP step 14). **The first four block any real user's sign-up:**
- [ ] **Blocking: `TRUSTED_PROXIES`.** From two networks and with a forged `X-Forwarded-For`, the API's access log shows each caller's own address, never a Google address, the load balancer's or the forged one.
- [ ] **Blocking: Cloud CDN reads the private uploads bucket** (the `service-<number>@https-lb.iam.gserviceaccount.com` grant; the account name is unverified) and the bucket answers 403 or 401 directly.
- [ ] **Blocking: mail** reaches a real inbox through the SMTP provider, SPF and DKIM passing.
- [ ] **Blocking: the worker pool** deploys with worker 0.75 vCPU and 384 MiB plus scheduler 0.25 vCPU and 128 MiB (or the fallback in step 12), and failed jobs stay at zero for a day.
- [ ] Content packages through the browser on Cloud Storage (presigned multipart PUTs, CORS, `CSP_TRANSFERS_ORIGIN`), apply, export and download; the S3 signing fix (`Accept-Encoding`, checksums only when required) on the real service.
- [ ] The alert policies and the two log-based queue metrics receive data; the release job's duration.
- [ ] `CSP_REPORT_ONLY` set to `"false"` after a clean browse.

**F6 content packages** (the browser upload on real storage is the F19 item above):
- [ ] **413 check:** a body past the API's limit is refused with 413 through the load balancer (the Go API enforces the limit itself; check that nothing in front of it lowers it).

**F7 lab management:**
- [ ] **Release task:** `cybercompass:release` replays every lab's solutions through `content:check-labs --warn-only`; watch its duration on the deployment.

## Follow-ups (not scheduled in a phase)

- **Larger assessment question pool with random selection per attempt** (content task). The Phase 4 bank is fixed at 40 questions, so a retake asks the same questions; D26 limits answer reveals to wrong answers until the pool grows. Scoring and the attempt schema already support it: an attempt would record which questions it drew.
- **Question bank admin area** (D24). Phase 4 keeps the bank in a seed file; an admin area follows the CLAUDE.md §3 admin recipe when needed.

## Decisions made

| # | Decision | Outcome (2026-11-19) |
|---|---|---|
| O1 | Local toolchain | **Docker Desktop.** Go, MySQL and Mailpit run in containers. The host needs only Node and Docker. |
| O2 | Learning content language | **English content.** The UI is bilingual (en/vi). Translatable content columns can be added later without changing the API shape. |
| O3 | Production domain layout | **Closed 2026-11-21 (D41, superseded by D108; the GCP layout is ARCHITECTURE §8):** `api.<domain>`, `app.<domain>` and a media host for uploads from a private bucket. |

## Open decisions
| O4 | **Email verification required before learning?** | Not required in the MVP. No verification email yet. | Auth flow |
