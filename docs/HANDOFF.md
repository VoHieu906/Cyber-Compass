# Handoff

Where the project stands and what the next session needs to know: the current state, every open item, and the conventions that the next feature depends on. The detail is in the docs it points to. Start with the reading order in the root [CLAUDE.md](../CLAUDE.md).

## Current state (2026-12-13)

- **Everything on the roadmap is delivered** (Phases 1 to 7 and F1 to F17, [IMPLEMENTATION_ROADMAP.md](IMPLEMENTATION_ROADMAP.md)). The backend is Go only (one binary, `cybercompass`; modules in `backend/internal`; the PHP version is at the git tag `php-final`). The whole Playwright suite passes, also against `docker-compose.prod.yml`, and the release path is `cybercompass cybercompass:release`. **Next: the first deployment, on AWS ([DEPLOYMENT_AWS.md](DEPLOYMENT_AWS.md)) or GCP ([DEPLOYMENT_GCP.md](DEPLOYMENT_GCP.md))**, run by the owner (D54); its checklist is "Deferred until first deployment" in the roadmap.
- **Where the rules are:** the module rows in [CLAUDE.md §3](../CLAUDE.md) say what each module owns and what a later change must do; the business rules are ARCHITECTURE §6 and §7. A rule that is missing is written into the docs first, then its tests.
- **Content** is YAML in `backend/content/` with a schema per file type in `backend/contracts/content/`. `docker compose exec api cybercompass content:import` loads it (also `db:seed`); `content:export <slug>` writes a course back. The golden test `backend/test/golden` keeps the imported rows stable: `go test ./test/golden -update` regenerates it when a change is intended (review the diff). **After pulling content or schema changes, run `content:import` on a dev database before the e2e suite** (for example `assessment_questions.code_language` stays null until then and `e2e/assessment-options.spec.ts` fails on missing colours).
- **Latest gate (2026-12-12, after F17):** `tsc` and ESLint clean; Vitest 1,266 passed in 96 files; Go tests ok in every package; Playwright 112 passed on the production build. Playwright's accounts are fixed roles (`e2e/support/accounts.ts`; the last is `assessmentOptions`, the twentieth learner, `--learners=20`); a new spec that signs in gets its own.
- **Feature notes the code does not say:** `blocks.checkZoom`, `checkFlowLoop`, `checkCluster`, `checkSpectrum`, `checkTension` and `checkIcons` hold the block rules, each mirrored in zod and in shared fixtures; label placement of `spectrum` is the pure `spectrum-scale.ts`; every guide example cites only a source that was opened and read, with its numbers copied exactly. Icons: `backend/contracts/icons/registry.json` is the one vocabulary; to swap an icon change its `lucide` field, run `npm run icons:gen` (the AI guide is unaffected). Option explanations: see CLAUDE.md §3 (F16) and the open items below.

- **F17 reader polish (2026-12-12), merged:** recap label (`callout-text.ts`, hint `label_repeated`), spectrum cards with full text (`cardSize`, measured content height, `ResizeObserver`), titles one weight step bolder (`font-title`, D100; +4 font files and +36 KB on every page) and colouring of code that is not shell (`code-syntax.ts`, D101). Gotcha: after editing `globals.css` the Next dev server can serve stale CSS until a second edit; run the Playwright suite against the production build (the dev server doubles API calls and trips the rate limiter).
- **F18 Lessons list (2026-12-12), merged (Part B `6e24502`, Part A `5258305`):** a list row counts the working copy and sends `live` only when it differs; `blocks.Type.Visual` is the one list of visual blocks (D102). The Lessons list has bulk select and actions (D103): `POST /admin/content/lessons/bulk` (`authoring.Service.BulkLessons` over `Publish`, `Archive`, `DiscardDraft`, `Delete`; max 50; a 25 s `BulkDeadline`, items not reached are `not_attempted`; per-lesson result and audit), `lock_version` on list rows, `features/content-editor/bulk.ts` (selection, which rows an action fits, chunked run), `components/bulk-ui.tsx` (bar, dialog, result; the bar sets `scroll-padding-bottom` so focus stays clear of it), `e2e/lessons-bulk.spec.ts` as `bulkAdmin` (e2e users are `--admins=8`). Open items: bulk actions on posts; bulk export; a hidden selected row keeps the lock it had when ticked and conflicts per item if it changed elsewhere; one bulk request is one `admin` rate-limit hit (accepted in D103).

