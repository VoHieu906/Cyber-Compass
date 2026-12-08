# Handoff

Where the project stands and what the next phase needs to know. This page only points to the docs that hold the detail. Start with the reading order in the root [CLAUDE.md](../CLAUDE.md).

## Current state (2026-12-05)

- **The backend is Go only** (one binary, `cybercompass`; modules in `backend/internal`). The history of how it got here is in [HISTORY.md](HISTORY.md). Every feature is delivered, the whole Playwright suite passes (also against `docker-compose.prod.yml`), and the release path is `cybercompass cybercompass:release`. **Next: the first AWS deployment** ([DEPLOYMENT_AWS.md](DEPLOYMENT_AWS.md)), run by the owner (D54).
- **Where the rules are:** the module rows in [CLAUDE.md §3](../CLAUDE.md) say what each module owns and what a later change must do; the business rules are ARCHITECTURE §6 and §7. A rule that is missing is written into the docs first, then its tests.
- **Content** is YAML in `backend/content/` with a schema per file type in `backend/contracts/content/`. `docker compose exec api cybercompass content:import` loads it (also `db:seed`); `content:export <slug>` writes a course back. The golden test `backend/test/golden` keeps the imported rows stable: `go test ./test/golden -update` regenerates it when a change is intended (review the diff).
- **Conventions:** start every endpoint in `internal/<module>/openapi.yaml`, then `go generate ./...` and `npm run api:types`; modules never import each other (`internal/app/archtest`); errors are `*httpx.Problem` with issue codes the frontend words through `useIssueText`; shared JSON contracts are in `backend/contracts/`; Go tests get a database per package (`testkit.NewDB`). Anything that ends sessions goes through `auth.Service.RevokeSessions`. A new email is a template pair plus a `mail.send` job enqueued in the causing transaction.
- **Tests (2026-12-04):** Go tests in 36 packages (`docker compose exec api go test ./...`), 658 Vitest (`npx vitest run --maxWorkers=2` on this machine; a full parallel run times out three timing-sensitive tests under load), and the whole Playwright suite (55 tests, one run, Edge) on the development stack and against `docker-compose.prod.yml`.
- **Courses can be created in the admin and by a package (F9, D90).** The Courses page has New course, Edit course, publish and unpublish, and Import package; a `course` package may carry `course`, `chapters` and `graph`. Admin-written courses are database-owned (`courses.updated_by`). **Known gap:** the YAML importer does not detect prerequisite cycles (the admin and packages do); add it to `content/importer` when a cycle in a content file becomes plausible. The AI guide (`content:format-guide`) documents the course package. `e2e/course-admin.spec.ts` covers the flow (its own admin, the sixth; the e2e purge also deletes `e2e-*` courses). After pulling a migration, run `docker compose exec api cybercompass migrate` and restart the `worker` if its air build looks stale: the worker validates and applies packages.
- **The `zoom` block (F10, D91)** shows the same pattern at smaller scales (the memory hierarchy is the example): 2 to 5 levels, a focus item per level but the last, a prominent "same as above" line, a box that grows from the item (Motion shared layout, none with reduced motion), breadcrumb, text version and print. Rules in `blocks.checkZoom` and the zod mirror; no course-map shape. After a contract change in the dev stack, restart `api` (air can leave the old binary bound to the port).
- **`flow` has a feedback-loop layout (F12 Part A, D94):** `layout: "loop"` with `loop`, optional `effect`, `delay`, `loop_kind`, `loop_label` and node kind `lever`. Rules in `blocks.checkFlowLoop` and the zod mirror; `loop_kind` is shown only when authored; `Registry.Hints` returns `loop_kind_missing` (a package-import warning, never a refusal); a ring wider than its column becomes a list. The admin editor does not show hints yet.
- **The `cluster` block (F12 Part B, D95)** groups items (2 to 6 groups, an item in one or two). Two or three groups are drawn as overlapping circles only when every chip fits inside its circles and the drawing fits the column, otherwise as cards; `ref` identifiers link through one helper (`blocks.RefURL`, `refUrl`, shared fixture `cluster.refs.json`). Rules in `blocks.checkCluster` and the zod mirror.
- **Icons on blocks (F13, D96):** `backend/contracts/icons/registry.json` (117 ids, `kinds` for topology and cluster) is the one vocabulary; Go `blocks.checkIcons` refuses an unknown id with `unknown_icon` and the closest ids and `Hints` warns `icon_not_drawn`; `npm run icons:gen` writes `ids.generated.ts` (validation), `registry.generated.ts` (picker, gallery) and `lucide.generated.ts` (the map `BlockIcon` loads with `import()`). The editor has `IconPicker`/`IconField`, `StepsEditor` and `icon-items.ts` (steps items and comparison columns are a string or an object and keep their icon); the admin Icons page is the gallery for reviewing a registry swap. **To swap an icon:** change `lucide` for its id in the registry, `npm run icons:gen`, `content:format-guide` is unaffected (it lists ids and labels). **Follow-up idea, not built:** inline icons in prose (`:icon[cpu]`), which needs a prose-parser decision and a plain-text export.
- **Clickable things look clickable (F14, D97):** one cursor rule in `globals.css` (`@layer base`) gives the hand to every control and `not-allowed` to disabled ones; existing `cursor-pointer` classes were left alone (a cleanup sweep is optional and not needed). `zoom` marks its three kinds of item (focus: ZoomIn and a ring; detail: a chevron that turns up while open, tinted when open; plain: static) and hints at the marker on a level that has a detail item; the step arrows no longer swallow clicks at the block's edge below `@xl`. **Reported, not changed:** a click on the course-map canvas background closes the open lesson (`course-map.tsx`, a `role=group`), and a click on the lab terminal focuses its input (`terminal.tsx`); both are mouse conveniences with a keyboard path (Escape, the input is focusable). `e2e/block-clicks.spec.ts` checks that nothing covers a control in zoom (375, 768, 1024, 1440 px), cluster, spectrum, tension and flow loop (375, 1440 px) and the cursor of each kind. The `tension` stop dots stay `aria-hidden` `div`s with `cursor-pointer` (the slider is their keyboard control). **Parts E to H (same day):** `ItemHeader` is the one icon, label and marker layout (list of blocks in D97); notes are body font with `tabular-nums`; "Same pattern" is a hairline, a repeat icon and a sentence; `StepFrame` arrows sit at a fixed offset from the top of the stage and `e2e/step-arrows.spec.ts` guards it. **Playwright reuses a dev server already on :3000** (`reuseExistingServer`): results from a run while someone's `npm run dev` is up are dev-mode results, and a `git checkout` swap of `src` can leave the dev server's CSS stale (touch `globals.css` to refresh).
- **Fixed: `e2e/admin-labs.spec.ts` timeout.** The test now has its own 180 s timeout (it takes 78 to 84 s on a quiet machine).
- **Open, flaky under load: Vitest `src/features/lab-admin/components/lab-admin.test.tsx` ("shows who owns each lab and hints at the file for one that is not").** It timed out (about 2 s) in a full run and passes alone (9 of 9).
- **Open, possibly a real bug: `e2e/blog-reader.spec.ts` ("an unknown tag shows no posts and an unknown post is a 404").** In the F11 full run the page error check caught `http://localhost:3000/blog/no-such-post: Encountered a script tag while rendering React component. Scripts inside React components are never executed when rendering on the client.` on the first load; it passed on re-run. It may be a `<script>` (for example JSON-LD) rendered inside a component on the not-found path, not only flakiness; investigate later.
- **Open, possibly flaky: MySQL deadlock in the admin role-change path.** During the F11 Part A `go test -count=1 ./...` run, `internal/app` logged `ERROR request failed method=PATCH path=/api/v1/admin/users/13/role error="Error 1213 (40001): Deadlock found when trying to get lock; try restarting transaction"` (the log line, not a failed assertion; the package passed on re-run). Test name not identified (the output did not name it; look in `internal/app` admin-users tests that change a role while other tests run in parallel). Not investigated; `auth.ChangeRole` locks the active admins (§6.6), which is the likely contention.
- **The `spectrum` block (F11 Part A, D92)** places markers on a linear, log or ordinal scale (memory latency is the example). Rules in `blocks.checkSpectrum` and the zod mirror; label placement is the pure `spectrum-scale.ts`; the compare line says "orders of magnitude" only on log scales; `ns` and `B` get SI prefixes (kB, never KB). Guide examples carry sources through `fixtures/<type>.example-sources.json`.
- **The `tension` block (F11 Part B, D93)** is a balance that tilts as a slider moves through 2 to 7 settings (CPU time slice is the example, from OSTEP only). Rules in `blocks.checkTension` and the zod mirror; only the beam rotates; effects are plain strings; the slider is a real ARIA slider and the panel a polite live region. Rule for every guide example: cite only a source that was opened and read, and copy its numbers exactly.
- **Deployment is not roadmap work (D54).** Nothing has been run against AWS yet; what the first deployment must add is in [Deferred until first deployment](IMPLEMENTATION_ROADMAP.md#deferred-until-first-deployment).

## Read first

| Topic | Doc |
|---|---|
| Session rules, precedence, what is already delivered | [CLAUDE.md](../CLAUDE.md) |
| Architecture and every decision (D1 to D72) | [ARCHITECTURE.md](ARCHITECTURE.md) |
| Assessment scoring and roadmap rules | [ARCHITECTURE §6](ARCHITECTURE.md#6-personalization-engine) |
| API contract | [API_SPECIFICATION.md](API_SPECIFICATION.md) |
| Schema | [DATABASE_SCHEMA.md](DATABASE_SCHEMA.md) |
| Content platform and admin console design (C1 to C21) | [PHASE_3_5_CONTENT_AND_ADMIN.md](PHASE_3_5_CONTENT_AND_ADMIN.md) |
| Sandboxed 3D: threat model and limits | [SANDBOXED_3D.md](SANDBOXED_3D.md) |
| Writing lessons, import and export | [CONTENT_AUTHORING_GUIDE.md](CONTENT_AUTHORING_GUIDE.md) |
| UI system | [DESIGN_SYSTEM.md](DESIGN_SYSTEM.md) |
| Backend commands and module rules | [backend/CLAUDE.md](../backend/CLAUDE.md) |
| Next.js version notes | [frontend/AGENTS.md](../frontend/AGENTS.md) |

## What Phase 7 builds on

- **Services to deploy:** `api`, `web` and `worker` (D37: notifications and the lesson recommendation fan-out are queued). The worker task also runs `cybercompass scheduler` as a second container (D38; it replaced the planned EventBridge rule). The only scheduled task is `notifications:send-reminders`, hourly. Deployment layout: ARCHITECTURE §8 and D37 to D45.
- **Mail:** Mailpit locally; the SES API with the task role in production (D39). Email is opt-in per notification type (D34), so most learners receive none.
- **Rate limits to review:** `api` 120 per minute per user (one dashboard load makes 8 requests and the bell polls once a minute), `search` 60, `lab-actions` 60, `exercise-attempts` 20, `admin` 120, `uploads` 10, `register` 10 per hour, `password` 5.
- **End-to-end suite (D45):** `frontend/e2e`, run with `npm run e2e` against the Docker API and the app on port 3000 (Edge locally; `E2E_CHANNEL=` for bundled Chromium). Global setup makes throwaway accounts with `cybercompass cybercompass:e2e-users` (local and testing only) and teardown purges every `e2e-*@example.test` account, including the learner the journey registers through the form. Every page fails its test on a console error unless the spec lists the expected status. Specs: the learner journey (register, assessment, goal, roadmap, exercise failed then passed from the revealed answers, dashboard, bell), auth edges, labs (refusals, completion, the 409), search, the admin console, and a phone layout pass.
- **CI (D46):** `.github/workflows/ci.yml`, three jobs on every pull request and push to `main`; the backend and E2E jobs use the compose stack (`.github/scripts/`). `npm run typecheck` runs `next typegen` first, so it works on a fresh checkout. Regenerate `package-lock.json` in a Linux container if `npm ci` fails on Linux (Windows drops Linux-only optional packages).
- **CSP (D42):** every page gets a nonce policy from `src/proxy.ts`. A new external origin (a script, image or API host) goes into `lib/security/csp.ts`; an inline `<script>` needs the nonce (`x-nonce` header, as `Providers` passes it to next-themes). `/sandbox` keeps its own policy.
- **Production settings the deployment must supply:** `INTERNAL_API_TOKEN` (same value on api and web), `CSP_MEDIA_ORIGIN` (the uploads CloudFront origin) and everything `cybercompass:preflight` checks.
- **Production build (Part F):** the deployment task runs `cybercompass cybercompass:release`; the production images run locally with `docker-compose.prod.yml` (README); every production variable is in `*/.env.production.example`. The queue metric line is `{"message":"queue","context":{"pending","reserved","failed","oldest_pending_seconds"}}` on the scheduler's output (D48).
- **AWS (Part G):** follow [DEPLOYMENT_AWS.md](DEPLOYMENT_AWS.md) in order; account values live only in `infrastructure/aws/config.sh` (git-ignored). `deploy.sh` is the one deployment procedure, by hand and from GitHub. Activate CD by copying `infrastructure/aws/templates/github/deploy.yml` into `.github/workflows/` only after the OIDC role exists (step 16).
- **Accessibility guard:** `e2e/sweep.spec.ts` covers every route; add a new route to its lists. The rules it enforced are in DESIGN_SYSTEM §10.
- **Performance guards:** `internal/app/budget_test.go` (a new hot endpoint gets a budget there) and `performance.spec.ts` (budgets per route, enforced in CI). A module that uses zod at runtime imports `@/lib/zod-config` (the CSP forbids zod's eval probe); never re-export `z` from another module, which defeats tree-shaking.
- **Security guards to keep green:** `TestOperationsDeclareAccessOnPurpose` (a new public route goes on its list on purpose; a new expensive route gets a limiter there) and `cybercompass:preflight` (a new production setting gets a check).
- **E2E rules:** each spec signs in as its own account (the `api` limit is per user: reloading the dashboard in a loop hits 120 a minute; poll the API instead with `apiGet`); register through the UI at most once per run (the limit is 10 an hour per IP); never read answer keys from the database.

## Browser and test tips

- **Course page cache:** the course page caches its API call for 60 seconds (`serverGetBody`): after a content import, the first request serves the old page and refreshes it.
- **Browser checks of lesson pages** in headless Edge: wait by polling `page.evaluate`, because the app's CSP blocks Playwright's `waitForFunction` and some locator waits. Load at most a handful of lessons a minute as one user (the `api` limit is 120 a minute).
- **E2E sign-in:** specs use `signIn()` (one form login per account and run, then the saved session); only the specs about signing in use `login()`.
- **E2E timing:** the course map settles once its box is measured after hydration, which can move a node from under a stationary pointer: hover checks retry the hover with every assertion inside `expect(...).toPass()`.
- **Screenshot scripts** that remove a React-owned node (a tooltip) break the page; hide it with CSS instead. Full-page captures paint the sticky header mid-image; hide `header` for the capture.
- **Where the map rules live:** line styles only in `EDGE_STYLES` (`features/course-map/components/edge-style.tsx`, drawn with `EdgePath` and `EdgeMarkers`); routing in `lib/graph/ortho.ts` and `lib/graph/shapes/route.ts`; ports from `spreadPorts` in `features/course-map/layout.ts`. All pure: keep any new obstacle in the obstacle list.
- **Sticky side panels** use one utility, `lg:sticky-panel` (DESIGN_SYSTEM §5); never write another `sticky top-…` string for a side column.
- **Blocks size themselves by their container:** every lesson `Section` is a CSS container; use `@xl:`-style container queries, not viewport breakpoints, in any new block.
- **Exercises are not assessment:** exercise keys stay server-side until submission; a passing attempt completes the lesson (D31); sections that teach a question cannot be deleted (D30).
- **Hallmark sloplint:** lint component files together with `src/app/globals.css`: the focus ring is the global `:focus-visible` rule there, so a component linted alone reports "no focus-visible styling".

## Conventions to keep

- **Learner-visible lessons only.** Every learner query, roadmaps included, lists only published lessons of published courses.
- **Archive, never delete** lessons and assessment questions once anything refers to them.
- **Seeded content** upserts by a stable key (slug, section UUID, question `key`) and archives what leaves the file. The assessment bank is loaded by `internal/assessment` (D24) from `backend/content/assessment.yaml`.
- **Roadmaps change only on request** (D26). `POST /learning-path/generate` is the only way to create a version; the path reports `outdated` reasons instead.
- **Business rules stay on the server.** The UI reads the band thresholds from the API's `formula` and status from `roadmap.Status`; it never re-scores or recomputes status.
- **Adding an admin area** (for example, the question bank follow-up) takes three things:
  - a page under `frontend/src/app/(admin)/admin/<area>`
  - an entry in `features/admin/components/admin-nav.tsx`
  - an `adminSession` route with `x-rate-limit: admin` in the spec and an audit entry in the same transaction ([PHASE_3_5 §8](PHASE_3_5_CONTENT_AND_ADMIN.md#8-admin-threat-notes))
- **Configuration and migrations.** New configuration only in `internal/platform/config`. Schema changes are new goose migrations in `backend/migrations` (the baseline is `00001_schema.sql`); name indexes explicitly when the generated name would pass MySQL's 64-character limit.

## Known caveats

- **Fixed question bank:** every attempt asks the same 40 questions. The result reveals answers only for missed questions (D26); a larger, randomly drawn pool is a follow-up content task ([roadmap follow-ups](IMPLEMENTATION_ROADMAP.md#follow-ups-not-scheduled-in-a-phase)). The schema already supports it.
- **Topic links and admin-owned lessons:** `topics.yaml` can add an admin-owned lesson to a topic, but removing it from the file does not unlink it (D19).
- **Assessment content is English:** the title, description and questions are content (O2); the UI around them is bilingual.
- **Vitest timing under load:** long interaction tests can pass the 5-second default during a full run (`register-form.test.tsx` once; the exercise-screen test now has 15 seconds). They pass alone and in later runs.
- **3D in automated screenshots:** full-page captures in headless Edge can stall a 3D scene until the watchdog closes it. Capture at viewport size.
- **Tests coupled to seeded content:** derive expected values from the data rather than hard-coding them.
- **Export formatting:** `content:export` output can reorder payload keys (MySQL JSON); review the diff before committing.
- **3D scripts** can be switched off with `CONTENT_SCRIPTED_3D=false` ([SANDBOXED_3D.md](SANDBOXED_3D.md)).
- **Not built yet:** email verification; a sitemap (F2 adds the blog without one).
- **Compass top ring** has 12 to 14 items once signed in (F2 added Blog), still icons-only with the hub naming each.
- **Admin post list** keeps its search and filter in component state, not in the address (the lesson list uses the address).
- **Lesson time** counts only when a learner reaches the end of a lesson; reading part of one records nothing (Phase 6 known gap).
- **Notifications created in the same second** can list in either order (timestamps are per second).
- **Lab content is English** like lessons (O2); engine messages (shell errors, refusals) are English too, while the UI around them is bilingual.
- **Step arrows** (`StepFrame`, sequence and step-through blocks) are always sticky at mid-screen. Follow-up: for a visual shorter than the viewport, centre them normally and use sticky only when the visual is taller than the viewport (today a short visual in the upper half of the screen can pin its arrows toward its bottom edge). Not yet checked with the Vietnamese UI or the ARP poisoning sequence in the admin preview.
- **Lessons list has no Delete** (the posts list has): a lesson's `can_delete` also depends on progress, topics, exercises and labs, so it is not derivable from the list. Follow-up: add `can_delete` to the lessons list endpoint (`openapi.yaml`, Go, `go generate ./...`, `npm run api:types`), then reuse `PostDeleteAction`'s pattern.
- **Old browser checks** (scratchpad `*-check.mjs`, Phases 3.5 to 6) are replaced by the Playwright suite. Four `e2e-*@example.com` accounts from 2026-11-19 remain in the dev database; they are outside the purge pattern on purpose.

## Local environment

- **Run the app:**
  - Go and MySQL run only in Docker: `docker compose up -d`; the `api` container rebuilds on change (air), and `docker compose exec api cybercompass <command>` runs the current source.
  - Next.js runs on the host: `npm run dev` in `frontend/` (D13).
- **Demo accounts** (`db:seed`, back since F8 Phase 2a; the learner's goal, assessment, lesson and roadmap below return in Phases 5 and 6):
  - `demo@cybercompass.test` and `admin@cybercompass.test`.
  - Their passwords come from `DEMO_USER_PASSWORD` and `DEMO_ADMIN_PASSWORD` in `backend/.env`, which is not committed. The admin account is skipped when its variable is empty.
  - On first seed the demo learner gets a SOC Analyst goal, a submitted assessment (strengths, developing domains and gaps), one finished lesson and a roadmap. Re-seeding leaves a learner who already has a roadmap alone.
  - To recover admin access: `cybercompass cybercompass:make-admin <email>` (`docker compose exec api cybercompass …`).
