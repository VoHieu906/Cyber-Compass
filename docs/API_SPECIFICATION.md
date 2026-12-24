# API Specification

The API is versioned under `/api/v1`. Requests and responses are JSON.

> **Contract:** the authoritative contract is [backend/api/openapi.json](../backend/api/openapi.json), bundled from `backend/api/common.yaml` and each module's `backend/internal/<module>/openapi.yaml` (D83) and served at `/docs/api` outside production. The frontend's types are generated from it. The endpoint map below is the readable overview; when they differ, the OpenAPI files win.

## Conventions

### Request

- Headers: `Accept: application/json`. The session is the `cc_session` cookie (send credentials); there is no CSRF token: the API refuses cross-origin writes by `Origin` and `Sec-Fetch-Site` (F8, D84).
- `Accept-Language: en | vi` selects the language of validation messages and translated content.
- IDs in URLs: **slugs** for public content (`/courses/network-fundamentals`), numeric IDs for user-owned records (`/assessment-attempts/42`).
- Field names use `snake_case` on the wire. The generated TS types keep that casing, so there is no mapping layer.

### Success envelope

```json
{ "data": { ... } }
```

Collections:

```json
{
  "data": [ ... ],
  "meta":  { "current_page": 1, "per_page": 12, "total": 48, "last_page": 4 },
  "links": { "next": "...", "prev": null }
}
```

Response shapes are generated from the OpenAPI contract. Pagination is `?page=` and `?per_page=` (max 50).

### Errors (Go, D85)

Every error is RFC 9457 problem details, `Content-Type: application/problem+json`:

```json
{
  "type": "about:blank",
  "status": 422,
  "code": "validation_failed",
  "title": "The request is not valid.",
  "issues": [{ "path": "email", "code": "required", "message": "This field is required." }]
}
```

`issues` appears on 422 (and on 429 for the login lockout): `path` is dotted (`sections.3.payload.items.0`), `code` is a stable issue code the app words in its own language (`errors.issues.*`), `params` carries the values the wording needs (`{"min": 8}`), and `message` is English for logs, the CLI and chatbot-facing reports. The schema is `Problem` in `backend/api/common.yaml`.

| Status | `code` | When |
|---|---|---|
| 400 | `bad_request` | The body could not be read (malformed JSON, wrong content type) |
| 401 | `unauthenticated` | No or expired session |
| 403 | `forbidden` | A policy denied access |
| 403 | `cross_origin` | A state-changing request from an origin that is not the frontend (D84) |
| 404 | `not_found` | Missing resource, or another user's resource (no leak) |
| 405 | `method_not_allowed` | The path exists, the method does not |
| 409 | `conflict` | State conflict (e.g. resubmitting a submitted attempt) |
| 413 | `payload_too_large` | Body above 16 MB |
| 422 | `validation_failed` | The request breaks the contract or a business rule, with `issues` |
| 429 | `too_many_requests` | Rate limited, with a `Retry-After` header |
| 500 | `server_error` | Generic message only, no internals |
| 503 | `service_unavailable` | A dependency is down |

Issue codes from the contract check: `required`, `type`, `min_length`, `max_length`, `min_items`, `max_items`, `minimum`, `maximum`, `enum`, `pattern`, `format`, `unknown_field`, `unique_items`, `invalid`. Business-rule codes are added by the phase that adds the rule. `419 csrf_mismatch` no longer exists.

### Filtering and sorting

`?filter[domain]=networking&filter[difficulty]=2&q=dns&sort=-published_at`, where `sort` takes a comma-separated list of fields and `-` means descending. Each endpoint whitelists its filter and sort fields.

## Authentication (✅ Phase 2)

Passwords: 8 to 128 characters, at least one letter and one number.

| Method | Path | Notes |
|---|---|---|
| POST | `/api/v1/auth/register` | name, email, password, password_confirmation. Logs in on success (201). 10 per hour per IP. |
| POST | `/api/v1/auth/login` | email, password, remember (bool). 5 failures per email+IP lock it for 60 s (429 with `errors.email`). |
| POST | `/api/v1/auth/logout` | |
| POST | `/api/v1/auth/forgot-password` | email. Always returns 202, so it never reveals whether an email exists. |
| POST | `/api/v1/auth/reset-password` | token, email, password, password_confirmation. Ends every session of that user. |
| GET | `/api/v1/me` | Current user with profile, goal and preferences |

## Endpoint map

🔓 public · 🔒 requires auth

### System

