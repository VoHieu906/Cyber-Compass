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

**The app is deployed (1.2.0 is live on GCP), so the exception of D72 has ended:** a feature that needs a check on the real deployment adds it to [Deployment checks not confirmed yet](#deployment-checks-not-confirmed-yet).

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
| F21 Reuse identical images on zip import (2026-12-24, not merged) | An image in a package with the alt text and the bytes of a stored one (SHA-256, `lesson_media.content_sha256`, migration `00007`) is that image; `content:hash-media` fills older rows in the release job. D123; report below. |

| F22 App version (2026-12-20) | One version in the root `VERSION` file (SemVer; 1.1.0), stamped into the API (`platform/buildinfo`, `-ldflags -X`) and the frontend (`NEXT_PUBLIC_*`) at build time; dev builds are `<VERSION>-dev+<sha>` timed by their commit. `/api/v1/health` adds `sha` and `built_at`; the footer shows `v<version>`; the admin About panel warns on a frontend/API mismatch; `CHANGELOG.md`; tags `v1.0.0` and `v1.1.0`; DEPLOYMENT_GCP "Releasing" (D109). Merged `900e486`; the full report is in git history. |
| F23 Reader polish (2026-12-20) | "On this page" as a bordered panel that fits the screen and scrolls its own list; option tooltips show the meaning directly, are reached by Tab, tap and focus, with no list under the block; comparison columns and tension sides get their own colours, the tension track the one gradient (D110). Merged `45b73b6`; the full report is in git history. Released in 1.2.0. |
| F24 Node popovers (2026-12-20) | A clicked node's details in tree, flow (and its loop), topology and cluster open beside the node in the layer stack's popover instead of a panel under the drawing; text versions print in full (D111). Merged `aeb82a1`; the full report is in git history. Released in 1.2.0. |
| F25 Diagram colours (2026-12-21) | Authors colour nodes and connectors of flow (and its loop), tree, topology and cluster with the palette's six slots, with an optional checked legend shown under the drawing, in the text version and in the popover; an editor picker with live preview (D112). Merged `9643fb0`; the full report is in git history; released in 1.2.0. |
| F26 Heading levels (2026-12-22) | Sections in lessons and posts take a heading level 1 to 3 (h2, h3, h4, each its own size, weight and colour: orchid, orange, lime); readers fold by heading in the page and in the "On this page" tree; every open heading draws a thread rail to the end of its part, which marks the reading position and folds on a click (D113). Merged `fb4c9b5`; the orchid level 1 and the levels in "The memory hierarchy" merged `eb84dcc`; levels in the eight other long Computer Architecture 101 lessons and `content:apply-heading-levels` for lessons edited in the admin merged with the 1.2.0 release; the full report is in git history; released in 1.2.0. |
| F27 Code conventions (2026-12-23) | Rules for comments and names in CLAUDE.md §7, linked from `backend/CLAUDE.md` and `frontend/AGENTS.md`; no refactor. Merged for 1.3.0. |
| F28 Bold, italic and underline (2026-12-23) | `*italic*` and `++underline++` beside bold at 700, with B, I and U buttons; one rule (ARCHITECTURE §6.11) and shared cases for the Go and TypeScript parsers; `content:check-markup` lists what it changes (D114). Merged for 1.3.0. |
| F29 Wider reading column (2026-12-23) | Drawings, tables and code fill the column up to 64rem and text stops at 68ch, for lessons, posts and the editor preview (D115). Merged for 1.3.0. |
| F30 Publish a whole course (2026-12-23) | A preview, one transaction per lesson and the course switched on last, with "Continue"; new lessons are announced once, by `lessons.announced_at` (migration `00006`); publishing retries a MySQL deadlock (D116). Merged for 1.3.0. |
| F31 AI authoring guides (2026-12-24) | One guide of 99,532 characters (143,413 before) with one entry per block, content rules in the same words in both guides, and heading levels in the course overview; a lesson package may name its chapter by number (D117). Two trial packages written from the guide alone validated the first time. Merged for 1.3.0; the full reports of F30 and F31 are in git history (`d0bd2a8`). |
| F33 Command line labs that are visual (2026-12-24) | A task map with a review for every lab; `linux-shell` scenarios that describe a system their commands change, a picture that shows only what was found, tables, charts and a command helper; four new labs (D118 to D121). On `feature/f33-cli-labs`, waiting for the owner; the report is below. |
| F34 Computer Networking 101 (2026-12-24) | A new beginner course that follows one message from a program to a program and back, with a chapter inside the computer, and three command line labs. Content only. On `feature/networking-101`; report below. |
| F32 A smaller course overview (2026-12-24) | The overview of one chapter in full, with the other lessons as titles and objectives; source addresses and the sections exercises use in every overview (D122). On `feature/f32-smaller-overview`, waiting for the owner; the report is below. |

## Feature report: F34 Computer Networking 101 (2026-12-24)

Content only: a course file, its images and three labs, on `feature/networking-101`, which starts from `integration/1.4.0` (F33, F32 and F21 merged, with a green gate). The design notes (cast, story, addresses, terms, colours, image rules) and the image source are in `scripts/course-media/computer-networking-101/`.

### Impact check (CLAUDE.md §5)

| Finding | Class | Handling |
|---|---|---|
| Networking Fundamentals teaches many of the same topics | Duplicate, asked for by the owner | The old course is unchanged. The new one has its own slugs, story and order, and goes inside the computer. A recommendation is in the decision log |
| Computer Architecture 101 teaches interrupts, DMA and processes | Overlap | Chapter 6 refers to those lessons by title |
| `public_test.go` expects Computer Architecture 101 as the newest course | Test follows the content | Updated with the course |
| Topics, assessment and roadmap | None | The course is not in `topics.yaml`, like Computer Architecture 101 |
| Block types, engines, migrations, API | None | Nothing new |

### What is there

- **The course** `computer-networking-101`: 35 lessons in 9 chapters, about 17 hours, 1,200 sections, 69 images (the picture of the whole journey is used twice), a course map that connects every lesson. English, difficulty 1.
- **Three labs:** *Some desks see each other, some do not* (easy, lesson 10), *Small pages load, large ones hang* (medium, lesson 31), *It fails only sometimes* (hard, lesson 34). Each has three complete solutions, tempting decoys that can be undone, a decision with a trade-off, a check of side effects, and a prevention step.
- **Two small fixes in the code.** A feedback loop of three steps drew its lowest arrow partly outside the picture (`frontend/src/lib/graph/loop.ts`, with a test). One drawing of an existing course changed with it, as intended. And a tall system picture in a lab left the console no room on a wide screen; it now takes at most 40% of the screen height and scrolls (`system-picture.tsx`, checked in `networking-labs.spec.ts`). It was found by looking at lab 1, whose picture also cut off the `/28` that the lab is about.

### Decision log

The owner was asleep; every choice can be changed. Restore point for all of them: `integration/1.4.0` (`a1bff05`), and the database dump in `docs/private/f34/`.

| Choice | Why | Alternative, and how to switch | Recommendation |
|---|---|---|---|
| 35 lessons, not 24 to 30 | Sockets, servers, a packet in, a packet out and heavy traffic each need a lesson for a beginner | Merge lessons 1 and 2, 20 and 21, 22 and 23 in the course file | Keep |
| **Keep Networking Fundamentals beside it** | It is a short reference, topic by topic, and careers, the assessment and the roadmap point to it | Retire it: first map its topics, exercises and course map to the new lessons, then archive it | Keep both. Name 101 "start here" and the old one "for reference and practice". Decide again after real learners have used 101 |
| The course is not in `topics.yaml` | A topic change alters every learner's roadmap, and Computer Architecture 101 is not there either | Add its lessons to the networking topics | Leave it until the point above is decided |
| Visible at once after an import (`published_at` 2026-12-24) | So that it can be opened on the dev stack | Remove `published_at` before a release that should not show it | Keep, if you like the course |
| A cast of seven people and helpers: Nia, Otto, Pim, Bram, Kit, Lena, Mallory (and Tom, once) | A returning cast carries the story. Each one arrives when a lesson needs them | They live in the text only; the names are listed in the design notes | Keep |
| No graded exercises | Not asked for; every lesson ends with a knowledge check | Add them as content files, as for Networking Fundamentals | A good next step |
| Design notes and image source in `scripts/course-media/computer-networking-101/` | They belong to the course tooling and must outlive the working files | Move them to `docs/` | Keep |
| Cloud words in lesson 33 are those of one large provider | Real words help more than invented ones; the lesson says that others use similar ones | Use neutral words only | Keep |
| Lab 1 runs commands on the other machines through `ssh`, over an address that does not depend on the fault | The learner compares machines without a second console | None without engine work | Keep |
| Lab 1: two ways to silence the second DHCP server count; switching off its wall socket does not | The socket also carries a telephone in use | Accept the socket in `labs/some-desks-see-each-other.yaml` | Keep: it is the trade-off of the lab |
| Lab 3 belongs to *Troubleshooting: a method*, not to chapter 8 | It needs the method, and lesson 31 only promises it | Change `lesson` in its file | Keep |
| Lab 3: the accepted repair sends the traffic to the shared address. A fixed route on the server, address translation or an open firewall are decoys | They hide the fault or break at the next failover | Accept another one as a solution | Keep |

### Checks

On `feature/networking-101`:

- Go vet, the whole Go suite (38 packages) and golangci-lint clean; generated files and the AI guides current; TypeScript and ESLint clean; Vitest 1,856 passed.
- The whole Playwright suite on a production build: 197 passed, 2 skipped (the storage specs, which need `E2E_STORAGE=1`; they passed on `integration/1.4.0`, and nothing about storage changed since). `e2e/networking-labs.spec.ts` plays each new lab from the first command to the review, with a wrong repair taken back in two of them, looks for answers in what the server sends, and runs the accessibility audit. After that run the pictures of labs 1 and 3 were corrected (see below), and all 14 browser tests of labs passed again; the other browser tests did not run again.
- `content:check-labs`: all 12 labs, every solution passes and every decoy fails. The course map has no error.
- All 35 lessons looked at in the dark theme at 1408 and 390 px: no overflow, broken image, console error or cut text. The slides of a sequence or a step-through after the first were not all looked at.
- **The dev database before and after** (counts of every table, then every row compared): no row is gone, and in the rows that existed only `updated_at` changed, plus the new column `content_sha256`. Added: 1 course, 9 chapters, 35 lessons, 739 sections, 10 images, 7 labs (4 of F33, 3 of F34).

### Independent review

A fresh reader read each chapter as a beginner, a second one read the whole course for flow, contradictions and terms used too early, and each lab was reviewed by somebody who had not written it. What they found was fixed, except:

- **Labs 2 and 3, right commands that get only an explanation:** logging in to `gw-hq` as `root@` or with `sudo` in front of the remote command, replacing a rule with `iptables -R`, clamping the segment size in `POSTROUTING` or with `--set-mss`, a rule bound to one interface with `-o eth1` (lab 2); `ss -p`, a capture filter `tcp port 80`, `iptables -S FORWARD`, `-I FORWARD 1`, `ip route del` followed by `add` (lab 3).
- **Lab 1:** `cat office/*` is not expanded, a fixed address on desk-12 is not simulated, and a filter rule on the switch port is refused with an explanation.
- **Counters per firewall rule** are shown only for the rules as they were found.
- Commands joined with `&&`, `ifup` and `ifdown` are not simulated. The briefing says so.

### Second round, part 1: "On this page" folds with the content (D113 amended)

- **What it does.** One shared state for the list and the text, in lessons and posts: headings, thread rails, Collapse all and Expand all, #links, find-in-page and restored folds. A heading with nothing below it in the list shows three small dots and says "(text folded)" to a screen reader. A section read inside a folded branch marks its nearest visible parent. Folding from the list keeps the text where the reader sees it.
- **The setting.** Settings, Preferences, "On this page", on by default, stored as `user_profiles.sync_outline_folding` (additive migration `00008`), effective without a reload. Off: the behaviour of F26, with the list's own folds kept. Guests get the default.
- **Found by the browser test and fixed:** after folding a branch the next heading moved up and took the mark. The mark now stays until the reader scrolls on (`useMarkedHeading`).
- **Search before building (CLAUDE.md §4):** no library; `useFolding` already held the state, so the list now reads it.

### Second round, part 2: deeper lessons, the pilot

The owner approved these two as the model; the other lessons follow in the third round. The rule for the length and the time is in `scripts/course-media/computer-networking-101/README.md` ("Length and time"); `measure.mjs` counts and fails when a lesson states a wrong time.

| Lesson | Sections | Words | Visuals | Text sections in a row | Honest minutes (stated) |
|---|---|---|---|---|---|
| Subnetting, before | 24 | 1,729 | 5 | 6 | 14 (45) |
| Subnetting, after | 58 | 5,518 | 22 | 2 | 44 (44) |
| TCP, before | 19 | 1,691 | 4 | 5 | 13 (35) |
| TCP, after | 52 | 5,327 | 20 | 2 | 42 (42) |

- **Longer than the target of 20 to 30 minutes.** Both are hard topics. For the others the plan is 3,000 to 4,000 words.
- **Fact check by separate reviewers who opened the sources:** TCP about 145 claims, 20 corrected; subnetting about 130 claims, 20 corrected. Left out for length or for lack of a source: proxy ARP, subnets in Kubernetes, the promise behind an ACK, and seven smaller sections.
- **All 35 lessons now state honest minutes** (11 to 23 for the 33 short ones; they said 25 to 45).

### Second round, parts 3 to 5: questions, real Linux, labs

- **Questions.** 99 questions outside the pilot were read. Six needed a fact they did not give and were corrected (lessons 3, 6, 22, 29, 30 and 35).
- **Real Linux** (throwaway containers with their own networks). The Python program, `nstat`, `ip route get`, both captures, the wrong prefix length, the tunnel that swallows large packets, all its repairs and a `keepalived` failover behaved as described, with two differences, both corrected in lab 3: `ip route get` for one connection names the right way only with `from <address>`, and prints no ports; open connections are not always cut when the shared address moves, some go on and some hang.
- **Commands that now work.** Lab 2: `iptables -R OUTPUT 1`, `--set-mss 1380`, clamping in `POSTROUTING`, and `-i wg0`. Lab 3: `ip route del`, `add` and `change`, `ss -p`, `tcpdump tcp port 80`. Three new solutions prove them at every import.
- **Still only an explanation:** several commands in one line (`&&`, `;`), `ifup` and `ifdown`, a login as `root@`, `iptables -L`, `-S FORWARD` and `-I FORWARD 1` in lab 3, `cat` with a pattern, a fixed address on `desk-12`, the filter of the switch, and counters that grow for each rule. Outputs of `ping` and `tracepath` in lab 2 are shortened.

### Third round: the other 33 lessons in full depth

Rules for every lesson: `scripts/course-media/computer-networking-101/README.md`. A separate reviewer opened the sources and checked every added claim; a second one read as a beginner; every lesson was looked at in the dark theme at 1408 and 390 px.

**The pilots first.** The three repetitions are gone (each kept its strongest form). Statements about Windows and macOS were confirmed on an official page or removed, and a command that was not tried says so.

**Four faults in blocks, not in content, fixed with tests:** the numbers of a `spectrum` scale were cut at 390 px; a `tension` label of three lines covered the line below it; a long address in a question, a step or a sequence state ran off a phone; a row of more than about 20 bits did too (it now wraps at a byte).

#### Chapter 1: One message, start to finish

| Lesson | Words | Visuals | Minutes |
|---|---|---|---|
| 1 Two programs and a question | 3,837 | 15 | 30 |
| 2 The first idea: packets | 3,534 | 15 | 28 |
| 3 Layers | 3,266 | 15 | 26 |

About 150 claims checked: 9 corrected (3 wrong, 6 imprecise), 5 without support corrected or given another source, 1 removed (jumbo frames). Beginner review: 22 points, not fixed: the layer picture of lesson 3 names TCP and HTTP before they are explained (the text says so); "499,500" is repeated in lesson 2; a damaged bit is mentioned before "links make mistakes". Unsure about: nothing.

#### Chapter 2: The local link

| Lesson | Words | Visuals | Minutes |
|---|---|---|---|
| 4 From bits to frames | 3,366 | 15 | 28 |
| 5 Switches and VLANs | 3,614 | 16 | 30 |
| 6 ARP | 2,923 | 15 | 26 |
| 7 Wi-Fi | 3,112 | 16 | 27 |

About 170 claims checked, with the changed claims of the TCP pilot: 5 corrected, 6 given a better source or softened, 5 removed. Lesson 6 stays a little under 3,000 words: the topic is short. Beginner review: 24 points, not fixed: "a MAC address says nothing about the place" comes three times in lesson 4; the listen, wait, ACK story of Wi-Fi is told in several forms. Unsure about: that a switch calculates the frame check again after it adds a tag follows from the frame format; no source says it directly.

#### Chapter 3: Addresses

| Lesson | Words | Visuals | Minutes |
|---|---|---|---|
| 8 IPv4 addresses | 2,843 | 16 | 26 |
| 9 Subnetting (pilot) | 5,515 | 22 | 44 |
| 10 DHCP | 3,230 | 15 | 27 |
| 11 Private addresses and NAT | 3,109 | 15 | 27 |
| 12 IPv6 | 3,227 | 16 | 28 |

About 250 claims checked: 11 corrected (2 wrong), 6 without support softened or given another source, 1 removed. The exchanges of DHCP, NAT and IPv6 shown in the lessons were recorded in throwaway Linux networks. Beginner review: 18 points, not fixed: the café of lesson 8 repeats a point of lesson 4; the three private ranges are named in lessons 8 and 11. Unsure about: nothing.

#### Chapter 4: Finding the way

| Lesson | Words | Visuals | Minutes |
|---|---|---|---|
| 13 The next hop | 3,484 | 16 | 29 |
| 14 How routers learn the way | 3,508 | 15 | 29 |
| 15 ICMP, ping and traceroute | 3,182 | 15 | 28 |

About 150 claims checked: 2 wrong (a link missing in a drawing; 62 steps instead of 63, measured again), 7 without support and 8 imprecise, all corrected or softened. Beginner review: 19 points, not fixed: the tree "Who is the most exact?" of lesson 14 partly repeats its timeline; the message "too big" is shown in several forms in lesson 15; the words of `ip route` in lesson 13 partly repeat lesson 9. Unsure about: nothing.

#### Chapter 5: Transport

| Lesson | Words | Visuals | Minutes |
|---|---|---|---|
| 16 Ports and UDP | 3,035 | 15 | 27 |
| 17 TCP (pilot) | 5,389 | 20 | 42 |
| 18 Latency, bandwidth and the window | 3,324 | 15 | 28 |
| 19 Congestion control | 3,423 | 15 | 28 |

About 230 claims checked: 2 wrong, 3 without support and 9 imprecise, all corrected (one more was called wrong by the reviewer, but the measurement supports the lesson). The curves and numbers called "on our computer" were measured in throwaway Linux networks. Beginner review: 22 points, not fixed: "30 segments" comes several times in lesson 17; "UDP does not repair" and "port unreachable" are told in more than one place in lesson 16; the 69 minutes of lesson 19 stand in the text and in the scale; "Who is braking?" is close to the flow of lesson 18. Unsure about: the measured numbers depend on one kernel and will differ on another computer; the lessons say so.

#### Chapter 6: Inside the computer

| Lesson | Words | Visuals | Minutes |
|---|---|---|---|
| 20 Sockets: a program's door to the network | 3,406 | 15 | 29 |
| 21 Servers: waiting for strangers | 3,655 | 15 | 32 |
| 22 A packet arrives | 3,532 | 15 | 30 |
| 23 A packet leaves | 3,126 | 15 | 27 |
| 24 When traffic is heavy | 3,879 | 15 | 31 |
| 25 Where the system can step in | 3,633 | 15 | 30 |

Two lessons are one and two minutes over 30: they hold the longest experiments of the course. About 430 claims checked: 5 wrong, 5 without support, 13 imprecise, all corrected. One of our own measurements was an outlier (734 guests served; three repeats gave 958, 964 and 923) and was replaced. Beginner review: 22 points, not fixed: the full waiting line is told in lessons 21 and 24 (24 uses it to find a fault); a window of 0 comes back in lessons 20, 22 and 23; *Address already in use* comes three times in lesson 21, each with another cause; the numbers on the scale "Early or late?" of lesson 25 only give an order. A test of SYN cookies under a real flood was not run: lesson 24 explains them from RFC 4987 only. Unsure about: the test with a published container port was built by hand with the kernel's own tools, not with Docker itself; Docker's documentation describes the same effect.

#### Chapter 7: Names and applications

| Lesson | Words | Visuals | Minutes |
|---|---|---|---|
| 26 DNS | 3,493 | 16 | 29 |
| 27 HTTP | 3,300 | 15 | 29 |
| 28 TLS | 3,916 | 16 | 32 |
| 29 QUIC and HTTP/3 | 3,148 | 15 | 26 |
| 30 Email | 3,471 | 17 | 30 |

Lesson 28 is two minutes over 30: secrecy, the seal and the certificate only make sense together. About 330 claims checked in two passes: 2 wrong, 6 imprecise, 12 without support in the cited source; all corrected, given a source or reworded. Comparing every cited RFC with the official index showed two that had been replaced in 2026: TLS 1.3 is now RFC 9846 (was 8446) and DMARC RFC 9989 (was 7489); all lessons now cite the new ones. Beginner review: 24 points, all handled except one: the story of the one names file still appears in a short sentence and in the timeline of lesson 26. Unsure about: after a changed port, our QUIC test needed about one second for the next answer; the standard allows an immediate one, so the pause belongs to the test program and not to QUIC. The lesson gives it as our result only. In the QUIC loss test only the order of events is told, not the times, because the test server added a pause of its own.

#### Chapter 8: Modern networks

| Lesson | Words | Visuals | Minutes |
|---|---|---|---|
| 31 Firewalls and VPNs | 3,517 | 15 | 29 |
| 32 Load balancers and CDNs | 3,295 | 15 | 27 |
| 33 Networks in the cloud | 3,351 | 16 | 29 |

About 215 claims checked: 1 wrong (WireGuard fills small packets up to a multiple of 16 bytes, so three percentages were too low), 8 imprecise, 11 without support in the cited source; all corrected, given a source or removed. One source page no longer exists (the manual page of nft) and was replaced in every lesson; every other source link was requested again and answers, except two Cisco pages that refuse automatic requests. Beginner review: 22 points, all handled except one: in lesson 31 the layer drawing "Who sees which packet?" shows the same addresses as the step drawing before it; it stays because it answers another question (who can read what). Unsure about: the cloud lesson takes names and defaults from the pages of one provider (AWS); other providers use other names. Nothing was tried in a real cloud, only the wrapping itself, on our own computer.

#### Chapter 9: Putting it together

| Lesson | Words | Visuals | Minutes |
|---|---|---|---|
| 34 Troubleshooting: a method | 3,584 | 17 | 32 |
| 35 The whole journey | 3,381 | 16 | 29 |

Lesson 34 is two minutes over 30: a method needs more than one case, and splitting it would part the method from its use. About 220 claims checked: 2 wrong (TCP repeats its first packet every second at the beginning, not with growing pauses; the TCP text of 1981 was not the first one), 8 imprecise, 2 without support; all corrected or removed. Beginner review: 23 points. Its best one: the second case (a wrong clock) was already told in lesson 28. It is now a hotel Wi-Fi with a login page, which we tested in our own small network. Not changed: the nine written steps beside the picture of the journey stay, although they repeat lessons 22 and 23 on purpose, and both ways to retell the story stay ("in three sizes" and "eight questions", which leads back to the lessons).

#### The whole course, read once from beginning to end

Two readers: one read lessons 1 to 19, the other 18 to 35, each line, and each opened the other half to check. A program also looked for sentences that appear twice and found only commands and fixed facts. 33 findings; 29 fixed. The important ones:

- **Contradictions:** the cake program was UDP in lesson 16 and TCP everywhere else; the CDN of lesson 32 and the cloud shop of lesson 34 had the same address; Nia had three addresses in the same café and two MAC addresses; a satellite's round trip was counted once instead of twice; Otto's own server had silently become a rented one; Nia's own hosts entry made it impossible for her laptop to see the CDN (she uses her phone now); Mallory came to a party that had not begun.
- **Wrong references:** six, for example "lesson 33" for CDNs, which are in lesson 32.
- **Repetition:** one drawing removed (the café in lesson 8, already in lesson 4) and five passages shortened to a reminder with the lesson number.
- **Not changed (4):** lesson 20 recalls in four sentences that TCP has no borders between messages (lesson 17); lesson 24 tells a guest's wait at a full door again, seen from her desk (lesson 21); lesson 23 keeps its drawing of the slow reader, because it shows the whole chain between two cities; the hang behind a tunnel in lesson 31 follows the same pattern as the one in lesson 15, now with a cause that can be repaired.

**A fault in the exporter, fixed with a test:** a text that begins with `? ` was exported without quotes (`platform/yamlx` `Marshal`). As a field, the file could not be imported again; in a list, its meaning changed without an error. The round-trip test found it with one line of lesson 17.

**The course now:** 35 lessons, 17 hours, about 123,000 words with everything inside the drawings, 1,200 sections, 550 visuals. The course map has five new connections (for example from routing to CDNs, and from load balancers to the cloud) and lost one that they made unnecessary.



#### The final gate of the third round (2026-12-25)

- **Go** (on `679a699`, no Go code changed since): `go vet` and golangci-lint clean, the whole suite green (38 packages).
- **Frontend** (on `ff64d21`): TypeScript and ESLint clean, Vitest 1,981 passed.
- **Playwright, whole suite, production build, budgets enforced:** 195 passed, 8 skipped (6 only take review screenshots, 2 need the storage profile and ran below), none failed.
- **Storage specs:** 5 passed against the local object store; the normal setup was restored after them.
- **Both production images** built from a clean clone of `ff64d21`.
- **Found and fixed by the gate:** (1) the export wrote a text that begins with a question mark without quotes, so it could not be read back (`yamlx`, with a test). (2) The lab page was over its weight budget (287 of 265 KB) since F21 brought the system picture and the charts; each lab now loads only its own parts (264 KB, [PERFORMANCE.md](PERFORMANCE.md) §3). The budget was not raised, so 1 KB is left.

### Not checked, not verified

- **No real beginner has read the course.** The readers were language models told to read like one.
- The counter for datagrams lost to a full buffer (`UdpRcvbufErrors`) is named without a citation of its own.
- The Python program and the main lab commands ran in containers on one Linux kernel, not on other systems.
- Not tried with a screen reader or on a real phone. The width of 390 px was checked in a desktop browser.
- The interface around the course can be Vietnamese; the course and the labs are English only.
- **A gap that is older:** the package validator accepts an unknown `architecture.shape` and an unknown lesson in a course map edge. The importer refuses the first; the second is dropped in silence. Not fixed here: it is not content.

### Try it

1. `docker compose exec api cybercompass migrate`, then `cybercompass content:hash-media` and `cybercompass content:import` (never `--force`).
2. Open `/courses/computer-networking-101`. Read first: *TCP: a reliable conversation*, *A packet arrives*, *The whole journey*.
3. The labs: `/labs/some-desks-see-each-other`, `/labs/small-pages-load-large-ones-hang`, `/labs/it-fails-only-sometimes`.
4. Screenshots, dark, local only: `docs/private/f34/after/` (labs) and `docs/private/f34/shots/` (lessons).

## Feature report: F33 Command line labs that are visual (2026-12-24)

**Branch `feature/f33-cli-labs`, from main `240a1ba`; not merged, waiting for the owner.** The rules are ARCHITECTURE §7.3 (task map) and §7.4 (declared systems); the decisions are D118 to D121.

### What changed

- **A task map for every lab (Part A, D118).** The list of boxes became a map of phases and tasks beside one open task with Previous, Next and "Next open task". State, type and importance are shown by icon, text and colour. The map scrolls by itself, the briefing folds away after the start, and on a phone the map is a bar that opens. After completion the map is the review: how you solved each task and why it mattered.
- **Commands that change things (Part B, D119, D121).** `linux-shell` can describe a system (variables, facts, commands with an output for each state, files that can be edited). The new task kind `state` passes when the system is right, whichever fix got it there; `discover` passes when something was found out. No tool is written in Go: `ip`, `systemctl`, `kubectl` and `gcloud` are data in the lab files. A lab may hold 40 tasks.
- **Seeing it (Part C, D120).** A system picture that names only what was discovered, outputs drawn as tables or charts, what each stage of a pipe passed on, Tab completion, "Did you mean", and "What do you want to do?".
- **Four labs (Part D):** `laptop-cannot-reach-the-internet` (beginner), `a-web-shop-is-down` and `a-release-breaks-the-orders-service` (intermediate), `a-sale-or-a-flood` (advanced). Each has phases, required and optional tasks, a picture, a review, at least two solutions and at least one tempting decoy. The sources are at the top of each file.
- **For authors:** the lab editor, its preview and validation, lab packages, LAB_AUTHORING_GUIDE (with a full example), CONTENT_AUTHORING_GUIDE and ADDING_AN_ENGINE cover all of it.

### Impact check (CLAUDE.md §5)

| Finding | Kind | What was done |
|---|---|---|
| `linux-shell` exists and is read-only | Duplicate if a second shell were added | Extended; a lab without a declared system behaves as before |
| §7.1: engines are pure, nothing runs | Possible conflict | Kept; the import scan and the replay still hold |
| D75: a changed scenario restarts attempts | Possible conflict | Task map fields, wording and the picture are left out of the breaking key |
| D28: every command runs on the server | None | Kept; Tab completion uses only the command list the learner may see |
| HANDOFF item 13: a popover could promise a flag the lab refuses | Answered | The helper lists only what the lab declares |

No migration, new dependency, environment variable or external origin.

### Choices, and the alternative to each

| Choice | Alternative not taken |
|---|---|
| Tools are declared in the scenario | One Go implementation per tool: every new lab would need a release |
| The map is a small list with drawn lines | `lib/graph`: unreadable at the width of the left column |
| A repaired system is judged by its state | Accepting listed commands: a right but unlisted fix would fail |
| The picture's parts are filled in only by discoveries | Showing the whole system: it would give the cause away |
| 40 tasks for every engine | Only for `linux-shell`: one more rule for authors, no gain |
| A file that alone tells something is kept until it was read | Letting it be deleted: a learner could be stuck and have to start again |
| Two repairs with one cause are one task ("remove everything that stops the shop's web server") | One task per repair: the titles gave the diagnosis away |

**Libraries looked at (CLAUDE.md §4):** [just-bash](https://github.com/vercel-labs/just-bash) (a real shell in JavaScript; D28 keeps commands on the server), [docopt.go](https://github.com/docopt/docopt-go) (parses one usage text, cannot say which part was wrong), [react-git-log](https://github.com/tomplum/react-git-log), `@gitgraph/react` and [react-path-tree](https://github.com/awesome31/react-path-tree) (drawn for commits or paths, no keyboard use). None fits, so the parser and the map are small code of our own. Not looked at: mvdan/sh, Cobra's suggestions, xterm.js.

### Checks

All on the final code (`66d5dd0`), 2026-12-24:

- **Go:** `go vet`, the whole suite and golangci-lint clean. Generated code and both guides are current.
- **Frontend:** `tsc` and ESLint clean, Vitest 1804 passed.
- **Playwright, whole suite, production build:** 194 passed, 2 skipped (they need the local storage profile). The first full run had used an API process built before the review fixes; this result is a second full run, against an API whose health showed this branch's current commit (`2e94eeb`, the same code as `66d5dd0`). An earlier run found one real bug, now fixed with a test: after "Start over" the old task panel stayed beside the new one.
- **Labs:** all nine replay (`content:check-labs`): every solution passes, every decoy fails. The five older labs are identical in the golden test, and the attempts in progress on four of them in the dev database are unchanged.
- **Leaks:** every answer of the server on the way through each new lab is searched for undiscovered sentences and for `why`; the browser test repeats it.
- **Packages:** the four new labs and an older one leave as a package and come back identical; the older example package still imports.
- **Accessibility:** axe on the main screens, one lab operated from the keyboard alone; no sideways scroll at 390, 768, 1408 and 1920.
- **Speed:** a command in the largest lab takes 2 ms on the server.
- **Production images:** both build from a clean checkout.
- **Merged with F32 and F21** (`a1bff05`, pushed as `integration/1.4.0`): Go vet, the whole suite (38 packages) and golangci-lint clean, all nine labs, guides current, `tsc` and ESLint clean, Vitest 1812 passed, storage specs 5 passed, both production images built. Playwright: 186 passed, 8 skipped (storage), 2 failed because files written into `backend/content` during the run restarted the API; both specs passed when run again.

### Not checked

- The production deployment, and labs on a real phone or with NVDA or VoiceOver (axe, the keyboard and the live regions were tested in Edge).
- **Google Cloud, on the pages themselves.** Some official pages could be opened and some could not; for those, only what a search engine quotes was read (the lab file lists which is which). No page shows what gcloud prints after a change, so the lab no longer imitates it (below).
- **Sample outputs** of `ping`, `nmcli`, `dig` without an answer, `ss`, `df` and a failing `nginx -t`, and the messages of `pkill`, `killall`, `nmcli device reapply` and `nmcli device connect`: the manuals confirm the commands and options but print no sample.

### After the owner's review (2026-12-24)

**Now works, and was only explained before:**

| Lab | Fix |
|---|---|
| Web shop | Apache on port 8080 or 8081 through `ports.conf`, applied by restart, reload or stop and start. Two servers never share a port, whichever comes second. The task "survives the next restart" accepts it too |
| Web shop | `nginx -tq` (nothing when the test passes); `service <name> start`, `stop`, `restart`; `systemctl enable --now nginx`; `pkill`, `killall`; `kill -15`; a `ports.conf` written anew, whatever stands around its `Listen` line; `listen 80 default_server;`; `root /var/www/shop/;` |
| Laptop | `ping -c N` prints N replies, 1 to 20; router and name server in one `nmcli connection modify`; `nmcli device reapply` and `connect`; the short `ip r add`, `replace`, `change`; `ip route del ... dev wlan0`; `ip link set dev`; `service NetworkManager restart` |
| Orders | Settings added with `kubectl set env` show in `--list`, in `describe` and go away with `rollout undo`; `DB_HOST` as the address of the database service, which the lab had wrongly called harmful; every command also in the form `deploy orders` |
| Flood | `--max-instances=27`, the number the notes work out to, and 35; `--max`, which Google recommends for a whole service |

**Common right fixes that still get only an explanation:**

| Lab | Not simulated |
|---|---|
| Web shop | `kill -9` (systemd may start apache2 again after it, which we could not confirm); `apachectl` and `apache2ctl` (listing them would name apache2 before the learner finds it); `service <name> status` and `reload`; `systemctl mask apache2`; `apt remove apache2`; `nginx -s reload`; `systemctl reload-or-restart`; two services in one command; `fuser -k 80/tcp`; two commands joined by `&&` or `;`; `Listen` with an address, or on another port than 80, 8080 and 8081 |
| Laptop | `nmcli connection modify office ipv4.method auto`; `nmcli connection down` and `up`; two name servers at once; `ip route ... metric N`; `nmtui`; `route add default gw`; `dhclient`; `systemd-resolve` |
| Orders | `kubectl edit`, `apply` and `patch`; two settings in one command, and removing one (`DATABASE_HOST-`); 1 or 3 copies; `--to-revision=2` (3 always works, also when real kubectl would skip it or no longer have it); `set env` with `-c` |
| Flood | A rule at another priority than 1000; an interval other than 60 seconds; a limit on `request.query` or with a referer; counting by `XFF-IP`; `--ban-threshold-count`; a reCAPTCHA redirect; changing the default rule; other numbers of instances |

**Google Cloud, what changed in the flood lab:**

- *Confirmed and kept:* `request.path` with `startsWith`, `matches` and `contains`; `origin.region_code`; `gcloud logging read --limit` and `--freshness`; `--no-preview`; the rate limit options; the log fields and `resource.type`; suggested rules only with Cloud Armor Enterprise.
- *Reworded:* every message that looked like gcloud's own (`Updated [https://www.googleapis.com/...]`, `ERROR: (gcloud...)`, `Listed 0 items.`) is now in the lab's plain words, and the briefing says so. `describe` says that its short form is the lab's own.
- *Corrected:* the maximum of instances limits the cost, but a spike can pass it for a moment; Adaptive Protection needs at least an hour to learn; `--enforce-on-key` is no longer called required, the lab asks whom to count.
- *Added:* `--freshness` is one day when left out; what `ALL` means.
- *Removed:* `--no-enable-layer7-ddos-defense`, which no page confirmed.

### Independent review

**The whole branch:** no critical finding, 9 important, 23 minor. **All 9 important ones are fixed**, and of the minor ones M17, M18, M19 and M20 after the owner's review (above).

**The changes after the owner's review:** no critical finding, 8 important, 10 minor. **All 8 important ones are fixed**, each with a test: the toolbox named apache2 from the start (`apachectl`); a `ports.conf` written anew was refused; "Remove everything that stops the web server" passed while nginx wanted a port that was taken; a failed start of apache2 did not say why; `rollout undo` went back two steps after an ordinary setting; undo lost or invented settings; the settings list and the logs disagreed after a change of image; a setting with a line break passed the 40-line limit. Eight of the minor ones are fixed.

**Not fixed:**

1. **The leak test** plays solutions, decoys and repairs-first, not every possible order; ARCHITECTURE says exactly that.
2. **`rollout undo --to-revision=3`** always works, also when real kubectl would skip it or no longer have that revision.
3. **The validator** does not refuse `{{#name}}` in the text of a file that a command writes.
4. **apache2's status** keeps its process number after a restart, and `rollout history` shows at most one new revision.

### Known limits

- A fact about a file looks for text, so an unusual way to break `shop.conf` can go unnoticed.
- The flood lab simulates one rule, at priority 1000, counted per minute.
- On a phone the system picture scrolls sideways.

### Screenshots (dark, local: `docs/private/f33/a/`)

Task map: `network-1-start-*`, `network-2-halfway-*`, `network-5-complete-*` at 390, 768, 1408 and 1920. System picture before and after the fix: `network-1-start-*` or `network-4-broken-*`, and `network-5-complete-*`. The other labs: `shop-*`, `release-*`, `flood-*` at 390 and 1408.

### Try it

1. `git switch feature/f33-cli-labs`, `docker compose up -d`, `docker compose exec api cybercompass content:import-labs`, `npm run dev` in `frontend/`.
2. Open `/labs/laptop-cannot-reach-the-internet` and start it. Type `ip a`, then `ip route`: the router appears in the picture.
3. Choose "What do you want to do?", search "change the router", and put the command in the terminal.
4. Break something: `sudo ip link set wlan0 down`. The picture and the consequence show it; `sudo ip link set wlan0 up` undoes it.
5. Finish the lab, then choose tasks in the map to read the review.
6. In the admin, open Labs, then a new lab, to see the task map fields, the system as JSON, and the preview.

### Deploy notes

- **Migrations, configuration, edge, storage, jobs:** not applicable.
- **Release task:** `cybercompass:release` imports the four labs; labs changed in the admin are left alone (D73).
- **By hand:** nothing. Attempts in progress on the five older labs go on: their definitions are byte for byte the same in the golden test.

## Feature report: F21 Reuse identical images on zip import (2026-12-24)

**Branch `feature/f21-reuse-images`, from main `240a1ba`; not merged, waiting for the owner.** The rule is ARCHITECTURE §6.9 "Images"; the decision is D123.

### What changed

- An image in a package with the bytes and the alt text of a stored one is that image, whatever its name in the zip. A course exported and imported back unchanged writes no draft and stores no image.
- `lesson_media.content_sha256` (migration `00007`, additive, indexed) holds the SHA-256 of the stored file. Every place that stores an image sets it, and `content:hash-media` fills older rows; `cybercompass:release` runs it after the migrations.
- A stored image is no longer put through the upload's size rules on its way back in: a 4000 x 100 banner is stored 1600 x 40, and its own export was refused.
- An import never changes the alt text of a stored image. The same bytes with another text are stored as a second image, so a new description reaches learners only when the draft is published. That second image keeps the stored bytes: it is not checked as an upload nor encoded again.
- `content:hash-media` prints what it did also when a storage error stops it.

### Impact check (CLAUDE.md §5)

| Finding | Kind | What was done |
|---|---|---|
| `documents.FileMediaUUID` already gives an image one id per path and bytes (D56) | Extends it | Kept for new images and for content files |
| `content:check-media` already reads every row and file | Extends it | The new command sits beside it and lists missing files the same way |
| Neither F32 nor F33 has a migration | None | `00007` is free |

**Libraries:** none needed; SHA-256 is in the Go standard library. No new dependency or setting.

### Choices, and the alternative to each

| Choice | Alternative not taken |
|---|---|
| Of several rows with the same bytes and text, the one the file is named after wins, then the one the same path made before, then the oldest | Always the oldest, as the plan said: such rows would swap ids on a round trip |
| **Owner, 2026-12-24:** a row is reused only when the alt text is the same too | The package's text wins, as the first plan said: it reached published pages at once, and `content:import` undid it for images from content files |
| Only the raw bytes are compared, as the plan said | Comparing the converted image too: it would also recognise a PNG that was uploaded before |

### Checks

2026-12-24, on a copy of the development database, so the shared one has no change. **On the final code (`8f8fadd`, tests `d977f58`):** the Go suite, `go vet` and golangci-lint, and with the local S3 storage (`E2E_STORAGE=1`) the storage, content-packages, lab-packages and uploads specs: 5 passed. There `content:hash-media` lists a file that is missing and stops, naming the file, when the storage is down. The other lines ran on `1aeee72`; the code after it changes only what happens to a stored image with another alt text, and the report of a stopped run.

- **Go:** generated code and guides are current. The new tests failed before the code.
- **Frontend:** TypeScript and ESLint clean, Vitest 1,736 passed.
- **Playwright, whole suite:** 183 passed, 8 skipped (2 need the local storage profile, run above; 6 only take review screenshots), against an API whose health showed `1aeee72`.
- **The case of F20, on real content:** Computer Architecture 101 (19 lessons, 74 images) exported and imported back: no draft and no image row changed. The same round trip with 1.3.0 wrote 19 drafts and 74 images.
- **Migration:** 254 ms on the copy; 276 images hashed, a second run changed nothing.
- **Rollback:** 1.3.0 on the migrated copy ran its content import, an export and a package import.
- **Production images:** both build from a clean clone.

### Independent review

**First version:** no critical findings, 4 important, 7 minor. Fixed: this report was missing; two descriptions of one image could collapse into one; an import could change the alt text on published pages (the owner's choice above); stored banners were refused; every reused image was converted again for nothing; a storage error did not name the file; two sentences in the docs were not exact; names and a comment.

**Final version with the alt text rule (2026-12-24), two rounds:** no critical findings, 3 important, all fixed. A known image with another alt text went through the upload checks, so a stored banner was refused and a second encoding hid the image from the next import. Two rules had no test that fails without them: which of several equal rows a package gets, and that a corrected alt text in a later zip makes a new image. Each now has one, checked by removing the rule.

**Not fixed, or fixed in part:**

- **Images uploaded while a release runs** have no hash until the next release, or until the job runs with `--args=content:hash-media` (now in DEPLOYMENT_GCP).
- **A storage error during `content:hash-media` stops the release** before the content import. Running the release again continues where it stopped.
- **Every image in a zip is read once more** to compute its hash, also images that nothing names.
- **Older than F21:** an image whose file is written back from a package keeps its recorded size and dimensions; two imports of the same new zip at the same moment could remove each other's image file; a broken block that names an image outside `payload.media` still gets a draft on a round trip.
- **A new image that a zip holds under two names** is still stored as two images (§6.9 says so).
- **A package lesson can share an image with a content file**, and `content:import` still updates that image's alt text from the file.
- **An image stored from a package and then lost from the disk:** if a content file names the same path and bytes, `content:import` can refuse it ("no longer converts"). Very unlikely.
- **`content:hash-media` stopped by an error** prints its counts first and the error after them, which can look finished for a moment.
- **Without a test:** an image inside a broken block.

### Not checked

- The backfill on real Cloud Storage. It was tried on the local S3 storage (above).
- Nothing was deployed. There is no change to a screen, so there are no screenshots.

### Try it

1. `git switch feature/f21-reuse-images`, then `docker compose restart api worker scheduler`.
2. `docker compose exec api cybercompass migrate`, then `docker compose exec api cybercompass content:hash-media`. This changes the shared development database: one new column, no content.
3. Admin, Courses, Computer Architecture 101: "Export course package", then "Import package" with the same file. Every lesson is unchanged, and none gets a new draft.

**Deploy notes:** nothing by hand; the release job runs the migration and the hashes. Rolling back to 1.3.0 is safe: the column can be empty, and the older code does not use it. Images it stores have no hash until the next release.

## Feature report: F32 A smaller course overview (2026-12-24)

**Branch `feature/f32-smaller-overview`, from main `240a1ba`; not merged, waiting for the owner.** The rule is ARCHITECTURE §6.9 "Course overview"; the decision is D122.

### What changed

- **One chapter in full.** `GET /admin/content/courses/{id}/overview?chapter=<n>`, `content:package overview --chapter <n>`, and an "Overview" link beside each chapter on the Courses page. The other lessons are titles and objectives.
- **Every overview says more:** the address of each source, and `keep` (`used_by_exercise`) on a section that a graded exercise uses, so an author knows it cannot be removed. No question, option or answer is in it. A source keeps its note, so "needs verification" is not lost.
- The AI guide tells a chatbot what a chapter overview is, what `keep` means and when to ask for another chapter.

| Computer Architecture 101 | Characters |
|---|---|
| Whole course, 1.3.0 | 414,972 |
| Whole course now (with addresses) | about 465,000 |
| One chapter | 62,000 to 95,000; chapter 5, with five long lessons, 139,000 |

### Impact check (CLAUDE.md §5)

| Finding | Kind | What was done |
|---|---|---|
| §6.9 said the overview never reads the exercise tables | Conflict, named in the approved plan | The rule changed first: it may say that a section is used, nothing else |
| The query for referenced sections exists (D30) | Duplicate if written again | Reused; the module may already read that table |
| Packages number chapters by their place in the course (D117) | Possible conflict | The same numbering |

No migration, dependency, configuration or content change. No library applies: this shapes our own data.

### Choices, and the alternative to each

| Choice | Alternative not taken |
|---|---|
| Terms of other chapters stay, as names only (64,000 characters become about 29,000 or less) | Cutting them: a chatbot would explain them again |
| The whole-course overview stays the default | Making a chapter the default: it would change what the existing button and command give |
| `sources` in the JSON became `{label, url}` | A second field beside the labels: two lists to keep in step. Only chatbots read this JSON |
| Chapter 5 is not cut further | Dropping gists or sections: "in full" is the approved scope |

### Checks

On the final code (`3f6cc7a`): `go vet` and the whole Go suite pass; golangci-lint 0 issues; generated code and both guides are current; TypeScript and ESLint clean; Vitest 1,736 passed; Playwright 189 passed and 2 skipped (the storage specs, which need the local storage profile), against an API whose health showed `3f6cc7a`; both production images build from a clean clone.

### Independent review

No critical findings; two important and ten minor. Fixed: a source's note ("needs verification") was dropped, so a chatbot could cite an unchecked page as checked; the AI guide did not say that the overview has source addresses; `keep` had no JSON name in the guide; a published lesson with unpublished changes looked finished in the list of other chapters; brackets in a label or address could break a link; a course with no chapters answered "a number from 1 to 0"; the leak test looked only at prompts and at escaped JSON; missing tests; the JSON shape change was not in the CHANGELOG.

**Not fixed:**

- The command that finds the sections exercises use also runs for lessons shown only as titles. It is one indexed query per lesson, and leaving it out needs another parameter.
- The command line reads `--chapter 0` as the whole course (its help says so); the API refuses 0.
- The command line's `--chapter` has no test of its own. It calls the same function as the API.
- A gist can show the text of an ungraded `knowledge-check`, as before F32. The documents now say "no exercise question or answer" instead of "no question".

### Not checked

- How a real chatbot works with a chapter overview.
- Production: nothing was deployed. No migration, setting or manual step is needed.

### Screenshots (dark, after)

`docs/private/f32/courses-1280.png` and `courses-390.png`: the "Overview" link beside each chapter.

### Try it

1. `git switch feature/f32-smaller-overview`, then `docker compose restart api worker scheduler`.
2. Admin, Courses, Computer Architecture 101: choose "Overview" beside chapter 5. A Markdown file downloads.
3. Give the file and the AI guide to a chatbot and ask for a change to one lesson of that chapter.
4. The whole course is still the button at the top of the course. On the command line: `docker compose exec api cybercompass content:package overview --course computer-architecture-101 --chapter 5 --as <admin email>`.

## Release 1.3.0: deploy notes (F27 to F31)

- **Migration:** `00006` only, additive. **Rehearsed 2026-12-24** on a copy of the development database (89 lessons, 944 sections) taken back to the 1.2.0 schema, which was identical to a fresh 1.2.0 database. It took 35 ms while the 1.2.0 API kept answering, and marked exactly the visible lessons and those the hidden-lessons query lists.
- **Rollback:** 1.2.0's whole Go suite passes on the new schema. The 1.2.0 API and worker, on the migrated copy, gave the same 211 answers as before and could publish, bulk publish, archive, enrol, complete a lesson and submit an exercise. **One limit:** a new lesson published while 1.2.0 runs again is not marked, so 1.3.0 announces it later, a second time.
- **Configuration, storage, content files, dependencies:** nothing new.
- **By hand:** the checklist in [DEPLOYMENT_GCP "Deploying 1.3.0"](DEPLOYMENT_GCP.md#deploying-130).

## Deployment checks not confirmed yet

The app is deployed: 1.2.0 is live on GCP. These checks need the real deployment, and the owner has not confirmed them yet. The steps are in [DEPLOYMENT_GCP.md](DEPLOYMENT_GCP.md); only the owner ticks them off here.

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
