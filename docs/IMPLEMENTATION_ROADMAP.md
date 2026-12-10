# Implementation Roadmap

The initial build (v1) is Phases 1 to 7. Work after v1 is the Feature track: each feature has a stable id `F<n>`. Everything below is delivered; the detailed reports of each phase are in the git history (a short history note is in [HISTORY.md](HISTORY.md)). Deploying to AWS is not roadmap work: the owner runs it on their own schedule with [DEPLOYMENT_AWS.md](DEPLOYMENT_AWS.md) and `infrastructure/aws/` (D54).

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

## Feature track, all delivered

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
| F10 Zoom block (2026-12-06) | A lesson and post block for knowledge that repeats at smaller scales: schema, Go and zod checks, renderer with shared-layout zoom, editor, AI guide (D91) |
| F11 Spectrum and tension blocks (2026-12-06) | Two lesson and post blocks built like `zoom`: `spectrum` (markers on a scale, Part A, D92) and `tension` (Part B, D93) |
| F12 Flow loop and cluster (2026-12-07) | Two visual tools: a feedback-loop layout for `flow` (Part A, D94, no new block) and a `cluster` block that groups items under headings and shares topology's vocabulary (Part B, D95) |
| F13 Icon registry (2026-12-08) | An optional `icon` (registry id) on 11 block kinds: one vocabulary in `backend/contracts/icons`, `unknown_icon` check, zod mirror, generated frontend map, editor picker, guide list (D96). Part A: contract, Go check, schemas, zod, fixtures, guide. Part B: renderers. Part C: editor picker, en and vi. Part D: gate and docs. Report below |
| F14 Clickable things look clickable (2026-12-08) | A site-wide pointer cursor rule, three visibly different kinds of zoom item with a hint, the step-arrow click fix, and a click-target e2e over five blocks (D97). Part A: cursor rule. Part B: zoom affordance. Part C: hit tests and the arrow fix. Part D: tests, docs, evidence. Parts E to H: one item header, notes, "same pattern", fixed step arrows. Report below |
| F15 Shell syntax colouring (2026-12-09) | CLI commands coloured by role (command, subcommand, option, argument, path, string, variable, operator, comment, prompt, output, keyword) in code blocks, assessment code and the lab terminal history: a pure TS tokenizer, `--syntax-*` colour tokens (D98; the colour legend was built and then removed before merge). Part A: tokenizer. Part B: rendering, colours, terminal. Part C (assessment `code_language`). Part D: docs and the AI guide. Shiki for other languages is only a proposal. Report below |
| F16 Option explanations (2026-12-09) | Hover or tap a short option (`-a`, `-i`) in a shell block for a one-sentence explanation from the tool's own page, plus a collapsed "Options in this command" list. A per-tool dictionary in `frontend/src/lib/shell-syntax/options/tools/`, loaded per tool, English sentences stored as `{ en }`. Impact check: no Duplicate, Conflict or Shift (D98 listed it as planned). Delivered (Parts A to D; see the F16 report), recorded as D99. Batches: 1 = tools in our labs and lessons plus lscpu; 2 = Computer Architecture 101 tools; 3 = the rest. Not in F16: a per-block `explain` field, Vietnamese sentences. |

## Deferred until first deployment

The app has not been deployed. Features finish on the development stack and list here what the first deployment must add (D72, an exception to the D54 gate). Do these before or during the first deployment with [DEPLOYMENT_AWS.md](DEPLOYMENT_AWS.md), and tick them off there.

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

## Feature report: F9 Create courses in the admin and from a package (2026-12-05)

Delivered in four Parts on `feat/admin-course-create`: **A** the course API and ownership (`ad219ee`), **B** the `course` package with `course`, `chapters` and `graph` (`8caff0f`, `e76517f`), **C** the admin screens (`2dc0edd`), **D** the guides and docs. Decision D90. Impact check (§5): no Duplicate and no Conflict; Shift: course creation was a YAML-only job (D87) and is now also an admin and package job, with the YAML importer unchanged except that it skips admin-owned courses.