| | Method | Path | Status |
|---|---|---|---|
| 🔓 | GET | `/up`: 200 while the process serves HTTP; touches no dependency (load balancer and container checks) | ✅ Phase 0 |
| 🔓 | GET | `/api/v1/health`: `{data: {status ok\|degraded, database ok\|down, version, sha, built_at}}`, always 200 while the API is up. `version` is the repository's `VERSION` (SemVer; a development build is `<VERSION>-dev+<sha>`), `sha` the commit's short SHA and `built_at` the build time (RFC 3339, UTC; a development build gives its commit's time), stamped into the binary at build time (`platform/buildinfo`, D109); `unknown` where the build had none. No secret and nothing about the environment | ✅ Phase 0, sha and built_at F22 |

### Profile and preferences

| | Method | Path | Status |
|---|---|---|---|
| 🔒 | PATCH | `/me/profile` (name, phone, date_of_birth, education_level) | ✅ Phase 2 |
| 🔒 | POST | `/me/avatar` (multipart `avatar`: jpg/png/webp, 64–6000 px, ≤ 2 MB; stored as a 256 px WebP under a random name) | ✅ Phase 2 |
| 🔒 | DELETE | `/me/avatar` | ✅ Phase 2 |
| 🔒 | PATCH | `/me/preferences` (locale, theme, `timezone` (an IANA name, legacy aliases such as Asia/Saigon accepted, Phase 6), `compass_enabled` (boolean), `sync_outline_folding` (boolean, D113: "On this page" folds with the content, default true) and `shortcuts` (an object of action id to `{code \| key, mod?, ctrl?, alt?, shift?, meta?}` or null for disabled, at most 64; `{}` resets all; F1, D53); any of them). `/me` returns them under `profile` | ✅ Phase 2, timezone Phase 6, compass and shortcuts F1 |
| 🔒 | PUT | `/me/password` (current_password, password, password_confirmation). Ends other sessions. | ✅ Phase 2 |
| 🔒 | PUT | `/me/learning-goal` (`career` slug, `self_level` beginner/intermediate/advanced, `weekly_minutes` 30 to 2400, `domains[]` slugs). Every field is optional and only the ones sent change; null clears. Returns me, whose `learning_goal` is `{career {slug, title} \| null, self_level, weekly_minutes, domains[]}` or null. Changing the career never rebuilds the roadmap. | ✅ Phase 4 |
| 🔒 | GET/PUT | `/me/notification-preferences`: GET lists every type `[{type, in_app, email}]` (defaults in app on, email off); PUT `{preferences: [{type, in_app, email}]}` changes the types sent (distinct, all three fields required) and returns the full list | ✅ Phase 6 |

### Taxonomy and careers

| | Method | Path |
|---|---|---|
| 🔓 | GET | `/domains` (with published course counts). ✅ Phase 3 |
| 🔓 | GET | `/careers`. ✅ Phase 3 |
| 🔓 | GET | `/careers/{slug}` (responsibilities, domains with required level, skills, suggested courses, `roadmap.stages[].topics[]` with `requires`). ✅ Phase 3 |

### Catalog

| | Method | Path |
|---|---|---|
| 🔓 | GET | `/courses` (q, filter[domain], filter[difficulty], filter[favorited] for signed-in viewers, sort = newest, title, -title, difficulty, -difficulty, duration, -duration; page, per_page default 6). Signed-in viewers get `is_favorited`. ✅ Phase 3 |
| 🔓 | GET | `/courses/{slug}` (chapters, lessons, objectives, skills, prerequisites, up to 3 related, and `graph`: the course map or null, F3). The same for every viewer. ✅ Phase 3 |
| 🔒 | GET | `/courses/{slug}/progress` (enrolled, favorited, completed/total lessons, percent, next lesson, status of each lesson). ✅ Phase 3 |
| 🔒 | POST/DELETE | `/courses/{slug}/favorite` (idempotent). ✅ Phase 3 |
| 🔒 | POST | `/courses/{slug}/enroll` (idempotent: 201 the first time, then 200). ✅ Phase 3 |

### Learning

| | Method | Path |
|---|---|---|
| 🔒 | GET | `/lessons/{slug}` (typed sections, objectives, takeaways, resources, course prerequisites, previous and next lesson across chapters, my progress, and `exercise` from Phase 5). ✅ Phase 3 |
| 🔒 | POST | `/lessons/{slug}/start` (idempotent). ✅ Phase 3 |
| 🔒 | POST | `/lessons/{slug}/complete` (`time_spent_seconds`, counted up to 4 h per call; returns `{status, completed_at}`; the client refetches the course progress, E22). Rules: ARCHITECTURE §6.4. ✅ Phase 3 |
| 🔒 | GET | `/lessons/{slug}/exercise`: questions **without answers**, each with its theory section `{id (UUID), heading}`; `pass_percent`, `question_count`, `passed`, `best_score`, `attempt_count`. 404 when the lesson has no exercise or learners cannot see it. ✅ Phase 5 Part B |
| 🔒 | POST | `/lessons/{slug}/exercise/attempts` `{answers: [{question_id, response}], time_spent_seconds?}` (rate limit `exercise-attempts`, 20 per minute): 201 with the result. A question left out is unanswered and wrong; a response of the wrong shape, a question of another exercise or the same question twice is 422 and nothing is written. A passing attempt completes the lesson (D31). ✅ Phase 5 Part B |
| 🔒 | GET | `/exercise-attempts/{id}`: one of my attempts with its result; anyone else's is 404. ✅ Phase 5 Part B |

The lesson (`GET /lessons/{slug}`) carries `exercise: {question_count, pass_percent, passed}` or null, and `POST /lessons/{slug}/complete` returns 422 (issue `exercise_required`) for a lesson whose exercise is not passed yet; completions recorded before the exercise existed stay. Roadmap and knowledge map lessons carry `exercise: {passed}` or null.

Question payloads and responses by type (`Learning\Services\QuestionTypes`; option, item and right-item ids are display positions, so an id never reveals an answer):

| Type | `payload` | `response` |
|---|---|---|
| `single_choice` | `{options: [{id, label}]}` | `{option: id}` |
| `scenario` | `{scenario, options}` | `{option: id}` |
| `multi_choice` | `{options}` | `{options: [id]}` (exact set) |
| `true_false` | `{}` | `{value: bool}` |
| `fill_blank` | `{text (one ___ per blank), blanks: n}` | `{blanks: [text]}` (case and spacing ignored) |
| `matching` | `{left: [{id, label}], right: [{id, label}]}` (right shuffled) | `{matches: [right id or null per left item]}` |
| `ordering` | `{items: [{id, label}]}` (shuffled, never already in order) | `{order: [id]}` |

Result shape (D31: `correct_answer` is null when the answer was right; it has the response's shape, except blanks, which list every accepted text):

```json
{ "data": {
  "id": 4, "lesson": { "slug": "osi-model", "title": "The OSI model" }, "score": 80, "passed": true, "pass_percent": 70,
  "correct": 4, "total": 5, "submitted_at": "...", "lesson_status": "completed",
  "questions": [{ "id": 17, "position": 3, "type": "fill_blank", "prompt": "...", "payload": { "text": "...", "blanks": 3 },
                  "section": { "id": "7c1e...", "heading": "Encapsulation" },
                  "response": { "blanks": ["segment", "packet", "cell"] }, "is_correct": false,
                  "correct_answer": { "blanks": [["segment"], ["packet"], ["frame"]] }, "explanation": "..." }]
} }
```

### Assessment (✅ Phase 4 Part A)

| | Method | Path |
|---|---|---|
| 🔒 | GET | `/assessments/active`: slug, title, description, `question_count`, `domains[]` (slug, name, question_count), `formula` (the same object as in the result, so the UI never restates the band edges), `open_attempt` {id, answered, total} or null, `latest_result` {id, score, band, submitted_at} or null. 404 if none is active. |
| 🔒 | POST | `/assessments/{slug}/attempts`: 201 with a new attempt, or 200 with the open one (one open attempt per learner, enforced by a unique index). |
| 🔒 | GET | `/assessment-attempts/{id}`: status (`in_progress`, `submitted`), total, answered, `questions[]` (id, position, domain, difficulty, prompt, code, `options[]` {id, label}, `selected_option_id`). No answer key. |
| 🔒 | PUT | `/assessment-attempts/{id}/answers/{questionId}` (`option_id`, required key, null clears): autosave, returns `answered`. 409 once submitted; 404 for a question the attempt did not draw; 422 for an option of another question. |
| 🔒 | POST | `/assessment-attempts/{id}/submit`: scores the attempt and returns the result. 409 if already submitted. Fires `AssessmentSubmitted` after commit. |
| 🔒 | GET | `/assessment-attempts/{id}/result`: 409 while open. See the shape below. |
| 🔒 | GET | `/assessment-attempts` (`per_page` ≤ 50): submitted attempts, newest first: id, submitted_at, score, band, `domains[]` {slug, score, band}. |

Another learner's attempt answers 404 on every route (`AssessmentAttemptPolicy`).

Result shape (D26: `correct_option` and `explanation` are null when the answer was correct):

```json
{ "data": {
  "id": 12, "assessment": { "slug": "initial-knowledge", "title": "..." }, "started_at": "...", "submitted_at": "...",
  "overall": { "score": 61, "band": "developing", "earned": 44, "possible": 72, "correct": 25, "answered": 38, "total": 40 },
  "domains": [{ "domain": { "slug": "networking", "name": "Networking" }, "score": 56, "band": "developing", "earned": 5, "possible": 9, "correct": 3, "answered": 4, "total": 5 }],
  "strengths": ["linux"], "gaps": ["cryptography"],
  "next_steps": [{ "kind": "course", "reason": "gap", "domain": { "slug": "cryptography", "name": "Cryptography" }, "score": 22, "course": { "slug": "applied-cryptography", "title": "..." } }],
  "formula": { "weights": { "1": 1, "2": 2, "3": 3 }, "unanswered": "incorrect", "developing_from": 40, "strength_from": 75 },
  "review": [{ "question_id": 3, "position": 3, "domain": "networking", "difficulty": 2, "prompt": "...", "code": null, "code_language": null, "is_correct": false,
               "your_option": { "id": 9, "label": "..." }, "correct_option": { "id": 8, "label": "..." }, "explanation": "..." }]
} }
```

### Roadmap (✅ Phase 4 Part C)

| | Method | Path |
|---|---|---|
| 🔒 | GET | `/learning-path`: my active roadmap, or `{"data": null}` before the first one |
| 🔒 | POST | `/learning-path/generate`: no body. Builds a new version from my career goal and latest submitted assessment, archives the old one, 201. 422 (issue `career_required` on `career`) without a published career goal. |
| 🔒 | GET | `/learning-paths`: my versions, newest first: id, version, status, generated_at, career, assessment_score, topic_count |

Every route acts on the signed-in learner, so there is no id to address someone else's roadmap. The career template is already part of `GET /careers/{slug}` (`roadmap.stages`), so there is no separate template endpoint. The response is graph-ready but layout-free; the client computes positions (Phase 5 reuses it for the graph).

```json
{ "data": {
  "id": 7, "version": 2, "status": "active", "generated_at": "...",
  "career": { "slug": "soc-analyst", "title": "SOC Analyst" },
  "assessment": { "attempt_id": 12, "score": 53, "submitted_at": "..." },
  "completion_percent": 34,
  "estimate": { "remaining_minutes": 219, "weekly_minutes": 240, "weeks": 1 },
  "next_lesson": { "slug": "threats-vulnerabilities-risk", "title": "...", "topic": "Security principles" },
  "outdated": ["new_assessment"],
  "nodes": [{ "topic": { "slug": "linux-shell", "title": "...", "summary": "...", "level": 1, "domain": { "slug": "linux", "name": "Linux" } },
              "stage": 1, "position": 3, "recommendation": "required", "status": "in_progress", "percent": 50,
              "reason": { "key": "gap", "params": { "domain": "Linux", "score": 22 } },
              "requires": [],
              "lessons": [{ "slug": "linux-file-permissions", "title": "...", "summary": "...", "estimated_minutes": 18, "is_required": true, "status": "completed" }] }],
  "edges": [{ "from": "linux-shell", "to": "linux-investigation" }]
} }
```

`status` is `locked`, `available`, `in_progress` or `completed`; lesson `status` is `not_started`, `started` or `completed`. `reason.key` is `career` {career}, `gap` {domain, score}, `strength` {domain, score} or `foundation` {topic, domain}; the UI renders it through i18n. `outdated` lists `career_changed` and `new_assessment`.

### Knowledge map (✅ Phase 5 Part A)

| | Method | Path |
|---|---|---|
| 🔒 | GET | `/knowledge-map`: every topic with a lesson I can see, by domain and level, with my status; needs no career goal |

Topic status uses the same rule as the roadmap (`TopicStatus`, ARCHITECTURE §6.3), except that a topic is available once every prerequisite topic on the map is completed (there is no plan, so `review` opens nothing). Domain completion counts the required lessons of the domain's topics; Phase 6 `/progress/skills` reuses `KnowledgeMap::domains()`.

```json
{ "data": {
  "domains": [{ "slug": "networking", "name": "Networking", "score": 82, "band": "strength", "completion": { "completed": 1, "total": 6, "percent": 17 } }],
  "topics": [{ "slug": "addressing-and-services", "title": "...", "summary": "...", "level": 1, "domain": "networking",
               "status": "locked", "percent": 0, "in_path": true, "requires": ["networking-basics"],
               "lessons": [{ "slug": "ip-addressing", "title": "...", "summary": "...", "estimated_minutes": 15, "is_required": true, "status": "not_started" }] }],
  "edges": [{ "from": "networking-basics", "to": "addressing-and-services" }]
} }
```

`score` and `band` are null before the first submitted assessment.

### Labs (✅ Go since F8 Phase 8; ARCHITECTURE §7, D28)

| | Method | Path |
|---|---|---|
| 🔒 | GET | `/labs`: labs on offer, in order: slug, title, summary, engine, difficulty, estimated_minutes, domain, lesson (only if learners can see it), `progress` {started, completed, passed, total, holds} (`passed` and `total` count required tasks only; `holds` counts conditions already true at the start) |
| 🔒 | GET | `/labs/{slug}`: the summary plus `briefing` (markdown), `scenario` (only what the learner may see: never answers, hidden test packets, routes or files), `phases` [{id, title}] when the lab has a task map, `checkpoints` [{id, title, kind, hint, passed, starts_true, and when set phase, type, optional, after, broken}, a `conclusion` also with `question`, `options` (in the attempt's own order), `max_cited`, `citable`] and `attempt` {id, version, state, completed_at, restarted, debrief} or null (`debrief` only once the attempt has completed; its `review` lists the solved tasks with how and why, ARCHITECTURE §7.3). A shell attempt's `state` holds the transcript, what was found (`known`) and the `picture` (§7.4). 404 for an archived lab. |
| 🔒 | POST | `/labs/{slug}/attempts`: start, 201 the first time, then 200 with my existing attempt (one per learner and lab). |
| 🔒 | POST | `/lab-attempts/{id}/actions` `{version, action}` (`throttle:lab-actions`, 60 per minute; action at most 8 KB): runs one action on the server engine and returns `{output, newly_passed, checkpoints, attempt}`. 409 when `version` is not the attempt's current version (another tab moved on; nothing changes). 422 (issue `action_rejected` on `action`) for a malformed action or when the stored state would pass 256 KB. Someone else's attempt is 404. |
| 🔒 | POST | `/lab-attempts/{id}/reset` `{version}`: starts the attempt over (same version check); completion is kept. |
| 🔒 | POST | `/lab-attempts/{id}/notice-seen`: the learner has read that the lab started over (D75); `{data: {restarted: false}}` (plan E17). |

Errors: a stale `version` is 409 (issue `lab_changed` on `version`); a refused action is 422 with the issue `action_rejected` on `action`, its English text in `params.message` (engine messages are not translated); an action over 8 KB is the same 422. Another learner's attempt, an archived lab and an unknown id are 404.

Actions by engine (each engine validates its own; a refused shell command is output, not an error):

| Engine | Actions | Output |
|---|---|---|
| every engine | `{type: "answer", checkpoint, value}` (≤ 200 characters; compared ignoring case and spacing) | `{checkpoint, correct}` |
| every engine | `{type: "conclude", checkpoint, option, cited: [ids]}` (a `conclusion` checkpoint: at most 6 ids; right only when the option is the answer, enough of the cited items are among the lab's evidence, no more than `max_cited` are cited, and each is citable now) | `{checkpoint, correct}`: right or not yet, never which half was wrong |
| `evidence-review` | `{type: "mark", artifact, view, line, on}` (line from 1) | `{marked, count}` |
| `incident-response` | `{type: "choose", choice}` (422 when the choice is unknown, not open in the current state, or the incident has ended) | `{consequence, attacker, changes: [{label, from, to}]}`; the attempt's `state` carries `situation`, `vars`, `choices` [{id, label, available}], `timeline`, `ended` and `dead_end` (`{unreachable: [task ids]}` or null) |
| `linux-shell` | `{type: "command", command}` (≤ 500 characters, ≤ 5 pipe stages) | `{text, error, clear?}` (≤ 64 KB) |
| `firewall-rules` | `add_rule {rule, position?}`, `remove_rule {index}`, `move_rule {from, to}`, `set_default {policy}`, `test {packet}` | `{verdict, rule}` for a test |
| `http-inspector` | `{type: "send", request: {method, path, headers?, cookies?, body?}}` | `{response: {status, headers, body}}` |

**Lab management (F7, D73 to D79; rules in ARCHITECTURE §7.2; Go, F8 Phase 11a).** All under `/admin/content/labs`, behind an admin session and the `admin` limit (the preview's actions and reset under `lab-actions`), and they carry answers. A 422 is `issues [{path, code, message, params}]` keyed by body path; `params.expected` and `params.found` say what the validator wanted and saw where that is knowable.

| | Method | Path |
|---|---|---|
| 🛡 | GET | `/admin/content/labs`: every lab (archived too) with status, `has_draft`, `owned`, started and completed counts; `meta.engines` [{key, checkpoint_kinds}] and `meta.domains` |
| 🛡 | POST | `/admin/content/labs` `{slug, engine, title, domain}`: a draft built from the engine's starter, 201 |
| 🛡 | GET | `/admin/content/labs/{id}`: the working copy `definition` (title, summary, briefing, domain, lesson, engine, difficulty, estimated_minutes, scenario, solutions), `lock_version` (0 without a draft), `scenario_version`, `position`, `impact` {breaking, in_progress, completed}, `domains` |
| 🛡 | PUT / DELETE | `/admin/content/labs/{id}/draft`: save (`lock_version` + the definition; 409 stale, 422 keyed by path such as `scenario.checkpoints.0.path`) / discard |
| 🛡 | POST | `/admin/content/labs/{id}/check`: `{valid, errors, warnings}` (issues) without saving (optional definition in the body), solutions and decoys replayed; always 200 |
| 🛡 | POST | `/admin/content/labs/{id}/publish` `{lock_version, note?, confirm_restart?}`: replays every solution; a breaking change with attempts needs `confirm_restart` (422 `confirm_restart`, `params {in_progress, completed}`); no draft is 422 `no_changes` |
| 🛡 | POST / DELETE | `/admin/content/labs/{id}/archive`: archive / unarchive |
| 🛡 | PUT | `/admin/content/labs/order` `{ids}`: every lab id once |
| 🛡 | GET, POST | `/admin/content/labs/{id}/revisions`, `/revisions/{version}/restore` (into the draft; `lock_version` optional) |
| 🛡 | POST | `/admin/content/labs/{id}/preview`, `/preview/actions` `{version, action}`, `/preview/reset`: play the working copy; the same shapes as the learner API, attempt `id` 0, no database writes or events |

The learner's `GET /labs/{slug}` attempt gains `restarted` (true until the learner acts after a breaking change; completion is kept).

The lesson (`GET /lessons/{slug}`) lists `labs` [{slug, title}] that practise it.

### Progress

| | Method | Path |
|---|---|---|
| 🔒 | GET | `/progress/summary`: `{enrolled_courses, completed_courses, completed_lessons, total_minutes, week {starts_on, minutes, goal_minutes}, streak {current, longest, active_today, last_active_on}, roadmap {career, completion_percent} \| null, timezone}` ✅ |
| 🔒 | GET | `/progress/activity?range=12w` (4w to 52w, else 422): `{timezone, lessons_completed_before, weeks [{starts_on, minutes, lessons_completed}]}`, oldest first, Monday weeks ✅ |
| 🔒 | GET | ~~`/progress/skills`~~: removed in Phase 6 (plan E23); read the `domains` of `GET /knowledge-map` |
| 🔒 | GET | `/progress/recent`: the last 15 activities, lesson starts left out, `[{id, type, occurred_at, minutes, subject}]`; `subject.kind` is `lesson` {slug, title}, `lab` {slug, title}, `exercise` {lesson, score, passed} or `assessment` {id, title, score} ✅ |
| 🔒 | GET | `/progress/next`: `{source: roadmap \| courses \| null, lessons [{slug, title, topic or course, estimated_minutes}]}`; up to 3 from the active roadmap (`PathProgress::nextLessons`), else the next lesson of each unfinished enrolled course ✅ |
| 🔒 | GET | `/progress/courses`: `[{slug, title, domain, enrolled_at, completed_at, completed_lessons, total_lessons, percent}]`, unfinished first ✅ |
| 🔒 | GET | ~~`/progress/assessments`~~: removed in Phase 6 (plan E23); read `GET /assessment-attempts?per_page=20` and reverse it |

Streaks and weeks use the learner's local date (`user_profiles.timezone`, D33; UTC until set). Phase 6 Part A.

### Notifications

| | Method | Path |
|---|---|---|
| 🔒 | GET | `/notifications?filter[unread]=1&per_page=20` (1 to 50), newest first: `{data: [{id, type, params, url, read_at, created_at}], meta {page, per_page, total, last_page}}` ✅ |
| 🔒 | GET | `/notifications/unread-count`: `{data: {count}}` (the header polls it) ✅ |
| 🔒 | POST | `/notifications/{id}/read`: the notification ✅ |
| 🔒 | POST | `/notifications/read-all`: `{data: {count}}`, how many were marked ✅ |
| 🔒 | DELETE | `/notifications/{id}`: 204 ✅ |

✅ Phase 6 Part C (D34). `type` is `recommendation`, `lesson_completed`, `milestone`, `reminder` or `assessment_result`. A notification holds parameters and a path in the web app, never text, so the app words it in the current language:

| type | params | url |
|---|---|---|
| recommendation | `lesson`, `slug`, `context` (roadmap topic or course title), `via` (`roadmap` or `course`) | `/learn/{slug}` |
| lesson_completed | `lesson`, `slug` | `/dashboard` |
| milestone | `kind` `course` (`title`, `slug`), `roadmap` (`percent`, `title`) or `streak` (`days`) | the course, `/roadmap` or `/dashboard` |
| reminder | `streak` (current days) | `/dashboard` |
| assessment_result | `score`, `band`, `attempt` | the attempt's result |

Another learner's notification id answers 404. Ids are UUIDs.

### Admin (✅ Phase 3.5 Part A)

🛡 = an admin session (`adminSession`) + the `admin` rate limiter (120 per minute per admin). Guests get 401, learners 403 (`forbidden`). Every mutating call writes an audit log entry.

| | Method | Path | |
|---|---|---|---|
| 🛡 | GET | `/admin/overview` (user counts: total, admins, suspended, new and signed in over 7 days; lessons by status; last 5 audit entries) | ✅ |
| 🛡 | GET | `/admin/users` (q on name and email, filter[role] = learner, admin; filter[status] = active, suspended; sort = name, -name, created_at, -created_at (default), last_login_at, -last_login_at; page, per_page default 20, max 50). Phone and date of birth are never included. | ✅ |
| 🛡 | GET | `/admin/users/{id}` (role, status, suspension {at, reason}, `is_last_active_admin`, stats {enrollments, completed_lessons}, last 10 audit entries about the user) | ✅ |
| 🛡 | PATCH | `/admin/users/{id}/role` (role). Ends the user's sessions. 422 `role` for self-demotion (`self_change`) or the last active admin (`last_admin`). Same role: no-op, no audit entry. | ✅ |
| 🛡 | POST | `/admin/users/{id}/suspend` (reason, 5 to 300 chars, admin-only). Ends the user's sessions. 422 `user` for your own account (`self_change`), the last active admin (`last_admin`) or an already suspended account (`already_suspended`). | ✅ |
| 🛡 | POST | `/admin/users/{id}/reactivate`. 422 `user` (`not_suspended`) if not suspended. | ✅ |
| 🛡 | POST | `/admin/users/{id}/password-reset`. 202; sends the standard reset email to the account's own address. 429 if one was sent in the last minute, 422 `user` (`suspended`) for a suspended account. The answer is `{data: {message}}`. The rules are ARCHITECTURE §6.6. | ✅ |
| 🛡 | GET | `/admin/audit-logs` (filter[actor], filter[subject_type] (user, lesson, chapter, course, media, post, lab); filter[subject_id], filter[action]; newest first; per_page default 25) | ✅ |
| 🛡 | GET | `/admin/content/block-types` (key, label, description, editor `form`/`json`/`scene`/`script`, JSON Schema, example; `diagram_keys` lists the bespoke diagrams offered for new blocks; the legacy `osi-model` and `tcp-handshake` still validate but are not listed) | ✅ B |
| 🛡 | GET | `/admin/content/courses` (every course, chapter and lesson in order, any status, with `has_unpublished_changes`) | ✅ B |
| 🛡 | POST | `/admin/content/courses` (course admin, D90: `slug`, `title`, `summary`, `description`, `domain` (slug), `difficulty` 1 to 3, `objectives`, `skills` (slugs), `prerequisites` (course slugs)) → 201 with the details. Created unpublished, owned by the admin (`updated_by`; `content:import` skips its metadata). Limits come from `course.schema.json`; 422 keyed by body path (`slug` `taken`, `domain` `unknown_domain`, `skills.0` `unknown_skill`, `prerequisites.0` `unknown_course`, `self_prerequisite`, `prerequisite_cycle`). Audited `course.created` | ✅ course admin |
| 🛡 | GET · PATCH | `/admin/content/courses/{id}` (the details: the body above plus `id`, `is_published`, `published_at`, `owned_by_admin`, `published_lessons`). PATCH takes the same fields (all optional but the slug is immutable: 422 `immutable`); audited `course.updated` with the changed fields | ✅ course admin |
| 🛡 | PUT | `/admin/content/courses/{id}/published` (`{published}`). Publishing needs at least one published lesson, else 422 `no_published_lessons` on `published`. Unpublishing hides the course from learners and deletes nothing (enrolments, favourites, progress and roadmaps return on republishing). Audited `course.published`, `course.unpublished` | ✅ course admin |
| 🛡 | GET · POST | `/admin/content/courses/{id}/publication` (F30, D116). GET previews publishing the course with its lessons and writes nothing: `{is_published, lessons[{id, title, chapter, state: new or changed, lock_version, content_hash, broken_count, error}], up_to_date, archived, waiting, to_announce}`. POST (`lessons[{id, lock_version, content_hash}]`, `only_ready`) publishes them one by one, then the course: `{results[{id, ok, error?}], published, failed, not_attempted, finished, is_published, announced, waiting}`. Nothing is written on 409 `course_changed`, 422 `lessons_not_ready` (`lessons`) or 422 `no_published_lessons` (`published`). Stops after 25 s; the same body continues it. The rules are ARCHITECTURE §6.7. Audited `lesson.published` per lesson and `course.published` | ✅ F30 |
| 🛡 | GET | `/admin/content/course-options` (the domains and skills a course may name: `domains[{slug, name}]`, `skills[{slug, name, domain}]`) | ✅ course admin |
| 🛡 | POST | `/admin/content/courses/{id}/chapters` (title; added at the end) | ✅ B |
| 🛡 | PATCH | `/admin/content/chapters/{id}` (title) | ✅ B |
| 🛡 | PUT | `/admin/content/courses/{id}/chapters/order` (chapter_ids: every chapter once) · `/admin/content/chapters/{id}/lessons/order` (lesson_ids: every lesson once). Applied at once; reordered lessons become admin-owned, so imports keep the order. 422 if the set differs. | ✅ B |
| 🛡 | GET | `/admin/content/courses/{id}/graph` (the course map panel, F3, D58: `graph` or null, `lock_version` (0 without a map), `owned_by_admin`, every lesson of the course with `status`, published `problem` and `shape`, `issues` [{type: unplaced, unconnected, dangling, link_outside, no_problem; lesson; detail?}], `history` of the last 20 map changes {id, action, at, actor, has_before}; each lesson also carries its published `architecture`, and `suggestions` are the rule-based fixes of ARCHITECTURE §6.8) | ✅ F3 A, Go in F8 Phase 10c |
| 🛡 | PUT | `/admin/content/courses/{id}/graph` (`graph`, `lock_version`). Saved live and audited (`course_graph.saved`, the whole map before and after); the database then owns the map (imports skip it unless `--force`). Stale lock → 409; 422 keyed `graph.edges.2.type`. References to lessons that are not live are kept and listed in `issues`, never refused | ✅ F3 A |
| 🛡 | POST | `/admin/content/courses/{id}/graph/restore/{audit_id}` (`lock_version`, `side`: `after` (default) or `before`). Saves that map again (`course_graph.restored`); 422 `entry` for an entry that is not a map change of this course | ✅ F3 A |
| 🛡 | GET | `/admin/content/lessons` (q on title/slug, filter[course], filter[chapter], filter[status], filter[has_draft], filter[broken]; sort -updated_at (default), course, title; section_count, visual_count, broken_count, last edited by/at) | ✅ B |
| 🛡 | POST | `/admin/content/lessons` (chapter_id, title, slug). 201; a `draft` lesson at the end of the chapter, invisible to learners | ✅ B |
| 🛡 | GET | `/admin/content/lessons/{id}` (`working_copy` = draft if any else live, `preview_sections` serialized exactly like the learner endpoint, `lock_version` (0 without a draft), `has_unpublished_changes`, `slug_editable`, `can_delete`, topics; F3: `working_copy.architecture` (null when none) and `architecture_issues`, the lesson slugs its sub-nodes link to that are not live in its course) | ✅ B |
| 🛡 | PUT | `/admin/content/lessons/{id}/draft` (whole working copy + lock_version). Sections without `id` get a UUID; ids of other lessons or duplicates → 422; stale lock → 409 `conflict`. Errors keyed like the body: `sections.3.payload.items.0`, in plain words. Each section may carry `sources` (D68: `[{label, url, kind, note?}]` or null; errors at `sections.3.sources.0.url`); readers receive it on every section, null when none | ✅ B |
| 🛡 | DELETE | `/admin/content/lessons/{id}/draft`. 422 for a never-published lesson (delete it instead) | ✅ B |
| 🛡 | POST | `/admin/content/lessons/{id}/publish` (lock_version, note?). Re-validates; needs a summary and ≥1 section; writes revision n+1; a chapter change appends at the end of the new chapter; republishes archived lessons | ✅ B |
| 🛡 | POST | `/admin/content/lessons/{id}/archive` (published only) | ✅ B |
| 🛡 | DELETE | `/admin/content/lessons/{id}`. 204 only if never published and no progress or topic links; else 409 | ✅ B |
| 🛡 | GET | `/admin/content/lessons/{id}/revisions` (version, author, note, section count, `changes` {initial, fields, sections {added, removed, edited, reordered}}) | ✅ B |
| 🛡 | POST | `/admin/content/lessons/{id}/revisions/{version}/restore` (lock_version). Into the draft only | ✅ B |
| 🛡 | GET/POST | `/admin/content/media` (list, 24 per page) · upload: multipart `image` jpg/png/webp 64–6000 px ≤ 5 MB + `alt` (3–250, required); re-encoded to WebP ≤ 1600 px wide; SVG rejected; `uploads` rate limit | ✅ B |

**Go (F8 Phase 10a):** the lesson, chapter and block-type rows above are served by `internal/content` under the rules of ARCHITECTURE §6.7. Differences: lists answer `meta {page, per_page, total, last_page}` (E4); errors are problem details with issues keyed by body path (E18; new codes `unknown_chapter`, `slug_taken`, `duplicate_id`, `foreign_section`, `missing_media`, `never_published`, `not_published`, `set_mismatch`); a stale lock is 409 `conflict`; `architecture_suggestions` is always `[]` until the course map admin returns; the same chapter order, the same chapter title and a discard with no draft are no-ops that write no audit entry; audit actions are `lesson.created`, `lesson.published`, `lesson.draft_discarded`, `lesson.archived`, `lesson.deleted`, `lesson.revision_restored`, `chapter.created`, `chapter.renamed`, `chapters.reordered`, `lessons.reordered`.

Content routes are exempt from the `TrimStrings` and `ConvertEmptyStringsToNull` middleware: content is stored as written (code indentation survives), and each block type's normalizer trims what should be trimmed. Draft saves are not audited one by one; create, publish, discard, archive, delete, restore, chapter and order changes, and uploads are. `EnsureAdmin` runs before route model binding, so learners get 403 whether or not an id exists.

Audit entry shape: `{ id, action, actor: {id, name} | null, subject: {type, id, label}, changes, created_at }`. `actor` is null for the `cybercompass:make-admin` command.

**Login change:** a suspended account gets 422 with `errors.email = auth.suspended`, only after the correct password; a wrong password still gets `auth.failed`. Successful logins set `last_login_at`. Any request from a session that belongs to a suspended user is answered 401.

**Course map (F3, D57):** `graph` on `GET /courses/{slug}` is

```json
{ "problem": "…", "layout": "auto|manual", "lanes": [{ "id": "a", "label": "…" }],
  "lessons": [{ "slug": "…", "title": "…", "placement": { "col": 0, "row": 0, "lane": "a" } | null,
                "problem": "…" | null, "shape": "pipeline" | null, "rows": null, "cols": null,
                "nodes": [{ "id": "…", "label": "…", "note?": "…", "section?": "<uuid>", "lesson?": "<slug>", "parent?": "…", "x?": 0, "y?": 0, "cell?": [0, 1] }],
                "edges": [{ "from": "…", "to": "…", "label?": "…" }] }],
  "edges": [{ "from": "<slug>", "to": "<slug>", "type": "requires|builds-on|feeds-into|contrasts-with|parallel-to", "label?": "…" }] }
```

Lessons are the course's published lessons in curriculum order; edges, placements and sub-node links to anything else are dropped on the server. A sub-node `section` is the id of a section of that lesson, so `/learn/{slug}#{section}` opens it. A lesson's completion state comes from `/courses/{slug}/progress`, never from the map.

**Lesson change (additive):** `GET /lessons/{slug}` section `id`s are now stable UUIDs (were `section-{position}`). Draft and archived lessons answer 404 and are left out of every count, curriculum and roadmap.

### Blog (✅ F2, D55)

Posts are read by anyone; their sections are the lesson blocks, serialized exactly like `GET /lessons/{slug}` (`BlockSerializer`, so `media` resolves to `{url, alt, width, height}` and `script-3d` code is left out when the operator switches it off). Reading a post records nothing: no progress, activity or learning event.

| | Method | Path | |
|---|---|---|---|
| 🔓 | GET | `/posts` (tag, page, per_page default 12, max 30): published posts, newest first, **without sections**: `{data [{slug, title, summary, tags, estimated_minutes, published_at, author, cover {id, url, alt, width, height} \| null}], meta, links, tags [every tag in use]}` | ✅ |
| 🔓 | GET | `/posts/{slug}`: the card fields plus `updated_at` and `sections`. Drafts and archived posts answer 404 | ✅ |
| 🛡 | GET | `/admin/content/posts` (q on title/slug, filter[status], filter[has_draft], filter[broken]; last edited first; `tags`, `section_count`, `broken_count`, last edited by/at) | ✅ |
| 🛡 | POST | `/admin/content/posts` (title, slug). 201; a `draft` post readers never see | ✅ |
| 🛡 | GET | `/admin/content/posts/{id}`: the editor shape shared with lessons (`working_copy` = `{slug, title, summary, cover, tags, estimated_minutes, sections}`, `preview_sections`, `lock_version`, `has_unpublished_changes`, `slug_editable`, `can_delete`) plus `cover` resolved | ✅ |
| 🛡 | PUT | `/admin/content/posts/{id}/draft` (whole working copy + lock_version). At most 150 sections and 8 tags (lowercase slugs); `cover` must be an uploaded media id or null; `estimated_minutes` is computed, a sent value is ignored. Same section id, 409 and error-key rules as lessons | ✅ |
| 🛡 | DELETE | `/admin/content/posts/{id}/draft`. 422 for a never-published post | ✅ |
| 🛡 | POST | `/admin/content/posts/{id}/publish` (lock_version, note?). Needs a summary and ≥1 section; writes revision n+1 | ✅ |
| 🛡 | POST | `/admin/content/posts/{id}/archive` (published only) · `/admin/content/posts/{id}/unarchive` (archived only; the last published version comes back) | ✅ |
| 🛡 | DELETE | `/admin/content/posts/{id}`. 204 only if never published; else 409 (archive it) | ✅ |
| 🛡 | GET | `/admin/content/posts/{id}/revisions` · POST `/admin/content/posts/{id}/revisions/{version}/restore` (lock_version), as for lessons | ✅ |

Covers and `media` blocks use the existing `/admin/content/media` upload. The admin routes sit under `/admin/content/`, so they share the lesson routes' exemption from `TrimStrings`. Audit actions: `post.created`, `post.published`, `post.draft_discarded`, `post.archived`, `post.unarchived`, `post.deleted`, `post.revision_restored` (subject type `post`).

**Go (F8 Phase 10b):** the Blog admin rows and the media row above are served by `internal/content` under ARCHITECTURE §6.7. Differences: lists answer `meta {page, per_page, total, last_page}` (E4); errors are problem details with issues keyed by body path (E18; new codes `not_archived`, `duplicate` (a tag), `min_length` (alt), `max_size`, `image`, `image_dimensions`); a stale lock is 409 `conflict`; `unarchive` on a post that is not archived is 422 `not_archived`; the media upload answers 201 `{data}`, reports every problem together (`image` and `alt`) and uses the `uploads` limit; `cover` in the editor view is the resolved `{id, url, alt, width, height}` or null, and `cover: ""` in a draft is 422 `format` (send null); a discard with no draft writes no audit entry.

### Content packages (F6, D67, D70)

All under `/admin/content/` (admin only: `adminSession`, `x-rate-limit: admin`; admin content is stored as written, never trimmed). A transfer belongs to the admin who started it; another admin's is a 404.

| | Method | Path | Notes |
|---|---|---|---|
| 🛡 | POST | `/admin/content/packages/check` | `{json}`: validate-only preview of pasted JSON (at most 2 MB; larger gets 422 telling the admin to upload a file); stores nothing. Returns the report below |
| 🛡 | GET | `/admin/content/lessons/{id}/package`, `/admin/content/posts/{id}/package` | The working copy as a `.ccpkg.json` attachment; `?sections=a,b` exports only those sections (keys or uuids) as `replace` operations. Audited (`lesson.package_exported`, `post.package_exported`) |
| 🛡 | GET | `/admin/content/courses/{id}/overview` | The course overview for chatbots (D71) as a Markdown attachment, or `?format=json`; `?chapter=<n>` gives one chapter in full and the other lessons as titles and objectives (422 `unknown_chapter`), D122. In JSON a section's `sources` are `{label, url, note?}` (labels only before F32). Audited (`course.overview_exported`) |
| 🛡 | GET | `/admin/content/labs/overview` | The labs overview for a chatbot: existing labs (slug, title, engine, domain, lesson, difficulty, status, summary), engines with checkpoint kinds, domains, and the lesson slugs a lab may link to. Markdown, or JSON with `?format=json`. No scenario, solution, decoy or briefing |
| 🛡 | GET | `/admin/content/labs/guide` | `LAB_AUTHORING_GUIDE.md` as shipped with the release (the lab guide, D81; the lesson and post guide stays at `/admin/content/packages/guide`) |
| 🛡 | GET | `/admin/content/labs/{id}/package` | The lab's working copy as a `kind: lab` `.ccpkg.json` (slug, every field of its definition, `base.lab_fingerprint`). It holds the scenario and the solutions: answers. Audited as `lab.package_exported` |
| 🛡 | GET | `/admin/content/packages/guide` | `AI_AUTHORING_GUIDE.md` as shipped with the release |
| 🛡 | POST | `/admin/content/transfers` | `{file_name (.json or .zip), size (≤ 250 MB)}` → 201 with `upload: {mode: s3 \| chunked, part_bytes, parts[{number, url}]}`. On S3 the browser PUTs each part to its presigned `url` and keeps the `ETag` header |
| 🛡 | PUT | `/admin/content/transfers/{id}/parts/{n}` | Chunked mode only (raw body of exactly `part_bytes`, the last part the rest); 404 on S3 |
| 🛡 | POST | `/admin/content/transfers/{id}/complete` | `{parts?: [{number, etag}]}` (S3). Checks the size, then queues validation: `status` `validating` → `ready` with `report` |
| 🛡 | GET | `/admin/content/transfers/{id}` | Poll: `{id, direction, status, file_name, size_bytes, report, error, expires_at}`. Statuses: `uploading`, `validating`, `ready`, `applying`, `applied`, `exporting`, `failed` (`error` says why) |
| 🛡 | POST | `/admin/content/transfers/{id}/validate` | Validate again (after content changed or a failed apply). Optional body `{replace_map}` (default: what the last validation used, else false): lets a `course` package replace a course map saved in the admin; it is kept with the transfer and the apply uses it |
| 🛡 | POST | `/admin/content/transfers/{id}/apply` | 202; queues the import into drafts. Idempotent: while `applying` or once `applied` it starts nothing. 422 when the report has errors, 409 when not `ready`, 410 when the file expired. A draft changed since the preview ends `failed` with "changed since this preview" |
| 🛡 | POST | `/admin/content/transfers/exports` | `{type: lesson \| post \| course, id, sections?}` → 202; a `.ccpkg.zip` with images is built on the worker. Audited (`<type>.package_exported`) |
| 🛡 | GET | `/admin/content/transfers/{id}/download` | `{url}`: a 10-minute presigned S3 link, or locally the API's `…/file` route |
| 🛡 | DELETE | `/admin/content/transfers/{id}` | Removes the file and the row (409 while a step runs) |

**Report** (`report`): `{kind, generator, valid, errors: {"<package path>": [messages]} (at most 100 messages), more_errors (how many more were found), warnings: [{path, message}], documents: [{type, slug, title, id, is_new, chapter, lock_version, fingerprint, changes: [{change: added \| replaced \| removed \| kept, key, uuid, type, heading}]}]}`. Paths name the place in the package (`operations.2.section.payload.text`, `document.minutes`). Applying writes one audit entry per document (`lesson.package_imported`, `post.package_imported`).

**Course packages (course admin, D90):** the report of a `course` package also holds `course: {slug, action: create \| update \| unchanged \| skipped \| none, fields: [changed metadata fields], chapters: [{title, action: create \| exists}], map: {action: none \| create \| replace \| unchanged \| skip}}` (null for other kinds). The package may carry `course`, `chapters` and `graph` besides `documents`, which may then be empty. Warnings: `course_published` (a published course keeps its details), `content_file` (a YAML course becomes database-owned), `graph_skipped`, `graph_replaced`. Format: CONTENT_PACKAGE_FORMAT.md.

**Go (F8 Phase 11b), rules in ARCHITECTURE §6.9:** the check, the lesson and post exports, the guide and the course overview are served by `internal/content` (the transfers, the lab routes and the lab guide are Phase 11c). Differences from the text above: the report has `issues: [{path, code, message, params}]` (E19) in place of `errors`, `more_issues` in place of `more_errors`, and warnings carry a `code` (`stale_base`, `no_sources`, `http_source`, `key_changes`, `new_lesson`, `has_draft`, `content_file`, ...). Every issue's `message` is a complete sentence with what was expected and what was found (`Expected one of: a, b; found: "c".`), and `params` repeats `expected`, `found` and, where a short valid value helps, `example`; found values over 120 characters are described by length, and lists and objects by size. There is no route that imports a pasted package: an import runs from the command line (`cybercompass content:package validate|import|export|overview`) and, with the transfers, from the admin in Phase 11c. An import writes drafts only (never a live section or status), in one transaction with its audit entry (`lesson.package_imported`, `post.package_imported`: counts and fingerprint, never section text); a package with problems writes nothing. A `?sections=` name that matches no section is 422 `unknown_section` listing the valid keys. Exports and the guide are `application/octet-stream` and `text/markdown` attachments; the overview takes `?format=markdown|json`.

**Go (F8 Phase 11c), rules in ARCHITECTURE §6.10:** the transfers, the lab package export and the lab guide are served by `internal/content` (`internal/content/transfers`). Differences from the table above: the transfer `report` is the same `{kind, generator, valid, issues[], more_issues, warnings[], documents[]}` as the check's. `GET /admin/content/transfers/{id}/file` is new: the owner's download on the local disk (the `download` route answers its path, `/api/v1/admin/content/transfers/{id}/file`, instead of an S3 link). A `.json` upload is at most 10 MB (422 `max_size` at start). Every problem of a start, a part, a complete or a package is an issue `{path, code, message, params{expected, found, example?}}`. `kind: course` packages are zip-only and carry `documents`; `kind: lab` packages carry the fields of the lab definition and `base.lab_fingerprint`. A step failure is a `failed` transfer with `error` (the job is not retried). `GET /admin/content/transfers/{id}` and the other routes answer 404 for another admin's transfer and 410 `gone` after the 7 days.

### Search

| | Method | Path |
|---|---|---|
| 🔓 | GET | `/search?q=` (2 to 100 characters after trimming, else 422): `{query, courses [{slug, title, summary, domain}], lessons [{slug, title, summary, course}], careers [{slug, title, summary}], posts [{slug, title, summary}]}`, at most 5 each, titles starting with the term first. D15 matching on title and summary; `%` and `_` match themselves. Throttle `search`: 60 per minute per learner or address. ✅ Phase 6 Part E (D36) |

## Security notes

- Exercise and assessment answer keys never appear in a response before the attempt is submitted. Feature tests assert this.
- Policies scope every user-owned record. Another user's record returns 404, not 403. Admin routes are the exception by design: a learner gets 403 on every `/admin/*` route (AdminAccessTest checks all of them, read from the router).
- Admins never see password hashes, remember tokens or reset tokens, and the audit log strips them from `changes`.
- Global search uses `Lesson::scopeVisibleToLearners`, `Post::scopeVisibleToReaders` and only published courses and careers, so drafts, archived lessons and posts and unpublished courses never leak through it (tested).
- Uploads are validated by MIME type and dimensions, stored under random names, and served from the private bucket through the CDN (or `/storage` in development). User-supplied SVG is never served.
- Lesson content is structured JSON rendered by React components. There is no `dangerouslySetInnerHTML` with user or content HTML.