- **F19 GCP deployment (2026-12-13), merged into main (`c80695b`, 2026-12-19); the owner has deployed it:** the same architecture on GCP (ARCHITECTURE §8.1, D104). Code: `storage.newClient` (checksums only when required for any `AWS_ENDPOINT`; `Accept-Encoding` left unsigned for `storage.googleapis.com` only), the preflight accepting SMTP on 587 to a real provider, the transfer failure message after a restart. `infrastructure/gcp/` (scripts and templates, `config.sh` git-ignored), `backend/.env.production.gcp.example`, the guide. AWS stays as it was. The AWS queue alarm fix was merged into main separately (PR #1, `31ee5b4`).

## Open items

Everything unfinished, undecided, flaky or known to be missing. Delete an item when it is fixed; add new ones here, not in a feature report.

**Deployment (owner)**

1. The first deployment itself (AWS or GCP), and the unchecked items under "Deferred until first deployment" in the roadmap (AWS: real S3 CORS upload, the 413 check, WAF Count-mode trials, the release task's duration; GCP: the list under F19).
   - **GCP, blocking before any real user signs up:** `TRUSTED_PROXIES` checked on real GCP (DEPLOYMENT_GCP step 14). Also unverified until then: the worker pool's CPU split between two containers, the Cloud CDN service account name for private buckets, the S3 signing fix against the real Cloud Storage, the cost figures (worker pool rate derived, Cloud SQL from a third party).
   - **GCP limits:** only `storage.googleapis.com` gets the unsigned `Accept-Encoding` (a regional or Private Service Connect endpoint would fail with 403); Cloud Run stops the worker within about 10 s, so a content package step running during a deploy fails with "the server restarted" and must be run again; no Cloud Armor yet; the JSON logs carry `level`, not Cloud Logging's `severity`.
   - **AWS queue alarms** (fixed on main, PR #1, `31ee5b4`): the CloudWatch filters now read `$.msg`, `$.pending` and `$.failed`. On an AWS account that already has them, run `create-alarms.sh` again.

**Possible bugs and flaky tests**

2. **Lesson 75, axe finding:** `e2e/sweep.spec.ts` (admin routes) reported `label-content-name-mismatch` on a flow node of `/admin/lessons/75` in the F14 run. The node is in the dev database's draft of that lesson (`lesson_drafts` row 31), not in the content file, and it failed the same with `main`'s files. Not investigated further.
3. **`e2e/blog-reader.spec.ts` ("an unknown tag shows no posts and an unknown post is a 404"):** once the page-error check caught `/blog/no-such-post: Encountered a script tag while rendering React component` on the first load; it passed on re-run. It may be a `<script>` (for example JSON-LD) rendered inside a component on the not-found path, not only flakiness.
4. **MySQL deadlock in the admin role-change path:** once, `internal/app` logged `Error 1213 (40001): Deadlock found` on `PATCH /api/v1/admin/users/{id}/role` during `go test -count=1 ./...` (the package passed on re-run; the test was not identified). `auth.ChangeRole` locks the active admins (ARCHITECTURE §6.6), the likely contention.
5. **Test stability (chore `chore/test-stability`):** Vitest timeouts under load (`zoom-editor`, `lab-admin`, `register-form`) came from too many jsdom workers: at the default (logical cores minus one, 15 here) the slowest tests reached the 5 s limit, so `vitest.config.mts` now caps `maxWorkers` at 8 (the physical cores) and `userEvent` runs without timer delay; the shortcut-settings test had two races that delay had hidden. `e2e/tension-block.spec.ts` (reduced motion) failed 1 in 40 under load because the global reduced-motion rule leaves a 0.01 ms transition: the test now waits two frames. **`e2e/step-arrows.spec.ts` (zoom at 375 px, "the page did not scroll") could not be reproduced in 108 loaded runs; the fix (wait for a stable scroll position in `place()`) rests on reading the failure, not on a reproduction.** If it fails again, do not rerun: keep `frontend/test-results/<spec>/trace.zip` and the screenshot (Playwright keeps them on every failure, `retain-on-failure`), the `seen` lines in the error text (each step's arrow y), and note whether the first `scroll` value was 0; open the trace and look at the layout and scroll events before the first `check`. Acceptance rule: a failure in any of the 5 runs is investigated and fixed, then the count restarts at zero.

**Gaps and follow-ups by feature**

6. **Courses (F9):** the YAML importer does not detect prerequisite cycles (the admin and packages do); add it to `content/importer` when a cycle in a content file becomes plausible.
7. **Zoom (F10):** the Computer Architecture 101 chapter 1 package (lessons `what-a-computer-really-is` and `everything-is-bits`, one `zoom` block each) is imported in the dev database as **drafts**; no content file in the repository and no published lesson uses the block yet. Publish them (or move them into `backend/content/` with `content:export`) when the course is ready. A course-level view of nested structure would be a new decision.
8. **Flow loop (F12):** the admin editor shows no `loop_kind_missing` hint (the JSON editor reports errors only); the hint appears on package import.
9. **Icons (F13):** inline icons in prose (`:icon[cpu]`) are an idea, not built; it needs a prose-parser decision and a plain-text export.
10. **Click handlers (F14), reported and left:** a click on the course-map canvas background closes the open lesson (`course-map.tsx`, a `role=group`), and a click on the lab terminal focuses its input (`terminal.tsx`); both are mouse conveniences with a keyboard path (Escape; the input is focusable).
11. **Shell colouring (F15):** the lab terminal's live input stays a plain `<input>` (colouring it needs an overlay or a contenteditable, and a mismatch would be worse than none); no highlighter for other languages (a Shiki proposal was made, not approved).
12. **Per-block `explain` field:** not built (F15 and F16).
13. **Option popovers in the lab terminal (F16):** the echoed history has no popover or list: a list per line would sit inside the `role=log` live region, the popover would be clipped by the scrolling screen, and the simulated shell accepts fewer flags than the real tool, so an explanation could promise a flag the lab refuses.
14. **Vietnamese option sentences (F16):** add `text.vi` to the dictionary entries; no code change (the UI falls back to English).
15. **Option dictionaries (F16), known gaps:** podman global options are not listed (`podman --url x run` explains nothing for `--url`); `cc` is not an alias of gcc (`apt-get` is one of apt); **ssh options after the destination are skipped, not parsed**: OpenSSH reads them (`ssh host -p 22 ls`), but `ssh` stops at the first argument (`stopAtArg: ["*"]`) so a flag of the remote command (`ssh host ls -la`) is never explained as ssh's; reading them needs ssh's own grammar; compose's own global options (`docker compose -f x.yml up -d` loses `up`, because the tokenizer reads `x.yml` as an argument); `docker --context`; most `openssl req` options; podman's sentences could not be checked by script (docs.podman.io answers 429), they were matched by hand.
16. **Printing the option list (F16):** it relies on `::details-content` (tested in Chromium only; a browser without it prints the list closed) and on `beforeprint` loading the dictionary, so a very fast print preview of a never-touched block may show "Loading".
17. **Step arrows** (`StepFrame`, sequence and step-through blocks) are pinned near the top of the stage (`sticky top-[calc(var(--header-height)+0.5rem)]`, F14 Part H): they follow the viewport only once the stage top is under the header and stay inside the column (D97). Not yet checked with the Vietnamese UI or the ARP poisoning sequence in the admin preview.

**Product follow-ups and known caveats**

18. **Fixed question bank:** every attempt asks the same 40 questions; the result reveals answers only for missed questions (D26). A larger, randomly drawn pool is a content task (the schema already supports it). A question bank admin area (D24) follows the admin recipe below when needed.
19. **Email verification** is not built (O4: not required in the MVP; S5 in SECURITY_REVIEW); no sitemap (F2 added the blog without one).
20. **Topic links and admin-owned lessons:** `topics.yaml` can add an admin-owned lesson to a topic, but removing it from the file does not unlink it (D19).
21. **Assessment and lab content is English** (O2); engine messages (shell errors, refusals) too; the UI around them is bilingual.
22. **Lesson time** counts only when a learner reaches the end of a lesson; reading part of one records nothing.
23. **Notifications created in the same second** can list in either order.
24. **Lessons list has no Delete** (the posts list has): `can_delete` also depends on progress, topics, exercises and labs. Follow-up: add `can_delete` to the lessons list endpoint (`openapi.yaml`, Go, `go generate ./...`, `npm run api:types`), then reuse `PostDeleteAction`'s pattern.
25. **Admin post list** keeps its search and filter in component state, not in the address (the lesson list uses the address).
26. **Compass top ring** has 12 to 14 items once signed in, icons-only with the hub naming each.
27. **`content:export`** can reorder payload keys (MySQL JSON); review the diff before committing.
28. **3D:** full-page captures in headless Edge can stall a scene until the watchdog closes it (capture at viewport size); scripts can be switched off with `CONTENT_SCRIPTED_3D=false` ([SANDBOXED_3D.md](SANDBOXED_3D.md)).
29. **Dev database leftovers:** four `e2e-*@example.com` accounts from 2026-11-19 remain; they are outside the purge pattern on purpose.
30. **Code colouring limits (F17 D, D101):** `html`, `xml`, `markdown`, `http`, `text` stay plain; a JavaScript regex literal containing `//` reads as a comment; no nesting or template interpolation; ARM `@` comments are not coloured. Add a language only as one `LANGS` entry with its test.
31. **Inline `strong` stays at weight 500 (F17 C);** raise it to `font-title` if bold emphasis in prose should match the titles.
32. **Font weights (F17 C):** Be Vietnam Pro 600 and 700 are preloaded on every page; scoping them to the reader would need a second font family (see D100).

## Read first

| Topic | Doc |
|---|---|
| Session rules, precedence, what is already delivered | [CLAUDE.md](../CLAUDE.md) |
| Architecture, business rules, the decision index (D1 to D99) | [ARCHITECTURE.md](ARCHITECTURE.md); moved decisions: [ARCHITECTURE_APPENDIX.md](ARCHITECTURE_APPENDIX.md) |
| API contract | [API_SPECIFICATION.md](API_SPECIFICATION.md) |
| Schema | [DATABASE_SCHEMA.md](DATABASE_SCHEMA.md) |
| Sandboxed 3D: threat model and limits | [SANDBOXED_3D.md](SANDBOXED_3D.md) |
| Security review, admin threat notes, rate limits | [SECURITY_REVIEW.md](SECURITY_REVIEW.md) |
| Performance budgets | [PERFORMANCE.md](PERFORMANCE.md) |
| Writing lessons, import and export | [CONTENT_AUTHORING_GUIDE.md](CONTENT_AUTHORING_GUIDE.md) |
| UI system | [DESIGN_SYSTEM.md](DESIGN_SYSTEM.md) |
| Backend commands and module rules | [backend/CLAUDE.md](../backend/CLAUDE.md) |
| Next.js version notes | [frontend/AGENTS.md](../frontend/AGENTS.md) |
| Deployment | [DEPLOYMENT_AWS.md](DEPLOYMENT_AWS.md), [DEPLOYMENT_GCP.md](DEPLOYMENT_GCP.md) |

## Conventions to keep

- **Rules in code:** start every endpoint in `internal/<module>/openapi.yaml`, then `go generate ./...` and `npm run api:types`; modules never import each other (`internal/app/archtest`); errors are `*httpx.Problem` with issue codes the frontend words through `useIssueText`; shared JSON contracts are in `backend/contracts/`; Go tests get a database per package (`testkit.NewDB`). Anything that ends sessions goes through `auth.Service.RevokeSessions`. A new email is a template pair plus a `mail.send` job enqueued in the causing transaction. New configuration only in `internal/platform/config`; schema changes are new goose migrations in `backend/migrations` (name indexes explicitly when the generated name would pass MySQL's 64-character limit).
- **Learner-visible lessons only:** every learner query, roadmaps included, lists only published lessons of published courses. Archive, never delete, lessons and assessment questions once anything refers to them. Seeded content upserts by a stable key (slug, section UUID, question `key`) and archives what leaves the file.
- **Roadmaps change only on request** (D26): `POST /learning-path/generate` is the only way to create a version; the path reports `outdated` reasons instead. **Business rules stay on the server:** the UI reads band thresholds from the API's `formula` and status from `roadmap.Status`.
- **Adding an admin area:** a page under `frontend/src/app/(admin)/admin/<area>`, an entry in `features/admin/components/admin-nav.tsx`, and an `adminSession` route with `x-rate-limit: admin` in the spec plus an audit entry in the same transaction (threat notes: SECURITY_REVIEW).
- **Guards to keep green:** `TestOperationsDeclareAccessOnPurpose` (a new public route goes on its list on purpose; a new expensive route gets a limiter), `cybercompass:preflight` (a new production setting gets a check and a line in `.env.production.example`), `internal/app/budget_test.go` and `e2e/performance.spec.ts` (a new hot endpoint or route gets a budget), `e2e/sweep.spec.ts` (a new route joins its lists; the accessibility rules are DESIGN_SYSTEM §10). A module that uses zod at runtime imports `@/lib/zod-config` (the CSP forbids zod's eval probe); never re-export `z`.
- **CSP (D42):** every page gets a nonce policy from `src/proxy.ts`; a new external origin goes into `lib/security/csp.ts`; an inline `<script>` needs the nonce.
- **Frontend layout rules:** blocks size themselves by their container (`@xl:` container queries, not viewport breakpoints); side panels use `lg:sticky-panel` (DESIGN_SYSTEM §5); course map line styles only in `EDGE_STYLES` (`features/course-map/components/edge-style.tsx`), routing in `lib/graph/ortho.ts` and `lib/graph/shapes/route.ts`, ports from `spreadPorts` in `features/course-map/layout.ts` (all pure: keep any new obstacle in the obstacle list).
- **Exercises are not assessment:** exercise keys stay server-side until submission; a passing attempt completes the lesson (D31); sections that teach a question cannot be deleted (D30).

## Tests and browser tips

- **E2E (D45):** `frontend/e2e`, run with `npm run e2e` against the Docker API and the app (Edge locally via `E2E_CHANNEL=msedge`, Chromium in CI). Global setup makes throwaway accounts with `cybercompass cybercompass:e2e-users` (local and testing only); teardown purges every `e2e-*@example.test` account. Every page fails its test on a console error unless the spec lists the expected status. Each spec signs in as its own account through `signIn()` (the `api` limit is per user: poll the API with `apiGet` instead of reloading in a loop); register through the UI at most once per run (10 an hour per IP); never read answer keys from the database. After pulling a migration run `docker compose exec api cybercompass migrate` and restart `worker` if its build looks stale; after a contract change restart `api` (air can leave the old binary bound to the port).
- **`npm run e2e` builds into `.next-e2e` and serves on :3100, never reusing a server** (the build also keeps `.next` and `tsconfig.json` untouched, via `tsconfig.e2e.json`). `backend/.env` must list `http://localhost:3100` in `CORS_ALLOWED_ORIGINS` (as `.env.example` does), otherwise every login in the suite fails. `E2E_BASE_URL` points the suite at an existing server instead (a `next dev` gives dev-mode results, not a production run). A `git checkout` swap of `src` can leave a running dev server's CSS stale (touch `globals.css`).
- **CI (D46):** `.github/workflows/ci.yml`; regenerate `package-lock.json` in a Linux container (`npm run lock:linux`) if `npm ci` fails on Linux.
- **Course page cache:** the course page caches its API call for 60 seconds (`serverGetBody`): after a content import the first request serves the old page and refreshes it.
- **Browser checks** in headless Edge: wait by polling `page.evaluate`, because the app's CSP blocks Playwright's `waitForFunction` and some locator waits. Load at most a handful of lessons a minute as one user. The course map settles once its box is measured after hydration, which can move a node from under a stationary pointer: hover checks retry with every assertion inside `expect(...).toPass()`.
- **Screenshot scripts** that remove a React-owned node (a tooltip) break the page; hide it with CSS. Full-page captures paint the sticky header mid-image; hide `header` for the capture.
- **Tests coupled to seeded content:** derive expected values from the data rather than hard-coding them.
- **Hallmark sloplint:** lint component files together with `src/app/globals.css` (the focus ring is its global `:focus-visible` rule).

## Local environment

- **Run the app:** Go and MySQL run only in Docker: `docker compose up -d`; the `api` container rebuilds on change (air), and `docker compose exec api cybercompass <command>` runs the current source. Next.js runs on the host: `npm run dev` in `frontend/` (D13). Go tests: `docker compose exec api go test ./...`.
- **Demo accounts** (`db:seed`): `demo@cybercompass.test` and `admin@cybercompass.test`; their passwords come from `DEMO_USER_PASSWORD` and `DEMO_ADMIN_PASSWORD` in `backend/.env` (not committed; the admin is skipped when its variable is empty). On first seed the demo learner gets a SOC Analyst goal, a submitted assessment, one finished lesson and a roadmap; re-seeding leaves a learner who already has a roadmap alone. To recover admin access: `docker compose exec api cybercompass cybercompass:make-admin <email>`.