- Backend: `internal/content/authoring/courses*.go` (`PlanCourse`, create, update, publish), `internal/content/packages/course.go`, `replace_map` through `content_transfers.subject` (no new column), `--replace-map` and `export --course` on the CLI. Migration `00002_course_ownership.sql` is the only schema change.
- Frontend: `CourseFormDialog`, New course, Import package, edit and publish with confirm on the Courses page; the course block and the replace-the-map choice in the import preview; en and vi.
- Tests: course admin and package tests (`internal/app/course_admin_test.go`, `course_package_test.go`: a new course with three chapters and lessons whose architectures link to each other, checked and applied in one package; unpublish keeps enrolments, favourites, progress and the roadmap and republishing brings them back; rollback; skeleton and empty-course round trip), importer tests, Vitest for the form, page and preview.
- Found and fixed: a stand-in chapter from another course was used to validate lessons of a new course (now `WithNewChapter`); the architecture-link check read links already dropped by validation (now captured first); a nil prerequisites slice serialised to `null`.
- Left for later: prerequisite-cycle detection in the YAML importer (the admin and packages have it).

## Feature report: F10 The zoom block (2026-12-06)

Delivered in one Part on `feat/zoom-block`. Decision D91. Impact check (§5): no Duplicate (`tree` and `layer-stack` cannot say "the same pattern again"); no Conflict (D23, D27 and D59 forbid a scaled canvas, and this block never scales text); no Shift. Owner choices: layout A (the zoomed box takes the full width, siblings become chips), the box visibly grows from the item's own box (Motion shared layout, none with reduced motion), no course-map suggestion, and a test that the content schemas list every block type.

- Backend: `contracts/blocks/schemas/zoom.json`, `zoom.valid.json` and `zoom.invalid.json` (13 cases, also run by Vitest), `blocks.checkZoom`, `metas`, `documents` (interactive), the block enums of `course.schema.json` and `post.schema.json`, the generated `AI_AUTHORING_GUIDE.md` (source rows in `CONTENT_AUTHORING_GUIDE.md`, the memory hierarchy as the example).
- Frontend: `zoomSchema` (same rules), `blocks/zoom.tsx` (on demand), `StepFrame` `unit="level"`, a shared `text-version.tsx`, `ZoomEditor` with live preview, en and vi.
- Tests: Go (`zoom_test.go` for each issue code, `contentschemas_test.go`, a zoom block suggests no shape, the guide-is-current tests), Vitest (renderer: zoom in and out, breadcrumb, chips, arrows, keyboard, detail, text version, print, reduced motion; editor; the contract fixtures), Playwright `zoom-block.spec.ts` at 1280 and 360 px against a published e2e post (keyboard zoom, first-frame growth, no sideways scroll, print).
- Found and fixed: the frame-budget tests in `course-map`, `lib/graph` and `shapes` failed under load (they asserted on a mean); they now assert on the fastest run (`test/fastest.ts`, merged separately); Next's hot reload left the old API binary running (`address already in use`), so a restart is needed after contract changes in the dev stack; on-demand blocks swap their placeholder once after load, so the spec retries until the node is stable.
- Left for later: no lesson uses the block yet (a content task; the memory hierarchy is the example in the guide); a course-level view of nested structure would be a new decision.

## Feature report: F12 Flow loop and cluster (2026-12-07)

Branch `feat/flow-loop-cluster`, two Parts, committed per Part, merged only on the owner's approval of the final result. **Part A is approved (committed `9df2ff9`, `48add2e`); Part B (`cluster`, D95) is done and awaits review.**

### Part A: the loop layout of `flow` (D94)

Impact check (§5): no Duplicate (`flow` already allows a back edge but draws it as a long line, and `coursemap` shapes are a different feature); no Conflict (static SVG, text at full size, D23/D27/D59 hold; `Suggest` already maps a cyclic flow to `cycle`); no Shift. Owner choices: NIST wording only from Rev. 3 with a superseded note, `loop_kind` shown only when authored plus a non-blocking hint, shortcut edges refused with guidance.

