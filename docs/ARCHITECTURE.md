# Architecture

> **The backend is Go** (F8, finished with Phase 12; D82 to D89; the PHP version is kept only at the git tag `php-final`). D1 to D81 below record decisions made before F8; where one names a class, command or file of the first backend implementation, D82 to D89 and the sections above say what runs now.

## 1. System overview

```mermaid
flowchart LR
  subgraph Browser
    UI[Next.js app<br/>React, TanStack Query]
  end
  subgraph Web["web service (Next.js, Node)"]
    RSC[Server Components<br/>public pages]
  end
  subgraph API["api service (Go, one static binary)"]
    R[/api/v1 routes/] --> M[Modules<br/>handler, service, store]
    M --> DB[(MySQL 8.4)]
    M --> Q[[Queue: jobs table]]
    W[worker] --> Q
    SCH[scheduler] --> DB
    M --> S3[(Object storage<br/>S3 / local disk)]
  end
  UI -- "fetch, credentials: include<br/>session cookie" --> R
  RSC -- "public GETs (internal token)" --> R
  W -- mail --> MAIL[SES / Mailpit]
```

There are two independently deployable applications in one monorepo:

| App | Path | Runtime | Responsibility |
|---|---|---|---|
| Frontend | `frontend/` | Next.js (App Router), Node 22 | UI, routing, i18n, client state, rendering visuals and lab simulations |
| Backend | `backend/` | Go 1.27, one binary (`cybercompass`) with subcommands `serve`, `worker`, `scheduler`, `migrate`, `content:*`, `cybercompass:*` | Auth, business rules, scoring, roadmap generation, persistence, notifications, lab engines, content packages |

The frontend contains no business rules such as scoring, unlock logic or progress completion. It renders what the API returns. The only logic duplicated on the client is form validation for UX, and the server validates again as the authority.

## 2. Repository layout

```text
CyberCompass/
├── frontend/              Next.js app (independent package.json)
├── backend/               Go module (cmd/cybercompass, internal/<module>, contracts/, migrations/, content/)
├── infrastructure/
│   ├── docker/            local MySQL initialisation
│   └── aws/               config, JSON templates and scripts for AWS (D44; no app code)
├── docs/
├── docker-compose.yml     local dev: mysql, mailpit, api, worker, scheduler, web
├── docker-compose.prod.yml  the production images, run locally (Phase 7 Part F)
├── .env.example           compose-level variables only
└── README.md
```

## 3. Backend architecture

### 3.1 Module layout

One Go package per business domain under `backend/internal/`, each owning its HTTP handlers, services, SQL (sqlc) and tables (`internal/app/archtest/tables.yaml`). The authoritative description, with the rules every module follows, is [backend/CLAUDE.md](../backend/CLAUDE.md); the modules are `system`, `auth`, `profile`, `catalog`, `careers`, `blog`, `search`, `learning`, `progress`, `assessment`, `roadmap`, `notifications`, `labs`, `admin` and `content` (blocks, importer, authoring, packages, transfers, course maps), over `internal/platform/*` (config, db, httpx, auth, ratelimit, queue, schedule, mail, storage, imaging, i18n, events) and the data-only `internal/shared`. `internal/app` is the composition root.

### 3.2 Layer rules