- Backend: `schemas/flow.json` (layout, loop, loop_kind, loop_label, edge effect and delay, node kind lever), `blocks/flow_loop.go` (`checkFlowLoop`, `derivedLoopKind`, `hintFlow`), `Type.Hint` and `Registry.Hints`, the hint reported as a package-import warning, reading-time skip keys, fixtures (valid and invalid, `example-2`, `example-3`), `ExtraExample.Heading` and `Note`, guide text (table row, "Feedback loop" bullet including what to do with a refused shortcut), regenerated `AI_AUTHORING_GUIDE.md`.
- Frontend: zod mirror with the same codes (`derivedLoopKind` shared with the renderer), `lib/graph/loop.ts`, `blocks/flow-loop.tsx` (ring, vertical list fallback, legend, walk, text version), en and vi.
- Tests: Go (every code, the hint, both examples valid with sources and the superseded note), Vitest (layout: order, no overlaps, growth, outside nodes, label bounds; renderer; shared fixtures), Playwright `flow-loop-block.spec.ts` at 1280 and 360 px in both themes.
- Sources: RFC 5681 section 3.1 (read in full for what is quoted) and NIST SP 800-61 Rev. 3 Table 1 and section 2.1 (read from the PDF text).
- Follow-up after review: the ring maximum went back to 10 (it had moved to 12 without a reason) and the guide says the ring is drawn only for about six or fewer short-labelled nodes.
- Not done in Part A: the admin editor shows no `loop_kind_missing` hint (the JSON editor reports errors only); the hint appears on package import.

### Part B: `cluster` (D95)