| Layer | Does | Doesn't |
|---|---|---|
| `openapi.yaml` + generated server | The module's contract: paths, request and response schemas, access (`security`) and limits (`x-rate-limit`); every request is validated against it before the handler runs | Business rules |
| Handler (`http.go`) | Maps the generated request to one service call and the result to the response type | SQL, business rules |
| Service | One use case, in a transaction when it writes several rows; raises events after the commit; enqueues jobs in the causing transaction | HTTP types |
| Store (`queries/*.sql`) | The module's own tables | Business rules |
| `deps.go` | The interfaces the module needs from other modules, implemented in `internal/app` | |
| Policy | Ownership and visibility (another user's record is a 404) | |

Cross-module side effects use **domain events** (`LessonCompleted`, `AssessmentSubmitted`, `MilestoneReached`) from `platform/events`, payloads in `internal/shared/events`, listeners registered in `app.listen`. Modules never import each other (`archtest` fails the build).

### 3.3 Error handling

Every error is `application/problem+json` with issue codes (D85, [API_SPECIFICATION.md](API_SPECIFICATION.md#errors-go-d85)); services return `*httpx.Problem`. Stack traces never reach clients; panics are logged and answered with a 500.

## 4. Authentication and authorization

**Decision (D84): opaque database sessions in an `HttpOnly` cookie.**

- Login sets the `cc_session` cookie: a random token whose SHA-256 is the `sessions` row; `HttpOnly`, `Secure` (in production), `SameSite=Lax`. JavaScript never sees a token. "Remember me" is a 30-day sliding session.
- **CSRF:** Go's `http.CrossOriginProtection` with the frontend origins (`CORS_ALLOWED_ORIGINS`) as the trusted origins; there is no XSRF cookie and no 419.
- Password reset: a single-use token (hashed in `password_reset_tokens`), sent by queued mail, linking to the frontend route `/reset-password?token=…&email=…`.
- **Constraint:** the frontend and the API must share a registrable domain (for example `app.example.com` and `api.example.com`; `SESSION_DOMAIN` is the parent). Locally this means `localhost:3000` and `localhost:8000`.
- **Route protection on the frontend:** the `(app)` route group is wrapped in `RequireAuth`, which asks `GET /api/v1/me` and redirects guests to `/login?next=…`; `next` only accepts same-site paths. The API gate (`security: sessionCookie` in each operation, enforced by `platform/auth.Gate`) is the real check.
- **Brute force:** login locks an email and address pair for 60 s after 5 failures; register is limited to 10 per hour per address; password endpoints to 5 per minute. Account-guarding limits are stored in MySQL (`rate_limits`), throughput limits are in memory per instance (D86).
- **Session hygiene:** a password change, a password reset (also admin-triggered), a suspension and a role change revoke every session of the user (`auth.Service.RevokeSessions`).
- **Rate limits:** `login` 20 a minute per address on top of the lockout, `password` 5 a minute, `api` 120 a minute per user, `admin` 120 a minute, `uploads` 10, `search` 60, `lab-actions` 60. The full table is in [SECURITY_REVIEW.md](SECURITY_REVIEW.md#rate-limits).
- **Client addresses:** the API trusts only `TRUSTED_PROXIES` (the ALB's subnets) and only `X-Forwarded-For`, so the per-address limits see the real client and a forged header changes nothing (SECURITY_REVIEW S9). The Next.js server identifies its public reads with `INTERNAL_API_TOKEN` so they skip the per-address limit (S8).
- **Production preflight:** `cybercompass cybercompass:preflight` refuses an unsafe production configuration (HTTPS addresses, CORS, Secure cookies, session domain, internal token, trusted proxies, mail, S3 disks, demo passwords, logs); the release task runs it before every deployment (SECURITY_REVIEW S2).
- **Roles:** `learner` and `admin`, an enum column on `users`; it changes only through `auth.Service.ChangeRole` (admin route) or `cybercompass:make-admin` (D16).
- **Admin console (D16):** `/api/v1/admin/*` operations declare `security: adminSession` and `x-rate-limit: admin` in the contract. An admin cannot demote or suspend themselves, and the last active admin cannot lose access (the active admin rows are locked inside the transaction). Every mutating admin action writes an append-only `admin_audit_logs` row in the same transaction through `admin.Service.Record`, with secrets stripped from `changes`. Admins never see or set passwords; they can only trigger the standard reset email. The frontend `(admin)` route group is wrapped in `RequireAuth` and `RequireAdmin`, which shape the interface only.
- **Suspension:** a suspended account is refused at login (told so only after the correct password); suspending revokes its sessions, and a request that still arrives as a suspended user is refused.

## 5. Frontend architecture

```text
frontend/src/
├── app/                    routes only: layouts, pages, loading/error boundaries
│   ├── (marketing)/        landing, public careers and courses
│   ├── (auth)/             login, register, forgot/reset password
│   └── (app)/              authenticated shell: dashboard, roadmap, learn, labs, profile
├── components/
│   ├── ui/                 shadcn primitives, restyled with tokens
│   ├── layout/             header, app shell, footer
│   └── shared/             cross-feature pieces (EmptyState, Measured, StatusChip)
├── features/<feature>/     components/, hooks/, api.ts, types.ts per feature
├── lib/                    api client, query client, utils, env
├── i18n/                   next-intl config, messages/en.json, messages/vi.json
├── styles/                 tokens.css, globals.css
└── (types live per feature: features/<feature>/types.ts)
```

- **Data fetching:** public pages (landing, course detail, careers) are Server Components using `serverGet` (`lib/api/server.ts`), revalidated every 60 s, through `INTERNAL_API_URL` when the API has a private address. Signed-in state on those pages (enrolled, favorited, lesson status) loads separately on the client, so the public HTML is the same for everyone. Authenticated pages are client components using **TanStack Query** through a single `apiClient` (base URL from `NEXT_PUBLIC_API_URL`, `credentials: 'include'`, XSRF header, envelope unwrapping, typed errors). No component calls `fetch` directly.
- **Types:** the backend publishes an OpenAPI document (generated by **Scramble**, browsable at `/docs/api` in local development only). The frontend's types are written by hand per feature (`features/<feature>/types.ts`), next to the API calls that use them, and checked against the API by the feature and end-to-end tests. (Generated types, the original plan, were not adopted: the hand-written ones are smaller and document intent.)
- **State:** server state lives in TanStack Query. The only global client state is the theme (`next-themes`) and transient UI state such as the exercise draft. No Redux, and no Zustand unless a real need appears.
- **i18n:** **next-intl**, with the locale stored in a cookie and synced from the user's saved preference. There is no locale prefix in URLs (assumption: SEO for a second locale is not a goal). Every user-facing string lives in `messages/*.json`.
- **Visuals:** lesson diagrams are static SVG from `lib/graph` (dagre layout, D23); the roadmap graph and knowledge map use the same approach, with HTML nodes over SVG edges (D27; no React Flow); dashboard charts are our own SVG components in `lib/charts` (D32; no Recharts); Motion animates state transitions. 3D runs only in the sandboxed Three.js runtime (D22; no React Three Fiber), which loads when a 3D block scrolls near.

## 6. Personalization engine

Rule-based, deterministic and documented, so a learner can see why a node was recommended.

### 6.1 Assessment scoring

- Each question has a domain and a difficulty of 1, 2 or 3. The **weight is the difficulty**.
- For a domain: `earned` is the sum of the weights of its correctly answered questions and `possible` the sum of the weights of **all** its questions in the attempt, answered or not. `domain_score = earned / possible × 100`, **rounded half up to a whole percent** (5 of 9 is 56).
- Unanswered questions count as incorrect once the attempt is submitted (they stay in `possible`).
- Bands: **gap** below 40, **developing** from 40 to 74, **strength** from 75 up.
- The overall score uses the same formula across all questions of the attempt (it is not an average of the domain scores). It is stored on the submitted attempt as `score_percent` and never changes.
- **The snapshot.** Submitting stores, with the attempt, its per-domain figures (`earned`, `possible`, `correct`, `answered`, `total`, `score`, `band`, with the domain's name) and its review (each question's text, code, domain, difficulty, the learner's option, and for wrong or unanswered questions the correct option and the explanation). Past results, the history and the roadmap's scores read the snapshot and never recompute from the questions, so editing, re-weighting, moving or archiving a question never changes a submitted attempt. Only the next steps look at the courses as they are now. An attempt submitted before snapshots existed gets its snapshot built once, from the questions as they are then, the first time it is read.
- Counts shown with every score: `earned`, `possible`, `correct`, `answered` (questions with a chosen option), `total` (questions).
- The result page shows the formula and the counts per domain. For questions answered wrongly (or left unanswered) it shows the correct option and the explanation; correctly answered questions only show that they were correct (D26).
- The bank is fixed (5 questions per domain, difficulties 1, 1, 2, 2, 3). This is a transparent questionnaire, not an adaptive or AI assessment, and the UI says so.

**An attempt** (`/assessments/{slug}/attempts` and the routes under `/assessment-attempts/{id}`):

1. Starting draws the assessment's active questions (an assessment with none is 404: there is nothing to take), in bank order, into the attempt as unanswered rows, so the attempt keeps its own question set when the bank changes later. A learner has at most one open attempt per assessment: starting again returns it (200) instead of creating another (201); two requests racing return the same attempt.
2. Saving an answer (autosave) stores one chosen option, or clears it with `null`. 404 for a question the attempt did not draw; 422 (`option_id`) for an option of another question; 409 once the attempt is submitted. Saves and submission are serialised, so no answer lands after scoring.
3. Submitting marks every answer correct or not, stores the overall score and the submission time in one transaction, and raises `AssessmentSubmitted` after the commit. 409 if already submitted; the result of an open attempt is 409 too.
4. Another learner's attempt is 404 on every route.
5. The learner's **latest** attempt is the submitted one with the newest `submitted_at` (ties: the highest id). The roadmap and the knowledge map use it.

**Result lists.** `strengths` and `gaps` are the domains in the strength and gap bands, in curriculum order. `next_steps` recommends the introductory course of weak domains: gap domains first, then developing ones; within a band the learner's areas of interest come first, then the lowest score, then curriculum order; at most 3; a domain with no published course is skipped; the *introductory* course of a domain is its published course with the lowest difficulty, ties by the oldest (lowest id). Strength domains get none.

### 6.2 Roadmap generation (✅ Phase 4, `roadmap.Plan`)

Input: the learner's career goal (its template: topics in stages) and the domain scores of the latest submitted assessment attempt.

For each topic in the career template, in order:

| Condition | Node recommendation | Reason shown |
|---|---|---|
| Domain score ≥ 75 and the topic's level ≤ 2 (intermediate) | `review`: optional | "You scored 82% in Networking" |
| Domain score below 40 | `required`, with the domain's foundation topics inserted before it when they are missing | "Networking is a gap (31%)" |
| Otherwise | `required` | "Needed for SOC Analyst" |

- **Foundations:** a domain's lowest-level topics, counting only topics that have a lesson learners can see. They are inserted only when the gap topic sits above that level; a gap in a foundation topic itself inserts nothing. An inserted topic goes into the same stage, just before the topic that needed it, after any of its own missing prerequisites (a topic's prerequisites are placed first, in id order, recursively); its reason is "Foundation for <topic>". A topic is never placed twice.
- **Order:** stages ascend; inside a stage topics keep the career template's order, with inserted foundations before the topic that needed them. `position` counts from 1 inside each stage.
- **Scores used:** the learner's latest submitted attempt (§6.1), one score per domain. A domain without a score (no question in it) is treated as having no assessment.
- **Left out:** topics with no lesson a learner can see; a gap topic that is left out inserts no foundations either. A career without a published template topic that has lessons produces an empty path (it is still a version).
- **No assessment:** every topic is `required`.
- **Generating** needs a published career goal (422, issue `career_required` on `career`, if there is none) and runs in one transaction that locks the learner, archives the active version and stores the next one (`version` = highest + 1, from 1). It returns the new path with 201.
- **Versions:** the path is a snapshot (`learning_paths`, `learning_path_nodes`), so it stays stable while the learner works through it. Only `POST /learning-path/generate` creates a version (D26); it archives the active one in the same transaction. A unique index on a generated column keeps one active path per learner. Progress lives in `lesson_progress` and is never copied, so it carries over.
- **Out of date:** the path reports `career_changed` when the goal has a career and it differs from the path's, and `new_assessment` when the learner's latest submitted attempt is not the one the path was built from (including a path built without one). The learner decides when to update.
- **Other goal fields:** areas of interest order the assessment's next steps within a band; the weekly study time gives the estimate (remaining required minutes ÷ weekly minutes, rounded up to weeks); the self-rated level is shown beside the result and never affects scoring or generation.

### 6.3 Node status (computed on read, never stored; `roadmap.Status`, used by the roadmap progress and the knowledge map)

- **completed:** every required lesson in the topic is completed (all its lessons, if none is marked required). A topic whose lessons were all archived after generation counts as completed, so it never blocks the next one.
- **in_progress:** at least one lesson started or completed.
- **available:** every prerequisite topic that is part of the path is completed or marked `review`. Prerequisites outside the path are not part of the plan and are ignored.
- **locked:** otherwise. Locking is guidance: the lessons themselves stay open.

- **Required lessons of a topic:** the lessons of the topic marked required; when none is marked, all of them. A topic's `percent` is its completed required lessons over its required lessons, rounded half up (a topic without lessons counts 100).
- **On the knowledge map** a topic is available once every prerequisite topic that is on the map is completed (there is no plan, so `review` opens nothing). The map lists the topics that have a lesson learners can see, by domain position, level and id. A domain's completion counts the distinct required lessons of its topics; its score and band are the latest assessment's (null before the first).

Completion counts the required lessons of `required` topics only, each lesson once even if two topics share it (the knowledge map's domain completion does the same); the path's `completion_percent` is `completed / total` of those, rounded half up (0 when there are none). The estimate is the minutes of the remaining ones; `weeks` is that over the goal's weekly minutes, rounded up (null without a weekly goal). The next lesson is the first unfinished lesson (any lesson of the topic, required or not) of the first open `required` topic, else of the first open `review` topic.

Lesson completion rule (D31, the lesson completion in `learning`): the learner marks the lesson complete at its end (the client reports time on page, capped at 4 hours per visit); a lesson with an exercise is completed instead by a passing attempt (score at or above `pass_percent`), in the same transaction as the attempt, and `POST /complete` returns 422 until then. Completions recorded before the exercise existed stay. Completing the last lesson of an enrolled course stamps `enrollments.completed_at` once.

### 6.4 Lessons, exercises and learning activity (the rules, written down for F8 Phase 4)

These rules complete D31 and D33; the Go tests in `internal/learning` and `internal/progress` are derived from them.

**Who sees a lesson.** A learner sees a lesson that is published in a published course (the visibility rule of D19). Anything else is 404, for every lesson route.

**Starting.** `POST /lessons/{slug}/start` creates the learner's progress row (`started`) the first time and changes nothing after. `LessonStarted` is raised whenever a learner's progress row for the lesson is created, whichever action creates it (starting, completing by reading, or an attempt), so every lesson a learner touches has exactly one `lesson_started` activity.

**Practice questions are not exercises.** A `knowledge-check` block holds one to three ungraded questions; their answers ship with the lesson, and they never count toward completion, progress, activity or the assessment, and are never reused as exercise or assessment items.

**Enrolment is not required.** Starting or completing a lesson, and passing its exercise, work for any visible lesson whether or not the learner is enrolled in its course; completing never enrols. An existing enrolment is stamped complete when its course is finished (below).

**Completing by reading.** `POST /lessons/{slug}/complete` with `time_spent_seconds` (0 to 86,400; the server counts at most 4 hours, 14,400 seconds, per call):

1. If the lesson has an exercise (an exercise with at least one active question) that the learner has not passed, and the lesson is not already completed, the answer is 422 with the issue `exercise_required` and nothing changes.
2. Otherwise the counted seconds are added to the lesson's study time. The first completion sets `completed` and `completed_at`; a later one keeps them.
3. After every completion is saved, an enrolment in the course without `completed_at` gets it when every published lesson of the course is completed; it is never changed afterwards. (A course finished only by lessons being unpublished is stamped at the learner's next completion in it.)
4. `LessonCompleted` is raised with the counted seconds and whether this was the first completion.

**An exercise attempt** (`POST /lessons/{slug}/exercise/attempts`):

1. Shape first: an answer for a question not in the exercise, a second answer to the same question, or a response of the wrong shape for its type (API_SPECIFICATION, Learning) is 422 and nothing is written. A question left out, or answered with `null`, is unanswered.
2. Grading is all or nothing per question (D31). Blanks are compared after lowercasing, trimming and turning every run of whitespace into one space; any of the accepted texts matches. A question marked `case_sensitive: true` (fill_blank only, in the content file's schema; shown to the learner as "upper and lower case matter") skips the lowercasing: the text must match an accepted answer in case too, spacing still ignored. A well-formed but incomplete response is an answer, graded wrong: an empty `options` list for `multi_choice` (a key always has at least one option), or `matching` with two left items on the same right item or a `null`.
3. The score is the share of correct questions as a whole percent, **rounded half up** (2 of 3 is 67, 1 of 8 is 13). The attempt passes when the score is at least the exercise's `pass_percent`.
4. Time counted is `time_spent_seconds` capped the same way (0 to 4 hours).
5. A passing attempt completes the lesson in the same transaction, as in "Completing by reading" step 2 to 4, except that it adds no study time to the lesson and `LessonCompleted` carries 0 seconds: the attempt's time is counted once, on the attempt and its `exercise_submitted` activity. A failing attempt starts the lesson if it was not started.
6. `ExerciseSubmitted` is raised with the attempt.
7. The attempt is all or nothing: the grading, the rows and the result built from them are one transaction, and the events are raised only after the commit. If building the result fails, nothing is stored and a retry is safe.
8. The result reveals, for every question, whether it was correct and its explanation; a wrong one also shows the correct answer (for blanks, every accepted text) and its theory section. Nothing about the key is sent before an attempt is submitted.

**Learning activity (D33).** The `progress` module turns the events into rows of `learning_activities`, after the action's transaction commits, so a rolled-back action leaves none:

| Event | Activity type | Duration | Subject |
|---|---|---|---|
| `LessonStarted` | `lesson_started` | 0 | the lesson |
| `LessonCompleted`, first completion | `lesson_completed` | the counted seconds | the lesson |
| `LessonCompleted`, later completion | `study_session` | the counted seconds | the lesson |
| `ExerciseSubmitted` | `exercise_submitted` | the attempt's seconds | the attempt |

`occurred_at` is the moment of the event in UTC, to the second. The learner's local date of an activity is that moment in the profile's timezone (UTC when it is missing or not a known IANA name, legacy aliases such as `Asia/Saigon` included); weeks start on Monday. Streaks and weekly figures that read these rows arrive with Phase 6.

### 6.5 Progress figures, milestones and notifications (the rules, written down for F8 Phase 6)

These rules complete D33 and D34; the Go tests in `internal/progress` and `internal/notifications` are derived from them.

**The learner's day.** A learner's *local date* and *week* come from the profile's timezone (§6.4). A day *counts* when it holds any activity row (a lesson only started counts). All figures below are in local time.

**Streaks.** From the set of counted days: `longest` is the longest run of consecutive days; `current` is the run that ends today, or, when today has no activity yet, the run that ends yesterday (today does not break a streak until it ends); `active_today` says whether today counts; `last_active_on` is the latest counted day (null before the first).

**`GET /progress/summary`.**
- `enrolled_courses` and `completed_courses` count the learner's enrolments and those with `completed_at`.
- `completed_lessons` counts every lesson the learner completed that they can still see (§6.4), in any course: completing a lesson needs no enrolment (opening it from the roadmap or search is enough), so the count never depends on enrolments.
- `total_minutes` is the whole seconds of every activity divided by 60, rounded down. `week.minutes` is the same for activity since Monday 00:00 local; `week.goal_minutes` is the learning goal's weekly minutes or null; `week.starts_on` is that Monday.
- `roadmap` is the active roadmap's career title and its `completion_percent` (§6.3), or null without one. `timezone` is the zone in use (UTC when none is known).

**Other progress routes.**
- `GET /progress/activity?range=Nw` (4 to 52, otherwise 422): the last N local weeks including this one, oldest first, each with its whole minutes (rounded down) and the number of `lesson_completed` activities; `lessons_completed_before` counts those before the first week.
- `GET /progress/recent`: the 15 newest activities (by time, then id), without `lesson_started`; `minutes` rounded down; the subject is the lesson, lab, exercise attempt (its lesson, score, passed) or assessment attempt (id, title, score), or null if it no longer exists.
- `GET /progress/next`: up to 3 lessons to study next. With an active roadmap: open lessons of its topics, topics that are required before review ones, in node order (§6.3); source `roadmap`. Without one: the first unfinished lesson of each unfinished enrolled course, newest enrolment first; source `courses`. Otherwise source null and no lessons.
- `GET /progress/courses`: every enrolled course with its completed and total lessons and percent (completed lessons × 100 ÷ total, rounded down); unfinished courses first, newest enrolment first, then finished courses the same way.
- The skills chart reads `GET /knowledge-map` (its `domains`) and the assessment chart reads `GET /assessment-attempts`; Phase 6 removed `/progress/skills` and `/progress/assessments` (plan E23).

**Milestones** are announced once per learner, after the action that reached them, by the key shown (a claimed key is never reused, even if the notification is deleted):
- `course:{course id}`: the lesson just completed finished its course (the enrolment has `completed_at`).
- `roadmap:{career slug}:{25, 50, 75 or 100}`: the active roadmap's completion percent has reached the step. Every step reached is claimed; only the highest newly reached one is announced. A regenerated roadmap for the same career does not repeat a step.
- `streak:{days}:{first day}`: today is active and the current streak is exactly 7, 30 or 100 days; the first day of the run is part of the key, so a new run of 7 days later announces again.

**Notifications (D34).** Five types, each with an in-app and an email channel, **defaults in-app on, email off**; only changed types are stored (`PUT /me/notification-preferences` sends the whole list and stores each row). A notification row holds its type, params and a path in the web app, never text; the app words it in its current language and emails are written in the account's language. A suspended account gets neither channel. The channels are read when the notification is created.

| Type | When | Once |
|---|---|---|
| `lesson_completed` | a lesson is completed for the first time | each completion |
| `assessment_result` | an assessment is submitted | each submission |
| `milestone` | a milestone above is reached | by its key |
| `recommendation` | a lesson is published for the first time: to learners whose active roadmap holds one of its topics, or who are enrolled in its course, unless they completed it; the context is the roadmap topic when there is one, else the course | `recommendation:lesson:{lesson id}` |
| `reminder` | hourly: at 18:00 local time, to learners (role learner, not suspended) with a learning goal and no activity yet that local day whose reminder channels are not both off; carries the current streak | `reminder:{local date}` |

Each is created by a listener after the action that caused it has committed: the in-app row, the queued `mail.send` job and, for a one-off key, the claim of the key are one transaction, and an email is never sent inside a request. A one-off key is not used up while both channels are off. Milestone keys are claimed by `progress` just before the event is raised. Notifications of another learner are 404 on every route. `GET /notifications` lists newest first (`filter[unread]=1`, `per_page` 1 to 50, default 20); `POST /notifications/read-all` marks every unread one and returns how many; `DELETE` answers 204.

**The scheduler** (`cybercompass scheduler`, one instance) runs on the minute: hourly the reminders, then the pruning of expired sessions, rate-limit windows and reset tokens, and the queue metrics line. Every task runs once at start and then once per period, under a deadline (`SCHEDULER_REMINDERS_TIMEOUT_SECONDS` 600, `SCHEDULER_PRUNE_TIMEOUT_SECONDS` 300, `SCHEDULER_METRICS_TIMEOUT_SECONDS` 20) and under a MySQL `GET_LOCK` named for the task, so a second scheduler skips it and a task that hangs is cancelled, its lock released and the timeout logged; the next period runs it again. A task that fails is logged and tried again at its next time; none of them is critical to a request.

**Worker health.** `GET /healthz` on the worker answers 200 only while its claim loop has turned within `--health-max-age` (30 s) and the database answers; otherwise 503. The compose files use it as the container health check.

### 6.6 Admin users and the audit log (the rules, written down for F8 Phase 9)

These rules complete the admin threat notes of [SECURITY_REVIEW.md](SECURITY_REVIEW.md) and the admin tables of API_SPECIFICATION; the Go tests in `internal/admin` and `internal/app` are derived from them.

**Access.** Every `/admin/*` route needs an active admin session: a guest is 401, a learner 403, and the `admin` limit (120 a minute per admin) applies. A suspended account has no session at all.

**The list** (`GET /admin/users`): `q` is a case-insensitive substring of the name or the email; `filter[role]` is `learner` or `admin`; `filter[status]` is `active` or `suspended`; `sort` is one of `name`, `-name`, `created_at`, `-created_at` (default), `last_login_at`, `-last_login_at`, always ending by id; an account that never signed in is last in both directions of `last_login_at`; `per_page` 20 by default, 50 at most. A user shows id, name, email, role, status, avatar, whether the email is verified, `created_at`, `last_login_at` and `is_self`; phone and date of birth are never shown.

**The detail** adds the language, the education level, the suspension (when and why), `is_last_active_admin` (the account is an active admin and the only one), `stats` {enrollments, completed lessons: the lessons the user completed that learners can see} and the last 10 audit entries about the user.

**Keeping the platform administrable.** An admin cannot remove their own access, and the last active admin cannot lose theirs. Losing access means being demoted or suspended. The check locks the active admins in the transaction that makes the change, so two admins demoting each other at once cannot both succeed.
- **Change role** (`PATCH /admin/users/{id}/role`): the same role is a no-op with no audit entry. Making someone an admin always works. Demoting yourself is 422 `self_change` on `role`; demoting the last active admin is 422 `last_admin` on `role`. A change ends the user's sessions (they sign in again into the new role). Audit `user.role_changed` with `role: [from, to]`.
- **Suspend** (`POST /admin/users/{id}/suspend`): a reason of 5 to 300 characters after trimming. 422 `already_suspended`, `self_change` or `last_admin` on `user`. Ends every session, keeps all learning data. Audit `user.suspended` with the reason.
- **Reactivate**: 422 `not_suspended` on `user` when the account is not suspended. Audit `user.reactivated` with `previous_reason`.
- **Password reset** (`POST /admin/users/{id}/password-reset`, 202): the same email the user could request; admins never see or set a password. 422 `suspended` on `user` for a suspended account (reactivate first); 429 when a link was issued to that account in the last minute. Audit `user.password_reset_sent`.
- The command `cybercompass:make-admin` is the recovery path and writes `user.promoted_from_cli` with no actor.

**The audit log** is append-only: nothing edits or deletes a row. Every mutating admin action writes its entry **in the same transaction as the change**, so a change is never recorded without happening or happen without being recorded. An entry holds the actor (null for the command line), an action such as `user.role_changed`, a subject (type and id), `changes` (usually `{field: [from, to]}` plus context such as a reason; at any depth the keys `password`, `password_confirmation`, `current_password`, `remember_token`, `token` and `secret` are dropped before storing, whatever the caller passes) and the address of the request (null from the command line). `GET /admin/audit-logs` lists newest first (by id) with `filter[actor]`, `filter[subject_type]`, `filter[subject_id]` and `filter[action]`, 25 a page (50 at most); each entry names its subject (a user's name, a lesson's, post's, chapter's or course's title, a media file's alt text) with one query per subject type, never one per row. `GET /admin/overview` counts users (total, admins, suspended, created and signed in over the last 7 days), lessons by status and shows the 5 latest entries. Other modules write the log through an `AuditWriter` interface in their `deps.go` (one method, implemented by `admin.Service.Record`, wired in the composition root; Phases 10 and 11), never the table. A refused or no-op action writes nothing, and two admins acting on one account at once are served one after the other (the target row is locked). **Assumption (owner, 2026-12-02):** there is one admin and will be for the foreseeable future. The guards and locks above stay as they are, but no further work goes into several admins acting on the same account at once (for example a second reset link issued in the same instant): the two-admins test is the extent of it.

### 6.7 Content authoring: working copies, publishing and revisions (the rules, written down for F8 Phase 10)

These rules complete D16 to D21 and D55 to D60; the Go tests in `internal/content` and `internal/app` are derived from them. They are written for lessons; **a blog post follows every rule below** (its `post.*` actions, its tables and a reading time computed from the content), and the differences are listed in the last paragraph.

**Access and storage.** Every `/admin/content/*` route needs an active admin session (guest 401, learner 403) and the `admin` limit. Content is stored as written: nothing is trimmed on the way in (code indentation survives); each block type's normalizer, and the metadata rules below, trim what should be trimmed. An unknown id is 404.

**Working copy and lock.** A lesson has a live part (its row and its sections) and at most one draft. The *working copy* is the draft's snapshot if a draft exists, otherwise a snapshot built from the live part. A snapshot is `{chapter_id, slug, title, summary, estimated_minutes, objectives[], key_takeaways[], resources[{label, url}], sections[{uuid, type, heading, payload, sources}], architecture|null}`; drafts and revisions store the same shape. The `lock_version` is the draft's, and 0 while there is no draft. Saving, publishing and restoring carry the `lock_version` the editor loaded; a different one is 409 `conflict` (somebody saved since). A save bumps it by one (the first save creates the draft with 1). Every change to a document locks its row first, so two admins changing one lesson are served one after the other and the lock check cannot race.

**Validation.** A save, a publish and a restore build the snapshot from the input with the same rules, so a rule tightened after a draft was saved applies at publish, and the content importer applies the same block rules (D17, D18). Failures are 422 with one issue per problem, keyed by the **body path** (`title`, `resources.1.url`, `sections.3.payload.items.0`, `sections.3.sources.0.url`; E18), a stable code the editor words, and an English message. The rules:
- `chapter_id`: required, an existing chapter (`unknown_chapter`). `slug`: while the lesson was never published it is required, lowercase letters, digits and single hyphens, at most 120 characters (`pattern`), and unique among lessons (`slug_taken`); once published the live slug is kept and a sent value is ignored (`slug_editable` tells the editor). `title`: 1 to 160 characters after trimming. `summary`: optional, at most 300 after trimming (stored as an empty string when absent). `estimated_minutes`: a whole number from 1 to 240. `objectives` and `key_takeaways`: lists (present, maybe empty) of at most 10 items, each 1 to 200 characters after trimming. `resources`: a list of at most 10 `{label (1 to 120), url (at most 500, `https://` only)}`, trimmed.
- `sections`: a list (present, maybe empty) of at most 60 sections (150 for posts). Each section is an object whose `type`, `heading` (at most 160 characters, trimmed, empty is none), `payload` and `sources` are checked by the block registry exactly as the importer checks them. A section may carry an `id`: it must be a UUID, appear once in the list (`duplicate_id`), and must not be the id of a section live in another lesson (`foreign_section`). A section without an `id` gets a new random UUID; the id then stays the section's identity through every save, publish and revision (D20). Every image a `media` block names must be an uploaded media (`missing_media` on `sections.N.payload.media`).
- `architecture` (F3): null, or checked by the course-map validator against **this snapshot's** sections, so a section a sub-node names cannot be removed until the reference is cleared. Links to lessons of another course are dropped.

**Save draft** (`PUT /lessons/{id}/draft`): validates the whole working copy and stores it as the draft with the lock version bumped, recording who saved it. Learners keep seeing the live lesson. A draft save is not audited.

**Publish** (`POST /lessons/{id}/publish`, `lock_version`, optional `note` of at most 300 characters, trimmed, empty is none): in one transaction, lock, validate the working copy, and require **a summary and at least one section** (`summary` `required`, `sections` `min_items`); then write the lesson row (status `published`, `published_at` kept or set now, `updated_by` the actor), its architecture, and its sections, **upserted by UUID** (a row is moved or updated, never deleted and recreated, so exercise questions keep pointing at it); a section an active exercise question teaches cannot be removed (409 `section_referenced`, D30). A lesson that **changed chapter** joins the end of its new chapter. A new revision `n+1` (n is the highest version, so 1 for the first) stores the snapshot, the note and the author, the draft is deleted, and `lesson.published` is audited with `{version, note?}`. Publishing with no draft republishes the live content and still writes a revision: this is how an **archived** lesson comes back. After the commit, the first publication of a lesson (`published_at` was empty) raises `LessonPublished{LessonID}`, which notifications turn into recommendations (§6.5); republishing never raises it.

**Revisions** (`GET /lessons/{id}/revisions`): every published version, newest first, each with `version`, the title it had, `note`, author name, time, `section_count` and `changes`, computed on read from the stored snapshots against the version before: `initial` (true for version 1, whose sections all count as added), `fields` (the snapshot keys other than `sections` whose value differs), and `sections` `{added, removed, edited, reordered}` (matched by UUID; `edited` compares type, heading, payload and sources, a missing `sources` equals null; `reordered` is true when the surviving sections changed their relative order).

**Restore** (`POST /lessons/{id}/revisions/{version}/restore`, `lock_version`): validates the revision's snapshot with the current rules and stores it **as the draft** only; the live lesson changes only when that draft is published. An unknown version is 404. Audit `lesson.revision_restored` with `{version}`.

**Discard draft** (`DELETE /lessons/{id}/draft`): drops unpublished changes. A never-published lesson has nothing to fall back to, so it is 422 `never_published` on `lesson` (delete it instead). With no draft it is a no-op and writes nothing. Audit `lesson.draft_discarded`.

**Create** (`POST /lessons`, `chapter_id`, `title`, `slug`, rules as above): a lesson in status `draft` at the end of the chapter (position one past the highest), no `published_at`, estimated minutes 10, empty summary and lists, `created_by` and `updated_by` the actor, plus its first draft (lock version 1). Learners never see it. Audit `lesson.created` with `{slug, chapter_id}`.

**Archive** (`POST /lessons/{id}/archive`): only a `published` lesson (422 `not_published` on `lesson`). Status becomes `archived`; progress, topic links and exercises are kept; learners get 404 and the lesson leaves every count, map and roadmap. Publishing brings it back. Audit `lesson.archived` with `{status: [published, archived]}`.

**Delete** (`DELETE /lessons/{id}`, 204): only a lesson that was never published and has no learner progress, no topic link, no exercise and no lab attached (`labs.lesson_id`, `exercises.lesson_id`); anything else is 409 `conflict` ("archive it instead"), so history is never lost. The row, its draft, sections and revisions go together. Audit `lesson.deleted` with `{slug, title}`, written before the row goes. `can_delete` in the editor answers the same question.

**Course structure** applies at once, without drafts, and each change is audited in its own transaction.
- *Add a chapter* (`POST /courses/{id}/chapters`, `title`, 1 to 160 after trimming): at the end of the course. Audit `chapter.created` `{title, course_id}`. *Rename* (`PATCH /chapters/{id}`): the same title is a no-op that writes nothing; else `chapter.renamed` `{title: [from, to]}`.
- *Order* (`PUT /courses/{id}/chapters/order`, `chapter_ids`; `PUT /chapters/{id}/lessons/order`, `lesson_ids`): the list must hold **every** chapter (or every lesson of the chapter, any status) **exactly once**, else 422 `set_mismatch` on the field. The new positions apply together. The same order is a no-op that writes nothing. Reordered lessons become **admin-owned** (`updated_by` set), so a later `content:import` keeps the order (D19). Audit `chapters.reordered` (subject course, `{chapter_ids: [from, to]}`) and `lessons.reordered` (subject chapter, `{lesson_ids: [from, to]}`).

**Ownership (D19).** A lesson is admin-owned once it is created in the admin, has a draft, or an admin saved, published, archived or reordered it; `content:import` skips admin-owned lessons unless forced, and a forced import bumps the lock version of an open draft so its next save is a 409.

**The lists.** `GET /courses` is every course with its chapters and lessons in order, any status, each lesson with `has_unpublished_changes`. `GET /lessons` searches title and slug (`q`), filters by course, chapter, status and `has_draft`, sorts `-updated_at` (default; the time of the last edit: the draft's save when a draft exists, else the live row's, the same value a row shows as last edited), `course` (course title, chapter and lesson order) or `title`, 20 a page by default and 50 at most; a row shows the draft's title when a draft exists, the live section count, the count of visual blocks (diagram, media, scene-3d, script-3d), and who last edited it and when (the draft's, else the live row's). `GET /block-types` lists every block type with label, description, editor (`form`, `json`, `scene`, `script`), JSON Schema and an example payload, and the bespoke diagram keys offered for new blocks.

**Audit.** Audited, each in the transaction of the change and never when the action is refused or a no-op: `lesson.created`, `lesson.published`, `lesson.draft_discarded`, `lesson.archived`, `lesson.deleted`, `lesson.revision_restored`, `chapter.created`, `chapter.renamed`, `chapters.reordered`, `lessons.reordered`. Draft saves are not audited. Entries hold no content, only ids, slugs, titles, versions and notes; the subject label of a lesson, chapter or course is its title.

**Posts differ in:** their own tables (`posts`, `post_sections`, `post_drafts`, `post_revisions`) and section UUID namespace; the snapshot `{slug, title, summary, cover, tags, estimated_minutes, sections}` (no chapter, objectives, resources or architecture); at most 150 sections and 8 tags (lowercase slugs); `cover` an uploaded media id or null; `estimated_minutes` computed from the content, a sent value ignored; no `LessonPublished`, no exercise references, no progress; publishing an archived post brings it back (as for lessons), and `unarchive` (archived only; the last published version comes back) and a delete that needs only "never published"; audit actions `post.*` with subject type `post`.

*Post rules in full (F8 Phase 10b).* The snapshot is `{slug, title, summary, cover, tags[], estimated_minutes, sections[]}`. `slug`, `title` and `summary` follow the lesson rules (a post's slug is unique among posts and fixed once published). `cover` is null or the id of an uploaded media (lowercased; 422 `format` for anything that is not a UUID, `missing_media` for an id that is not an uploaded image). `tags` is present (maybe empty), at most 8, each a distinct lowercase slug of at most 30 characters after trimming (`pattern`, `max_length`, `duplicate` at `tags.N`). `estimated_minutes` is computed by `documents.ReadingMinutes` from the validated sections on every save, publish and restore; a sent value is ignored. Publish needs a summary and one section, writes the post row (status `published`, `published_at` kept or set now), upserts the sections by UUID and writes revision n+1, as for lessons; it raises no event. *Create* (`POST /posts`, `title`, `slug`): status `draft`, empty summary and tags, 1 minute, its first draft (lock version 1), audit `post.created` `{slug}`. *Archive*: only `published` (422 `not_published` on `post`), audit `post.archived` `{status: [published, archived]}`. *Unarchive*: only `archived` (422 `not_archived` on `post`); the live row was never touched, so the last published version comes back; audit `post.unarchived`. *Delete*: only a never-published post (409 `conflict` otherwise); its draft, sections and revisions go with it; audit `post.deleted` `{slug, title}` before the row goes. Discard and restore audit `post.draft_discarded` and `post.revision_restored` as for lessons; a refusal or a no-op writes nothing. *The list* (`GET /posts`): every status, newest edit first (the last-edit time as for lessons, so a draft save moves a post up; then id), `q` on title and slug, `filter[status]`, `filter[has_draft]`, 20 a page (50 at most); a row shows the draft's title and tags when a draft exists, the live section count, and who last edited it and when. An audit entry about a post is labelled with the post's title.

**Media** (`/admin/content/media`; the table is `lesson_media`, used by `media` blocks and post covers). `GET` lists every image, uploaded in the admin or imported from content files, newest first, 24 a page, `{id (uuid), url, alt, width, height, size_bytes, created_at}`. `POST` is `multipart/form-data` with `image` and `alt`, under the `uploads` limit (not the `admin` limit). Only the pixels survive: the image must be JPEG, PNG or WebP (SVG and GIF are refused), at most 5 MB, 64 to 6000 px on each side; it is decoded, shrunk to at most 1600 px wide (aspect kept) and stored as WebP at quality 82 under `lesson-media/<random uuid>.webp` through the one uploads disk, with no ACL. `alt` is trimmed and must be 3 to 250 characters, because every image is described for screen reader users. Refusals are 422 with issues on `image` (`required`, `max_size`, `image`, `image_dimensions`) and on `alt` (`required`, `min_length`, `max_length`), reported together; a refusal stores nothing and writes no audit entry. The row, its audit entry `media.uploaded` `{alt}` (subject type `media`, labelled with the alt text) are written in one transaction; if it fails the stored file is deleted. Answer 201 `{data: {…}}`.

### 6.8 Course map admin (the rules, written down for F8 Phase 10c)

These rules complete D57 to D66 and §6.7; the tests in `internal/content/coursemap` and `internal/app` are derived from them. Routes: `GET`, `PUT /admin/content/courses/{id}/graph` and `POST /admin/content/courses/{id}/graph/restore/{audit_id}` (admin session, `admin` limit; an unknown course is 404).

**Ownership and lock.** A course has at most one map. It is **admin-owned** (`owned_by_admin`) once an admin saved or restored it: `content:import` then skips it unless forced (D19, D58), and a forced import replaces it (and bumps the lock, so an open panel's next save is a 409). The `lock_version` is the map row's, and **0 while the course has no map**; a save or restore sends the one the panel loaded and a different one is 409 `conflict`. The first save creates the map with 1; each save adds one. The course row is locked first, so two saves are served one after the other.

**Saving.** The map is course structure, not a secret, and a save is **live** (no draft). The input is checked by the one `coursemap.Validator.CourseGraph` and failures are 422 issues keyed by the body path (`graph.edges.2.type`, E18); validation comes before the lock check. Lessons are **not** checked against the course: a reference to a lesson that is not live (archived, draft, removed) is kept and shown in `issues`, never refused, so a lesson that disappears can never block a save. Learners never see such a reference: the learner course map drops every edge and placement of a lesson that is not live.

**Issues** (`issues`, computed on every read from the stored map, the live lessons of the course and their published architectures; nothing is refused for them): `unplaced` (a live lesson without a placement on a `manual` layout), `unconnected` (a live lesson with no edge, when the course has more than one live lesson), `dangling` (an edge or placement names a lesson that is not live; `detail` is `edge` or `placement`), `link_outside` (a live lesson's architecture node links a lesson that is not live in the course; `detail` is that slug) and `no_problem` (a live lesson without an architecture, when the course has a map). Each is `{type, lesson, detail?}`, listed once.

**The panel** (`GET` and the answer of `PUT` and restore): `course` {id, slug, title}, `graph` (or null), `lock_version`, `owned_by_admin`, `lessons` (every lesson of the course, any status, in course order: id, slug, title, status, and the published architecture's `problem`, `shape` and the `architecture` itself, each null without one), `issues`, `suggestions` and `history`.

**History and restore.** Every save and restore is audited in the transaction of the change, never a refusal: `course_graph.saved` and `course_graph.restored`, subject type `course`, with `changes` `{graph: [before, after]}` (the whole map, `before` null for the first save; a restore adds `restored_from` (the entry id) and `side`). The map is course structure and never a secret, so it **is** stored in the entry (this is the one audit entry that holds content, because restoring needs it). `history` is the last 20 such entries of the course, newest first: `{id, action, at, actor (name or null), has_before}`. **Restore** puts back the map as it was `after` (the default) or `before` an entry through the same save (audited, the lock checked, validated again with the current rules, the map then admin-owned). An entry that is not a `course_graph.*` entry of this course, or whose chosen side holds no map (`before` of a first save), is 422 `entry`; an unknown entry id is the same 422 (the entry is part of the request, not of the path's resource).

**Suggestions** are produced by the pure `coursemap.Suggest` and never applied without an admin save. Only live lessons are suggested. In the order listed:
- `relation` (resolves `unconnected`): `builds-on` from the previous live lesson when it is in the same chapter, else `requires` from it; if that edge would duplicate a pair (either direction) or close a loop of ordering edges (`requires`, `builds-on`, `feeds-into`), the same kind of edge from this lesson to the next live one (the edge type follows the same chapter rule). Each accepted relation counts as an edge for the next, so accepting all stays acyclic. Key `relation:<slug>`.
- `placement` (resolves `unplaced`): the lane most of the lesson's chapter is placed in (the first on a tie; else the lane of the nearest placed lesson before it; a lane the map lacks means no lane), and the first free cell of that lane after the nearest earlier lesson of the lane, scanning rows and columns of the 8 by 10 grid; none when the grid is full. Key `placement:<slug>`.
- `start_map` (a course with live lessons and no map): `graph` `{version, problem: the course summary (or the first lesson's slug), at most 200 characters, layout: auto, edges: the relation chain}`. Key `start_map`.
- Per lesson (`lesson` is its slug; `key` is `<type>:<slug>` plus `:<section>` for a shape): `problem` (resolves `no_problem`; the lesson's summary, at most 140 characters, `draft: true`) while the architecture has no problem and the summary is not empty; `shape` for every block whose type has a shape (`layer-stack` layers, `flow` pipeline, or cycle when its edges loop, `tree` tree, `topology` mesh, `comparison` matrix) only while the architecture has neither a shape nor a problem (a problem with no shape is the author's choice). A shape carries `section` (the block's UUID), `block` and `heading`.

The same `ForLesson` rules fill `architecture_suggestions` on the lesson editor (computed from the working copy: its summary, sections and architecture), and `content:check-graphs` prints the suggestions of each course that has a map after its issue warnings as `<course>: suggest <key>` lines (never errors).

### 6.9 Content packages (the rules, written down for F8 Phase 11b)

These rules complete D67 to D72 and §6.7; the tests in `internal/content/packages` and `internal/app` are derived from them. **Phase 11b covers lessons and posts and JSON files; zip bundles, the transfers that move them, `course` packages, lab packages and the guide generator are Phase 11c (§6.10).** The package code keeps a registry of kinds (`packages.Kind`), so 11c registers `course` and `lab` without changing the reader or the report.

**Why this section exists: the owner's main workflow.** Chatbots write lessons, posts and labs; the owner pastes or uploads them in the admin and sends the errors back to the chatbot. So every problem a package can have is reported **precisely**: the package path, a stable code, what was expected, what was found, and where it helps a short valid example. A person (or a chatbot) can fix the package from the report alone.

**The file.** A package is one UTF-8 JSON object (`.ccpkg.json`; a leading byte-order mark is ignored), at most **10 MB** as a file and **2 MB** when pasted into the check box (larger is 422 `max_size` on `json`, telling the admin to upload a file), nested at most **64** levels deep. `{"$file": ...}` is valid only inside a zip (11c): in a JSON file it is `file_reference`. Envelope:

| Field | Meaning |
|---|---|
| `format` | `"cybercompass.content"` (`format`) |
| `format_version` | a whole number; `1` is the one this build reads; a newer one is `unsupported_version`, naming version 1 |
| `kind` | `lesson`, `lesson-sections`, `post`, `post-sections` (11c: `course`, `lab`); an unregistered kind is `enum`, listing the registered ones |
| `generator` | optional text, at most 200 characters; shown in the preview and kept in the audit entry |
| `target` | optional object: `lesson` (slug), `course`, `chapter` (a new lesson); `post` (slug) |
| `base` | optional object: `lesson_fingerprint` or `post_fingerprint`, 16 lowercase hex digits |
| `document` | `lesson`, `post`: the whole document |
| `operations` | `lesson-sections`, `post-sections`: 1 to **200** operations, applied in order |

Every object of a package is **closed**: a field this section does not name is `unknown_field` (the issue lists the allowed fields), so a typo such as `takeways` is never silently dropped. A field of the wrong shape is `type`; a missing required one is `required`.

**Documents.** A lesson's `document` is `{slug, title, minutes, summary, objectives, takeaways, resources, sections, architecture?}`; a post's is `{slug, title, summary, tags, cover, sections}`. `sections` is required (the whole list, in order). Every other field is optional: for an existing document an absent field keeps the working copy's value; for a new one `slug` and `title` are required and the rest default to a summary of `""`, 10 minutes (lessons), empty lists, no cover and no architecture. A new lesson needs `target.course` (a course slug) and `target.chapter` (that course's chapter by exact title or 1-based position). A document that already exists is never moved to another chapter: a different `target.chapter` is the warning `chapter_ignored`; a slug of a lesson in another course than `target.course` is `slug_other_course`. Field rules are exactly §6.7's (lengths, counts, URLs, tags, cover): the package builds the editor's request body and runs the one validator, so there is no second copy. Issue paths are translated back to the package (`minutes`, `takeaways`, `sections.3...`).

**Sections** are `{key?, uuid?, type, heading?, payload, sources?}` (closed). `type` is a registered block type, `payload` is checked by that block's schema and `sources` by the sources schema, through `blocks.Registry` (the same call as the editor and the YAML importer, J9). A **key** is lowercase letters, digits and single hyphens, at most 80 characters, unique in the document; without one a section gets its heading's slug (or `<type>-<position>`), as `documents.SectionKeys` derives for every document. Keys are not stored: the next export derives them from headings, so a given key that differs from that is the warning `key_changes` (its uuid stays). **Identity is the UUID.** An existing section is matched by `uuid`, by `key`, or by both (naming two different sections is `key_uuid_mismatch`). A section new to the document gets `documents.LessonSectionUUID(slug, key)` (`PostSectionUUID` for posts), or a random UUID if that one is already taken in the document. A package never invents UUIDs: a `uuid` in a whole document is accepted only when it is a section of the same document (its working copy or its live sections, which lets a removed section come back), else `unknown_uuid`; a `section` inside an operation never carries one (`section_uuid`).

**Whole document** (`lesson`, `post`): each given section is matched to an existing one (a match keeps its UUID and position in the package's order) or is new; existing sections not given are removed. Two given sections matching the same existing one is `duplicate_section`. **Operations** (`lesson-sections`, `post-sections`): `append {section}`, `insert_after {uuid|key, section}`, `insert_before {uuid|key, section}`, `replace {uuid|key, section}` (keeps the section's UUID and takes the given key or the old one), `remove {uuid|key}`. An operation names an existing section as it stands **after the earlier operations**, so a section added earlier is addressable by its new key. A key naming no section is `unknown_key` and says whether the document changed since the base was exported (`base` stale: a heading may have been renamed, name the section by `uuid`). A new section reusing a key is `duplicate_key`. A document that is named but does not exist is `unknown_lesson` or `unknown_post` (operations cannot create one).

**Protected sections.** Removing a section that an active exercise question teaches (D30) is `section_referenced` at the operation (or at `document.sections`), naming the section and the questions; architecture nodes naming a removed section are caught by the architecture validation of the resulting snapshot (`document.architecture.nodes.N.section`). A lesson's `architecture` is checked against the resulting sections; a node may name a section by key as content files do, and an absent `architecture` keeps the current one.

**The fingerprint** is the first 16 hex digits of the SHA-256 of the canonical JSON (object keys sorted, no HTML escaping, UTF-8) of the working copy's sections `[{uuid, type, heading, payload, sources}]`, with absent sources as null. It identifies the sections, not the metadata. Exports and the course overview carry it; a package returns it in `base`. **Staleness:** when the base fingerprint differs from the working copy's now, the package is **not** refused: it is the warning `stale_base` at `base`, and a missing key is explained as probably renamed. A base for a document that does not exist is ignored.

**Check** (`POST /admin/content/packages/check`, `{json}`; `content:package validate`) plans the package and writes nothing, not even a lock. It always answers 200 with the **report**: `{kind, generator, valid, issues[], more_issues, warnings[], documents[]}`. `issues` is `[{path, code, message, params}]` (E19, replacing the former `errors` map), at most **100**, `more_issues` counting the rest; `valid` is true only with no issue at all. `warnings` is `[{path, message}]` (not errors): `stale_base`, `no_sources` (a block that states facts has none, D69), `http_source`, `key_changes`, `new_lesson` (a new lesson joins no roadmap topic and no course map, D62), `has_draft` (applied on top of an unpublished draft), `content_file` (the lesson comes from a content file: after the import the database owns it, D19), `chapter_ignored`. `documents` lists per document `{type, slug, title, id (null when new), is_new, chapter {id, title} | null, lock_version, fingerprint (of the working copy before), changes[{change: added | replaced | removed | kept, key, uuid, type, heading}]}`. Problems are found in one pass: a broken operation does not hide the problems of the others.

**The issue** is the one shape every validator reports through: `path` (the place in the package, counting from 0, `operations.2.section.payload.items.0.label`), a stable `code` (the editor's codes plus the package codes above), and an English `message` that is a complete sentence on its own, **already containing** what is expected and what was found: `Expected one of: info, tip, warning, recap, fun-fact; found: "loud".` The same facts are in `params.expected` and `params.found` (strings), and where useful `params.example` (a short valid JSON value, from the block's schema example or the shape of the envelope, at most 400 characters). Rules for `found`: a short text is quoted; a text over 120 characters is described by its length and first words; a list by its length; an object by its field names; a number or boolean as written; absence as `nothing`. Nothing is ever echoed in full from a large value. Schema failures get these facts at the source (`documents.Enrich`), so the editor, the YAML import and packages word them alike.

**Import** (`packages.Service.Import`; `content:package import --as <admin email>`; the transfers of 11c) plans again inside **one transaction** with the documents' rows locked, so it checks the documents as they are now. It refuses the whole package, writing nothing, when any issue exists (422 with the same report issues) or when a document's lock version differs from `expected_locks` given by the caller (409 `conflict`, "changed since this preview"). Otherwise: a new lesson or post is created exactly as the editor creates one (`lesson.created` / `post.created`, in this transaction) and every document's snapshot is stored as its **draft** through the editor's draft rules (the lock version is bumped, `updated_by` is the actor). **An import never publishes and never touches the live lesson or post**: learners see nothing until a person publishes the draft. The audit entry is `lesson.package_imported` or `post.package_imported`, one per document written, subject the document, in the same transaction, with `changes {kind, generator, created, sections: {added, replaced, removed}, fingerprint (after)}`: counts and the fingerprint, never text. **Idempotence:** a document whose resulting working copy equals its current one writes no draft and no audit entry (and shows every section `kept`), so importing the same package twice changes nothing the second time.

**Export** (`GET /admin/content/lessons/{id}/package`, `/posts/{id}/package`; `content:package export`): the working copy as a package (`kind` `lesson` or `post`, `target` with the course and chapter for a lesson, `base` with the fingerprint, `document` with sections as `{key, type, heading, payload, sources?}` and no uuids) as a `.ccpkg.json` attachment; `?sections=a,b` (keys or uuids, in the order given) exports `lesson-sections` / `post-sections` with one `replace` operation per section carrying both `key` and `uuid`; a name that matches nothing is 422 `unknown_section` on `sections` listing the valid keys. An export writes `lesson.package_exported` / `post.package_exported` `{sections: "all" | the count, fingerprint}`. **Round trip:** importing an export changes nothing (idempotence above).

**Course overview** (`GET /admin/content/courses/{id}/overview`, Markdown by default or `?format=json`; `content:package overview`): what a chatbot reads before writing, without ever reading an answer key: the course (slug, title, domain, difficulty, summary, objectives, skills, prerequisites), up to 5 related courses (other published courses of the same domain, by title, with their published lesson titles), the course map (problem and relations) when there is one, every non-archived lesson in course order with its working copy (a draft when there is one, marked `unpublished_draft` when it differs from what learners see): slug, title, status, minutes, summary, objectives each with `hint` (keys of the fact-stating sections whose heading or opening share the objective's distinctive words; a hint only), takeaways, **fingerprint**, sections (`key`, `uuid`, `type`, `heading`, `gist` of at most 200 characters from the payload's own text, `states_facts`, source labels), block types used and unused, the architecture (nodes with section key and uuid, the lessons they link), the terms the lessons introduce in bold and where, and the registered block types. Exercise, assessment and lab tables are never read. An overview is audited as `course.overview_exported`.

**The guide** (`GET /admin/content/packages/guide`): the shipped `AI_AUTHORING_GUIDE.md` as a Markdown attachment, embedded in the binary (`backend/resources`). The guide for lessons and posts is generated in 11c; until then it is the committed file, and `TestTheGuideAgreesWithTheRegistry` keeps it in step with the registry and the constants of this section: every block type (and only those) has its heading and its committed schema equal to the registry's, every kind, operation, section field, document field, callout tone and limit named in the guide exists in the code and the other way round.

**Access and limits.** Every route here is admin-only (guest 401, learner 403) under the `admin` limit. The routes are plain JSON or text bodies within the global 16 MB cap; the 2 MB paste rule is the service's. Failing the check is a 200 report, never an HTTP error; HTTP 4xx are for access, an unknown id (404) and a body the contract refuses.

### 6.10 Content transfers, zip bundles, course and lab packages, the guides (the rules, written down for F8 Phase 11c)

These rules complete §6.9 (the package, the report and the issue are unchanged: there is one issue format, `documents.Mismatch` with `params.expected`, `params.found` and `params.example`, and no second one). The owner's priority stays: **every problem of a package, at any step, is pasteable back to a chatbot** (JSON path, code, expected, found, a short example where it helps).

**A transfer** (`content_transfers`, owned by `content`) is one file moving through the admin: `{id, direction (import | export), status, file_name, size_bytes, report, error, expires_at}`. It belongs to the admin who started it: another admin's transfer is 404 on every route, a guest 401, a learner 403. Statuses: an import runs `uploading`, `validating`, `ready` (with a `report`; an invalid report is still `ready`, and `apply` then answers 422 `invalid_package`), `applying`, `applied`; an export runs `exporting`, `ready`. Any step may end `failed` with `error` in plain words. A transfer expires **7 days** after it starts (410 `gone` on use); `content:prune-transfers` removes expired rows and their files and step folders older than one hour, and the scheduler runs it hourly (`content:prune-transfers` task).

**Upload.** `POST /admin/content/transfers {file_name, size}`: the name ends in `.json` or `.zip`, `size` is 1 to 250 MB (a `.json` at most 10 MB, 422 `max_size`, `file_type`, `min`, `file_name` with the issue format). The answer holds `upload: {mode, part_bytes (8 MiB), parts: [{number, url}]}`. `mode` is `chunked` (local disk, development): the browser `PUT`s each part to `/transfers/{id}/parts/{n}` (exactly `part_bytes`, the last part the rest, else 422 `part_size`); or `s3` (`TRANSFERS_DISK=s3`): each part has a presigned `url` valid for 2 hours that the browser `PUT`s directly, keeping the `ETag` response header. `POST .../complete {parts?: [{number, etag}]}` (the ETags on S3) joins the parts, checks that the size equals the announced one (else `failed` and 422 `size`) and queues validation. Files live in the transfers store (`platform/storage.Blobs`: `LocalBlobs`, or `S3Blobs` over the private transfers bucket `AWS_TRANSFERS_BUCKET`, never the uploads bucket; no ACL is ever sent).

**Jobs.** `transfer.validate`, `transfer.apply` and `transfer.export` run on the queue worker with a 15-minute timeout and one try: a failure is recorded on the transfer (`error`) and the handler returns success, because a retry repeats it. Every step unpacks into its own folder under the system temp folder and removes it however it ends. `validate` checks the package exactly as `POST /packages/check` does and stores the report and the lock versions it saw; `apply` imports into drafts with those locks (a document that changed since the preview ends `failed` with "changed since this preview"; validate again). `apply` is idempotent while `applying` or `applied`. An import never publishes (§6.9). Audit entries are the ones of §6.9 (`lesson.package_imported`, `post.package_imported`, `lab.package_imported`), written once per document in the import's transaction; an export through a transfer records `<type>.package_exported` once.

**Download.** `GET .../transfers/{id}/download` answers `{url}`: a 10-minute presigned S3 link, or on the local disk the API's `GET .../transfers/{id}/file` (the owner only, `Content-Disposition: attachment`).

**Zip bundles.** A `.ccpkg.zip` holds `manifest.json` (the package) at its root, text files and images. Limits (issue codes in brackets): 250 MB compressed, 1 GB unpacked [`max_unpacked`], 5000 entries [`max_entries`], a compression ratio of at most 100 for an entry over 1 MB [`zip_bomb`], one JSON document at most 10 MB, every `{"$file": ...}` of a manifest together at most 32 MB with each reference counted [`file_budget`] (the entry count is read from the zip's end record before the directory is parsed). A name echoed in an issue is cut at 120 characters; a section that fails its own checks does not add the errors that only follow from it (a removed section, missing items). An entry path that is absolute, has `..`, a backslash or a drive letter is [`entry_path`]; a duplicate path [`duplicate_entry`]; a zip inside the zip [`nested_archive`]; an unknown file type [`file_type`]; no manifest [`no_manifest`]; not a zip [`not_a_zip`]. The bundle is read from the file lazily; nothing is unpacked to disk for validation.

**`$file` references.** Inside a bundle, a value may be `{"$file": "path"}` (only that key) [`file_reference`]. The path is relative, inside the zip, with no `..` [`file_path`], and names an entry that exists [`file_missing`]. A text file (an extension in `packages.TextExtensions`: `.md`, `.txt`, `.json`, `.html`, `.csv`, `.yaml`, source code and the like) is at most 1 MB [`file_size`], valid UTF-8 [`file_encoding`], and replaces the value as a string. A `.json` file may be nested: its value replaces the reference, and it may contain further references up to depth 3 [`file_depth`]. In a plain `.json` package a `$file` is `file_reference` ("works only inside a .ccpkg.zip bundle").

**Images.** A cover or an image block names a file as `{"file": "path", "alt": "text"}`. The file is a JPEG, PNG or WebP (GIF is refused) of at most 5 MB [`max_size`], 64 to 6000 px on each side [`image_dimensions`], decodable [`image`], with alt text of 3 to 250 characters [`min_length`, `max_length`]; it needs a zip [`image_needs_zip`]. Checking runs the same `authoring.CheckImage` as the media upload. At import the image is re-encoded to WebP on the uploads disk and recorded in `lesson_media`; its media id is `documents.FileMediaUUID(path, bytes)`, so the same file imported twice is one image. Validation treats a pending image as present (`authoring.WithPendingMedia`); a failed import deletes the image files it just wrote.

**Course packages** (`kind: course`, zip only: [`needs_zip`] otherwise). The envelope has `documents`: a list of lesson documents, each as in §6.9 (`target.course` names the course and each document its `target.chapter`). A course package may also carry `course` (the details), `chapters` (`[{title}]`, an existing title is kept, a new one goes at the end) and `graph` (the course map), and then `documents` may be empty (a skeleton); D90 holds the ownership and publishing rules. Planning writes nothing: a course or chapter the package would create is described (`coursePlan`, chapter 0) and every lesson, architecture link and map edge is validated against the package's own course, never another; the import writes the course, the chapters, the lessons and the map, in that order, in one transaction. Each document is planned and imported like a lesson, in one transaction; the same slug twice is [`duplicate_document`]. A course export (`type: course` in `POST /transfers/exports`) is a zip with `manifest.json` and `media/<uuid>.webp` for every image, which the manifest refers to as `{file, alt}`; `sections?` is for lessons and posts.

**Lab packages** (`kind: lab`, JSON or zip). `document` is `{slug, title, summary, briefing, domain, lesson, engine, difficulty, estimated_minutes, scenario, solutions}` (`labs.DefinitionFields`, plus the `slug`; the tasks (`checkpoints`) live in `scenario`, the decoys beside the solutions, as in §7.2); a field left out keeps the working copy's value. `base.lab_fingerprint` is the first 16 hex digits of the SHA-256 of the working copy. Planning merges the package's fields over the lab's working copy (a new lab starts from the package alone and needs `slug` and `engine`) and runs **`labs.Validator.Check`, the one validator, with the replay of every reference solution and decoy**: a lab whose solution no longer completes it, or whose decoy completes it, is refused with the replay's own message at its path. Issues carry an example from the engine's starter (`labs.Example`) or the field's static example. An import writes the lab's **draft only** (never the live lab), in one transaction with `lab.package_imported` (slugs, counts and the fingerprint; never a scenario or a solution). A changed breaking key restarts attempts when the draft is published (§7.2). Export: `GET /admin/content/labs/{id}/package` (a `.ccpkg.json`; answers inside, admin only; audited `lab.package_exported`).

**The guides.** `AI_AUTHORING_GUIDE.md` (lessons, posts, courses) and `LAB_AUTHORING_GUIDE.md` are **generated** by `cybercompass content:format-guide` (`--check` fails when a file is out of date) from their `*.source.md` files and `AUTHORING_SHARED.source.md` (fragments marked `<!-- shared: name -->`), with the block registry, the lab engines, the schemas and the limits of this section filled in at `<!-- generated: ... -->` markers. Editing a guide means editing its source and running the command; the generated files are committed. Tests keep them honest: `TestTheGuideAgreesWithTheRegistry` and `TestTheGuideAgreesWithThePackageReader` (lessons), `TestTheLabGuideAgreesWithTheEngines` (each engine's section holds its description, its task kinds and its starter's fields, the limits agree, and the example package passes the real check with replay), and `TestTheShippedGuidesAreWhatTheGeneratorWrites` (the committed files equal a fresh generation). The generator is deterministic. Routes: `GET /admin/content/packages/guide`, `GET /admin/content/labs/guide`.

**Access and limits.** Every route here is admin-only under the `admin` rate limit. Part uploads are raw bodies of at most `part_bytes`.

### 6.11 Text rules shared by content (the rules, written down for the Go cleanup)

Two small rules decide stored identifiers, so they never change without a migration of the stored data.

- **Content trim.** Content text is trimmed with the set space, tab, newline, carriage return, NUL and vertical tab (code points 32, 9, 10, 13, 0 and 11), implemented once in `platform/texts` (`Trim`, `TrimRight`, `Blank`; `documents.Trim` delegates). Never use `strings.TrimSpace` on content: it also removes other Unicode whitespace, which would change stored text. Form fields (name, email, phone) are the one exception: they are trimmed with Unicode whitespace by `httpx` (`x-trim: true` in the spec).
- **Not given.** A section key or heading that is empty or exactly `"0"` counts as not given (`texts.Blank`).
- **Section key.** A section's key is its heading turned into a slug by `documents.Slug`: transliterate to ASCII (Latin scripts only), `_` becomes `-`, `@` becomes `-at-`, lowercase, drop everything but letters, digits, spaces and `-`, collapse runs of spaces and `-` into one `-`, trim `-` from both ends. Keys are not stored; a section's UUID is a UUIDv5 of the lesson slug and the key, so the same heading always gives the same UUID. The golden import test (`backend/test/golden`) compares every section UUID.

## 7. Labs architecture (D28)

```mermaid
flowchart LR
  L[Lab definition<br/>engine key + scenario JSON] --> A[POST /lab-attempts/id/actions<br/>one action + state version]
  A --> E[Server engine, Go, in memory<br/>linux-shell / firewall-rules / http-inspector / evidence-review / incident-response]
  E --> S[lab_attempts.state<br/>optimistic lock]
  E -->|output + checkpoints passed| B[Browser: terminal, rule table,<br/>request view: drawing only]
```

- Each lab names an **engine** and a scenario. A scenario holds a virtual filesystem, a rule set or a simulated web app, plus checkpoints. The scenario's checkpoint answers never leave the server.
- **The server runs the simulation** (D28). The browser sends one action at a time (a command, a rule change, a request), the engine applies it to the attempt's stored state and returns the output and the checkpoints passed. The browser only draws. There is one engine per lab type, so nothing is duplicated between the Go engines and TypeScript (master prompt rule 4), and completion cannot be faked by editing client state.
- **Engines are pure in-memory simulations.** They interpret a whitelisted subset (for the shell: `pwd`, `ls`, `cd`, `cat`, `head`, `tail`, `grep`, `wc`, `sort`, `uniq`, `find`, `whoami`, `id`, simple `|` pipes) against a virtual filesystem held in the state JSON. See §7.1 for the security rules.
- **Future sandboxes:** the `LabProvider` interface (`simulated` today) takes the same "action in, output out" calls, so a `container` provider (an isolated ECS task with no egress) can replace an engine without changing the API, the lab or the attempt schema.
- **Management (F7):** labs are created, edited, previewed, published and archived in the admin console (D73 to D79); a lab carries admin-only reference solutions that are replayed before it can go live (D78).
- Labs never gate lesson completion. Completing every checkpoint stamps `lab_attempts.completed_at` once and fires `LabCompleted` after commit (Phase 6 listeners).

### 7.1 Lab engine security rules

(Go, F8 Phase 7: `internal/labs` holds what is common to the engines (`provider.go`: runs, typed answers and conclusions; `definition.go`: the one validator and the replay of the reference solutions), `internal/labs/engine` the `Engine` interface, the bounds and the bounded regex, and `internal/labs/engines/<name>` one package per engine. `TestEnginesImportNothingThatTouchesTheOutsideWorld` is the import scan of the rules below; `cybercompass content:check-labs` replays every lab's solutions and decoys.)

| Rule | How it is enforced |
|---|---|
| No process or real filesystem access | Engines never call `exec`, `shell_exec`, `system`, `passthru`, `proc_open`, `popen`, backticks, or any filesystem function (`fopen`, `file_get_contents`, `scandir`, ...). An architecture test scans `app/Modules/Labs/Engines` and fails if any appears. Files exist only as arrays in the attempt state. |
| No shell metacharacters | The tokenizer accepts words, quotes and `|`. Redirects (`>`, `<`, `>>`), `;`, `&&`, `||`, `&`, backticks, `$()` and `${}`, and `find -exec`/`-delete` are refused with a friendly message, never an exception. Unknown commands and flags get the same treatment. |
| No ReDoS | `grep` matches literal text by default (`-i` folds case). `grep -E` accepts a regex only up to 100 characters, compiled by Go's `regexp` (RE2: matching takes time linear in the text, whatever the pattern, so no backtracking limits are needed; D88). A pattern that does not compile, or uses what RE2 lacks (backreferences, lookaround), answers `grep: invalid pattern`. Any future learner-supplied pattern uses `engine.CompileRegex`. |
| Bounded work | Command length ≤ 500 characters, ≤ 5 pipe stages, output ≤ 64 KB (truncated with a notice), stored state ≤ 256 KB (the action is refused above it), and a per-user rate limit on the action endpoint (`throttle:lab-actions`, 60 per minute). |
| No lost updates | `lab_attempts.state_version` is sent with every action and checked under a row lock; a stale version returns 409, so two tabs cannot overwrite each other. |
| No external targets | The HTTP inspector answers only from the scenario's routes; there is no outbound request. Requests are bounded (method from a list, path ≤ 200 characters without spaces, ≤ 10 headers and cookies of ≤ 500 characters, body ≤ 2 000). |
| Deterministic engines (F7, D78) | An engine never reads the clock or a random source: the same state and action give the same result, so a reference solution replays the same way every time. |
| An incident is a graph, walked before it is played (F7, D80) | The `incident-response` scenario is a state machine (variables with named values, nodes with choices, effects, requirements and outcome tasks). `IncidentGraph` walks every reachable state (a node and the variable values) from the start, at most 500, and the validator refuses a larger scenario, a node nothing reaches, a state with no available choice, a state from which no ending can be reached (a cycle that never ends) and a task no sequence of choices can pass, alone or together. The same walk gives, per state, which tasks can still pass; it is built once per scenario and kept in the shared cache store (key `incident-graph:<fingerprint of the variables, nodes and outcomes>`, so a breaking publish, which changes the scenario, can never read an older entry; a per-process copy sits in front), and the engine only looks a state up while a learner plays (no search per action). The table, the effects, the requirements and the trade-offs never reach the browser; the view says only that a task is out of reach, which tasks, and to start over, never which choice would have saved it. Stored variable keys come back from MySQL reordered, so state keys are sorted. |
| Evidence is text (F7, D80) | The `evidence-review` engine's artifacts are plain text lines, and the browser draws every line as a text node: raw HTML is never rendered (a `<img>` or `<script>` shows as those characters), no link is clickable (a URL or a `javascript:` address is only text), no external image or resource is loaded, and URLs and headers are plain text. There is no CSP change. Vitest renders an artifact holding HTML, a `javascript:` URL and an image tag and asserts that no element, link or request comes out of it. |
| Nothing of the reasoning before completion (F7, D80) | Indicators, their explanations, a `conclusion`'s answer and evidence never leave the server while a lab is played. `attempt.debrief` is written (`Engine.Debrief` is called) when the attempt's state first completes every checkpoint, kept until a reset or a restart, and sent only when it exists. The public cap on marks is the author's own `max_marks`, not derived from the indicators, so it does not say how many lines to mark, and it never says which; the server answers a conclusion only right or not yet. The debrief is stored on the attempt when it first completes and cleared on reset or restart. |
| Bounded envelope | The action request is at most 8 KB; answers are at most 200 characters; the firewall holds at most 20 rules; the shell keeps 40 history entries of at most 4 KB each. |

### 7.2 Lab management: working copies, publishing, preview (the rules, written down for F8 Phase 11a)

These rules complete D73 to D79; the Go tests in `internal/labs` and `internal/app` are derived from them. They follow §6.7 (working copy, lock version, 409, a revision per publish, restore into the draft) for a lab, whose definition has no sections.

**Access.** Every `/admin/content/labs*` route needs an active admin session (guest 401, learner 403) and the `admin` limit; the preview's actions and reset run under the stricter `lab-actions` limit. A lab carries answers (its scenario and solutions): these routes are the only ones that send them, and no audit entry, log line or learner response ever holds them. An unknown lab id is 404.

**The definition** is `{title, summary, briefing, domain, lesson, engine, difficulty, estimated_minutes, scenario, solutions}`: the domain and the lesson are named by slug (`lesson` is null or a lesson slug, any status), `solutions` is `{solutions: [], decoys: []}` (absent means both empty), and `provider` does not exist. A stored lab row, a draft snapshot, a revision snapshot, a content file and a package all carry this one shape. `title`, `summary` and `briefing` are trimmed on the way in.

**Validation** (one rule set for save, check, publish, restore and create). The metadata is checked by the content file's schema (`contracts/content/lab.schema.json`: lengths, `difficulty` 1 to 3, `estimated_minutes` 1 to 600, a field it does not know is `unknown_field`), then the domain must exist (`unknown_domain`) and a lesson slug must exist (`unknown_lesson`); the engine, scenario and solutions are checked by `Validator.Check`, the one lab validator (D76). Failures are 422 with one issue per problem keyed by the **body path** (`title`, `scenario.checkpoints.0.path`, `solutions.solutions.0.actions.2`), a stable code, and an English message written to be pasted back to the chatbot that wrote the lab: **it says what was expected and what was found there** where that is knowable, and the issue carries the same two as `params.expected` and `params.found`. A value that holds an answer is described by its type, never printed. A save, create and restore do not replay solutions (they are cheap to repeat and an editor saves half-written labs); `check` and `publish` do.

**Working copy and lock.** The working copy is the draft's snapshot if a draft exists, otherwise the definition of the live row. A lab has at most one draft. `lock_version` is the draft's, and 0 while there is no draft; a save, a restore and a publish carry the one the editor loaded, and a different one is 409 `conflict`. A save bumps it by one (the first save creates the draft with 1). Every change locks the lab row first, so the lock check cannot race.

**Create** (`POST /labs`, `{slug, engine, title, domain}`): `slug` lowercase letters, digits and single hyphens, at most 120 (`pattern`, `max_length`), unique (`slug_taken`); `engine` one the build has; `title` 1 to 200 after trimming; `domain` an existing slug. The lab is built from the engine's starter (its `starter.json` scenario and solutions, so it is valid and solvable from the start) with the summary "Describe the lab in one or two sentences.", a one-paragraph briefing, difficulty 1 and 15 minutes. The row has status `draft`, is not archived, takes the position after the last lab, `updated_by` is the actor and `scenario_version` 1; its first draft has lock version 1. Learners never see it (they are offered only `published`, not archived, labs). Audit `lab.created` `{slug, engine}`.

**Save draft** validates the whole working copy and stores it as the draft. **A save is an admin write**: it sets the lab's `updated_by`, so the database owns the lab from then on, even after the draft is discarded, and `content:import` skips it unless forced (D73). Learners keep seeing the live lab. A draft save is not audited.

**Check** (`POST /labs/{id}/check`, optional definition in the body, otherwise the working copy): validation plus the replay: every solution must complete the lab, no decoy may, a refused action is an error (D78). The answer is `{valid, errors, warnings}`, both lists of issues; a warning never blocks anything. Nothing is saved.

**Publish** (`{lock_version, note?, confirm_restart?}`, `note` at most 300, trimmed, empty is none): in one transaction, lock the row, require a draft (422 `no_changes` on `lab`), check the lock (409), validate with the replay (a lab whose reference solution fails cannot go live: 422 with the replay's issues). The change is **breaking** when the lab is `published` and its `breakingKey` (engine plus scenario without the words a learner reads, D75) differs from the live one. Attempts are counted as those with at least one action: `in_progress` (not completed) and `completed`. A breaking change with any attempts needs `confirm_restart` (422 `confirm_restart` on `confirm_restart`, `params {in_progress, completed}`, a message with both numbers). Then the row takes the definition, status `published`, `updated_by` the actor, `lock_version` + 1, and `scenario_version` + 1 when breaking; revision `n+1` (n is the highest version) stores the snapshot, the note and the author; the draft is deleted. Attempts behind the new scenario version restart on their next visit and keep their completion (D75, the learner side). Audit `lab.published` `{version, restarts_attempts, attempts}` (counts only).

**Discard draft**: only a lab that was published once (422 `never_published` on `lab` for a draft-status lab: archive it instead); with no draft it is a no-op that writes nothing. Audit `lab.draft_discarded`.

**Archive / unarchive** (`POST`/`DELETE /labs/{id}/archive`): sets `is_archived`, `updated_by`; learners get 404 and attempts are kept. Already in that state is a no-op that writes nothing. Audit `lab.archived` / `lab.unarchived`.

**Order** (`PUT /labs/order`, `{ids}`): the list must hold **every** lab id (archived too) **exactly once**, else 422 `set_mismatch` on `ids`; positions become 1 to n; the same order is a no-op that writes nothing. Audit `labs.reordered` `{lab_ids: [from, to]}`. Reordering does not change ownership (the loader writes `position` only when it creates a lab).

**Revisions** (`GET`): every published version, newest first, `{id, version, note, created_by, created_at}`. **Restore** (`POST /labs/{id}/revisions/{version}/restore`, `lock_version` optional and checked when sent): validates the revision's snapshot with today's rules and stores it **as the draft** only; the live lab changes when that draft is published. Unknown version 404. Audit `lab.revision_restored` `{version}`.

**Preview** (`POST /labs/{id}/preview`, `/preview/actions` `{version, action}`, `/preview/reset`): an admin plays the working copy with the learner API's shapes (`LabDetail` and `ActionResult`), the attempt's `id` is 0. It runs the same `Provider.Step` as a learner (D79) and writes **nothing** to the database and raises no event (no attempt, activity, notification or `LabCompleted`). Its state is held in the server's memory, per admin and lab, for two hours (at most 100 previews are kept; the oldest goes first). A change to the working copy, or a missing state, starts the preview over: the next open says `restarted`, and an action sent against the old version is 409 `lab_changed`. An action's `version` must be the state's, else 409. A rejected action is 422 `action_rejected` on `action`. Answers, indicators and the debrief follow the learner rules (nothing before completion). Shortcut: the state lives in one process, so with several API tasks a request that lands on another one starts the preview over; use one task or sticky routing for the admin (the preview is a tool for one admin).

**Overview** (`GET /labs/overview`, Markdown, or JSON with `?format=json`): for a chatbot, the labs that exist (slug, title, engine, domain, lesson, difficulty, status, summary; a lab with a draft shows its working copy's), the engines with their checkpoint kinds and descriptions, the domains and the lessons a lab may link to. Never a scenario, solution, decoy or briefing.

**Audit.** Each in the transaction of the change, never for a refusal or a no-op: `lab.created`, `lab.published`, `lab.draft_discarded`, `lab.archived`, `lab.unarchived`, `lab.revision_restored`, `labs.reordered`; subject type `lab`, labelled with the lab's title (the live row's). Entries hold slugs, engine keys, versions and counts, never scenario or solution text; draft saves, checks and previews are not audited.

## 8. Deployment architecture (AWS)

Decided in the Phase 7 impact check (D37 to D45, 2026-11-21). Region: `ap-southeast-1`. `<domain>` stands for the project's domain until it is registered.

```mermaid
flowchart TB
  U[Browser] -->|"app.domain"| CFA[CloudFront: web<br/>caches /_next/static]
  U -->|"media.domain"| CFM[CloudFront: uploads]
  U -->|"api.domain"| ALB
  CFA -->|"origin-app.domain<br/>+ secret origin header"| ALB[Application Load Balancer<br/>ACM certificate, host rules]
  CFM -->|OAC| S3U[(S3 uploads, private:<br/>avatars, lesson media)]
  ALB -->|"host: origin-app."| WEB[ECS service web<br/>Next.js standalone]
  ALB -->|"host: api."| API[ECS service api<br/>Go binary on distroless]
  subgraph WT[ECS service worker: one task, two containers]
    WRK[worker]
    SCH[scheduler]
  end
  API & WRK & SCH --> RDS[(RDS MySQL 8.4<br/>db.t4g.micro, private subnets)]
  API --> S3U
  API & WRK --> SES[SES API<br/>DKIM on domain]
  SM[Secrets Manager] -.-> API & WT & WEB
  API & WEB & WT -.-> CW[CloudWatch Logs]
  R53[Route 53: domain + hosted zone] -.-> CFA & CFM & ALB
```

| Piece | How it runs | Why |
|---|---|---|
| `web` | ECS service, Next.js standalone image. Reached only through CloudFront: the ALB rule for `origin-app.<domain>` requires a secret header that CloudFront adds, so the ALB address cannot bypass CloudFront | CloudFront caches `/_next/static` (immutable, hashed) from the app itself, so a deployment has no separate S3 sync step (D41) |
| `api` | ECS service, the Go production image (`cybercompass serve`, distroless, health check `/up`), `api.<domain>` straight on the ALB (no CloudFront) | The ALB's `X-Forwarded-For` entry is the real client, so per-IP limits (login lockout, register) stay per person (D41) |
| `worker` | ECS service with one task holding two containers from the api image: `cybercompass worker` (stop timeout 120 s, so running jobs finish) and `cybercompass scheduler` | Mail, notifications and the content package steps are queued jobs (D37, D86); the hourly reminders and pruning run in the scheduler with no extra AWS service (D38). The scheduler also logs the queue's figures once a minute as JSON for the CloudWatch alarms (D48) |
| migrations | One-off ECS task from the api image: `cybercompass cybercompass:release` (the preflight, then `migrate`, the content import, the course map health check and the replay of every lab; never the demo users) | Never on container start, so two api tasks cannot race; an unsafe configuration stops the release before anything changes |
| Database | RDS MySQL 8.4, `db.t4g.micro`, single AZ, private subnets, reachable only from the three services' security group | D43; Multi-AZ is a documented upgrade |
| Uploads | Private S3 bucket through the `s3` disk, served by CloudFront with origin access control | The bucket is never public (D41) |
| Transfers | A second private S3 bucket (`TRANSFERS_BUCKET`) for content package uploads and exports: the browser PUTs parts to presigned URLs (CORS rule from the app origin, `ExposeHeaders: ETag`), a lifecycle rule expires objects after 8 days | A package is never public and never on a task's disk (D70, §6.10) |
| Mail | SES v2 through the task role's permission (`MAIL_MAILER=ses`); DKIM on `<domain>` | No mail password to store (D39) |
| Network | Tasks in public subnets with public IPs; security groups accept traffic only from the ALB; RDS in private subnets; no NAT gateway | Cheapest path to ECR, Secrets Manager, CloudWatch, S3 and SES (D40) |

MVP deliberately leaves out, each documented as a later step:

- ElastiCache. Sessions, rate limits and the queue use **MySQL** (`sessions`, `rate_limits`, `jobs`), which is enough at this scale (D84, D86).
- A NAT gateway or VPC endpoints with private task subnets (D40), Multi-AZ RDS (D43) and infrastructure as code (D44).
- EventBridge: the scheduler is a container (D38).
- Container Insights (D48) and a permanent WAF (D50, trial first).

Configuration is read from environment variables only. Secrets come from Secrets Manager, injected through ECS task definitions; the task role grants S3 and SES access, so no AWS keys exist in the app's configuration. No AWS resource names appear in application code. Files go through `platform/storage` (the `s3` disk in production, a local directory in development).

## 9. Key decisions

> **Reading this table after F8.** D1 to D81 are kept as the record of why things are as they are; where one names a tool of the first backend implementation, the Go equivalent is in §1 to §4 and in D82 onwards (opaque `cc_session` cookie, Go tests, `cybercompass <command>`), and the rules in §6 and §7 govern. The reasons (same-site cookies, no tokens in scripts, deterministic labs, additive migrations) still hold.

> **Statuses.** **Active**: the row is here. **Carried**: the decision is **still binding**; its row moved to [ARCHITECTURE_APPENDIX.md](ARCHITECTURE_APPENDIX.md) and its rule now lives where the index names (a section of this file, a CLAUDE.md §3 row, a doc or the code); read the appendix row when a cited D-number needs its detail. **Historical**: moved and no longer binding. **Superseded by Dn**: replaced by Dn. A row marked "shortened" keeps its rules here and its full text in the appendix. `frontend/src/lib/docs/decisions.test.ts` keeps this index, the table and the appendix consistent with every D-number cited in the repository.

### Decision index

| D | Decision | Status |
|---|---|---|
| D1 | Same-site session cookie auth (an opaque cookie, D84) | Active |
| D2 | Modules with their own tables and one public service each (internal/<module>, D82) | Active |
| D3 | Rule-based personalization | Active |
| D4 | Roadmap snapshot plus computed status | Active |
| D5 | OpenAPI (Scramble) generates the TypeScript types | Superseded by D83 (appendix) |
| D6 | Database queue, cache and session in the MVP | Active |
| D7 | next-intl with a cookie locale | Active |
| D8 | Browser-simulated labs | Active |
| D9 | Cache Components off | Active |
| D10 | Route protection by a client RequireAuth gate backed by /me (revised in Phase 2) | Active |
| D11 | Dev containers keep vendor/ in a named volume, with OPcache on and timestamp validation | Historical (appendix) |
| D12 | Backend tests run on MySQL (cybercompass_testing), not SQLite | Active |
| D13 | Next.js dev server runs on the host (npm run dev); the web container is opt-in (--profile… | Active |
| D14 | Diagram content lives in lesson data (lesson_sections.payload.data), validated by a zod… | Carried: D17, D18, the block registry, CLAUDE.md §3 Lesson content model row (appendix) |
| D15 | Catalog search is a case-insensitive substring match on title and summary (LIKE,… | Active |
| D16 | An admin console exists: /api/v1/admin/* and a /admin web area for users, lessons, course… | Carried: CLAUDE.md §3 Admin console row, §6.6, §6.7, SECURITY_REVIEW (appendix) |
| D17 | One Content module owns every write to content tables, through one blocks.Registry | Active |
| D18 | JSON Schema per block type is the canonical contract (backend, opis/json-schema); zod… | Active |
| D19 | Once a lesson is edited in the admin (updated_by set, or a draft exists), the database… | Active |
| D20 | Lesson sections have stable UUIDs (uuid5 of lesson slug + section key for seeded content;… | Active |
| D21 | One MySQL schema, with table ownership per module | Active |
| D22 | Interactive 3D lesson blocks run only in a sandbox: <iframe sandbox="allow-scripts">… | Active |
| D23 | Lesson graph blocks (flow, tree, topology) render as static, themed SVG. flow and tree… | Active |
| D24 | The Assessment module owns its tables (assessments, questions, options, attempts,… | Carried: CLAUDE.md §3 Assessment row, §6.1, archtest/tables.yaml (appendix) |
| D25 | Phase 4 roadmap as an outline; the graph and map come in Phase 5 | Historical (appendix) |
| D26 | Assessment result reveals the key only for wrongly answered questions | Active |
| D27 | Roadmap graph and knowledge map: static SVG edges with our own HTML nodes | Carried: D23, CLAUDE.md §3 Roadmap row (appendix) |
| D28 | Labs run on the server, one action per request | Active |
| D29 | The Learning module owns exercises (exercises, questions, attempts, answers) and their… | Carried: CLAUDE.md §3 Lessons row, §6.4 (appendix) |
| D30 | A section referenced by an active exercise question cannot be deleted | Active |
| D31 | Exercise scoring: every question weighs the same and is all or nothing (multiple choice… | Carried: §6.4, questiontypes/grade.go (appendix) |
| D32 | Dashboard charts are our own static SVG components | Active |
| D33 | Learning activity is append-only, written only by listeners | Carried: §6.4, §6.5, CLAUDE.md §3 Lessons row (appendix) |
| D34 | Notifications: a database row plus opt-in mail | Carried: §6.5, CLAUDE.md §3 Progress row (appendix) |
| D35 | /dashboard is the learner's home: the page after login and the first header link | Carried: CLAUDE.md §3 Dashboard row (appendix) |
| D36 | Global search reuses the D15 substring match | Carried: D15, CLAUDE.md §3 Public reading row (appendix) |
| D37 | The queue worker runs as its own ECS service (worker, one task, cybercompass worker,… | Active |
| D38 | The scheduler is a second container in the worker task | Active |
| D39 | Amazon SES's API | Active |
| D40 | ECS tasks in public subnets with public IPs; RDS private | Active |
| D41 | Domain layout | Carried: DEPLOYMENT_AWS.md (appendix) |
| D42 | Security headers and a nonce-based CSP | Active |
| D43 | RDS MySQL 8.4, db.t4g.micro, single AZ | Carried: DEPLOYMENT_AWS.md (appendix) |
| D44 | AWS setup as documented CLI commands and JSON templates | Carried: DEPLOYMENT_AWS.md (appendix) |
| D45 | End-to-end tests with Playwright | Carried: CLAUDE.md §3 Critical workflow tests row, HANDOFF (appendix) |
| D46 | CI with GitHub Actions | Carried: CLAUDE.md §3 CI row, .github/workflows/ci.yml (appendix) |
| D47 | CD with GitHub Actions and OIDC | Carried: DEPLOYMENT_AWS.md (appendix) |
| D48 | Monitoring: budget, SNS and CloudWatch alarms | Carried: DEPLOYMENT_AWS.md (appendix) |
| D49 | Sleep and wake scripts | Carried: DEPLOYMENT_AWS.md (appendix) |
| D50 | AWS WAF as a trial | Carried: DEPLOYMENT_AWS.md (appendix) |
| D51 | Compass radial menu (Phase 7.5) | Carried: CLAUDE.md §3 Compass row, lib/navigation.ts (appendix) |
| D52 | Keyboard shortcut registry | Carried: CLAUDE.md §3 Compass row, lib/shortcuts (appendix) |
| D53 | Compass and shortcut preferences | Carried: CLAUDE.md §3 Auth and profile row, API_SPECIFICATION (appendix) |
| D54 | Feature track and a deploy-ready gate | Active |
| D55 | Blog posts beside lessons on a shared block-document core  | Carried: CLAUDE.md §3 Blog row, §6.7 (appendix) |
| D56 | Images in content files | Carried: CLAUDE.md §3 Content files row (appendix) |
| D57 | Course map: data model and API  | Carried: DATABASE_SCHEMA, §6.8 (appendix) |
| D58 | Course map history: saved live, audited, restorable  | Carried: §6.8 (appendix) |
| D59 | Course map rendering and shapes ; extends D23 and D27 | Carried: CLAUDE.md §3 Course map row, lib/graph/shapes (appendix) |
| D60 | Course map health check  | Carried: §6.8, content:check-graphs (appendix) |
| D61 | Course maps that would not fit their box  | Carried: the course-map renderer and its tests (appendix) |
| D62 | Expanding a course: new lessons join new topics  | Carried: CLAUDE.md §3 Course expansion row, CONTENT_AUTHORING_GUIDE (appendix) |
| D63 | Course map suggestions for admins  | Carried: coursemap.Suggest, §6.8 (appendix) |
| D64 | Course map line routing (UI round after F4) | Carried: HANDOFF Conventions, lib/graph/ortho.ts (appendix) |
| D65 | Course map line styles (UI round after F4) | Carried: CLAUDE.md §3 Course map row (EDGE_STYLES) (appendix) |
| D66 | Only Networking Fundamentals has a course map; F3 Part C is dropped | Carried: CLAUDE.md §3 Course map row (appendix) |
| D67 | Content packages go through the admin working-copy path  | Carried: §6.9, CLAUDE.md §3 Packages row (appendix) |
| D68 | Section sources  | Carried: CONTENT_AUTHORING_GUIDE, block schemas (appendix) |
| D69 | Recap and fun fact as callout tones; block metadata in the schemas  | Carried: CONTENT_AUTHORING_GUIDE, callout schema (appendix) |
| D70 | Transfers: storage and jobs  | Active |
| D71 | Course overview and AI authoring guide  | Carried: §6.10, content:format-guide (appendix) |
| D72 | F6 is done when it is dev-complete: an explicit, recorded exception to the D54… | Active |
| D73 | Lab ownership follows D19  | Carried: CLAUDE.md §3 Labs row, D19 (appendix) |
| D74 | Labs have their own small lifecycle, not the block-document core  | Carried: §7.2, labs.Admin (appendix) |
| D75 | Attempts are pinned to a scenario version; a breaking change restarts them  | Carried: §7.2, labs.Service (appendix) |
| D76 | One lab validator: a JSON Schema per engine, shared fixtures, reference checks  | Carried: CLAUDE.md §3 Labs row (Validator.Check), §7.2 (appendix) |
| D77 | Admin lab editor: one shell, an engine form per engine key, a raw-JSON fallback  | Carried: features/lab-admin (appendix) |
| D78 | Reference solutions, replayed before anything goes live  | Carried: §7.2, Validator.Check (appendix) |
| D79 | One execution path, and a side-effect-free preview  | Carried: CLAUDE.md §3 Labs row (Provider.Step) (appendix) |
| D80 | conclusion checkpoint and the first two new engines  | Carried: docs/labs/ADDING_AN_ENGINE.md (appendix) |
| D81 | Lab packages go through the F6 pipeline with a lab kind  | Carried: §6.9, §7.2 (appendix) |
| D82 | Backend in Go, a modular monolith  | Active |
| D83 | OpenAPI per module is the single API contract  | Active |
| D84 | Opaque database sessions and CrossOriginProtection  | Active |
| D85 | Problem details with issue codes; the frontend words errors  | Active |
| D86 | Queue on a reshaped jobs table, scheduler with GET_LOCK  | Active |
| D87 | Content files in YAML with a JSON Schema per file type  | Active |
| D88 | Lab grep -E on RE2  | Active |
| D89 | One static binary on distroless  | Active |
| D90 | Courses are created in the admin and by a content package (course admin, 2026-12-05) | Active |
| D91 | The zoom block: one pattern at smaller scales  | Active (shortened; full text in appendix) |
| D92 | The spectrum block: markers on a scale  | Active (shortened; full text in appendix) |
| D93 | The tension block: a trade-off on a balance  | Active (shortened; full text in appendix) |
| D94 | flow gets a feedback-loop layout; no new block type | Active (shortened; full text in appendix) |
| D95 | The cluster block: things grouped by what they share  | Active (shortened; full text in appendix) |
| D96 | An icon registry for blocks  | Active (shortened; full text in appendix) |
| D97 | Clickable things look clickable  | Active (shortened; full text in appendix) |
| D98 | Shell code is coloured by role  | Active (shortened; full text in appendix) |
| D99 | Options in shell code are explained from the tool's own page  | Active (shortened; full text in appendix) |

### Decisions

| # | Decision | Alternatives considered | Why |
|---|---|---|---|
| D1 | Same-site session cookie auth (an opaque cookie, D84) | JWT in localStorage, Next.js BFF proxy | Tokens can't be read by scripts, CSRF protection is built in, and it's the least custom code. The cost is the same-site domain constraint. |
| D2 | Modules with their own tables and one public service each (`internal/<module>`, D82) | Full DDD packages, nwidart/modules | Clear boundaries without a framework that fights the language's conventions |
| D3 | Rule-based personalization | ML or LLM recommendations | Transparent, testable, and honest about what it is |
| D4 | Roadmap snapshot plus computed status | Store status per node | No derived state that can drift, and history is kept across versions |
| D5 | → appendix. Superseded by D83. | | |
| D6 | Database queue, cache and session in the MVP | Redis | Fewer moving parts on AWS. Easy to switch later. |
| D7 | next-intl with a cookie locale | URL-prefixed locales | Simpler routing for an app that is mostly behind auth |
| D8 | Browser-simulated labs | Live containers | Safe by construction. A provider interface leaves room for containers later. |
| D9 | Next.js 16 with **Cache Components off** | Cache Components + `use cache: private` | Every route reads request cookies (locale, theme, session), and user data comes from the API on the client. With it on, every cookie read would need its own Suspense boundary for no real gain. Public catalog pages can opt into `fetch` revalidation. |
| D10 | Route protection by a client `RequireAuth` gate backed by `/me` (revised in Phase 2) | Cookie-presence check in `proxy.ts`; server-side `/me` call per navigation | The API can give guests a session cookie too, so its presence means nothing. A server-side check would add an API round trip to every navigation. The API enforces auth on every route regardless. |
| D11 | → appendix. Historical. | | |
| D12 | Backend tests run on MySQL (`cybercompass_testing`), not SQLite | In-memory SQLite | The schema uses MySQL features (FULLTEXT, enums, JSON). Tests run against the engine that runs in production. |
| D13 | Next.js dev server runs on the host (`npm run dev`); the `web` container is opt-in (`--profile web`) | Next.js inside Docker for development | Docker Desktop on Windows and macOS delays or drops file events across its file share, so hot reload in the container was unreliable. This is the setup Next.js's own docs recommend. The API, MySQL and the worker stay in Docker. |
| D14 | → appendix. Carried: D17, D18, the block registry, CLAUDE.md §3 Lesson content model row. | | |
| D15 | Catalog search is a case-insensitive substring match on title and summary (`LIKE`, wildcards escaped) | MySQL FULLTEXT | FULLTEXT ignores words under 3 characters and does not match prefixes ("netw"). At catalog scale substring search is predictable and fast enough. Revisit with a search engine if the catalog grows into the thousands. |
| D16 | → appendix. Carried: CLAUDE.md §3 Admin console row, §6.6, §6.7, SECURITY_REVIEW. | | |
| D17 | One `Content` module owns every write to content tables, through one `blocks.Registry` | The seeder and the admin each validating payloads their own way | Block rules exist once. The importer (seeder, `content:import`) and the admin actions call the same registry. |
| D18 | JSON Schema per block type is the canonical contract (backend, opis/json-schema); zod mirrors it for rendering; shared fixtures are checked by both test suites | zod only; hand-written backend rules only | The backend must reject bad content before it is stored, and errors name the exact field (`sections.1.payload.items.1`). Fixtures stop the two schemas drifting. |
| D19 | Once a lesson is edited in the admin (`updated_by` set, or a draft exists), the database owns it; imports skip it unless `--force` | The seeder always overwrites | Re-seeding must never destroy an admin's work. Lessons removed from a content file are archived, never deleted. |
| D20 | Lesson sections have stable UUIDs (uuid5 of lesson slug + section key for seeded content; content files carry an explicit `uuid` for sections made in the admin console, added by `content:export`); the API's section `id` is the UUID | Position-based ids | Phase 5 exercises link to theory sections; references must survive edits, reordering and re-imports. |
| D21 | One MySQL schema, with table ownership per module | A separate content database | Foreign keys from progress, topics and future exercises to lessons and sections, and the transactions across them, need one schema. No new AWS service. |
| D22 | Interactive 3D lesson blocks run only in a sandbox: `<iframe sandbox="allow-scripts">` (opaque origin) under a no-network CSP, with Three.js in a Web Worker on an OffscreenCanvas and a watchdog. Two block types share it: `scene-3d` (declarative, the default) and `script-3d` (admin-written Three.js, operator kill switch `CONTENT_SCRIPTED_3D`) | Author JS in the page; sanitising JS; a sandboxed iframe running code on its own thread; declarative-only | Admins asked for creative freedom up to code. Code on the app origin would be account takeover; a same-thread sandbox can still freeze the page and phish by navigating. The worker has no DOM, origin, storage or network and can be terminated. Decision record and threat model: [SANDBOXED_3D.md](SANDBOXED_3D.md). |
| D23 | Lesson graph blocks (`flow`, `tree`, `topology`) render as static, themed SVG. `flow` and `tree` are laid out by a pure dagre function (`lib/graph/layout.ts`); `topology` uses the author's positions. Nodes with details are keyboard buttons, and every graph has a text version | React Flow for lesson diagrams | Lesson diagrams are read-only. A pan-and-zoom canvas traps page scrolling and touch, and React Flow adds about 50 KB plus its CSS for no interaction a reader needs. SVG prints, follows theme tokens and stays legible because wide graphs scroll in their own box. dagre (about 19 KB gzip) loads only on lessons with a flow or tree. The Phase 5 roadmap follows the same approach (D27). |
| D24 | → appendix. Carried: CLAUDE.md §3 Assessment row, §6.1, archtest/tables.yaml. | | |
| D25 | → appendix. Historical. | | |
| D26 | The assessment result shows every domain score, band and the formula, and **reveals the correct answer and explanation only for questions the learner got wrong**. Correct answers are listed as correct without the key being restated. A new roadmap version is created only by an explicit "Update my roadmap" action | Revealing every question; regenerating automatically on submit | Learners learn from their mistakes without the whole key being handed out, which keeps retakes somewhat meaningful until the question pool grows (a follow-up content task: a larger pool with random selection per attempt). An explicit update means the path never changes behind the learner's back. |
| D27 | → appendix. Carried: D23, CLAUDE.md §3 Roadmap row. | | |
| D28 | Labs run **on the server**: each action goes to `POST /lab-attempts/{id}/actions`, a Go engine applies it to the attempt's stored state in memory and returns the output and the checkpoints passed; the browser only draws. Engines follow the §7.1 security rules | A TypeScript engine with a server re-check of the action log; one TypeScript engine on both sides through a Node service | A re-check means two interpreters that must agree forever (master prompt rule 4), and it ships the solution to the browser. A Node service adds an AWS service. Server engines cannot be faked, keep answers server-side, and give the `LabProvider` seam the same calls a future container provider needs. One request per command (about 50 to 100 ms) is acceptable for a training shell (Phase 5 decision, 2026-11-21). |
| D29 | → appendix. Carried: CLAUDE.md §3 Lessons row, §6.4. | | |
| D30 | **A section referenced by an active exercise question cannot be deleted.** the section writer, used by both publishing and the content importer, refuses with 409 naming the sections and questions; the lesson editor warns when such a section is removed from the draft and shows which questions use it | Clearing the reference and flagging it | Clearing would let an admin's publish break the next seed (the loader rejects missing references) and would leave questions without theory silently. Refusing keeps references valid everywhere. To remove the section, the exercise file changes first (no exercise admin yet). Archived questions do not block; their reference is set to null on delete. |
| D31 | → appendix. Carried: §6.4, questiontypes/grade.go. | | |
| D32 | Dashboard charts are **our own static SVG components** in `frontend/src/lib/charts` (bars, a line, a meter), drawn with the design tokens, rendered on the server where possible, laid out by container queries, and each paired with a data table for screen readers. Recharts is not installed | Recharts (named in the brief) | Same reasoning as D23 and D27: the five charts are simple (weekly bars, a cumulative line, domain bars with bands, assessment history, course completion), so a library adds 50 to 60 KB gzipped, client-only rendering and restyling work for little gain. Revisit for interactive exploration (zoom, brushing), many overlaid series, or more than about ten chart kinds |
| D33 | → appendix. Carried: §6.4, §6.5, CLAUDE.md §3 Lessons row. | | |
| D34 | → appendix. Carried: §6.5, CLAUDE.md §3 Progress row. | | |
| D35 | → appendix. Carried: CLAUDE.md §3 Dashboard row. | | |
| D36 | → appendix. Carried: D15, CLAUDE.md §3 Public reading row. | | |
| D37 | The queue worker runs as its own ECS service (`worker`, one task, `cybercompass worker`, three attempts) on the api image | Worker containers inside the `api` task; no worker (`sync` or `deferred` queue) | Every notification is queued after commit and a first publish fans out through `RecommendNewLesson`. With `sync` the publish request would wait for the fan-out and every mail call and fail with them; `deferred` drops failed jobs. A separate service keeps slow mail away from API requests and scales on its own. About $13 a month (Phase 7 impact check, 2026-11-21) |
| D38 | The scheduler is a **second container in the worker task** running `cybercompass scheduler`; it replaces the planned EventBridge rule that ran the schedule every minute | EventBridge every minute (the earlier plan); EventBridge Scheduler running `notifications:send-reminders` hourly | An hourly task runs only if the clock still reads minute 0 when the schedule starts, and a Fargate task takes 30 to 60 s to start, so reminders would be skipped; starting about 43 000 tasks a month also costs as much as a running container. A container keeps the schedule in `app.Scheduler` only and adds no AWS service; it runs as one task |
| D39 | Mail in production goes through **Amazon SES's API** (the SES mailer) with permission from the task role; `<domain>` is verified with DKIM. The AWS SDK serves S3 and SES | SES SMTP with stored credentials; a third-party SMTP service; no production mail | Password reset (Phase 2) needs mail, and notification email is opt-in (D34), so volume is tiny (about $0.10 per 1 000). The SDK is needed for S3 anyway, and the task role means no mail secret exists. SES starts in its sandbox: production access is requested during deployment |
| D40 | ECS tasks run in **public subnets with public IPs**; their security groups accept traffic only from the ALB. RDS sits in private subnets, reachable only from the tasks' security group. No NAT gateway | Private subnets with a NAT gateway (about $43 a month); private subnets with VPC endpoints (about $70 a month or more) | Tasks need outbound access to ECR, Secrets Manager, CloudWatch, S3 and SES. A public IP costs about $3.65 per task per month and inbound traffic is still refused. NAT is the documented hardening step |
| D41 | → appendix. Carried: DEPLOYMENT_AWS.md. | | |
| D42 | Security headers on every response: HSTS, `X-Content-Type-Options`, `Referrer-Policy: strict-origin-when-cross-origin` (`no-referrer` on `/reset-password`), `frame-ancestors`, `Permissions-Policy`; a **nonce-based CSP** set in `proxy.ts`, shipped report-only first and enforced once the E2E suite passes under it. The API sends the same non-CSP headers | No CSP; a static CSP with `'unsafe-inline'` | Every route is already dynamic (D9), so nonces cost little. The reset token sits in the URL and must not leak through the Referer header. The sandbox keeps its own stricter CSP (D22). As built (Part C): `style-src` allows inline style attributes (graphs and charts position with them; a nonce cannot cover an attribute); `CSP_REPORT_ONLY=true` is the runtime rollback; the API sends a deny-all CSP, CORP and the framing, sniffing, referrer and HSTS headers itself |
| D43 | → appendix. Carried: DEPLOYMENT_AWS.md. | | |
| D44 | → appendix. Carried: DEPLOYMENT_AWS.md. | | |
| D45 | → appendix. Carried: CLAUDE.md §3 Critical workflow tests row, HANDOFF. | | |
| D46 | → appendix. Carried: CLAUDE.md §3 CI row, .github/workflows/ci.yml. | | |
| D47 | → appendix. Carried: DEPLOYMENT_AWS.md. | | |
| D48 | → appendix. Carried: DEPLOYMENT_AWS.md. | | |
| D49 | → appendix. Carried: DEPLOYMENT_AWS.md. | | |
| D50 | → appendix. Carried: DEPLOYMENT_AWS.md. | | |
| D51 | → appendix. Carried: CLAUDE.md §3 Compass row, lib/navigation.ts. | | |
| D52 | → appendix. Carried: CLAUDE.md §3 Compass row, lib/shortcuts. | | |
| D53 | → appendix. Carried: CLAUDE.md §3 Auth and profile row, API_SPECIFICATION. | | |
| D54 | **Feature track and a deploy-ready gate.** Phases 1 to 7 are the initial build (v1). Every later feature gets a stable id `F<n>` in start order, never renumbered or inserted between others, with Parts A, B, C inside and commits `type(scope): summary (F<n> Part X)`; the compass (formerly Phase 7.5) is F1. Deployment is removed from the roadmap (the planned Phase 7 Part H): the owner deploys independently with DEPLOYMENT_AWS.md and `infrastructure/aws/`, whose guide, templates and scripts (CD draft, alarms, sleep and wake, WAF trial) stay as the owner's tools. In its place every feature passes a deploy-ready gate (migrations expand-only, `cybercompass:release` covers it, configuration in the production examples and task templates with a preflight check when unsafe, CSP, WAF, route inventory and ALB or CloudFront rules, uploads and jobs on the existing services, budgets, production parity on `docker-compose.prod.yml` with CI green, deployment docs) and its report carries Deploy notes | Keep decimal phases (7.5, 7.6) and Part H in the roadmap | Decimal numbers do not scale to an open-ended list of features and invite inserting work between finished phases. The owner deploys on their own schedule, so a deployment phase would stay open indefinitely; the gate instead keeps every feature deployable whenever the owner chooses to deploy. |
| D55 | → appendix. Carried: CLAUDE.md §3 Blog row, §6.7. | | |
| D56 | → appendix. Carried: CLAUDE.md §3 Content files row. | | |
| D57 | → appendix. Carried: DATABASE_SCHEMA, §6.8. | | |
| D58 | → appendix. Carried: §6.8. | | |
| D59 | → appendix. Carried: CLAUDE.md §3 Course map row, lib/graph/shapes. | | |
| D60 | → appendix. Carried: §6.8, content:check-graphs. | | |
| D61 | → appendix. Carried: the course-map renderer and its tests. | | |
| D62 | → appendix. Carried: CLAUDE.md §3 Course expansion row, CONTENT_AUTHORING_GUIDE. | | |
| D63 | → appendix. Carried: coursemap.Suggest, §6.8. | | |
| D64 | → appendix. Carried: HANDOFF Conventions, lib/graph/ortho.ts. | | |
| D65 | → appendix. Carried: CLAUDE.md §3 Course map row (EDGE_STYLES). | | |
| D66 | → appendix. Carried: CLAUDE.md §3 Course map row. | | |
| D67 | → appendix. Carried: §6.9, CLAUDE.md §3 Packages row. | | |
| D68 | → appendix. Carried: CONTENT_AUTHORING_GUIDE, block schemas. | | |
| D69 | → appendix. Carried: CONTENT_AUTHORING_GUIDE, callout schema. | | |
| D70 | **Transfers: storage and jobs (F6).** Packages and exports live in a separate private bucket (`${APP}-transfers`, no CloudFront, CORS for browser PUT from the app origin, lifecycle: expire after 7 days, abort incomplete multipart uploads after 1 day), because the media distribution may read the whole uploads bucket. Production uploads go straight from the browser to S3 (presigned multipart); local development uses a chunked upload endpoint behind the same interface. One `content_transfers` table (direction import or export; uploaded, validating, ready, applying, applied, failed; errors by path) per admin; another admin's transfer is 404. Validation and zip exports are queued jobs with a 900-second timeout and one attempt; a failed or timed-out job deletes its temporary files and leaves the transfer `failed` with a readable reason. Caps in the transfers package: 250 MB compressed, 1 GB uncompressed, 5 000 entries, a ratio cap per entry, 10 MB per JSON document, JSON depth 64; entries are unpacked one at a time. Single documents and the overview are returned directly. A scheduled command removes expired files and rows | The uploads bucket with random keys or narrowed CloudFront reads; a separate queue connection and worker container | The media CDN must never serve drafts. A large import delays notifications on the single worker, which is acceptable at this scale and documented in DEPLOYMENT_AWS (F6 impact check, 2026-11-24). |
| D71 | → appendix. Carried: §6.10, content:format-guide. | | |
| D72 | **F6 is done when it is dev-complete: an explicit, recorded exception to the D54 deploy-ready gate.** The app has not been deployed, so F6 finishes on the development stack (local transfers disk, the worker, the hourly prune in the scheduler service). The production code already written stays and is not extended: the S3 multipart path and the `transfers` disk, the preflight check, the `.env.production.example` entries; it is configuration-driven and changes nothing in development. Every AWS step F6 needs (the transfers bucket, IAM, CORS exposing `ETag`, the lifecycle rule, the CSP `connect-src` origin, the SeaweedFS browser-CORS check, the production-image 413 check, the production-parity run and the DEPLOYMENT_AWS updates, including the 960-second queue retry and its effect on notifications) is listed in IMPLEMENTATION_ROADMAP "Deferred until first deployment", linked from DEPLOYMENT_AWS and HANDOFF, and done before or during the first deployment | Finishing the AWS part now (resources the owner cannot test or pay for yet); dropping the production code | Work that cannot be run is guesswork, and the D54 gate exists so a deployment never meets surprises: a written checklist keeps that promise without building blind. Later features that touch AWS add their items to the same list (owner decision, 2026-11-24). |
| D73 | → appendix. Carried: CLAUDE.md §3 Labs row, D19. | | |
| D74 | → appendix. Carried: §7.2, labs.Admin. | | |
| D75 | → appendix. Carried: §7.2, labs.Service. | | |
| D76 | → appendix. Carried: CLAUDE.md §3 Labs row (Validator.Check), §7.2. | | |
| D77 | → appendix. Carried: features/lab-admin. | | |
| D78 | → appendix. Carried: §7.2, Validator.Check. | | |
| D79 | → appendix. Carried: CLAUDE.md §3 Labs row (Provider.Step). | | |
| D80 | → appendix. Carried: docs/labs/ADDING_AN_ENGINE.md. | | |
| D81 | → appendix. Carried: §6.9, §7.2. | | |
| D82 | **Backend in Go, a modular monolith (F8).** The backend is a Go program, one package per module (`internal/<module>`), each with handler, service and repository layers; modules never import each other: a need is an interface in the consumer's `deps.go`, implemented by the composition root (`internal/app`); event payloads live in the data-only `internal/shared/events`; read-only SQL joins across modules are allow-listed. `internal/app/archtest` (a `go test`) enforces the import rules and `depguard` repeats them in the editor. Business rules are written in this document and proved by tests and the golden import test | Keeping the first framework; a strangler proxy with byte-for-byte compatibility | Owner decision, 2026-11-29 (the PHP version is at the git tag `php-final`). Supersedes the framework parts of D1 and the module layout in §3. |
| D83 | **OpenAPI per module is the single API contract (F8).** Each module writes `internal/<m>/openapi.yaml` (OpenAPI 3.0.3) and refers to `backend/api/common.yaml` for problem details, issues, pagination and ids; oapi-codegen generates a strict server per module; `cybercompass openapi:bundle` merges everything into `backend/api/openapi.json`, refusing duplicate schema names, `operationId`s and path and method pairs; `kin-openapi` validates every request against it before the handler runs; `openapi-typescript` generates the frontend's `src/lib/api/schema.d.ts`. CI regenerates both sides and fails on a diff. Multipart and raw-body routes may use plain handlers but stay fully described in the spec | Code-first (huma); one spec file for all modules; hand-written frontend types (the Phase 3 choice) | One contract, two generated sides: a mismatch is a compile error on either side. Supersedes Scramble (ARCHITECTURE §5 "Types"). |
| D84 | **Opaque database sessions and `CrossOriginProtection` (F8, from Phase 2).** The session cookie holds a random token whose SHA-256 is the `sessions` row; "remember me" is a 30-day sliding session; changing the password, a password reset (also admin-triggered), a suspension and a role change revoke every session of the user. CSRF is Go's `http.CrossOriginProtection` with the frontend origins (`CORS_ALLOWED_ORIGINS`) as trusted origins: no XSRF cookie, no CSRF endpoint, no 419 | Cookies built for a framework's SPA mode; double-submit tokens; JWT | Nothing to encrypt with an app key, nothing for scripts to read, and the browser-enforced headers make tokens unnecessary (Phase 0 tests the three cases: frontend origin allowed, unknown origin refused, server-to-server allowed). Supersedes the framework parts of the earlier design. |
| D85 | **Problem details with issue codes; the frontend words errors (F8).** Every error is `application/problem+json` `{type, status, code, title, issues?: [{path, code, params, message}]}`; `path` is dotted as before; `code` comes from a closed list; `message` is English for logs, the CLI and chatbot-facing reports. The app words codes with `errors.issues.*` (en, vi) through `useIssueText`; the server keeps en and vi only for emails and notification content | Server-worded messages in both languages | One wording system, as notifications already work (D34). Replaces the error envelope of API_SPECIFICATION.md. |
| D86 | **Queue on a reshaped `jobs` table, scheduler with `GET_LOCK` (F8, Phases 2 and 6).** Jobs are typed by `kind` with a JSON payload, enqueued in the same transaction as the write that causes them, claimed with `FOR UPDATE SKIP LOCKED` and a lease, run in a goroutine pool with per-kind timeouts and graceful shutdown; the scheduler's tickers take a MySQL named lock so two containers never run a task twice. Throughput rate limits are in memory per instance; security limits (login, lockout, register, password change and reset) are in MySQL (`rate_limits`) | Redis queues; SQS; all limits in MySQL | No new AWS service (D6, D38), and a job exists if and only if its cause committed. |
| D87 | **Content files in YAML with a JSON Schema per file type (F8, Phase 1).** The content files are YAML (literal blocks keep Markdown and code readable), each type validated by `backend/contracts/content/<type>.schema.json` on import with file, line and column in errors; the content is embedded in the binary, `--dir` reads from disk and `content:export` writes YAML into the source tree in development. Import rules (D19, D24) are unchanged | JSON; code files | Content will be written by chatbots; a schema per file catches their mistakes early. |
| D88 | **Lab `grep -E` on RE2 (F8, Phase 7).** Go's `regexp` runs learner patterns in linear time, so the PCRE backtracking limits are unnecessary; backreferences and lookaround are not supported and answer the same refusal as an invalid pattern | `regexp2` (PCRE-like, with a timeout) | Safer by construction; `content:check-labs` replays every solution to prove no lab needs PCRE. Amends §7.1 "No ReDoS". |
| D89 | **One static binary on distroless (F8).** `cybercompass` holds `serve`, `migrate`, `healthcheck`, `openapi:bundle` and, phase by phase, `worker`, `scheduler` and the `content:*` and `cybercompass:*` commands; the production image is `distroless/static:nonroot` (about 23 MB, no shell; health checks run `cybercompass healthcheck`); development uses the same Dockerfile's `development` target with air | Alpine; scratch | Smallest attack surface with CA certificates and time zones built in. |
| D90 | **Courses are created in the admin and by a content package (course admin, 2026-12-05).** `POST/PATCH /admin/content/courses`, `PUT …/published` and a `course` package that may carry `course`, `chapters` and `graph`. A course written in the admin or by a package is owned by the database (D19: `courses.updated_by`, migration 00002): `content:import` skips its metadata unless forced, and a YAML course a package updates becomes owned with a `content_file` warning. A **published** course keeps its details when a package names it (warning `course_published`); an unpublished one is updated. A course is never published with zero published lessons (422 `no_published_lessons`, on the route and in `content:import`), and an import never publishes (D67). Unpublishing hides the course (every learner query filters `is_published`) and deletes nothing. A map saved in the admin is replaced only with `replace_map` (the admin checkbox, `--replace-map`, the transfer's `validate` body), and the replaced map stays in `course_graph.saved` history (D58). Prerequisite cycles of any length are refused; the YAML importer does not check them yet | A separate course editor; publishing from a package; letting a package overwrite a published course | One authoring path for courses (D67: the admin and packages share the code), so the rules and audit entries are the same, and a new course can arrive in one `.ccpkg.zip`. |
| D91 | **The `zoom` block: one pattern at smaller scales (F10, 2026-12-06).** 2 to 5 levels of 2 to 8 items (`label` ≤ 40, `note` ≤ 80, `detail` ≤ 400, `tone`); every level but the last names the `focus` item the next level zooms into; from level 2 `same_as_above` (≤ 200) says what repeats. Item ids are unique per level; facts need sources. Rules in `checkZoom` and the zod mirror with the same codes (`duplicate_id`, `unknown_id`, `focus_required`, `focus_on_last`, `same_as_above_first`). Layout A: zooming grows the target's box to full width (Motion shared layout; nothing animates under reduced motion), siblings become chips, a breadcrumb zooms out; text is never scaled (D23, D27, D59); keyboard, a nested text version and print show every level; loaded on demand; no course-map shape is suggested. **Wiring for any new block** (copy this): schema and fixtures, registry entry and `metas`, both content-schema enums (`TestContentSchemasListEveryBlockType` fails if one misses a type), reading time, guide rows, renderer, editor with preview, en and vi. Full text: appendix. | Literal nesting at every width; a `tree` with a repeat flag; a viewBox zoom | A repeated shape is the point; layout A keeps one layout to test and full-size text (owner, 2026-12-06). |
| D92 | **The `spectrum` block: markers on a scale (F11 Part A, 2026-12-06).** `scale` is `linear`, `log` or `ordinal` (ordinal has no numbers); numeric scales take a `value` per marker (positive on `log`), an optional `unit` and optional `bands`; `ends` names the two ends. `ns` and `B` get decimal SI prefixes (µs, ms; kB with a lowercase k, never "KB"); `B` is decimal, so KiB and MiB are a free-text unit. Rules in `checkSpectrum` and the zod mirror, same codes (`value_required`, `value_forbidden`, `value_not_positive`, `duplicate_id`, `bands_on_ordinal`, `band_order`, `band_outside`, `band_overlap`, `unit_on_ordinal`). Drawn at real pixel width in own SVG and HTML (no chart library, D32); labels are placed by the pure `spectrum-scale.ts` with leader lines; comparing two markers says "orders of magnitude" only on a log scale, the difference on a linear one, nothing on an ordinal one; arrow keys, a text version and print. **Every guide example cites only a source its author opened and read, numbers copied exactly** (`fixtures/<type>.example-sources.json`, `TestSourcedExamplesAreComplete`). Wiring as D91. Full text: appendix. | A chart library; one scale for every unit | Placement is a layout rule, so it lives in one tested module; honest comparison wording per scale (owner, 2026-12-06). |
| D93 | **The `tension` block: a trade-off on a balance (F11 Part B, 2026-12-06).** Two opposed sides (`left`, `right`) and 2 to 7 `settings` between them (`position` 0 to 100 rising strictly, `text` ≤ 400, optional `left_effect` and `right_effect` ≤ 160 as plain strings), optional `initial` and `recommended`. Rules in `checkTension` and the zod mirror (`duplicate_id`, `position_order`, `unknown_id`). Only the beam rotates (up to 10°, Motion spring; plain div under reduced motion); cards and labels stay full-size HTML (D23, D27, D59). The slider is a real ARIA slider (stops evenly spaced by index, `aria-valuetext` the setting's label, arrows, Home, End, Page keys, click snaps to the nearest stop) and the panel a polite live region; the recommended stop has a diamond and a legend; text version and print list every setting. Examples cite only what was read (round robin's time slice from OSTEP chapter 7; page sizes from the kernel's HugeTLB documentation, qualitative); extra examples are `fixtures/<type>.example-N.json`. No course-map shape is suggested. Wiring as D91. Full text: appendix. | Structured `{gain, loss}` effects with icons; a rotating card layout | Plain strings keep the editor and schema small; only the beam rotating keeps text at full size (owner, 2026-12-06). |
| D94 | **`flow` gets a feedback-loop layout (F12 Part A, 2026-12-07); no new block type.** `layout: "loop"` draws a ring: `loop` lists 3 to 10 unique node ids in order, every step (including the closing one) is an edge; optional `loop_kind` (`reinforcing` or `balancing`), `loop_label` (≤ 40), edge `effect` (`same` or `opposite`) and `delay`, node `kind: "lever"`; nodes outside the ring need an edge to a ring node. Rules in `checkFlowLoop` and the zod mirror (`loop_required`, `unknown_id`, `duplicate_id`, `loop_edge_missing`, `loop_chord`, `loop_detached`, `loop_fields_without_layout`, `loop_kind_mismatch`: an odd number of `opposite` edges balances). **`loop_kind` is shown only when authored**; when every ring edge has an effect and it is missing, `Registry.Hints` returns the non-blocking `loop_kind_missing` (a package-import warning; `httpx.Issue` has no severity, so hints are a separate channel, `Type.Hint`). `lib/graph/loop.ts` lays the ring out over static SVG with real-size text; a ring wider than its column becomes a list, never a shrunken drawing (the ring is for about six or fewer short-labelled nodes). Guide examples are sourced (RFC 5681; NIST SP 800-61 Rev. 3, noting Rev. 2's model is superseded). Full text: appendix. | A new `loop` block; a separate `cause-effect` type | Everything a loop needs is `flow`'s; a second type would copy it (CLAUDE.md §4). |
| D95 | **The `cluster` block: things grouped by what they share (F12 Part B, 2026-12-07).** 2 to 6 `groups` (`id`, `label` ≤ 40, `common` ≤ 200 required, `tone`) and 2 to 24 `items` (`id`, `label` ≤ 40, `groups`: one or two ids, optional `kind`, `ref`, `detail` ≤ 400). Reuses topology's vocabulary: `tone` is its zone tones plus `accent` and `muted`, `kind` its device kinds plus `concept`. `ref` is a security identifier (ATT&CK, CWE, CVE, CAPEC); the link is built in one place, `blocks.RefURL` and `refUrl`, held together by `fixtures/cluster.refs.json` (CVE links go to cve.org, owner's choice); an author never writes the URL. Rules in `checkCluster` and the zod mirror (`duplicate_id`, `unknown_id`, `max_items`, `pattern`, `group_empty`, `region_full`: more than 6 items in a region of a two or three group drawing). The non-blocking hint `region_cards` fires when such a region holds more than 3 items. Two or three groups draw as overlapping circles (`lib/graph/venn.ts`) only when every chip fits and the drawing fits the column; otherwise (and for four to six groups) as cards that mark a shared item "also in ..."; HTML at full size; selecting a group or item shows its line or detail; text version, print list. No course-map shape is suggested. Full text: appendix. | A new block per grouping kind; a hub or matrix course-map shape | `tree`, `comparison` and topology's zones cannot hold "an item in two groups" (owner, 2026-12-07). |
| D96 | **An icon registry for blocks (F13, 2026-12-08).** `backend/contracts/icons/registry.json` is the one vocabulary (117 ids in 10 groups: id, Lucide source, group, `en` and `vi` labels, keywords). One id per concept; synonyms are keywords. Content stores only the id. Blocks get an optional `icon`: `callout`, `steps` items, `comparison` columns, `tree` nodes, `layer-stack` layers, `timeline` events, `zoom` items, `spectrum` markers, `cluster` items, `flow` nodes, `topology` devices; a `steps` item or comparison column is a string or an object, and a plain string stays a string, so old content and exports are unchanged. `blocks.checkIcons` (one walk over any field named `icon`) refuses an unknown id with `unknown_icon` and the three closest ids; topology and cluster `kind` maps onto registry ids through `kinds`, and `icon` overrides it. Icons are decorative (`aria-hidden`), never the only carrier of meaning, fixed-size, no brand logos. Authoring: an `IconPicker` dialog over one gallery, the admin Icons page for review; `icon_not_drawn` is a non-blocking import warning. Bundle: validation imports only the id list; the Lucide map loads through `import()` when a block draws an icon. Inline `:icon[id]` in prose is not part of this decision. Full text: appendix. | A free `icon` string; an enum in each schema; an icon registry in the frontend only; SVG files in content | One list for the validator, renderers, picker and AI guide, a small bundle, and round-trip safety. |
| D97 | **Clickable things look clickable (F14, 2026-12-08).** (1) **One cursor rule** in `globals.css` `@layer base`: every control that reacts to a click gets the hand (`button`, `summary`, `select`, `label[for]`, checkbox, radio, range and file inputs, `[role=button\|tab\|option\|menuitem\|radio\|switch]`) and `not-allowed` when disabled; not text fields, links or `role=slider`. (2) A click that only a mouse needs may stay on a non-interactive element only beside a real keyboard control (the `aria-hidden` stop dots of `tension`); it carries `cursor-pointer` and no role. Anything else clickable in a block is a `<button>` or an SVG element with `role=button`, `tabIndex` and a key handler. (3) **`zoom` (refines D91):** a `focus` item is a button with ZoomIn and a ring; an item with `detail` is a button with a chevron (turned up and tinted while open, never the ring); any other item is a static box; a level with a detail item shows the hint `learn.zoom.detailHint`. (4) `StepFrame`'s arrow column is `pointer-events-none` and its buttons `pointer-events-auto`; its arrow sits at a fixed offset from the stage top (`mt-2`) and never moves (`e2e/step-arrows.spec.ts`). (5) `ItemHeader` is the one `[icon][label][marker]` layout for an icon beside wrapping text. (6) A note is body font with `tabular-nums`; "same pattern" has a hairline and no fill or side bar. **Check:** `e2e/block-clicks.spec.ts` (`elementFromPoint` on every control of zoom, cluster, spectrum, tension and flow-loop, and the cursor of each kind). Full text: appendix. | A cursor class on every new control; turning the stop dots into buttons; widening padding to clear the arrows | One rule covers later controls, markers say what a click does, and a test finds a covered control instead of a reader. |
| D98 | **Shell code is coloured by role (F15, 2026-12-09).** `frontend/src/lib/shell-syntax` is a pure, lossless, linear tokenizer: it never throws and returns plain text above the 10,000-character code limit or for another language (`bash`, `sh`, `shell`, `zsh`; `console`, `shell-session`; `powershell`, `ps1`, `pwsh`). Roles: `prompt`, `command`, `subcommand`, `option`, `argument`, `path`, `string`, `variable`, `operator`, `keyword`, `comment`, `output`. It guesses nothing: a short option's value is the next argument; a subcommand comes only from `subcommands.ts` (one test per tool, reference URL in a comment); wrappers (`sudo`, `env`, `time`, `nohup`, `watch`, `xargs`, `exec`) pass through to the real command. A `bash` block whose first line starts with `$ ` is a session like `console`. Six `--syntax-*` tokens, each at least 4.5:1 on `--color-paper-3` in both themes (`syntax-contrast.test.ts`); colour is never the only signal (command and keyword are weight 500, a comment is italic) and there is no legend. `ShellCode` renders a `data-tok` span per token; no token is a tab stop; text, selection, wrapping and copy are unchanged. Used by the learning code block, assessment code through the optional `code_language` (migration 00003) and the lab terminal's echoed history (the live input and output stay plain). Not built: other languages (a Shiki proposal) and a per-block `explain`. Full text: appendix. | One generic highlighter; a regex-only one; a 600 weight; a colour legend; focusable tokens; guessing an assessment snippet's language | Roles show which word is the program and which are options and values; the tokenizer is data driven, testable and lossless. |
| D99 | **Options in shell code are explained from the tool's own page (F16, 2026-12-10).** (1) One dictionary per tool in `frontend/src/lib/shell-syntax/options/tools/` (60; `index.ts` `TOOL_LOADERS` registers each and a test fails on an unregistered file; `git`, `docker` and `podman` are split per command in `subs/<tool>/`); an entry is `{ names, value?, text: { en, vi? }, paraphrased? }`, and **every sentence is the page's own words** (the file names the page and read date; a rewrite is `paraphrased`; tests check structure only, accuracy is reviewed). (2) `explainOptions` reads like getopt (combined short flags, a value letter takes the rest of the word or the next word, an unknown letter shows "not in our list"), with per-tool switches `bare`, `style: "words"`, `stopAtArg`, `looksLikeArgument`. (3) **Lazy:** nothing loads until someone points at an option or opens the list; `loadFor(tokens)` loads only the block's tools and used commands (`e2e/shell-options-loading.spec.ts`). (4) Hover or tap opens one popover (option, a sentence per letter, "from man X"); Escape or a press elsewhere closes it; no token is a tab stop; a collapsed "Options in this command" list serves keyboard, screen-reader and print users (it loads on `beforeprint`). Used in lesson and post code blocks, and in assessment code **only on the result page** (owner, 2026-12-10): during an open attempt `QuestionCode` shows colours but no popover, no list and loads nothing. (5) Interface strings are en and vi; sentences are English (`text.vi` falls back). Not built: lab-terminal popovers, a per-block `explain`, podman globals, ssh options after the destination. Full text: appendix. | Sentences from memory or a model; fetching man pages at run time; one bundle with every tool; focusable tokens; a hover-only tooltip; a panel that covers the code | A beginner sees what `-xzf` means in the tool's own words without leaving the lesson, and a page with no shell block pays nothing. |

## 10. Risks

| Risk | Mitigation |
|---|---|
| Cookie auth breaks across domains in deployment | Document the domain setup, and test the deployed CSRF/login flow in Phase 7 |
| Writing lesson content takes most of the time | Fixed content budget per phase; see IMPLEMENTATION_ROADMAP |
| Roadmap graph readability on mobile | A list/outline view of the same data below the `md` breakpoint |
| 3D adds bundle weight | Dynamic import per lesson, and a static fallback image |
| Bilingual content doubles authoring | See open decision in IMPLEMENTATION_ROADMAP |