Impact check (§5): no Duplicate (`tree` is parent and child, `comparison` a table, topology's zones spatial; none holds an item in two groups); no Conflict (HTML chips over SVG circles, text never scaled, D23/D27/D59 hold); no Shift. Owner choices: CVE links to cve.org; T1557's tactics verified on attack.mitre.org first (Credential Access TA0006 and Collection TA0009); no course-map shape.

- Backend: `schemas/cluster.json`, fixtures (`valid`, `invalid`, `example-sources`, `refs`), `blocks/cluster.go` (`checkCluster`, `RefURL`), `metas`, the two content-schema enums, reading time, guide row and section, regenerated guide, a test that no map shape is suggested.
- Frontend: `clusterSchema`, `cluster-refs.ts`, `zone-tones.ts` (shared with topology), `lib/graph/venn.ts`, `blocks/cluster.tsx` (on demand), `ClusterEditor` with live preview, en and vi.
- Tests: Go (every issue code, ref URLs), Vitest (layout, ref pairs shared with Go, renderer, editor, contract fixtures), Playwright `cluster-block.spec.ts` at 1280 and 360 px in both themes (circles then cards, group selection and dimming, reference link, no sideways scroll, print).
- Sources: the example's techniques, tactics and tactic wording were read on attack.mitre.org (ATT&CK content v20.1), not recalled.
- Honest limits: the circles need the chips to fit wholly inside them, so at reading width a drawing shows about 3 short-labelled items per region (fewer with three groups); everything else falls back to cards, and the guide says so. `region_full` (6 per region) is the hard limit; `region_cards` (more than 3 in a region) is a non-blocking import warning that circles will not be drawn.

## Feature report: F14 Clickable things look clickable (2026-12-08)

Branch `fix/clickable-affordance`, one commit per Part (A `7261d5d`, B `7445c6c`, C `0452f10`, D this commit); merged only on the owner's approval of the final result.

Impact check (§5): no Duplicate, no Conflict beyond refining D91 (recorded as D97), no Shift. The owner's changes to the plan: the tension stop dots stay `aria-hidden` divs with `cursor-pointer`; the cursor rule also covers `tab`, `option`, `menuitem`, `radio` and `switch` roles (not `slider`); an open detail item is marked by a tint and a turned chevron, never a ring.

- **Part A (cursor):** one rule in `globals.css` `@layer base`; `not-allowed` for disabled and `aria-disabled`. Existing `cursor-*` utilities were left alone and none conflicted (the five `disabled:cursor-not-allowed` agree with the rule). Elements with these roles that are not buttons: `compass-menu.tsx` (SVG `g` `menuitem`), `evidence-console.tsx` (`li` `option`, already `cursor-pointer`), the `switch` in `preferences-panel.tsx` (an `input`, covered by the input rule). Segmented control radios and the editor tabs are buttons. Non-interactive elements with a click handler: `tension.tsx` stop dots (kept, `cursor-pointer`), the course-map canvas (background click leaves focus mode; Escape does too) and the lab terminal (click focuses the input); the last two are reported, not changed. The admin pages and the content editor have none.
- **Part B (zoom):** focus item (ZoomIn, ring), detail item (chevron turned up when open, hover border, tinted when open), plain item (static). Chips and the breadcrumb have a hover state. The hint `learn.zoom.detailHint` (en and vi, with the chevron as a rich-text tag) shows only on a level with a detail item. Unit tests in `zoom.test.tsx`: the three kinds, the open state, the hint with and without a detail item.
- **Part C (hit tests):** `e2e/block-clicks.spec.ts`. Zoom (the memory-hierarchy fixture and a generated five-level block with 8, 6, 5, 3 and 2 items), every level: items, chips, breadcrumb, arrows; 80 controls per width at 375, 768, 1024 and 1440 px. Cluster, spectrum, tension and flow loop at 375 and 1440 px: 19 and 24 controls. Each control is checked at the centre and 4 px inside both edges. **Found and fixed:** at 375 px the step-arrow column (absolute, full height, 4 px wider than the body's `px-9`) took the clicks on the right edge of the first level's right-column items (the zoom target and four detail items); the column is now `pointer-events-none` and the button `pointer-events-auto`. After it, all 356 checks reach their control. The tension stop under the slider's thumb is reached through the slider, which takes the same click (accepted in the test). The Next dev indicator covered the bottom arrow in a dev server; it is not in the production build the suite uses.
- **Found and fixed (Part B):** the hint's icon was passed as a plain value (`{icon}`) instead of a rich-text tag, which React refused ("Functions are not valid as a React child") and fell back to client rendering; found by the console guard of the new e2e, and now asserted in the unit test.
- **Cursor check:** pointer on a zoom detail button, the zoom target, a cluster item, a tension stop and the "in" arrow; `auto` on a plain zoom item; `not-allowed` on the disabled "out" arrow at level 1.
- **Evidence:** `docs/private/f14-shots/` (git-ignored), `before-*` and `after-*` of the zoom block at 1280 and 360 px, light and dark, closed and with a detail open; `after-1280-light-open-hover-focus.png` shows an open detail item next to a hovered zoom target.
- **Parts E to H (after the owner's review of the zoom block):**
  - **E (`967cff2`):** `ItemHeader`, the one `[icon][label][marker]` layout; the icon and marker line up with the label's first line. Blocks changed: zoom (items and frame header), cluster chip, timeline, steps, comparison columns, layer-stack, spectrum (selected-marker line), callout, `flow-loop` list. Zoom grid minimum 7rem to 9rem (a phone gets one column, so a word never meets the marker).
  - **F (`33863ce`, `7e24a43`):** notes in the body font with `tabular-nums`; a spectrum value stays measured; unit tests in `zoom.test.tsx` and `spectrum.test.tsx`.
  - **G (`813c41f`):** "Same pattern" ("Cùng khuôn mẫu"): a hairline, the `repeat` icon in accent, a sentence-case medium `ink-2` label, the sentence in `ink`; no fill, no side bar. Contrast from the tokens: sentence at least 11.95, label at least 8.2, icon at least 4.28 (graphic, 3 needed) on plain, accent, attn and muted in both themes. Chosen from two options (Option 1).
  - **H (`adc815c`):** the step arrow sits at a fixed offset from the top of the stage and follows the viewport only once the stage top is under the site header. `e2e/step-arrows.spec.ts` (zoom by item, arrow and breadcrumb including level 1 to 2, step-through and sequence, uneven steps, 375, 768 and 1440 px, measured after the change has settled): 5 of 9 failed before the fix, 9 of 9 pass after.
  - **Found and fixed:** `block-clicks.spec.ts` was flaky against a re-mounting cluster block (retry the scroll, wait for the first control).
  - **Evidence:** `docs/private/f14-shots/` (git-ignored): `before2-*` (from `main`) and `after2-*` for E (zoom, timeline, steps, callout), G (all four parent tones, 360 and 1280 px, light and dark) and H (a three-step sequence with the arrow's position marked by a red line).
  - **Environment note:** Playwright reuses a dev server already on :3000, so these runs were against `next dev`, not the production build.
- **Gate:** `tsc`, ESLint, Vitest 960 passed; Playwright (zoom, cluster, spectrum, tension, flow-loop, block-clicks, sweep): 32 passed, 1 failed, the sweep's admin-routes test, `label-content-name-mismatch` on a flow node of `/admin/lessons/75`. It fails the same with `main`'s versions of the changed files, and the node is in the dev database's draft of that lesson (`lesson_drafts` row 31), not in the content files, so it is not caused by this feature; not investigated further.


## Feature report: F16 Option explanations (2026-12-10)

Branch `feat/option-explanations`, committed per Part; merged only on the owner's approval of the final result. Recorded as D99 (CLAUDE.md §3 row, DESIGN_SYSTEM "Option explanations").

Impact check (§5): no Duplicate, Conflict or Shift (D98 listed it as planned).

- **Part A (`b595e6c`):** dictionary types (`o()`, `tool()`), the getopt-style parser `explainOptions`, the first eight tools.
- **Part B (`98c3564`, `32ad1a9`, `6ecfa58`, `c1defa7`, `50a5899`, `8180385`, `75653e1`, `3f5d57b`, `1aa2629`):** 60 tool dictionaries in three batches (1 = tools in our labs and lessons plus lscpu; 2 = Computer Architecture 101; 3 = the rest); docker and `docker compose` generated from the reference YAML. Follow-ups the owner asked for: apt `--upgradable` as a second spelling (`c1defa7`); ssh `stopAtArg` (`50a5899`); global-flag clusters before a subcommand read like getopt, `virsh -qr undefine vm1` (`8180385`); genuinely cut sentences rewritten and marked `paraphrased` (`75653e1`); `value: ?` quoted in `security-fundamentals.yaml` (`3f5d57b`; the importer and golden tests pass, the stored value is unchanged).
- **Part C (`397ff14`, `2e09416`):** `ShellOptions` (popover on hover or tap, "Options in this command" list), lazy loading per tool, and per command for git, docker and podman (`subs/<tool>/`).
- **Part D (`28b08d0` and the docs commit):** D99, the §3 row, DESIGN_SYSTEM, HANDOFF, this report, and an independent review.
- **Found and fixed:** `index.ts` registered 8 of 60 tools after a silent rewrite failure (now a test fails on an unregistered file); `docker exec web nginx -v` explained `-v` as docker's (`stopAtArg`); the substring check passed cut sentences (now a boundary check, plus entity decoding); independent review: a subcommand named `constructor` threw and left the list on "Loading" (own-key lookups), `--` was shown as an unknown option, `-5` as an unknown option, `strace -yf` and `sudo -Eu` swallowed the rest of the cluster (short `-y`, `-T`, `-r`, `-E`, `-m` take no value; only the long forms have `[=…]`), the popover closed while the pointer crossed to its link (250 ms grace), the `find -perm` sentence ignored `-mode` and `/mode` (now `paraphrased`).
- **Accuracy:** sentences are the page's own words; `docs/private/f16-review/batch-*.md` (local) lists, over about 1,800 checked sentences, 6 "shortened" rows (all complete sentences that the page continues after: sort `-V`, `--version` of sort and echo, mv `-n`, chown `-R`, ufw `--dry-run`) and the `paraphrased` ones (file `-L`, find `-type` and `-perm`, git `--diff-filter` and `--guess` and rebase `--empty`, top `-E` and `-e`). **podman is unchecked by script** (docs.podman.io answers 429); its 176 sentences were matched by hand against saved pages. The independent review compared 2,130 non-podman entries to their pages and found them verbatim.
- **Bundle:** nothing loads on a page without a shell option interaction. The core UI is about 8 KB gzip (in the lesson and assessment route chunks). The 60 dictionaries are about 110 KB gzip as separate chunks, loaded only for the tools a block uses; before the split git alone was 27.6 KB gzip, now git's largest command piece (`log`) is about 2.2 KB and its common part is smaller still; the largest chunks (measured on the production build, gzip of each chunk file) are virsh (about 4.2 KB), gcc (2.9), docker `run` (2.5), git `log` (2.2).
- **Not done on purpose:** lab terminal popover (reason in HANDOFF); podman global options; compose global options (`docker compose -f x.yml up -d` loses `up`, `docker --context`); most of `openssl req`; ssh options after the destination are skipped, not parsed (OpenSSH reads them, but `stopAtArg` keeps remote-command flags from being read as ssh's); a per-block `explain` field; Vietnamese sentences (later item).
- **Open question for the owner:** explanations also show on a question's code **while an assessment attempt is open** (`QuestionCode`), so "what does `find / -perm -4000` do?" can be answered by hovering. No answer key leaves the server (D26), but it may defeat such a question; the proposal is to show them on the result page only.
- **Gate:** `tsc` and ESLint clean; Vitest 1,179 passed in 92 files (`zoom-editor.test.tsx` timed out once in two full runs under load, passes alone and on the rerun); Go tests all packages ok (`go test ./... -count=1`); Playwright 109 passed on the production build, including `e2e/shell-options-loading.spec.ts`.
- **Evidence:** `docs/private/f16-shots/` (git-ignored): popover and list at 360 and 1280 px, light and dark, and the closed list in print media.

## Feature report: F15 Shell syntax colouring (2026-12-09)

Branch `feat/shell-syntax`, one commit per Part (roadmap entry `eedcf22`; A `239ca8f`, `68f5d8b`, `d02f59e`, `097e359`; B `93b5fdb`, `14ac1a6`; C `b88722f`; D the commit after); merged only on the owner's approval of the final result.

Impact check (§5): no Duplicate (there was no highlighter or syntax token), no Conflict, one Shift: the assessment's `code` had no language, so the owner chose an optional `code_language` (Part C) over guessing. Recorded as D98.

- **Part A (tokenizer):** `frontend/src/lib/shell-syntax`; roles, the `bash` plus `$ ` rule, heredocs, `\` continuations, quotes and `<# #>` that span lines when a closer exists, wrappers with the options that take a value, subcommands from `subcommands.ts` (30 tools, second levels, global options). Global options of git, docker, podman and kubectl were checked against the official pages (URLs in the file); fixed: git `--super-prefix` removed and `--exec-path` a flag, kubectl `--disable-compression` removed, podman `--namespace` removed and nine documented globals added.
- **Part B (rendering):** six `--syntax-*` tokens, `ShellCode`, the terminal's echoed history. Command and keyword weight 500 (no 600); history wraps with `overflow-wrap: anywhere`. Contrast: every colour at least 4.84:1 on `--color-paper-3` in both themes (the unit test reads the tokens). Colour-vision: the closest pairs under red-green deficiency are about 6 (OKLab x100; 12 is comfortable).
- **Part C (`code_language`):** the bank has six questions with code; only `linux-suid-search` (a shell command) got `bash`; the permissions listing is command output and the other four are Python.
- **Part D:** D98, the CLAUDE.md §3 row, DESIGN_SYSTEM, DATABASE_SCHEMA, API_SPECIFICATION, CONTENT_AUTHORING_GUIDE §3 (a "Code and commands" subsection, mirrored into the AI guide source) and the regenerated AI guide.
- **Found and fixed:** the `${…}` search was quadratic (81 ms at 10,000 characters, now 17 ms); the guide-includes test caught a subsection added in the wrong file (the human doc is the source of §3); the Windows clipboard returns `\r\n`, which the e2e normalizes.
- **Tokenizer timings (3 languages each, 10,000 characters):** 2 to 19 ms across 13 stress inputs, including unclosed quotes on every line (5 ms) and block comments (3 ms).
- **Gate:** `tsc` and ESLint clean; Vitest 1,063 passed in 88 files; Go tests 37 packages ok (`go test ./... -count=1`); Playwright 104 passed on the production build (`next build` and `next start`), including `e2e/shell-syntax.spec.ts`, the sweep and the performance budgets.
- **Evidence:** `docs/private/f15-shots/` (git-ignored): the iptables line, the docker line, a console session, a multi-line `\` command, the PowerShell pipeline, the lab terminal history and the assessment snippet, at 360 and 1280 px, light and dark, plus the hover highlight.
- **Not done on purpose:** the live terminal input stays plain; no highlighter for other languages (a proposal only); option explanations are F16, planned after the merge.

## Feature report: F13 Icon registry (2026-12-08)

Branch `feat/icon-registry`, four Parts, committed per Part, merged only on the owner's approval of the final result. Parts A to C are approved (`41e79b1`, `8442539`, `20b5951`, plus the separate chore `26bfeaf` for three files Prettier flagged); Part D (this gate and the docs) awaits the owner's approval of the final result.

Impact check (§5): no Duplicate (the only icon logic was `DEVICE_ICONS` of topology and cluster, now a mapping into the registry). One Conflict, decided by the owner (D96): `steps` items and `comparison` columns were plain strings, so they accept a string or an object (a plain string stays a string, so old content and exports are unchanged). No Shift. Inline `:icon[id]` in prose is a follow-up idea (HANDOFF), not part of F13.

- **Registry:** `backend/contracts/icons/registry.json`, 117 ids in 10 groups, one id per concept (synonyms are keywords), the Lucide source of each verified against the installed version by a test, labels in en and vi, and `kinds` mapping topology and cluster device kinds to ids. No brand logos.
- **Backend:** `blocks/icons.go` (`Icons()`, `checkIcons` over any payload field named `icon`, `unknown_icon` with the three closest ids, a Lucide name or keyword finds the registry id); schemas of 11 blocks; hints `icon_not_drawn` (flow decision, cluster item in three circles) reported as import warnings; a generated icon section in the AI guide, and the doc's §3 mirrored into the guide source.
- **Frontend:** `scripts/gen-icons.mjs` writes `ids.generated.ts`, `registry.generated.ts`, `lucide.generated.ts`; `BlockIcon` (aria-hidden, loads the map with `import()`, reserves its space); renderers for callout, steps, comparison, timeline, tree, layer-stack, flow (graph and loop), zoom, spectrum, cluster and topology; editor `IconPicker`/`IconField`, `StepsEditor`, comparison columns and the other forms; the JSON-edited blocks get a copy-an-id browser; the admin Icons page (the gallery, with each icon's Lucide source); en and vi.
- **Tests:** Go (registry consistency, every device kind, unknown ids and close matches, the hints, the guide agrees with the schemas), Vitest (generated files fresh, Lucide names exist, zod and Go accept and reject the same fixtures, renderers add decorative pictures and no text, picker, gallery search, steps and columns keep icons), Playwright `icons-block.spec.ts` (every block with icons, 1280 and 360 px, both themes) and `icons-editor.spec.ts` (pick an icon, save, reload, preview; the Icons page at both widths and themes).
- **Gate (2026-12-08):** `scripts/generate.sh` no diff; `go vet` clean; `golangci-lint` 0 issues; `go test -count=1 ./...` all 37 packages ok; `tsc` and ESLint clean; Vitest 958 passed; the whole Playwright suite 86 passed in 12.1 minutes against the production build (the performance budgets and the sweep, which now includes `/admin/icons`); `next build` passes and the bundle check is in PERFORMANCE.md §3.
- **Found and fixed:** a race in `BlockIcon` (an instance mounted before another finished loading the map stayed blank; found by the zoom e2e); spectrum pills too narrow for an icon (label wrapped and clipped); the editor dropped icons on object `steps` items and showed `[object Object]` for object columns (fixed with `icon-items.ts` and `StepsEditor`); the zod mirror pulled the registry's labels and keywords into every lesson route (38 KB raw), found by the bundle check and fixed by splitting out the id list.
- **Honest limits:** an icon is dropped where a layout has no room (flow decision, cluster in three circles; both warn on import); an unregistered or misspelled id in an old exported file is refused on import with the closest ids; the JSON editor for `tree`, `flow`, `layer-stack` and `topology` has no picker, only the copy-an-id browser; the shapes of some icons are a taste call and can be swapped in the registry (`npm run icons:gen`); no lesson uses an icon yet (a content task).
- **Deploy notes:** no new setting, table, migration or dependency; `contracts/embed.go` embeds `icons`, so the API image needs a rebuild; the web image gains one lazy chunk (about 11 KB gzip) loaded only when a block draws an icon.

## Feature report: F11 The spectrum and tension blocks (2026-12-06)

Branch `feat/spectrum-tension`, two Parts, committed per Part, merged only on the owner's approval of the final result.

### Part A: `spectrum` (D92)

Impact check (§5): no Duplicate (`bar-chart` compares categories, not positions on one scale; `timeline` is dates); no Conflict (D32 and D23 hold: own SVG and HTML, text never scaled); no Shift. Owner choices: units `ns` and `B` with decimal prefixes and the SI symbols (kB, never KB), the guide says `B` is decimal and binary sizes take a free-text unit; honest compare line per scale type; examples must carry sources.

- Backend: `schemas/spectrum.json`, fixtures (`valid`, `invalid`, `example-sources`), `blocks.checkSpectrum`, `metas` with `ExampleSources`, the two content-schema enums, reading time, the guide (a `sources` frame for examples, `TestSourcedExamplesAreComplete`), regenerated `AI_AUTHORING_GUIDE.md`.
- Frontend: `spectrumSchema`, `spectrum-scale.ts` (scale, ticks, label placement, unit formatting), `spectrum.tsx` (on demand), `SpectrumEditor` with a number field that keeps what is being typed, en and vi.
- Tests: Go (every issue code, the schema lists, guide current), Vitest (scale module, renderer, editor, the shared fixtures), Playwright `spectrum-block.spec.ts` at 1280 and 360 px in both themes (axis switch, compare line, arrow keys, twelve crowded markers never overlap, no sideways scroll, print).
- Sources: the example's numbers (L1 0.5 ns, L2 7 ns, main memory 100 ns, disk seek 8 ms) are copied exactly from Norvig's "Teach Yourself Programming in Ten Years", Answers section (a page that was opened and read). An earlier draft cited Patterson and Hennessy for a table that could not be opened; the owner asked for that to be replaced (amended in this commit).


### Part B: `tension` (D93)

Impact check (§5): no Duplicate (`comparison` lists pros and cons, it cannot show "push one side and the other drops"); no Conflict (only the beam rotates, labels stay full-size HTML); no Shift. Owner choices: effects are plain strings; examples cite only what was opened and read.

- Backend: `schemas/tension.json`, fixtures (`valid`, `invalid`, `example-sources`), `blocks.checkTension`, `metas`, the two content-schema enums, reading time, guide rows and section, regenerated guide, a test that neither new block suggests a course-map shape.
- Frontend: `tensionSchema`, `blocks/tension.tsx` (on demand), `TensionEditor` with live preview (a setting that `initial` or `recommended` names takes the reference with it when removed), en and vi.
- Tests: Go (every issue code, schema lists, guide current), Vitest (renderer: both sides, ARIA slider, tilt direction, keys, pointer, recommended, reduced motion, text version, print, compact; editor), Playwright `tension-block.spec.ts` at 1280 and 360 px in both themes (the beam's rendered angle from its computed transform, keyboard, drag, `initial` and recommended, seven settings, no sideways scroll, print) and one reduced-motion test.
- Sources: the example is taken from OSTEP chapter 7 (`cpu-sched.pdf`, section 7.7 Round Robin), read by decoding the PDF text. It has two settings only, because those are the only two time slices the chapter gives numbers for; there is no `recommended` because the chapter names none.

### Follow-up: stable tests and the second tension example (branch `fix/f11-followups`)

- The zoom spec's first-frame check no longer races the machine: it takes over the page clock (Playwright `page.clock`, which fakes `requestAnimationFrame` and `performance.now`, so Motion's animation too), advances exactly 16 ms after Enter and measures the box, then runs the animation out. Measured on a quiet machine: 119 to 131 px against a final 364 px, with the assertion at 60% (218 px).
- `admin-labs` has its own 180 s timeout (one long flow, 78 to 84 s on a quiet machine).
- The guide's tension block has a second example, the memory page sizes, sourced only from the kernel's HugeTLB documentation.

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
