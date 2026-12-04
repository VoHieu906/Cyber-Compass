# Backend migration plan: Laravel to Go

Status: **revision 3 (2026-12-01)**: revision 2 was approved by the owner on 2026-11-29 with the answers in [section J](#j-owner-decisions-2026-11-29); after Phase 3 the owner dropped every requirement to match the PHP behaviour (**J.6**, binding from Phase 4 on). **Phases 0, 1, 2a, 2b, 3, 4, 5, 6, 7, 8, 9, 10 and 11 are done (2026-11-29 to 2026-12-02; reports in IMPLEMENTATION_ROADMAP F8).** Revision 1 aimed for byte-for-byte compatibility with Laravel. Revision 2 drops that goal. What stays fixed is the architecture and code organisation, and the results of the business rules. Everything else is redesigned to suit Go, and the frontend is updated in the same phase as each API change.

Reference implementation: branch `main-php`, checked out as the worktree `../Cyber-Compass-php` (commit `c093bfe`). It stays untouched and remains the working fallback. **Since revision 3 it is reading material only**, consulted when the docs are unclear; nothing is compared with it. Inventory figures (section A) come from that code: 343 PHP files and about 23,500 lines under `backend/app`, 41 models, 28 migrations, 76 Pest files (1,159 tests once datasets expand), and 114 shared JSON schema and fixture files.

**Fixed (must not change):**

- modules 1:1 with the Laravel modules;
- handler, service and repository layers inside each module;
- no imports between modules: consumer-declared interfaces, a composition root, one data-only shared events package and a read-only join allow-list, all enforced by the architecture test;
- "one place per rule" (CLAUDE.md §3);
- business rules are **correct as written in `docs/`** (ARCHITECTURE and its D-decisions, API_SPECIFICATION, the content and lab guides), not as the PHP code behaves (J.6). A rule area is written down before it is implemented, and its Go tests are derived from the document.

**Free to change (with a stated reason):** API shapes, error format, pagination, validation messages, session and auth design, queue and scheduler design, configuration and schema details.

**Decided (no longer open):**

| Topic | Decision |
|---|---|
| Content files | YAML, with a JSON Schema per file type |
| Migrations | goose |
| Lab regex | RE2 (Go's `regexp`) |
| WebP encoder | `gen2brain/webp` |
| Dev reload | `air` |
| Go tests | one test database per package (MySQL grant on a name prefix) |
| Commits | one per phase, `type(scope): summary (F8 Phase n)` |
| Changes during the migration | feature freeze until the migration is done |
| Cutover | before the first AWS deployment |
| PHP in `backend/` | removed in Phase 0; `main-php` is the fallback |
| Who implements | Claude implements everything; no owner-implemented parts |

How this plan relates to the project rules (CLAUDE.md §5): this is an unplanned feature. Once approved, it becomes **F8** in IMPLEMENTATION_ROADMAP.md, and its decisions become ARCHITECTURE decisions from **D82** on (section D.0 lists them).

---

## Contents

- [A. Inventory of the current system](#a-inventory-of-the-current-system)
- [B. Mapping: Laravel component to Go](#b-mapping-laravel-component-to-go)
- [C. Changes outside `backend/`](#c-changes-outside-backend)
- [D. Conflicts, risks and design decisions](#d-conflicts-risks-and-design-decisions)
- [E. API changes and the matching frontend changes](#e-api-changes-and-the-matching-frontend-changes)
- [F. Phased migration plan](#f-phased-migration-plan)
- [G. Verification strategy](#g-verification-strategy)
- [H. Go directory structure and libraries](#h-go-directory-structure-and-libraries)
- [I. Effort per phase](#i-effort-per-phase)
- [J. Owner decisions (2026-11-29)](#j-owner-decisions-2026-11-29)

---

## A. Inventory of the current system

This inventory describes the Laravel reference as it is. It is the checklist of what must be ported; how each piece is ported is in sections B to E.

### A.1 HTTP pipeline (applies to every route)

From `bootstrap/app.php`, `AppServiceProvider` and the framework defaults:

| Order | Middleware | Effect today (Go keeps the intent, not the mechanism; see D.1, D.6) |
|---|---|---|
| global | `TrustProxies(at: REMOTE_ADDR, headers: X-Forwarded-For/Proto/Port only)` | Client IP = last hop from the ALB only; `X-Forwarded-Host` never trusted (SECURITY_REVIEW S9) |
| global | `HandleCors` (`config/cors.php`) | Paths `api/*`, `sanctum/csrf-cookie`; origins from `CORS_ALLOWED_ORIGINS` (falls back to `FRONTEND_URL`), trailing slash trimmed; methods GET POST PUT PATCH DELETE OPTIONS; headers Accept, Accept-Language, Content-Type, X-Requested-With, X-XSRF-TOKEN; exposed `Retry-After`; max-age 600; credentials true |
| global | `ValidatePostSize`, `PreventRequestsDuringMaintenance` | 413 above PHP's `post_max_size` (16M, Dockerfile); maintenance mode is unused |
| global | `SecurityHeaders` | `Content-Security-Policy: default-src 'none'; frame-ancestors 'none'; base-uri 'none'` and `Cross-Origin-Resource-Policy: same-site`, not on `docs/*` |
| global | `TrimStrings`, `ConvertEmptyStringsToNull` | Skipped for `api/v1/admin/content/*` (content is stored exactly as written) |
| nginx | serversideup `security.conf` | `X-Frame-Options`, `X-Content-Type-Options`, `Referrer-Policy`, HSTS. **Today nginx adds these, not Laravel**: Go has no nginx in front, so the Go server must add them itself |
| api group | `statefulApi()` = Sanctum `EnsureFrontendRequestsAreStateful` | For requests whose `Origin`/`Referer` host is in `SANCTUM_STATEFUL_DOMAINS`: `EncryptCookies`, `AddQueuedCookiesToResponse`, `StartSession`, `ValidateCsrfToken` (XSRF), `AuthenticateSession`. Other requests (the Next.js server) are stateless: no session, no CSRF |
| api group | `throttle:api` | 120/min by user id, else by IP; skipped (no limit) for a guest sending a valid `X-Internal-Token`; sends `X-RateLimit-Limit` and `X-RateLimit-Remaining` on every response, plus `Retry-After` and `X-RateLimit-Reset` on 429 |
| api group | `SetRequestLocale` | `Accept-Language` picks `en` or `vi` (default `en`) for every translated message |
| api group | `RejectSuspendedUsers` | A session user who is suspended: logout, invalidate, rotate token, 401 |
| api group | `SubstituteBindings` with `EnsureAdmin` prepended before it | Admin routes answer 403 to learners before any id lookup (no id-existence leak) |
| errors | `ApiExceptionRenderer` | `{message, code, errors?}`; codes 400 bad_request, 401 unauthenticated, 403 forbidden, 404 not_found, 405 method_not_allowed, 409 conflict, 413 payload_too_large, 419 csrf_mismatch, 422 validation_failed, 429 too_many_requests, 503 service_unavailable, other 5xx server_error, other 4xx `error`; `debug` object only with `APP_DEBUG`. Messages translated (`lang/vi.json`) |

Outside `/api/v1`: `GET /` (JSON `{name, api}`), `GET /up` (Laravel health), `GET /sanctum/csrf-cookie` (204, sets `XSRF-TOKEN`), `GET /docs/api` and `/docs/api.json` (Scramble, non-production only), `/storage/*` (the `public` disk, served by nginx locally).

### A.2 Routes (`/api/v1` prefix)

Legend for middleware: **A** = `auth:sanctum`; **ADM** = `auth:sanctum`, `EnsureAdmin`, `throttle:admin`; `t:x` = `throttle:x`. `{id}` constraints are `whereNumber` unless stated. Every route also has the api group above.

**System, Auth, Profile**

| Method | Path | Middleware | Controller |
|---|---|---|---|
| GET | `health` | | `System\HealthController` |
| POST | `auth/register` | t:register | `Auth\RegistrationController` |
| POST | `auth/login` | t:login | `Auth\SessionController@store` |
| POST | `auth/forgot-password` | t:password | `Auth\PasswordResetController@store` |
| POST | `auth/reset-password` | t:password | `Auth\PasswordResetController@update` |
| POST | `auth/logout` | A | `Auth\SessionController@destroy` |
| GET | `me` | A | `Auth\CurrentUserController` |
| PATCH | `me/profile` | A | `Profile\ProfileController@update` |
| POST | `me/avatar` | A, t:uploads | `@storeAvatar` |
| DELETE | `me/avatar` | A | `@destroyAvatar` |
| PATCH | `me/preferences` | A | `@updatePreferences` |
| PUT | `me/learning-goal` | A | `@updateLearningGoal` |
| PUT | `me/password` | A, t:password | `@updatePassword` |
| GET, PUT | `me/notification-preferences` | A | `Notifications\NotificationPreferenceController@show/update` |

**Catalog, Careers, Learning, Search, Blog (reader)**

| Method | Path | Middleware | Controller |
|---|---|---|---|
| GET | `domains` | | `Catalog\DomainController@index` |
| GET | `courses`, `courses/{slug}` | | `Catalog\CourseController@index/show` |
| GET | `courses/{slug}/progress` | A | `Catalog\CourseLearnerController@progress` |
| POST | `courses/{slug}/enroll` | A | `@enroll` |
| POST, DELETE | `courses/{slug}/favorite` | A | `@favorite/unfavorite` |
| GET | `careers`, `careers/{slug}` | | `Careers\CareerController@index/show` |
| GET | `lessons/{slug}` | A | `Learning\LessonController@show` |
| POST | `lessons/{slug}/start`, `lessons/{slug}/complete` | A | `@start/complete` |
| GET | `lessons/{slug}/exercise` | A | `Learning\ExerciseController@show` |
| POST | `lessons/{slug}/exercise/attempts` | A, t:exercise-attempts | `@submit` |
| GET | `exercise-attempts/{id}` | A | `@attempt` |
| GET | `search` | t:search | `Search\SearchController` |
| GET | `posts`, `posts/{slug}` | | `Blog\PostController@index/show` |

**Assessment, Roadmap, Progress, Notifications, Labs (learner)**

| Method | Path | Middleware | Controller |
|---|---|---|---|
| GET | `assessments/active` | A | `Assessment\AssessmentController@active` |
| POST | `assessments/{slug}/attempts` | A | `@start` |
| GET | `assessment-attempts` | A | `Assessment\AttemptController@index` |
| GET | `assessment-attempts/{attempt}` | A | `@show` |
| PUT | `assessment-attempts/{attempt}/answers/{question}` | A | `@answer` |
| POST | `assessment-attempts/{attempt}/submit` | A | `@submit` |
| GET | `assessment-attempts/{attempt}/result` | A | `@result` |
| GET | `learning-path`, `learning-paths` | A | `Roadmap\LearningPathController@show/index` |
| POST | `learning-path/generate` | A | `@generate` |
| GET | `knowledge-map` | A | `Roadmap\KnowledgeMapController` |
| GET | `progress/{summary,activity,skills,recent,next,courses,assessments}` | A | `Progress\ProgressController@<name>` |
| GET | `notifications`, `notifications/unread-count` | A | `Notifications\NotificationController@index/unreadCount` |
| POST | `notifications/read-all` | A | `@readAll` |
| POST | `notifications/{id}/read` (uuid) | A | `@read` |
| DELETE | `notifications/{id}` (uuid) | A | `@destroy` |
| GET | `labs`, `labs/{slug}` | A | `Labs\LabController@index/show` |
| POST | `labs/{slug}/attempts` | A | `@start` |
| POST | `lab-attempts/{id}/actions` | A, t:lab-actions | `@act` |
| POST | `lab-attempts/{id}/notice-seen` | A, t:lab-actions | `@noticeSeen` (not in API_SPECIFICATION.md) |
| POST | `lab-attempts/{id}/reset` | A, t:lab-actions | `@reset` |

**Admin (all ADM)**

| Method | Path | Controller |
|---|---|---|
| GET | `admin/overview` | `Admin\AdminOverviewController` |
| GET | `admin/users`, `admin/users/{user}` | `Admin\UserAdminController@index/show` |
| PATCH | `admin/users/{user}/role` | `@updateRole` |
| POST | `admin/users/{user}/{suspend,reactivate,password-reset}` | `@suspend/reactivate/sendPasswordReset` |
| GET | `admin/audit-logs` | `Admin\AuditLogController` |
| GET | `admin/content/block-types` | `Content\BlockTypeController` |
| GET | `admin/content/courses` | `Content\CourseStructureController@index` |
| POST | `admin/content/courses/{course}/chapters` | `@storeChapter` |
| PUT | `admin/content/courses/{course}/chapters/order` | `@reorderChapters` |
| PATCH | `admin/content/chapters/{chapter}` | `@updateChapter` |
| PUT | `admin/content/chapters/{chapter}/lessons/order` | `@reorderLessons` |
| GET, PUT | `admin/content/courses/{course}/graph` | `Content\CourseGraphController@show/update` |
| POST | `admin/content/courses/{course}/graph/restore/{entry}` | `@restore` |
| GET, POST | `admin/content/lessons` | `Content\LessonAdminController@index/store` |
| GET | `admin/content/lessons/{lesson}` | `@show` |
| PUT, DELETE | `admin/content/lessons/{lesson}/draft` | `@saveDraft/discardDraft` |
| POST | `admin/content/lessons/{lesson}/{publish,archive}` | `@publish/archive` |
| DELETE | `admin/content/lessons/{lesson}` | `@destroy` |
| GET | `admin/content/lessons/{lesson}/revisions` | `Content\LessonRevisionController@index` |
| POST | `admin/content/lessons/{lesson}/revisions/{version}/restore` | `@restore` |
| POST | `admin/content/packages/check` | `Content\PackageController@check` |
| GET | `admin/content/packages/guide` | `@guide` |
| GET | `admin/content/courses/{course}/overview` | `@overview` |
| GET | `admin/content/lessons/{lesson}/package`, `admin/content/posts/{post}/package` | `@lesson/post` |
| POST | `admin/content/transfers`, `admin/content/transfers/exports` | `Content\TransferController@store/export` |
| GET, DELETE | `admin/content/transfers/{transfer}` | `@show/destroy` |
| PUT | `admin/content/transfers/{transfer}/parts/{part}` | `@part` |
| POST | `admin/content/transfers/{transfer}/{complete,validate,apply}` | `@complete/validatePackage/apply` |
| GET | `admin/content/transfers/{transfer}/{download,file}` | `@download/file` |
| GET | `admin/content/media` | `Content\MediaController@index` |
| POST | `admin/content/media` (+ t:uploads) | `@store` |
| GET, POST | `admin/content/posts` | `Blog\PostAdminController@index/store` |
| GET, DELETE | `admin/content/posts/{post}` | `@show/destroy` |
| PUT, DELETE | `admin/content/posts/{post}/draft` | `@saveDraft/discardDraft` |
| POST | `admin/content/posts/{post}/{publish,archive,unarchive}` | `@publish/archive/unarchive` |
| GET | `admin/content/posts/{post}/revisions` | `Blog\PostRevisionController@index` |
| POST | `admin/content/posts/{post}/revisions/{version}/restore` | `@restore` |
| GET, POST | `admin/content/labs` | `Labs\LabAdminController@index/store` |
| PUT | `admin/content/labs/order` | `@order` |
| GET | `admin/content/labs/{guide,overview}` | `@guide/overview` |
| GET | `admin/content/labs/{lab}`, `.../{lab}/package`, `.../{lab}/revisions` | `@show/package/revisions` |
| PUT, DELETE | `admin/content/labs/{lab}/draft` | `@saveDraft/discardDraft` |
| POST | `admin/content/labs/{lab}/{check,publish}` | `@check/publish` |
| POST, DELETE | `admin/content/labs/{lab}/archive` | `@archive/unarchive` |
| POST | `admin/content/labs/{lab}/revisions/{version}/restore` | `@restore` |
| POST | `admin/content/labs/{lab}/preview` | `Labs\LabPreviewController@show` |
| POST | `admin/content/labs/{lab}/preview/{actions,reset}` (+ t:lab-actions) | `@act/reset` |

Total: about 150 method and path pairs. Phase 0 records the authoritative list with `php artisan route:list --json` on the reference into `backend/test/PEST_PORT.md`, so every route is accounted for in the module OpenAPI files.

### A.3 Rate limiters (`AppServiceProvider::configureRateLimits`)

| Name | Limit | Key |
|---|---|---|
| `api` | 120/min | user id, else IP; none for a guest with a valid `X-Internal-Token` (`hash_equals`) |
| `login` | 20/min | `login:` + IP (plus `AttemptLogin`: 5 failures per email+IP lock 60 s, answered 429 with `errors.email = auth.throttle`) |
| `register` | 10/hour | IP |
| `password` | 5/min | user id or `guest`, + IP |
| `admin` | 120/min | `admin:` + user id or IP |
| `uploads` | 10/min | user id or IP |
| `lab-actions` | `LabLimits::ACTIONS_PER_MINUTE` (60)/min | `lab:` + user id or IP |
| `search` | 60/min | `search:` + user id or IP |
| `exercise-attempts` | 20/min | `exercise:` + user id or IP |

Counters live in the `cache` table (database cache store, `RetryingDatabaseStore` retries deadlocks).

### A.4 Validation, policies and authorization

- **Form Requests:** 33 classes across the modules plus inline `$request->validate()` and `Validator::make` calls (58 rule sites in total). Rules in use: `required`, `sometimes`, `nullable`, `present`, `string`, `integer`, `boolean`, `array`, `list`, `json`, `email`, `url`, `uuid`, `regex`, `min`, `max`, `size`, `between`, `in`/`Rule::in`, `Rule::enum`, `distinct`, `confirmed`, `current_password`, `timezone`, `date_format`, `before`, `after`, `file`, `image`, `File::image`, `Rule::dimensions`, `unique`/`Rule::unique`, `Rule::exists`, `Rule::prohibitedIf`, `Password::defaults()` (8 to 128 characters, letters, numbers, `MaxBytes(72)`), and custom closures. Several requests normalize input in `prepareForValidation` (trim, lowercase email).
- **Messages:** `lang/en/validation.php` (203 lines), `lang/vi/validation.php` (58), `lang/vi.json` (88 keys for the hand-written messages), `auth.php`, `passwords.php`, `pagination.php`, `notifications.php`. The 422 body is `errors: {field: [messages]}` with Laravel's attribute substitution (`The email field is required.`), translated by `Accept-Language`.
- **Policies:** `UserAdminPolicy` (no self-demotion or self-suspension, last active admin keeps access, rows locked in the transaction), `LessonPolicy`, `PostPolicy`, `LabPolicy`, `ContentTransferPolicy` (owner only, else 404), `AssessmentAttemptPolicy` (owner only, else 404). Other learner-owned records (exercise attempts, lab attempts, notifications) are scoped in queries and answer 404.
- **Middleware:** `EnsureAdmin` (403 for non-admins, before bindings), `RejectSuspendedUsers`, `SetRequestLocale`, `SecurityHeaders`.

### A.5 Models and what shapes the JSON

- 41 Eloquent models in `app/Models`, 11 backed enums in `app/Enums` (`UserRole`, `LessonStatus`, `LessonProgressStatus`, `ScoreBand`, `ActivityType`, `NotificationType`, `ExerciseQuestionType`, `Difficulty`, `EducationLevel`, `Locale`, `ThemePreference`).
- **Output is explicit.** JSON comes from 23 API Resources (850 lines) and three presenters (`BlockSerializer`, `ExercisePresenter`, `LabPresenter`), plus array responses built in controllers (`response()->json(['data' => …])`). Only one place returns a model's `toArray()` indirectly (`PackagePlan::toArray`). Model `$hidden` (`User`: password, remember_token; `LabAttempt`: state, debrief) is a second safety net.
- **Dates:** 44 `toIso8601String()` calls (`2026-11-29T10:00:00+00:00`, app timezone UTC), 12 `toDateString()` (`2026-11-29`), one `format('Y-m-d')`. No resource relies on Eloquent's default `toJSON` date format (`…000000Z`). The Go API changes the offset to `Z` (E5).
- **Casts that change wire values:** enum casts (emitted with `->value`), `boolean` (MySQL `tinyint` to `true/false`), `array`/`json` (decoded JSON; an empty PHP array encodes as `[]` even where an object is meant, so code casts with `(object)` in places such as `profile.shortcuts`), `datetime`, `date`, `integer` columns that MySQL returns as strings for `DECIMAL` or aggregate results (`SUM`, `AVG`).
- **Polymorphic names:** morph map `lesson`, `lab`, `exercise_attempt`, `assessment_attempt` (activity subjects); audit `subject_type` strings (`user`, `lesson`, `chapter`, `post`, `course`, `lab`, …); `notifications.notifiable_type = App\Models\User` and `notifications.type` = the PHP notification class name. Go keeps the short morph and audit names; the notification class names go away with the reshaped table (D.7).
- **Pagination:** Laravel's paginated resource collections return `meta {current_page, from, last_page, links[], path, per_page, to, total}` and `links {first, last, prev, next}` with absolute URLs (`withQueryString`), which is more than API_SPECIFICATION.md shows. Some endpoints build their own (`NotificationController`, `/posts` adds `tags`). The Go API trims this to what the UI reads (E4).

### A.6 Schema, seeders and content import

- **Schema:** 28 migrations, 60 tables: the framework's (`users`, `password_reset_tokens`, `sessions`, `cache`, `cache_locks`, `jobs`, `job_batches`, `failed_jobs`, `migrations`) and the app's (`user_profiles`, `domains`, `skills`, `courses`, `course_prerequisites`, `course_skills`, `course_chapters`, `lessons`, `lesson_sections`, `topics`, `topic_prerequisites`, `topic_lessons`, `careers`, `career_domains`, `career_skills`, `career_topics`, `enrollments`, `course_favorites`, `lesson_progress`, `lesson_drafts`, `lesson_revisions`, `admin_audit_logs`, `lesson_media`, `assessments`, `assessment_questions`, `assessment_options`, `assessment_attempts`, `assessment_answers`, `learning_goals`, `learning_goal_domains`, `learning_paths`, `learning_path_nodes`, `exercises`, `exercise_questions`, `exercise_attempts`, `exercise_attempt_answers`, `labs`, `lab_attempts`, `lab_drafts`, `lab_revisions`, `learning_activities`, `notifications`, `notification_preferences`, `notification_sends`, `posts`, `post_sections`, `post_drafts`, `post_revisions`, `course_graphs`, `lesson_architectures`, `content_transfers`). Includes a generated column with a unique index (one active learning path per learner) and a unique index for one open assessment attempt.
- **Seeders:** `DatabaseSeeder` → `ContentSeeder` (245 lines, wraps `ContentImporter`), `AssessmentSeeder`, `ExerciseSeeder`, `LabSeeder`, `DemoUserSeeder` (118 lines: demo learner with a goal, a submitted assessment, a finished lesson and a roadmap; demo admin when `DEMO_ADMIN_PASSWORD` is set).
- **Content files** (`database/seeders/content/`, 20 files, 748 KB): `domains.php`, `careers.php`, `topics.php`, `assessment.php`, `labs.php`, `courses/*.php` (8), `exercises/*.php` (2), `posts/*.php` (1) and post images. **They are PHP source, not data:** 155 nowdoc blocks (`<<<'MD'`, `<<<'SH'`, …), and `labs.php` and the post use variables, `implode()` and string interpolation. Go cannot read them as they are (risk D.10).
- **Importers:** `ContentImporter` (upsert by slug and UUID, archive instead of delete, skip admin-owned lessons unless `--force`, D19), `AssessmentLoader` (by question `key`, D24), `ExerciseLoader`, `LabLoader`, `ContentFileMedia` (images by file, D56). Exporters: `ContentExporter` + `PhpArrayWriter` (writes canonical PHP), `LabExporter`, `PackageExporter`.
- **Shared JSON contracts** (also read by the frontend's Vitest and two frontend source files): 19 block schemas + 3 diagram schemas + 38 fixtures (`Content/Blocks`), 12 map schemas + 22 fixtures (`Content/CourseMap`), 1 schema + 2 fixtures (`Content/Documents`), 6 lab schemas + 11 fixtures (`Labs/schemas`). All JSON Schema draft 2020-12, validated with `opis/json-schema`; `JsonSchemaBlock` rewrites errors into plain, translated messages keyed by dotted path.
- **Generated guides:** `resources/content-format/` (`AI_AUTHORING_GUIDE.md`, `LAB_AUTHORING_GUIDE.md`, their `.source.md`, `CONTENT_PACKAGE_FORMAT.md`, examples), built by `FormatGuide` and checked by `content:format-guide --check`.

### A.7 Jobs, schedule, mail, notifications, events

- **Queue:** `database` driver on `jobs` (`retry_after` 960 s from `DB_QUEUE_RETRY_AFTER`), `failed_jobs` with `database-uuids`. Queued classes: `LearningNotification` (a queued notification: `database` channel row + optional mail), `RecommendNewLesson` (fan-out after `LessonPublished`), `ValidateTransfer`, `ApplyTransfer`, `ExportTransfer` (base `TransferJob`, timeout 900 s, temporary folders under `storage/app/tmp/packages/transfer-<id>-<step>`, cleaned in `failed()`). Worker: `queue:work --tries=3 --sleep=3` (dev adds `--max-jobs=1 --max-time=60`).
- **Schedule** (`routes/console.php`): `notifications:send-reminders` hourly; queue metrics closure every minute (`metrics` channel, one JSON line on stderr `{"message":"queue","context":{pending,reserved,failed,oldest_pending_seconds}}`, read by the CloudWatch alarms, D48); `content:prune-transfers` hourly. All `withoutOverlapping()->onOneServer()` (cache locks).
- **Events and listeners** (all dispatched after commit): `LessonStarted`, `LessonCompleted`, `ExerciseSubmitted`, `AssessmentSubmitted`, `LabCompleted` → `RecordLearningActivity` (one method per event), `CheckMilestones` (→ `MilestoneReached`); `LessonCompleted`, `AssessmentSubmitted`, `MilestoneReached`, `LessonPublished` → `NotifyLearner`. `Registered`, `PasswordReset`, `Lockout` are framework events with no app listener.
- **Mail:** Mailpit (SMTP) locally, SES API in production (task role, D39). Messages: Laravel's `ResetPassword` notification (link `FRONTEND_URL/reset-password?token=…&email=…`, sent synchronously) and the opt-in `LearningNotification` emails worded from `lang/*/notifications.php`, rendered with Laravel's default Markdown mail layout.

### A.8 Console commands

| Command | Purpose |
|---|---|
| `content:import [--force]` | Courses, lessons, topics, careers, posts from content files |
| `content:export {slug} [--post] [--lab]` | Write a course, post or lab back to its content file |
| `content:import-labs [--force]`, `content:check-labs [--warn-only]` | Labs import; validate and replay solutions |
| `content:check-graphs [--warn-only] [--upgrade]` | Course map health (D60) |
| `content:package {validate,import,export,overview} {file?} [--as=] …` | Content packages from the CLI (F6) |
| `content:format-guide [--check]` | Generate or check the AI guides |
| `content:prune-transfers` | Expire transfers and temporary folders |
| `progress:backfill` | Activities for progress before Phase 6 |
| `notifications:send-reminders` | Hourly reminders at 18:00 learner time |
| `cybercompass:make-admin {email}` | Promote, lift suspension, audit with null actor |
| `cybercompass:preflight` | Refuse unsafe production configuration |
| `cybercompass:release` | Preflight, `migrate --force`, content import, label checks (the deployment task) |
| `cybercompass:e2e-users [--learners] [--admins] [--purge]` | Throwaway E2E accounts (local and testing only), prints JSON |
| `cybercompass:e2e-course-map {install,remove}` | Test map on Applied Cryptography |
| framework: `migrate`, `db:seed`, `queue:work`, `schedule:work`, `storage:link` | Used by compose, CI and AWS tasks |

### A.9 Configuration and integrations

- **Environment variables** (`backend/.env.example`, `.env.production.example`): `APP_NAME APP_ENV APP_KEY APP_DEBUG APP_URL APP_VERSION FRONTEND_URL APP_LOCALE APP_FALLBACK_LOCALE BCRYPT_ROUNDS LOG_CHANNEL LOG_STACK LOG_LEVEL DB_CONNECTION DB_HOST DB_PORT DB_DATABASE DB_USERNAME DB_PASSWORD SESSION_DRIVER SESSION_LIFETIME SESSION_ENCRYPT SESSION_PATH SESSION_DOMAIN SESSION_SECURE_COOKIE SESSION_SAME_SITE SANCTUM_STATEFUL_DOMAINS CORS_ALLOWED_ORIGINS CACHE_STORE QUEUE_CONNECTION DB_QUEUE_RETRY_AFTER MAIL_MAILER MAIL_SCHEME MAIL_HOST MAIL_PORT MAIL_USERNAME MAIL_PASSWORD MAIL_FROM_ADDRESS MAIL_FROM_NAME FILESYSTEM_DISK UPLOADS_DISK TRANSFERS_DISK AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY AWS_DEFAULT_REGION AWS_BUCKET AWS_TRANSFERS_BUCKET AWS_URL AWS_ENDPOINT AWS_USE_PATH_STYLE_ENDPOINT INTERNAL_API_TOKEN CONTENT_SCRIPTED_3D DEMO_USER_PASSWORD DEMO_ADMIN_PASSWORD`. Several are Laravel-only and become unused (`BROADCAST_CONNECTION`, `APP_FAKER_LOCALE`, `APP_MAINTENANCE_DRIVER`, `LOG_DEPRECATIONS_CHANNEL`).
- **Session:** `database` driver, lifetime 120 min, `serialization: json` (the session payload is JSON, not PHP-serialized), not encrypted at rest, cookie name `Str::slug(APP_NAME).'-session'`, `http_only`, `same_site=lax`, `secure` from env.
- **Sanctum:** guard `web`, stateful domains list, no token expiry, no personal access tokens in use.
- **S3:** `s3` disk (uploads; private bucket, never an ACL) and `transfers` disk (presigned multipart uploads, 10-minute presigned downloads); `public` local disk in development (`APP_URL/storage`).
- **Images:** GD (`imagecreatefromstring`, `imagewebp`): avatars to a 256 px square WebP, lesson media to WebP ≤ 1600 px wide; size and dimension checks.
- **Zip:** `ZipArchive` for `.ccpkg.zip` (limits on entries, ratio, uncompressed bytes).
- **Regex:** `SafeRegex` runs learner `grep -E` patterns through PCRE with lowered backtrack and recursion limits and JIT off.
- **OpenAPI:** Scramble at `/docs/api` (local only).
- **Logging:** `stderr` channel in production, JSON `metrics` channel.

### A.10 Tests

| Folder | Files | Focus |
|---|---|---|
| `tests/Feature/Admin` | 7 | user admin, audit, admin access read from the router |
| `tests/Feature/Content` | 13 | editor, publish, revisions, media, imports, packages, transfers, course map |
| `tests/Feature/Labs` | 6 | learner labs, management, preview, packages |
| `tests/Feature/{Assessment,Auth,Blog,Catalog,Learning,Notifications,Profile,Progress,Roadmap,Search,Careers,System}` | 26 | each module's endpoints |
| `tests/Feature/Security` | 4 | `RouteInventoryTest`, `SecurityHeadersTest`, `ClientAddressTest`, `InternalTokenTest` |
| `tests/Feature/{Performance,Operations,Support}` | 5 | `QueryBudgetTest`, release and preflight, cache |
| `tests/Unit` | 13 | scoring, block schemas, lab engines (`EngineSafetyTest`), question types, streaks |

Frontend tests that depend on the backend: Vitest contract tests import the shared JSON fixtures by relative path; Playwright (`frontend/e2e`, 42 tests) calls `docker compose exec -T api php artisan …` through `e2e/support/artisan.ts`.

---

## B. Mapping: Laravel component to Go

`<m>` is a module package under `backend/internal/`. Section H shows the tree and the libraries.

### B.1 Framework pieces

| Laravel | Go | Why this shape |
|---|---|---|
| `bootstrap/app.php`, `AppServiceProvider` | `cmd/cybercompass/main.go` (subcommands) and `internal/app` (the composition root: builds platform services and modules, the adapters between modules, routes, event listeners, job handlers, schedule) | All wiring in one place that is visible at a glance; no container or reflection |
| `routes/api.php` + module `routes.php` | Per module, the module's OpenAPI file `internal/<m>/openapi.yaml` and the server interface oapi-codegen generates from it (`internal/<m>/apigen`); the module's `Handler` implements that interface; `internal/app/routes.go` mounts every module under `/api/v1` | The OpenAPI document is the single contract (D.3); a missing or misspelt operation does not compile |
| Global middleware | `internal/platform/httpx/middleware`: request id, `slog` access log, panic recovery, client IP (trust only the ALB), CORS, `http.CrossOriginProtection`, security headers, body size limit, internal-token check | Small `net/http` middleware with one job each |
| Sanctum session, CSRF, remember-me | `internal/platform/auth`: opaque session token, sessions table, `RequireUser`, `RequireAdmin`; CSRF by `net/http.CrossOriginProtection` (D.1) | No cookie encryption key, no XSRF token round trip |
| `RateLimiter::for`, `throttle:*` | `internal/platform/ratelimit`: in-memory limiter for throughput limits, MySQL-backed for security limits (D.6) | Most requests write nothing to the database for rate limiting |
| `SetRequestLocale`, `lang/*` | `internal/platform/i18n` with embedded `lang/en.json`, `lang/vi.json`, used **only for email text**; API errors carry codes that the frontend words (E.3) | The server never words UI text, as notifications already do (D34) |
| `ApiExceptionRenderer` | `internal/platform/httpx/problem.go`: one `Problem` type, one writer, `errors.As` mapping of domain errors (`NotFound`, `Conflict`, `Forbidden`, `Validation`) | Domain code returns errors; one place turns them into HTTP |
| Form Requests | Request shape in the module's OpenAPI schema, checked by `kin-openapi`'s request validator before the handler runs; business checks (unique email, current password, image size, lock version) in the service, returning `validation.Error` | Each shape rule lives once, in the contract the frontend's types are generated from |
| Policies, `Gate` | `policy.go` per module: plain functions returning `httpx.ErrNotFound` or `ErrForbidden` | No magic lookup |
| Eloquent models and relationships | Per-module repository: SQL in `internal/<m>/queries/*.sql`, typed code generated by sqlc into `internal/<m>/store`; hand-written SQL only for dynamic list queries (whitelisted sorts and filters) | Plain SQL checked against the schema at generation time |
| Casts, enums | Go types: `string` enums with a `Valid()` method, `time.Time` in UTC, `*T` for nullable, `json.RawMessage` for stored JSON | Encoding is explicit |
| API Resources, presenters | The generated response types from the module's OpenAPI file, filled in `view.go` | The frontend's types come from the same schemas |
| Paginator | `internal/platform/httpx/page.go`: `{data, meta: {page, per_page, total, last_page}}` | Only what the UI uses (E.4) |
| `DB::transaction`, `lockForUpdate` | `db.Tx(ctx, func(tx *db.Tx) error)` with `tx.AfterCommit(fn)`; `SELECT … FOR UPDATE` in queries | |
| Events (dispatched after commit) | `internal/shared/events` (payload structs only) + `internal/platform/events` (typed bus; handlers run after commit, in the request's goroutine, errors logged and never failing the request, as today) | Same semantics as the Laravel listeners; type-checked |
| Queued jobs, queued notifications | `internal/platform/queue`: `jobs` table, typed handlers registered by kind, a goroutine pool, `FOR UPDATE SKIP LOCKED`, leases, retries with backoff, `context` timeouts, graceful shutdown (D.5); enqueued **in the same transaction** as the write that causes the job | A job exists if and only if its cause committed |
| `schedule:work`, `withoutOverlapping`, `onOneServer` | `internal/platform/schedule`: tickers in goroutines, MySQL `GET_LOCK` for "one server", `context` cancellation | No cron daemon and no extra AWS service (D38 stays) |
| Mail | `internal/platform/mail`: `Mailer` interface, SMTP (Mailpit) and SES v2 implementations, `html/template` and `text/template` files embedded; mail is always sent from a queued job | Requests never wait on SMTP |
| `Storage` disks | `internal/platform/storage`: a `Disk` interface (`Put`, `Get`, `Delete`, `URL`, `PresignPut`, `PresignGet`, multipart) with local and S3 implementations | |
| GD re-encoding | `internal/platform/imaging`: standard library decoders, `x/image/webp` decoder, `x/image/draw` resize, `gen2brain/webp` encoder | Pure Go, no cgo, so the distroless image works |
| `ZipArchive` | `archive/zip` | Standard library |
| `opis/json-schema` | `internal/platform/jsonschema` over `santhosh-tekuri/jsonschema/v6`: block, map, document, lab and content-file schemas, with issues `{path, code, params, message}` | One validator for every non-API schema |
| `SafeRegex` | `internal/labs/engines/saferegex.go` over `regexp` (RE2: linear time; the length cap of 100 stays) | The backtracking limits become unnecessary |
| Hash | `golang.org/x/crypto/bcrypt`, cost from `BCRYPT_ROUNDS` (default 12) | Existing development hashes still verify |
| Artisan commands | Subcommands of the one binary, same names (`cybercompass content:import`) | |
| Seeders | `cybercompass db:seed` (`internal/app/seed`: demo learner and admin) and `content:import` | |
| Migrations | goose, `backend/migrations` embedded; `00001_schema.sql` is the full schema of D.7 | |
| Scramble | The module OpenAPI files, bundled into `backend/api/openapi.json` and served at `/docs/api` outside production | The contract is written first, not inferred |
| Config files | `internal/platform/config`: one typed struct loaded from the environment at start, validated, then passed down | Fails fast on a bad configuration |
| Pest | `*_test.go` in each module with `internal/testkit` (own database per package, a transaction per test, an HTTP client that signs in) | |

### B.2 Modules (1:1)

| Laravel | Go package | Notes |
|---|---|---|
| `System` | `internal/system` | `/up`, `/api/v1/health` |
| `Auth` | `internal/auth` | register, login, logout, password reset, `/me`; owns `users`, `sessions`, `password_reset_tokens` |
| `Profile` | `internal/profile` | profile, avatar, preferences, password, learning goal |
| `Catalog` | `internal/catalog` | domains, courses, favorites, enrolments, course progress |
| `Careers` | `internal/careers` | |
| `Learning` | `internal/learning` | lessons, lesson progress, exercises; subpackage `questiontypes` |
| `Assessment` | `internal/assessment` | subpackage `scoring` |
| `Roadmap` | `internal/roadmap` | generator, topic status, path progress, knowledge map |
| `Labs` | `internal/labs` | subpackages `engines/{shell,firewall,httpinspector,evidence,incident}`, `definition` |
| `Progress` | `internal/progress` | activity recorder, clock, streaks, report, milestones |
| `Notifications` | `internal/notifications` | |
| `Search` | `internal/search` | |
| `Admin` | `internal/admin` | users, audit log; offers `AuditWriter` to other modules through the composition root |
| `Content` | `internal/content` | subpackages `blocks`, `documents`, `lessons`, `coursemap`, `media`, `importer`, `packages`, `transfers`, `guides` |
| `Blog` | `internal/blog` | |

### B.3 One place per rule (CLAUDE.md §3), Go homes

| Rule | Laravel home | Go home |
|---|---|---|
| Block types, block validation | `Content\Blocks\BlockRegistry`, schemas | `content/blocks.Registry` + `backend/contracts/blocks/` |
| Section-level fields (`sources`) | `Content\Documents` | `content/documents` |
| Block documents (drafts, publish, revisions) | `Content\Documents\*` | `content/documents` (`WorkingCopy`, `Drafts`, `Publisher`) |
| Course map shapes and validation | `Content\CourseMap\MapSchemas` | `content/coursemap.Schemas` + `backend/contracts/coursemap/` |
| Map suggestions | `CourseMapSuggestions` | `content/coursemap.Suggestions` |
| Content import (upsert by key, archive, admin-owned skip) | `ContentImporter` | `content/importer` (calls the loaders of assessment, learning and labs through interfaces) |
| Learner visibility of lessons | `Lesson::scopeVisibleToLearners` | `content/lessons.VisibleToLearners`, a SQL fragment exported to consumers through the read-join allow-list (D.2) |
| Question types | `Learning\Services\QuestionTypes` | `learning/questiontypes` |
| Assessment scoring, bands | `ScoringService`, `AttemptResult` | `assessment/scoring` |
| Roadmap rules, node status | `RoadmapGenerator`, `TopicStatus`, `PathProgress` | `roadmap.Generator`, `roadmap.TopicStatus`, `roadmap.PathProgress` |
| Activity, streaks, "today" | `ActivityRecorder`, `StreakCalculator`, `LearnerClock` | `progress.Recorder`, `progress.Streaks`, `progress.Clock` |
| Lab execution | `LabRunner`, engines | `labs.Runner`, `labs/engines/*` |
| Lab definition validation | `LabDefinitionValidator` + schemas | `labs/definition.Validator` + `backend/contracts/labs/` |
| Search matching | `App\Support\Search\Like` | `search.Like` (consumers call search's interface; catalog's `q` filter uses an injected matcher) |
| Notifications | `LearningNotification`, `SendOnce` | `notifications.Send`, `notifications.Once` |
| Audit entries | `AuditLogger` | `admin.AuditWriter` |
| Uploads | `StoreAvatar`, `StoreLessonMedia` on `uploads_disk` | `platform/imaging` + `platform/storage` (`uploads` disk) |
| Content file shapes (new) | (PHP arrays, no schema) | `backend/contracts/content/*.schema.json`, checked by `content/importer` |

---

## C. Changes outside `backend/`

| Place | Change | Phase |
|---|---|---|
| `docker-compose.yml` | Service names `api`, `worker`, `scheduler` stay. `api` runs `air` (rebuild and restart on change) in the `development` target; `worker` and `scheduler` run the same binary built by `air` with `worker` and `scheduler` subcommands. `env_file: backend/.env`. The `api-vendor` volume is replaced by a Go build and module cache volume | 0 |
| `infrastructure/docker/mysql/init` | Grant the app user rights on `cybercompass_test_%`, so each Go test package gets its own database | 0 |
| `docker-compose.prod.yml` | Production target: a distroless static image `cybercompass-api:prod`; commands `serve`, `worker`, `scheduler` | 0 (image), 12 (checked) |
| `backend/Dockerfile` | Multi-stage: `golang:1.27` build (`CGO_ENABLED=0`, `-trimpath`, version stamped with `-ldflags`) → `gcr.io/distroless/static-debian12:nonroot`; port 8080; `HEALTHCHECK` through `cybercompass healthcheck` (distroless has no curl); `development` target with the toolchain and `air` | 0 |
| `.github/workflows/ci.yml` | Backend job on the compose stack (D46): `go vet`, `golangci-lint` (depguard), `go test ./...` (unit, feature, architecture, oracle replays), "generated code is current" (`go generate ./...`, `npm run api:types`, `git diff --exit-code`). Pint and Pest removed. Frontend job: unchanged plus the generated-types check. E2E job: unchanged | 0 |
| `.github/scripts/*.sh` | `php artisan migrate` → `cybercompass migrate`; `storage:link` removed; `APP_KEY` generation removed; wait on `/up` | 0 |
| `infrastructure/aws/templates/ecs/*.json`, `scripts/deploy.sh` | Commands `cybercompass serve|worker|scheduler|release`; container health checks through `cybercompass healthcheck`; `stopTimeout` 120 s for the worker (graceful shutdown, D.5); environment names per D.8 | 12 |
| `backend/.env.example`, `.env.production.example` | Variables per D.8 | 0, 12 |
| `frontend/` | Per section E, in the phase that changes each endpoint | 0 to 11 |
| `frontend/e2e/support/artisan.ts` | Runs `cybercompass <cmd>` in the `api` container; same arguments and JSON output | 2 |
| `frontend/e2e/support/blog.ts` | Stops reading the `XSRF-TOKEN` cookie and sending `X-XSRF-TOKEN` | 2 |
| Frontend imports of shared JSON | `backend/app/Modules/{Content,Labs}/…` → `backend/contracts/…` (four source files, five tests) | 1 |
| `CLAUDE.md` (root) | §1 and §2 (Pest → `go test`, artisan → `cybercompass`); §3 "Where it lives" column rewritten with the B.3 homes; new rows: OpenAPI contract, module boundaries and the architecture test, queue and schedule | per phase for its rows; 12 for the rest |
| `backend/CLAUDE.md`, `AGENTS.md`, `README.md` | Rewritten for Go: commands, module layout, boundary rules, codegen | 0 |
| `README.md` (root) | Setup and commands | 0, 12 |
| `docs/ARCHITECTURE.md` | §1, §3 (module layout and layer rules in Go), §4 (auth design D.1), §5 (generated types), §7.1 (RE2), §8 (images, distroless); D82+ decisions | per phase |
| `docs/API_SPECIFICATION.md` | Becomes conventions only (envelope, problem details, issue codes, pagination, auth); the endpoint map points at `backend/api/openapi.json` | 0, then per phase |
| `docs/DATABASE_SCHEMA.md` | Schema changes of D.7 | 0 |
| `docs/CONTENT_AUTHORING_GUIDE.md`, `docs/content-format/*`, `backend/resources/content-format/*.source.md` | YAML content files, their schemas, command names | 1, 10 |
| `docs/SECURITY_REVIEW.md`, `docs/PERFORMANCE.md`, `docs/DEPLOYMENT_AWS.md`, `docs/PHASE_3_5_CONTENT_AND_ADMIN.md`, `docs/HANDOFF.md`, `docs/IMPLEMENTATION_ROADMAP.md` | Class, command and mechanism references; F8 report per phase | per phase |

---

## D. Conflicts, risks and design decisions

### D.0 Impact check (CLAUDE.md §5) and new decision ids

| Finding | Type | Handling |
|---|---|---|
| Laravel, Sanctum, Scramble and Eloquent are named in ARCHITECTURE §1 to §5 and in the D-table (D1 framework, auth, D6 database drivers, OpenAPI) | Conflict | Superseded by new decisions; old rows stay with "superseded by D8x" |
| CLAUDE.md §3 names PHP classes as the one place for each rule | Conflict (wording) | Rules unchanged; homes rewritten per B.3 |
| API_SPECIFICATION.md is the contract | Conflict | The OpenAPI files become the contract (D.3); the document keeps the conventions |
| Content files are PHP; D19 and CONTENT_AUTHORING_GUIDE §4c describe them | Conflict | YAML with schemas (D.9) |
| Pest and the "never `--parallel`" rule | Conflict (process) | `go test`, one database per package |
| Follow-ups (new lab engines, question bank admin, email verification, sitemap) | Shift | Frozen until F8 ends |

Proposed decision ids, recorded when the owner approves:

| Id | Decision |
|---|---|
| D82 | Backend in Go, modular monolith, modules 1:1 with the Laravel modules, no imports between modules (enforced) |
| D83 | OpenAPI per module as the single API contract; server interfaces and frontend types generated |
| D84 | Opaque database sessions and `CrossOriginProtection` instead of Sanctum, XSRF and remember tokens |
| D85 | Problem details with issue codes; the frontend words errors |
| D86 | Queue on a reshaped `jobs` table with transactional enqueue; scheduler with `GET_LOCK` |
| D87 | Content files in YAML with a JSON Schema per file type, embedded in the binary |
| D88 | Lab `grep -E` on RE2 |
| D89 | Distroless static image; one binary with subcommands |

### D.1 Authentication and sessions (redesigned)

- **Session:** login creates 32 random bytes. The cookie `cc_session` holds the token in base64url (`HttpOnly`, `Secure` outside local, `SameSite=Lax`, `Path=/`, domain from `SESSION_DOMAIN`). The `sessions` table stores only its SHA-256, so a database leak gives no usable session.
- **Lifetime:** 120 minutes of inactivity (`SESSION_LIFETIME`). "Remember me" makes it a persistent session of 30 days (`SESSION_REMEMBER_DAYS`). The `last_seen_at` write happens at most once a minute per session. A separate remember token is no longer needed.
- **Session hygiene, unchanged in effect:**
  - a new token on login;
  - logout deletes the row;
  - a password change, a password reset (by the learner or triggered by an admin), a suspension and a role change delete **all** of the user's sessions, the current one included (owner decision J5; each has its own test). After changing the password the learner signs in again (E21).
- **Request auth:** one query resolves the token to the user, joining `users`. A suspended user gets 401 and the session is deleted. This replaces `RejectSuspendedUsers` with the same effect.
- **CSRF:** Go's `http.CrossOriginProtection` (standard library since Go 1.25) rejects state-changing requests whose `Sec-Fetch-Site` or `Origin` says cross-origin, unless the origin is trusted. Trusted origins come from `FRONTEND_URL` and `CORS_ALLOWED_ORIGINS`. The API and the frontend are on different origins of one site, so the frontend origin is added explicitly.
  - Gone: no XSRF cookie, no `/sanctum/csrf-cookie` call, no 419.
  - Why it is safe: browsers always send these headers on cross-origin requests and scripts cannot forge them. Requests without either header (non-browser clients) carry no cookies an attacker could ride.
  - Alternative: a double-submit token in the Go server. Rejected: more code and a frontend round trip, for no gain over the browser-enforced headers.
- **The Next.js server's public reads:** unauthenticated, as today; `X-Internal-Token` still exempts them from the per-address limit (SECURITY_REVIEW S8).
- **Passwords:**
  - **hashing:** bcrypt, cost 12.
  - **policy:** 8 to 128 characters with a letter and a number. The 72-byte cap stays as a validation rule, because bcrypt ignores anything after 72 bytes.
  - **login lockout:** 5 failures per email and IP lock that pair for 60 s.
  - **suspended accounts:** told so only after the correct password.
- **Password reset:** a 32-byte token, sent by email. `password_reset_tokens` stores its SHA-256 instead of a bcrypt hash: the token is long and random, so a fast hash is enough. Expiry 60 minutes; one link per minute per account. The link format stays `FRONTEND_URL/reset-password?token=…&email=…`. The response is always 202 (no account enumeration).
- **Cutover:** the database is created fresh (D.7). Development sessions end, which is harmless.

### D.2 Module boundaries

- A module imports only the standard library, `internal/platform/*`, `internal/shared/*` and its own subpackages.
- **Calls into another module** go through an interface declared in the consumer's `deps.go`. The composition root implements it with an adapter that calls the provider's exported service. Example: roadmap declares `LessonCatalog` (visible lessons per topic with the learner's status); `internal/app` adapts `content/lessons` and `learning` to it.
- **Events:** payload structs live in `internal/shared/events`, which has no logic and imports only the standard library. Publishers and listeners import it; the root registers each listener.
- **Read-only joins:** a module's SQL may join another module's tables only when listed in `internal/app/archtest/joins.yaml` (table, reading module, reason). The test parses `queries/*.sql` and the hand-written SQL, and fails on an unlisted table or on any write (`INSERT`, `UPDATE`, `DELETE`) to a table the module does not own. Shared predicates such as lesson visibility are exported by the owner as SQL constants and passed in through the composition root, so the rule still has one home.
- **Enforcement:** `internal/app/archtest` (a `go test` reading `go list -deps -json`, plus the SQL scan), and `depguard` in `golangci-lint` for editor feedback. `go-arch-lint` is the alternative if the rules outgrow import checks.

### D.3 OpenAPI as the single contract

- **Spec-first, one file per module:** `internal/<m>/openapi.yaml` (OpenAPI 3.0.3) references the shared components in `backend/api/common.yaml` (problem, issue, page meta, ids).
- **Go side:**
  - `oapi-codegen` generates per module a **strict server interface** and its models (`internal/<m>/apigen`). The handler implements typed request and response objects, so a response that does not match the contract fails to compile.
  - The composition root mounts the generated routers on one chi router.
  - Why oapi-codegen: it generates standard `net/http` and chi code with no runtime framework, and the strict mode gives typed responses per status code.
- **Validation:** `kin-openapi`'s `openapi3filter` validates every request (path, query, body) against the module's spec before the handler runs, and its errors become problem issues (E.3). Shape rules therefore live only in the spec; business rules live in services.
- **Frontend side:**
  - `cybercompass openapi:bundle` writes `backend/api/openapi.json` (all modules, resolved refs) with kin-openapi.
  - `openapi-typescript` turns it into `frontend/src/lib/api/schema.d.ts` (`npm run api:types`).
  - Feature `types.ts` files become aliases of the generated types (`type Course = components["schemas"]["Course"]`), one module per phase.
- **CI** regenerates both sides and fails on a diff.
- **Docs:** `/docs/api` (not in production) serves the bundled document with a static viewer.
- **Alternative:** code-first with `huma` v2, which generates OpenAPI 3.1 from Go types and has problem details and validation built in. It is less to write per endpoint, but the contract becomes a by-product of Go code, and huma's handler signature and validation tags are a framework layer. Spec-first fits "one contract, two generated sides" better.
- **Envelope:** success responses keep `{data}` and `{data, meta}` (E.2). It is not Laravel-specific, keeps every list and single response alike, and the frontend unwraps it in one function.

### D.4 Validation and errors

- **Error body:** RFC 9457 problem details, `Content-Type: application/problem+json`:

  ```json
  { "type": "about:blank", "status": 422, "code": "validation_failed",
    "title": "The request is not valid.",
    "issues": [ { "path": "sections.3.payload.items.0", "code": "min_items", "params": { "min": 2 }, "message": "Add at least 2 items." } ] }
  ```

  - **`code`:** a stable id per status. Same list as today, minus `csrf_mismatch`, plus `cross_origin` (403).
  - **`issues[].path`:** dotted, the form the editors already use.
  - **`issues[].code`:** a small, closed set:
    - from the schema keywords: `required`, `type`, `min_length`, `max_length`, `min_items`, `max_items`, `enum`, `pattern`, `format`, `minimum`, `maximum`, `unknown_field`;
    - from business rules: `taken`, `wrong_password`, `stale`, `throttled`, `image_too_small`, and the others listed in `common.yaml`.
  - **`issues[].message`:** English only, for logs, CLI output and chatbot-facing package reports.
  - **UI wording:** the frontend shows its own en/vi text for the code, and falls back to `message` when it does not know the code.
- **Why:** one wording system (the frontend's), as notifications already work (D34). The server holds no UI language except emails. Package reports still read well, because `message` is plain English.
- **429:** `Retry-After` header plus `issues[0].params.seconds` for the login lockout.

### D.5 Queue, worker and scheduler

- **Table (D.7):** `jobs(id, kind, payload JSON, attempts, max_attempts, run_at, locked_until, locked_by, last_error, created_at)`; `failed_jobs(id, kind, payload, error, failed_at)`.
- **Enqueue:** `queue.Enqueue(tx, kind, payload)` inside the causing transaction. A notification exists if and only if the lesson completion that caused it committed.
- **Worker:** `cybercompass worker --concurrency=4`. Claiming uses `SELECT … WHERE run_at <= NOW() AND (locked_until IS NULL OR locked_until < NOW()) ORDER BY id LIMIT n FOR UPDATE SKIP LOCKED`, then sets `locked_until` (now plus the job type's timeout plus margin).
  - Each job runs in a goroutine with `context.WithTimeout` (transfer jobs 15 minutes, mail 60 s).
  - On error: exponential backoff, up to `max_attempts` (3), then `failed_jobs`.
  - Polling backs off from 200 ms to 3 s when idle.
- **Graceful shutdown:** on SIGTERM the worker stops claiming and waits for running jobs until `SHUTDOWN_GRACE` (default 110 s, under ECS's `stopTimeout` of 120 s). Then it cancels their contexts; the lease expires and another worker retries. Transfer jobs stay idempotent, as today.
- **Handlers** register by kind in `internal/app/jobs.go`; modules expose them through interfaces. Kinds:
  - `mail.send`;
  - `notifications.deliver`;
  - `notifications.recommend_lesson`;
  - `transfers.validate`, `transfers.apply`, `transfers.export`.
  - The password reset email is now queued too, so the request no longer waits on SMTP.
- **Scheduler:** `cybercompass scheduler` runs three tickers:
  - reminders, hourly;
  - queue metrics, every minute: the same JSON line on stderr for the CloudWatch alarms, D48;
  - prune transfers, hourly.

  Each run takes `GET_LOCK('cc:schedule:<name>', 0)`, so a second scheduler container skips it ("on one server, without overlapping"), and shuts down on SIGTERM.
- **Health:** `worker` and `scheduler` serve `GET /healthz` on `127.0.0.1:9090` (last loop tick younger than 30 s); `cybercompass healthcheck --url=…` is the container health command.
- **Development:** `air` restarts the worker on rebuild after a graceful stop, so code changes reach it without the `--max-jobs=1` workaround.
- **Alternatives considered:**
  - Redis-based queues (`asynq`): would need ElastiCache, against D6 and the AWS cost decisions.
  - `river`: PostgreSQL only.
  - SQS: more AWS setup and no transactional enqueue.

### D.6 Rate limiting

| Limiter | Store | Why |
|---|---|---|
| `api` 120/min, `search` 60, `lab-actions` 60, `exercise-attempts` 20, `admin` 120, `uploads` 10 | In memory per process: one token bucket per key (`golang.org/x/time/rate`), entries swept after idle | Throughput protection. No database write per request; with N api tasks a client gets N times the limit at worst, acceptable at this scale (1 to 2 tasks) |
| `login` 20/min per IP, login lockout 5 per email+IP, `register` 10/hour per IP, `password` 5/min (change and forgot/reset) | MySQL `rate_limits(key, hits, resets_at)` (a fixed window per key, reset when `resets_at` has passed) with one `INSERT … ON DUPLICATE KEY UPDATE` | Security limits must hold across tasks and restarts |

In-memory limits are **per instance** (J4): with N api tasks a client can make N times the limit. Only throughput limits are kept in memory; every security-relevant limit is in MySQL.

The internal-token exemption, the keys and the limits stay the same. Responses carry `Retry-After` on 429 only; the `X-RateLimit-*` headers on every response go away, because the frontend never reads them.

### D.7 Schema: what changes and why

The goose baseline `00001_schema.sql` is the current schema with these changes. Every app table and column not listed keeps its name and type.

| Table | Change | Reason |
|---|---|---|
| `sessions` | `id` CHAR(64) (SHA-256 of the token), `user_id`, `remember` bool, `ip_address`, `user_agent`, `created_at`, `last_seen_at`, `expires_at`; no `payload`, no `last_activity` | Opaque server-side sessions (D.1) |
| `users` | drop `remember_token` | Remember-me is a long session |
| `password_reset_tokens` | `token` holds a SHA-256; add `expires_at` | D.1 |
| `cache`, `cache_locks` | dropped | Limits in `rate_limits` or in memory; locks through `GET_LOCK`; the incident graph table in an in-process cache keyed by scenario fingerprint (deterministic, at most 500 states, built once per process; the "never per request, never across a changed scenario" rule holds) |
| `rate_limits` | new | D.6 |
| `jobs`, `failed_jobs` | reshaped; `job_batches` dropped | D.5 |
| `notifications` | `user_id`, `type` (`recommendation`, …), `params` JSON, `url`, `read_at`, `created_at`, `id` CHAR(36); no `notifiable_type`, `notifiable_id` or PHP class name in `type`, no `data` wrapper | No PHP morph or class names in data |
| `migrations` | replaced by `goose_db_version` | goose |
| everything else | unchanged | Keeps DATABASE_SCHEMA.md and the SQL straightforward; morph names in `learning_activities` are already short (`lesson`, `lab`, …) |

Development data: Phase 0 drops and recreates the development database, then seeds it with `content:import` and `db:seed`. Content edited in the admin is first exported from the reference with `content:export`; HANDOFF says the Docker post file is already equivalent. Owner confirmation is question J.1.

### D.8 Configuration

Read once at start into a typed struct, validated, and a bad value stops the process. Variable names stay where the meaning stays:

| Kept | `APP_ENV APP_DEBUG APP_URL APP_VERSION FRONTEND_URL CORS_ALLOWED_ORIGINS DB_HOST DB_PORT DB_DATABASE DB_USERNAME DB_PASSWORD SESSION_LIFETIME SESSION_DOMAIN SESSION_SECURE_COOKIE BCRYPT_ROUNDS LOG_LEVEL MAIL_MAILER (smtp, ses, log) MAIL_HOST MAIL_PORT MAIL_USERNAME MAIL_PASSWORD MAIL_FROM_ADDRESS MAIL_FROM_NAME UPLOADS_DISK TRANSFERS_DISK AWS_DEFAULT_REGION AWS_BUCKET AWS_TRANSFERS_BUCKET AWS_URL AWS_ENDPOINT AWS_USE_PATH_STYLE_ENDPOINT AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY INTERNAL_API_TOKEN CONTENT_SCRIPTED_3D DEMO_USER_PASSWORD DEMO_ADMIN_PASSWORD` |
|---|---|
| New | `HTTP_ADDR` (default `:8080`), `SESSION_COOKIE` (`cc_session`), `SESSION_REMEMBER_DAYS` (30), `WORKER_CONCURRENCY` (4), `SHUTDOWN_GRACE` (110s), `LOG_FORMAT` (`json` or `text`) |
| Removed | `APP_KEY` (nothing is encrypted with it any more), `APP_NAME`, `APP_LOCALE`, `APP_FALLBACK_LOCALE`, `APP_FAKER_LOCALE`, `APP_MAINTENANCE_DRIVER`, `LOG_CHANNEL`, `LOG_STACK`, `LOG_DEPRECATIONS_CHANNEL`, `DB_CONNECTION`, `SESSION_DRIVER`, `SESSION_ENCRYPT`, `SESSION_PATH`, `SESSION_SAME_SITE`, `SANCTUM_STATEFUL_DOMAINS`, `BROADCAST_CONNECTION`, `FILESYSTEM_DISK`, `QUEUE_CONNECTION`, `DB_QUEUE_RETRY_AFTER`, `CACHE_STORE`, `MAIL_SCHEME` |

`cybercompass:preflight` checks the production rules: secure cookie, HTTPS URLs, CORS origins, mail `ses`, uploads `s3`, demo passwords empty, debug off.

### D.9 Content files: YAML plus a JSON Schema per file type

- **Conversion:** a one-off tool runs in the reference container. PHP evaluates each content file and emits JSON; then `tools/content2yaml` (Go) writes YAML with literal block scalars (`|`) for multi-line text, so Markdown and shell samples stay readable. The result is checked by the import comparison in G.2.
- **Layout:** `backend/content/` holds `domains.yaml`, `careers.yaml`, `topics.yaml`, `assessment.yaml`, `labs/<slug>.yaml` (one file per lab, smaller files for chatbots), `courses/<slug>.yaml`, `exercises/<course>.yaml`, `posts/<slug>.yaml`, `posts/media/…`.
- **Schemas:** `backend/contracts/content/{domains,careers,topics,assessment,lab,course,exercises,post}.schema.json` (draft 2020-12).
  - Each YAML file starts with `# yaml-language-server: $schema=…`, so editors validate as people type.
  - Blocks inside lessons and posts are checked by the block schemas.
  - Lab scenarios are checked by the lab engine schemas, through `$ref` to the existing files.
- **Import:** `content:import` decodes YAML strictly (`goccy/go-yaml`, unknown keys rejected), validates against the file's schema, then applies the unchanged rules:
  - upsert by slug, UUID or key;
  - archive instead of delete;
  - skip admin-owned items unless `--force`;
  - assessment questions by `key`;
  - exercises validated against their section references.

  Errors name the file, line and column, and the schema path. This matters when a chatbot writes the file.
- **Embedded:** the content directory is embedded in the binary (`//go:embed`), so `cybercompass:release` imports what was built and the production image needs no content files. `--dir` imports from disk instead (development, `content:export` round trips).
- **Export:** `content:export` writes canonical YAML in the same style. The hand-curated-file convention (CONTENT_AUTHORING_GUIDE §4c) stays: edit by hand, export only on purpose.
- **Packages:** `.ccpkg.json` and `.ccpkg.zip` keep their JSON format (D67); only the content files change.

### D.10 Risks

| Risk | Handling |
|---|---|
| Scope: about 23,500 lines of PHP, 1,159 tests | 16 small phases (F); every phase ends green on its own E2E specs |
| `main` partly broken between phases (features not yet ported answer 404) | Accepted (owner constraint); `main-php` is the fallback; each phase lists which E2E specs must pass |
| A business rule implemented from memory of the PHP code instead of a written rule | Each rule area is written in `docs/` first (J.6); tests are derived from the document; a rule that looks wrong or needlessly complex is proposed to the owner |
| Lab engines behaving wrongly | Every lab's solutions must pass and its decoys must fail (`content:check-labs`, replayed in CI), plus engine unit tests (J.6) |
| RE2 versus PCRE in `grep -E` | `content:check-labs` replays all solutions; the unsupported-pattern message has its own test; ARCHITECTURE §7.1 updated |
| WebP output differs from GD | Only format, dimensions and size limits are contract; bytes are not |
| Timezones (legacy aliases such as `Asia/Saigon`) | `time/tzdata` embedded; a test over every alias the PHP code accepts |
| Frontend type churn | Types are switched to generated ones module by module, in the phase that ports the module; `tsc` and Vitest in each phase's gate |
| Generated code going stale | CI regenerates and diffs |
| Graceful shutdown versus long transfer jobs | Lease expiry and idempotent jobs; `SHUTDOWN_GRACE` documented in DEPLOYMENT_AWS |
| In-memory limits per process | Security limits are in MySQL (D.6) |

---

## E. API changes and the matching frontend changes

Each change lands in the phase named, together with its frontend change, so the affected features work at the end of that phase.

### E.1 Cross-cutting

| # | API change | Frontend change | Phase |
|---|---|---|---|
| E1 | `GET /sanctum/csrf-cookie` removed; no `XSRF-TOKEN` cookie; `X-XSRF-TOKEN` ignored; cross-origin writes refused with 403 `cross_origin`; 419 never sent | `lib/api/client.ts`: remove `readCookie`, the XSRF header and `api.csrf`; `features/auth/api.ts`: remove the four `api.csrf()` calls; `client.test.ts` updated; `e2e/support/blog.ts`: drop the XSRF header | 2a |
| E2 | Session cookie `cc_session` (opaque) replaces `cybercompass-session` and `remember_web_*` | None (HttpOnly; the client never reads it). Saved Playwright sessions in `e2e/.auth` are invalid once and get re-created by `signIn()` | 2a |
| E3 | Errors are `application/problem+json`: `{type, status, code, title, issues?: [{path, code, params, message}]}` instead of `{message, code, errors: {field: [text]}}` | `ApiError` parses the new body, keeps `code` and `status`, exposes `issues` and a derived `fieldErrors` (path → English messages) for unchanged callers; new `useIssueText()` hook and `errors.issues.<code>` messages in `en.json` and `vi.json`; the 12 files using `fieldErrors` switch to `useIssueText` as their module is ported; the editors' error mapping by path is unchanged | 0 (client + hook), 2 to 11 (callers) |
| E4 | Pagination `meta` is `{page, per_page, total, last_page}`; no `links`, `from`, `to`, `path`; query stays `?page=&per_page=` | `catalog-view.tsx`, `users-view.tsx`, `audit-view.tsx`, `lessons-view.tsx`, `posts-view.tsx`, `notifications-view.tsx`: read `meta.page` instead of `meta.current_page`; a shared `PageMeta` type from the generated schema | 3, 6, 9, 10 |
| E5 | Timestamps are RFC 3339 in UTC with `Z` (`2026-11-29T10:00:00Z`) instead of `+00:00`; dates stay `YYYY-MM-DD` | None at runtime (parsed with `Date`); 17 test fixtures with `+00:00` strings updated where they compare text | per module |
| E6 | Validation messages come from the frontend (E3); `Accept-Language` no longer changes API responses (emails still use the learner's saved locale) | The client keeps sending `Accept-Language` (harmless) or drops it in Phase 12 | 0 |
| E7 | `X-RateLimit-Limit`, `X-RateLimit-Remaining` headers removed; `Retry-After` stays on 429 | None (never read) | 0 |
| E8 | Every response type is generated from OpenAPI | `src/lib/api/schema.d.ts` generated; each feature's `types.ts` becomes aliases of it in the module's phase; `npm run api:types` script and CI check | 0 (pipeline), per module |
| E9 | `/docs/api` serves the bundled OpenAPI document (non-production); `/api/v1/health` and `/up` kept | None | 0 |
| E10 | Empty `PUT`/`POST` bodies for actions with no input (`enroll`, `favorite`, `submit`, `generate`, `read-all`) are optional instead of ignored-if-present; unknown body fields are refused (422 `unknown_field`) where the spec says `additionalProperties: false` | Remove stray fields the client sends, if Vitest or E2E show any | per module |

### E.2 Per module

| # | Module | API change | Frontend change | Phase |
|---|---|---|---|---|
| E11 | Auth | `POST /auth/login`, `/auth/register` return `{data: user}` as before. The login lockout is 429 with an issue `{path: "email", code: "throttled", params: {seconds}}`; a suspended account is 422 `{path: "email", code: "suspended"}`; wrong credentials 422 `{path: "email", code: "invalid_credentials"}` | Login and register forms show `useIssueText` text for these codes | 2a |
| E12 | Auth | `POST /auth/logout` stays 204 | None | 2a |
| E13 | Profile | `POST /me/avatar` keeps multipart `avatar`; the 2 MB and 64 to 6000 px checks are issue codes `max_size`, `image_dimensions` | Avatar form wording via codes | 2b |
| E14 | Profile | `PATCH /me/preferences` `shortcuts`: same shape, validated by the schema instead of hand-written checks | None | 2a |
| E15 | Catalog | `GET /courses` sort and filter values become enums in the spec; an unknown value is 422 instead of silently ignored | None if the UI sends only valid values (checked by E2E) | 3 |
| E16 | Notifications | Rows come from the reshaped table; response shape `{id, type, params, url, read_at, created_at}` unchanged | None | 6 |
| E17 | Labs | `POST /lab-attempts/{id}/notice-seen`, missing from the old spec, is documented | None | 8 |
| E18 | Content | Block, map and lab validation issues use the same issue format with `path` as before (`sections.3.payload.items.0`) and English `message` | Editors show `message` or the code's text; the path mapping is unchanged | 10, 11 |
| E19 | Content packages | Report `errors` becomes `issues` `[{path, code, message}]` (at most 100) with `more_issues`; `warnings` unchanged | `ImportDialog` and `features/content-packages` read `issues` | 11 |
| E20 | Admin | `PATCH /admin/users/{id}/role` and suspension rules: same codes as issues (`self_change`, `last_admin`, `already_suspended`) | Users view wording via codes | 9 |
| E21 | Profile | `PUT /me/password` ends **every** session of the user, the current one included (J5), and answers 204 with the session cookie cleared | The password form signs the learner out and sends them to `/login` with a notice | 2a |
| E22 | Learning | `POST /lessons/{slug}/complete` returns `{status, completed_at}` only; the course progress is no longer embedded (learning would need the catalog's progress builder through an interface for one field). The 422 for a lesson whose exercise is not passed is the issue `exercise_required` on `exercise` | `useCompleteLesson` invalidates the catalog progress query instead of writing `result.course` into it; `errors.issues.exercise_required` in en and vi (J.6 rule 6: a frontend change that makes the Go code simpler) | 4 |
| E24 | Labs | `GET /labs` is paginated (`?page=&per_page=`, 12 a page, `meta` as E4); the response is `{data, meta}` | `features/labs` (`fetchLabs(page)`, `useLabs(page)`, `LabsList` with `Pagination`) | 10 |
| E23 | Progress | `GET /progress/skills` and `GET /progress/assessments` are removed: the dashboard reads the `domains` of `GET /knowledge-map` and `GET /assessment-attempts?per_page=20` (reversed, oldest first). `ActivitySubject` is one object with optional parts in the contract (the frontend keeps its union as a refinement) | `features/progress/api.ts` (`fetchSkills`, `fetchAssessments`); the progress, notification, assessment and roadmap types are aliases of the generated ones; `meta.page` in the notification list (E4) | 6 |

Every other path, method, status code and field name stays as it is today unless the generated contract reveals an inconsistency worth fixing. Each such change is then added to this table before it is made.

---

## F. Phased migration plan

**Every phase is accepted when:**

- the Go tests for the phase are green (`go test ./...`);
- the architecture test is green;
- each business rule area the phase implements is written in `docs/` (written or clarified first, J.6) and its Go tests are derived from that text;
- the frontend's `tsc`, ESLint and Vitest are green;
- the phase's Playwright specs are green;
- docs, the CLAUDE.md §3 rows for the module, HANDOFF and the roadmap's F8 report are updated;
- the phase is committed as one commit.

Then the phase stops for the owner.

Specs not yet listed may fail until their phase.

| Phase | Deliverables | Playwright specs that must pass |
|---|---|---|
| **0. Foundation** | <ul><li>PHP removed from `backend/`</li><li>Go module, `cmd/cybercompass` (`serve`, `migrate`, `healthcheck`, `openapi:bundle`, `version`)</li><li>`platform/{config,db,httpx,auth (middleware only),ratelimit,jsonschema,events,clock,logging,storage,imaging}`</li><li>goose baseline schema (D.7)</li><li>sqlc config</li><li>OpenAPI pipeline: `common.yaml`, oapi-codegen, kin-openapi validator, bundle, `openapi-typescript`, CI freshness check</li><li>`system` module</li><li>architecture test and depguard</li><li>`testkit` (database per package)</li><li>Dockerfile (development with `air`, distroless production), compose, CI, MySQL init grant</li><li>frontend `ApiError` for problem details, `useIssueText`, the error code messages</li></ul> | none (only `/up` and health); Vitest for the client |
| **1. Content data and import** | <ul><li>YAML conversion and content file schemas</li><li>`content/blocks` (registry, block schemas, serializer)</li><li>`content/coursemap` validation and read model</li><li>`content/importer` for domains, skills, careers, topics, courses, chapters, lessons, sections, posts and media</li><li>loaders for the assessment bank and exercises (in `assessment` and `learning`, called through interfaces)</li><li>`content:import`, `content:export`, `content:check-graphs`, `db:seed` (content only)</li><li>contracts moved to `backend/contracts/` and the frontend import paths updated</li></ul> | none (no learner endpoints yet); Vitest contract tests read the moved fixtures |
| **2a. Auth, sessions, rate limits** | <ul><li>`platform/auth` (opaque sessions, `RequireUser`, `RequireAdmin`), `platform/ratelimit` (in memory per instance for throughput, MySQL `rate_limits` for login, lockout, register, password change and reset)</li><li>register, login, lockout, logout, `/me`, suspended users refused</li><li>profile, preferences, password change (revokes every session, J5), learning goal (stored; the roadmap reads it later)</li><li>`cybercompass:make-admin`, `cybercompass:e2e-users`, demo users in `db:seed`</li><li>frontend E1, E2, E11, E12, E14, E21; `artisan.ts`, `e2e/support/blog.ts`</li></ul> | `auth.spec` tests that stay on auth pages (listed by `file:line`; the one that lands on the dashboard joins in Phase 6), the registration step of the journey, settings parts of `sweep` |
| **2b. Queue, mail, storage, images** | <ul><li>`platform/queue` (the `jobs` table, transactional enqueue, a minimal worker; the full pool and leases in Phase 6), `cybercompass worker` and the compose `worker` service</li><li>`platform/mail` (SMTP for Mailpit, SES v2), `platform/i18n` with embedded en/vi email text</li><li>forgot and reset password (queued mail, revokes every session, J5)</li><li>`platform/storage` (local and S3 disks), `platform/imaging` (decode, resize, WebP), avatar upload and delete, `/storage/*` in development</li><li>frontend E13</li></ul> | the password-reset path of `auth.spec` if present, `uploads.spec` (avatar part), Mailpit check of the reset email |
| **3. Public reading** | <ul><li>Catalog (domains, courses list and detail with map, favorites, enrol, course progress)</li><li>careers, blog reader, search</li><li>frontend types for these modules, E4 for the catalog, E15</li></ul> | `search.spec`, `blog.spec` (reader), public routes in `sweep` and `performance` |
| **4. Learning and exercises** | <ul><li>Lessons (show, start, complete, D31)</li><li>exercises (7 question types, reveal)</li><li>events bus wiring</li><li>`progress` activity recorder and `Clock`</li></ul> | exercise parts of the learner journey |
| **5. Assessment and Roadmap** | Assessment (attempts, autosave, submit, scoring, result), roadmap (generator, status, progress, versions), knowledge map, goal effects | `journey.spec` (whole), roadmap and map routes in `sweep` |
| **6. Progress and Notifications** | <ul><li>remove the notification-bell 404 allowance from `lesson-exercise.spec.ts` once `/notifications/unread-count` exists (owner, Phase 4 review)</li><li>`/progress/*`, streaks, milestones</li><li>notifications API, preferences, `SendOnce`</li><li>notification jobs and mail</li><li>full worker (pool, leases, shutdown) and `scheduler` (reminders, metrics, prune)</li><li>`progress:backfill`, `notifications:send-reminders`</li><li>E4 for notifications, E16</li></ul> | dashboard and bell parts of the journey, `notifications` checks in `sweep` |
| **7. Lab engines** | <ul><li>`labs/engines` (shell, firewall, HTTP inspector, evidence review, incident response with its graph), `saferegex`</li><li>`labs/definition` validator and solution replay, without HTTP</li></ul> | none (pure logic; every lab's solutions pass and its decoys fail, plus engine unit tests, J.6) |
| **8. Labs for learners** | <ul><li>`labs.Runner`, sessions (lock, version, caps, completion, debrief), presenter, learner routes</li><li>`content:import-labs`, `content:check-labs`, labs in `content:import`</li><li>E17</li><li>import tests for the lab tables (idempotent, an edited lab is archived not deleted; no comparison with the PHP import, J.6)</li></ul> | `labs.spec` |
| **9. Admin users and audit** | Overview, users (role, suspend, reactivate, reset), audit log, `AuditWriter` interface for other modules, E4 for users and audit, E20 | admin user parts of `admin.spec` |
| **10. Content authoring** | <ul><li>`content/documents` (working copy, drafts, lock version, publish, revisions)</li><li>lesson admin, course structure, media upload, course graph admin and suggestions, posts admin</li><li>E4 for lessons and posts, E18</li><li>acceptance: audit entries name their subject for posts (a post's title in the audit log, as lessons already have)</li></ul> | the rest of `admin.spec`, `blog.spec` (editor), `course-map` specs |
| **11. Packages, transfers, lab management** | <ul><li>`content/packages` (reader, planner, import to drafts, exporter, fingerprint, zip limits)</li><li>`content/transfers` (S3 multipart presign, local chunked mode, transfer jobs)</li><li>`content/guides` (`content:format-guide`)</li><li>`content:package`, `content:prune-transfers`</li><li>lab admin (working copy, publish with replay, preview, revisions, packages, overview, order)</li><li>E19</li><li>acceptance: audit entries name their subject for labs (a lab's title in the audit log)</li></ul> | `content-packages.spec`, `lab-packages.spec`, lab admin specs |
| **12. Release and cutover** | <ul><li>`cybercompass:preflight`, `cybercompass:release`</li><li>production compose, ECS templates and scripts</li><li>`.env.production.example`</li><li>remaining docs and the full CLAUDE.md §3 rewrite</li><li>E6 clean-up</li><li>`QueryBudgetTest` and route inventory complete</li><li>the deploy-ready gate (D54, D72)</li></ul> | **the whole Playwright suite**, also against `docker-compose.prod.yml` |

Order rationale: content data first, because every later phase needs seeded data for tests and E2E. Auth before anything signed in. Pure lab engines before their HTTP layer, because they are the riskiest logic and need no other module. Admin and authoring last, because they depend on everything else.

---

## G. Verification strategy

### G.1 Go tests

- **Per module:** `*_test.go` beside the code. `testkit.NewDB(t)` gives each package its own database (`cybercompass_test_<pkg>`), migrated once; each test runs in a transaction rolled back at the end. Tests that need committed data (after-commit events, the queue) use `testkit.Committed(t)`, which truncates the touched tables afterwards. Packages run in parallel; tests inside a package run in sequence unless marked.
- **Feature tests:** HTTP through the real router (`httptest`), signed in with `testkit.Client.As(user)`. The Pest suite is the floor: `backend/test/PEST_PORT.md` maps every Pest file and case to its Go test or says why it no longer applies (for example XSRF tests). The intent of each Pest test is ported, not its Laravel-specific assertions.
- **Unit tests:** table-driven for pure logic, `go-cmp` for diffs. Fuzz tests (`testing.F`) for the shell parser, the YAML and package readers, and `saferegex`.
- **Guards kept:**
  - route inventory: every route is in the spec, public routes are listed, expensive routes have a limiter;
  - security headers;
  - engine safety: an import scan of `labs/engines` allowing no `os`, `os/exec`, `syscall`, `net`, `time` clock reads or `math/rand`;
  - query budgets: a counting driver wrapper;
  - client address and internal token tests.
- **Shared JSON fixtures** in `backend/contracts/` stay the single source for both Go and Vitest.

### G.2 Business rules: from the docs, not from PHP (revision 3, J.6)

- **No differential tests.** Nothing new is recorded from the PHP reference and nothing is fuzzed against it. `main-php` is read only when a document is unclear.
- **Rules first in `docs/`.** Before a phase implements a rule area (exercise grading, assessment scoring and bands, roadmap generation, topic status, knowledge map, streaks, progress, notification triggers, lab engines), the rule is checked in ARCHITECTURE (and its D-decisions), API_SPECIFICATION or the content and lab guides. If it is missing or ambiguous, it is written there first, in the same phase, and the Go tests are derived from that text (table tests citing the section). A rule that looks wrong or needlessly complex is proposed to the owner as a simpler one before it is built.
- **Phase 1 fixtures stay as regression tests.** `test/oracle/content` keeps the content import from regressing; where Go intentionally differs, the fixture is updated and the reason documented next to it.
- **Labs:** each lab's own solutions must pass and its decoys must fail (`content:check-labs`, run in CI), plus engine unit tests. No comparison with the PHP engines.

### G.3 Frontend and end to end

- `tsc`, ESLint, Vitest after every phase. The generated `schema.d.ts` makes a contract change a compile error in the frontend.
- **Playwright:** the phase's specs (F) against the Go stack.
  - Global setup and teardown call `cybercompass cybercompass:e2e-users` and `cybercompass:e2e-course-map`; the course-map command is ported in Phase 3, the users command in Phase 2.
  - Phase 12 runs the whole suite on the development stack and against `docker-compose.prod.yml`.

### G.4 CI

| Job | Steps |
|---|---|
| backend (compose stack) | `go vet ./...`, `golangci-lint run`, `go generate ./... && git diff --exit-code`, `go test ./...` (includes architecture, the content import regression fixture, lab solution replays, route inventory, query budgets) |
| frontend | `npm run api:types && git diff --exit-code`, `tsc`, ESLint, Vitest |
| e2e | unchanged runner; during the migration, a list in `frontend/e2e/phase-specs.txt` names the specs expected to pass, and Phase 12 deletes the list |
| nightly (manual) | Go fuzz tests for 10 minutes each |

---

## H. Go directory structure and libraries

```text
backend/
├── cmd/cybercompass/            main.go: serve, worker, scheduler, migrate, db:seed, healthcheck,
│                                openapi:bundle, content:*, cybercompass:*, progress:backfill,
│                                notifications:send-reminders, version
├── api/
│   ├── common.yaml              shared OpenAPI components (problem, issue, page meta)
│   └── openapi.json             bundled contract (generated, committed; the frontend's input)
├── internal/
│   ├── app/                     composition root
│   │   ├── wire.go              builds platform services, modules and adapters
│   │   ├── routes.go            chi router: middleware, module routers under /api/v1, /docs/api
│   │   ├── adapters.go          consumer interfaces implemented over provider services
│   │   ├── listeners.go         event → listener registrations
│   │   ├── jobs.go              job kind → handler registrations
│   │   ├── schedule.go          reminders, queue metrics, prune transfers
│   │   ├── seed/                demo users
│   │   └── archtest/            import rules, joins.yaml, SQL write scan
│   ├── platform/                infrastructure; never imports a module or shared domain code
│   │   ├── config/  db/  httpx/ (problem, page, middleware/)  auth/  ratelimit/
│   │   ├── jsonschema/  events/  queue/  schedule/  mail/ (templates/)  storage/
│   │   └── imaging/  i18n/ (emails)  clock/  logging/
│   ├── shared/
│   │   └── events/              event payload structs only (standard library imports only)
│   ├── system/
│   ├── auth/
│   │   ├── openapi.yaml         the module's contract
│   │   ├── apigen/              generated strict server and models (do not edit)
│   │   ├── http.go              Handler implementing apigen.StrictServerInterface
│   │   ├── service.go           use cases
│   │   ├── policy.go
│   │   ├── deps.go              interfaces this module needs from others
│   │   ├── view.go              domain → apigen response types
│   │   ├── queries/*.sql  store/ (sqlc output)
│   │   └── *_test.go
│   ├── profile/  catalog/  careers/  search/  admin/  blog/  notifications/  progress/
│   ├── learning/      questiontypes/
│   ├── assessment/    scoring/
│   ├── roadmap/
│   ├── content/       blocks/  documents/  lessons/  coursemap/  media/  importer/  packages/  transfers/  guides/
│   └── labs/          engines/{shell,firewall,httpinspector,evidence,incident}/  definition/
├── contracts/                   shared JSON read by Go (embedded) and Vitest
│   ├── blocks/  coursemap/  documents/  labs/
│   └── content/                 one schema per content file type
├── content/                     YAML content files and media (embedded)
├── lang/                        email strings en.json, vi.json (embedded)
├── migrations/                  goose SQL (embedded)
├── resources/content-format/    guides and examples (unchanged place)
├── test/
│   ├── oracle/                  php/ scripts, fixtures/, replay helpers
│   └── PEST_PORT.md
├── testkit/
├── tools/content2yaml/          one-off converter
├── sqlc.yaml  .golangci.yml  .air.toml  Dockerfile  Makefile  go.mod
└── CLAUDE.md  AGENTS.md  README.md
```

Layer rules inside a module:

| File | Does | Does not |
|---|---|---|
| `http.go` | Implements the generated interface: maps request objects to service calls, results to `view.go` responses, domain errors to problem responses | SQL, business rules |
| `service.go` | One method per use case; transactions; enqueues jobs; publishes events | HTTP types |
| `store/` (`queries/*.sql`) | Reads and writes the module's tables; allow-listed read joins | Business rules |
| `deps.go` | Declares what the module needs from other modules | |
| `policy.go` | Ownership and visibility (404 for another user's record) | |
| `view.go` | Builds the generated response types | |

### Libraries

| Need | Choice | Why | Alternative |
|---|---|---|---|
| Go version | Go 1.27 (the current `golang` image) | `http.CrossOriginProtection` (1.25+), range-over-func, `testing/synctest` for the worker and scheduler | none |
| HTTP | `net/http` + `github.com/go-chi/chi/v5` | oapi-codegen's chi output, route groups and middleware, standard handlers | `net/http.ServeMux` patterns alone (oapi-codegen supports `std-http`; fewer features for grouping) |
| API codegen | `github.com/oapi-codegen/oapi-codegen/v2` (strict server, chi) | Generated, typed, no runtime framework | `ogen` (faster, own runtime, own router); `huma` (code-first) |
| Request validation | `github.com/getkin/kin-openapi` (`openapi3filter`) | Validates requests against the same document; also loads and bundles it | oapi-codegen's `nethttp-middleware` (wraps the same library) |
| Frontend types | `openapi-typescript` | Types only, no runtime cost, fits the existing client | `openapi-fetch` on top for path-checked calls (question J.3) |
| SQL | `database/sql` + `github.com/go-sql-driver/mysql` + `sqlc` | Plain SQL, generated typed code checked against the schema | `sqlx` (no generation); `bob` or `jet` (query builders, more API) |
| Migrations | `github.com/pressly/goose/v3` | SQL files, embeddable, Go-code steps when data needs code | `golang-migrate` |
| JSON Schema | `github.com/santhosh-tekuri/jsonschema/v6` | Draft 2020-12, structured errors with keyword and instance path | `kaptinlin/jsonschema` |
| YAML | `github.com/goccy/go-yaml` | Maintained, strict mode, errors with line and column (needed for chatbot-written files) | `go.yaml.in/yaml/v3` (the maintained fork of `gopkg.in/yaml.v3`) |
| Logging | `log/slog` | Standard library, JSON for CloudWatch | `zerolog` |
| Config | standard library | About 40 variables; a typed struct and a validation function | `caarlos0/env` |
| Rate limits | `golang.org/x/time/rate` + a MySQL table | D.6 | `ulule/limiter` |
| Passwords | `golang.org/x/crypto/bcrypt` | Standard | `argon2id` (`x/crypto/argon2`); bcrypt keeps the seeded hashes valid and needs no tuning |
| UUID | `github.com/google/uuid` | v4 for section ids and notifications | `gofrs/uuid` |
| AWS | `github.com/aws/aws-sdk-go-v2` (`s3`, `s3/manager`, presign, `sesv2`) | Task-role credentials, presigned multipart | `minio-go` (S3 only) |
| SMTP | `net/smtp` | Enough for Mailpit | `wneessen/go-mail` |
| Images | `image/*`, `golang.org/x/image/{webp,draw}`, `github.com/gen2brain/webp` | Pure Go, no cgo | `chai2010/webp` (cgo) |
| Tests | `testing`, `github.com/google/go-cmp` | Readable diffs, no assertion DSL | `testify` |
| Lint and boundaries | `golangci-lint` with `depguard`, plus the architecture test | One tool; the test also checks SQL | `go-arch-lint` |
| Dev reload | `air` | Rebuild and restart on change in the container | `docker compose restart` by hand |
| Image | `gcr.io/distroless/static-debian12:nonroot` | About 2 MB base, no shell, non-root; the binary is about 30 MB with embedded content | `scratch` (no CA certificates or time zones without extra steps); Alpine (a shell, larger attack surface) |

---

## I. Effort per phase

S is roughly a day of focused work, M two to three days, L a week. The previous L phases are split (labs into 7 and 8; admin and content into 9, 10 and 11).

| Phase | Scope | Size |
|---|---|---|
| 0 | Foundation, OpenAPI pipeline, platform, Docker, CI, frontend error client | M |
| 1 | Content conversion, schemas, blocks, course map, importer and loaders | M |
| 2a | Auth, sessions, rate limits, Profile without avatar, E2E commands | M |
| 2b | Queue and minimal worker, mail and email i18n, password reset, storage, images, avatar | M |
| 3 | Catalog, Careers, Blog reader, Search | M |
| 4 | Learning, exercises, events, activity recording | S (was M) |
| 5 | Assessment, Roadmap, knowledge map (rules written first where missing) | M |
| 6 | Progress, Notifications, full worker and scheduler | M |
| 7 | Lab engines and definition validation (pure); gate: solutions pass, decoys fail | M (smaller: no oracle corpus) |
| 8 | Labs for learners, lab import and checks | S |
| 9 | Admin users and audit | S |
| 10 | Content authoring (documents, lessons, posts, course graph, media) | M |
| 11 | Packages, transfers, guides, lab management | M |
| 12 | Release, cutover, infrastructure, docs, full suite | S |

**Re-estimate after revision 3 (2026-12-01):** the PHP comparison work is gone from every remaining phase (oracle scripts, recordings, replays, the lab import diff, generated action corpora). That was roughly a third of Phases 4, 5, 6 and 7, and the riskiest part of 7. Phase 4 drops to S; 5 and 7 stay M but smaller, and part of 5 is now writing down the rules the docs leave open (bands, roadmap rules, topic status). The frontend may change where it makes the Go code simpler (J.6), which trims Phases 5, 6 and 10. Remaining: five M and four S phases (was six M and three S).

Total: about eleven M and three S phases (Phase 2 split into 2a and 2b after Phase 0, when auth, rate limits, queue, mail, i18n, storage and images all landed in it). No L phase remains. The largest risks are Phases 7 and 11, because of the size of the lab and package logic.

---

## J. Owner decisions (2026-11-29)

The owner accepted all eight defaults of revision 2, with the additions below. These are binding for every phase.

| # | Decision | Addition |
|---|---|---|
| J1 | The development database starts fresh in Phase 0 (D.7 schema, re-seeded content and demo users) | A full dump of the old development database was kept outside the repository before it was dropped (`../cybercompass-backups/cybercompass-dev-2026-11-29.sql.gz`) |
| J2 | API error messages are worded by the frontend from issue codes (D.4, E3) | The **server keeps en/vi i18n for emails and notification content** (`internal/platform/i18n`, embedded `lang/`); only API error messages move to the frontend |
| J3 | Generated types only (`openapi-typescript`); `openapi-fetch` is a later follow-up | |
| J4 | Hybrid rate limits (D.6) | In-memory limits are **per instance**, and this is documented next to the limiter and in SECURITY_REVIEW. **Security-relevant limits stay in MySQL: login (per address and the per-account lockout), register, password change and password reset** |
| J5 | "Remember me" is a 30-day sliding session | **Changing the password, suspension and an admin-triggered reset revoke all of the user's sessions** (also the learner's own reset and a role change, D.1). Each has its own test |
| J6 | Content is embedded in the binary; `--dir` reads from disk | **`content:export` still writes YAML files into the source tree in development** (`backend/content/…`) |
| J7 | One OpenAPI file per module | A **common spec** (`backend/api/common.yaml`: problem details, issues, pagination, ids) shared by every module; a **bundle step** (`cybercompass openapi:bundle`) producing `backend/api/openapi.json`; a **CI check that fails on duplicate schema names and duplicate `operationId`s** across modules (and on duplicate path and method pairs) |
| J8 | One YAML file per lab | |

Additional requirements:

- **`http.CrossOriginProtection`:** the frontend origins from `CORS_ALLOWED_ORIGINS` are registered as trusted origins. Tests cover:
  - a browser request from the frontend origin (allowed);
  - a browser request from an unknown origin (rejected, 403 `cross_origin`);
  - a server-to-server request from Next.js with neither `Origin` nor `Sec-Fetch-Site` (allowed).
- **oapi-codegen fallback:** if the strict server does not fit multipart or raw-body routes (avatar and media uploads, transfer parts, file downloads), those routes use plain `http.Handler`s mounted beside the generated router. They stay fully described in the module's spec, and the request validator and the route inventory still cover them.
- **PHP comparison:** the recorded expected outputs are committed (`backend/test/oracle/fixtures/`), so CI never needs PHP. The recording scripts are run by hand.
- **Commits:** one commit at the end of each phase, then stop for the owner's review.

### J.1 Phase 0 scope notes

Phase 0 follows section F with two adjustments, both found while starting it:

- **Shared JSON contracts move in Phase 0, not Phase 1.** Removing the PHP tree removes `backend/app/Modules/…`, where the block, map, document and lab schemas and fixtures live, and the frontend's Vitest and two source files import them. They move to `backend/contracts/` in Phase 0, with the frontend import paths, so Vitest stays green.
- **Platform packages arrive with their first user.** Phase 0 builds what its own code and tests use:
  - config, db and migrations;
  - `httpx` (problem details, request validation, middleware: client IP, CORS, cross-origin protection, security headers, body limit, recovery, access log);
  - logging and the test kit.

  The other packages arrive with the phase that first needs them, so no package lands untested or unused:
  - `jsonschema`: Phase 1;
  - `auth`, `ratelimit`: Phase 2a; `queue`, `mail`, `i18n`, `storage`, `imaging`: Phase 2b (Phase 2 was split after Phase 0, see section F);
  - `events`: Phase 4;
  - `schedule`: Phase 6;
  - the pagination helper: Phase 3.

  The architecture test's SQL scan arrives with the first sqlc queries, in Phase 1.
- **Also moved to Phase 1** (found in the Phase 0 review): the `sqlc.yaml` configuration, with the first queries it has to generate; `APP_DEBUG` is not read until a phase needs it (the preflight in Phase 12), so it is out of the Phase 0 configuration.
- **Problem `type`** is `about:blank` with a short custom `title` (RFC 9457 allows it; the stable meaning is in `code`). Dedicated problem type URIs can come later without changing clients, which read `code`.
- **Request validation runs before routing** (Phase 0 review): one global middleware finds the operation with chi's `Find` and checks parameters and bodies before generated code binds them, so a bad parameter is a 422 with issues, never a 400 from the binder; a body past 16 MB is a 413 on every path.

### J.2 Phase 1 scope notes (2026-11-29)

- **Pulled forward from Phase 2b:** `platform/storage` (the local disk only) and `platform/imaging`. Content files name images (`{file, alt}`, D56) that the import stores through the upload pipeline (WebP, at most 1600 px wide), so the import needs both. The S3 disk stays in Phase 2b; `UPLOADS_DISK` accepts only `public` until then, and the production compose file uses it.
- **Labs:** converted to `content/labs/<slug>.yaml` and loaded only in Phase 8 with the lab engines and validator; the import oracle leaves the lab tables out until then. `TestLabFilesMatchTheirSchemas` checks every lab file against `lab.schema.json` and its scenario against the engine schema with the core `conclusion` checkpoint added, as Laravel's `LabScenarios` does. That pair cannot be one `$ref`, so `lab.schema.json` leaves the scenario to the validator (the Phase 8 validator owns the rule; the test's copy is marked `shortcut:`).
- **`content:check-graphs`:** errors and warnings now; the admin suggestion lines (`CourseMapSuggestions`) arrive with the admin course graph panel in Phase 10, and `--upgrade` returns with the first map format after version 1.
- **Table ownership** (`internal/app/archtest/tables.yaml`, enforced by `TestSQLOwnership`): the content module owns the curriculum tables and the block-document tables of lessons **and posts** (one writer for sections, drafts and revisions; the blog module reads posts and changes them through the content module's document service); learning owns exercises and lesson progress; assessment owns the bank and attempts. Each read of another module's table is listed with its reason.
- **`content:import --force`** asks for `--yes` instead of an interactive prompt (containers have no terminal).
- **J9 (decided 2026-11-30): packages stay JSON, one source of block rules.** YAML content files and JSON packages validate against the same schemas (`contracts/blocks`, `contracts/content`, the sources schema) through the same `blocks.Registry`; the package code (Phase 11) calls the registry and never copies a rule. `TestYAMLLessonAndItsPackageFormPassTheSameBlockSchemas` (importer package) sends every lesson of the content files through the package JSON form and checks that both forms pass with the same normalized result, and that a broken block fails the same way in both. Phase 11 extends it to posts and labs once those readers exist.
- **Section keys (decided 2026-11-30):** lessons are English only for now, so keys stay Latin only. Guard added: a heading with no usable characters falls back to the positional key `<type>-<n>`, and a key is never empty or repeated within a lesson (`TestSectionKeysAreUsableAndUnique`). The content oracle is unchanged.
- **Follow-up, not part of this migration:** Vietnamese lesson content will come later. Section keys must then handle Vietnamese properly, including đ/Đ and every tone mark (and the section UUIDs derived from them must stay stable for existing English lessons). Port the needed `voku/portable-ascii` tables or choose a new key rule with a migration of stored UUIDs; see the `shortcut:` note in `documents/keys.go`.
- **Same follow-up, labs:** the messages of lab engines inside the `action_rejected` issue (a refused rule, an unknown command, a malformed request) are English-only: the issue carries the text in `params.message` and the frontend shows it as it is. A Vietnamese lab experience needs engine messages as codes with parameters (like the other issue codes) and wording in `errors.issues`, or per-engine message catalogues.

### J.3 Phase 2a scope notes (2026-11-30)

- **Access and limits are read from the contract.** `httpx.ValidateRequests(doc, routes, gates...)` runs gates before validation: `ratelimit.Limiters.Gate` (the `api` limit for every operation, plus the operation's `x-rate-limit` name) and `auth.Gate` (`security: [{sessionCookie: []}]` is 401 without a session, `adminSession` is 403 for a learner). `TestOperationsDeclareAccessOnPurpose` fails for an operation with no `security` that is not on the public list, and for an unknown limit name or security scheme. This replaces the plan's `RequireUser` and `RequireAdmin` middleware with the same effect and one place for the rule.
- **One user view.** `profile.Service.View` builds the user JSON. Auth needs it for register, login and `GET /me`, and declares `Profiles` in its `deps.go`; profile needs the account fields, a rename inside its transaction and the password change, and declares `Accounts` (wired in `internal/app/wire.go`). The `User`, `UserEnvelope` and `Shortcuts` schemas live in `api/common.yaml`, because two modules answer with them.
- **The lockout is 429.** Five failures per email and address lock that pair for 60 seconds in the MySQL `rate_limits` table (so another instance honours it, tested with a second router over the same database); the answer is 429 with `Retry-After` and issue `throttled` (`seconds`) on `email`. Wrong credentials look the same for an unknown email (a dummy bcrypt comparison keeps the timing alike); a suspended account is told so only after the correct password.
- **Sessions.** The cookie `cc_session` holds 32 random bytes; the table holds their SHA-256. The expiry moves forward at most once a minute (120 minutes of inactivity, or 30 days for "remember me", which also sets a persistent cookie). A suspended user's session is deleted when it is seen.
- **J5 tests.** `TestChangingThePasswordEndsEverySession`, `TestSuspendingEndsEverySession` (revokes at once, and refuses and deletes a session that outlived a suspension made another way), `TestPromoteLiftsASuspensionAndEndsSessions` and `TestRevokeSessionsEndsEverySession`. The admin-triggered reset needs the reset link: its test through the link is added in Phase 2b with the reset endpoints; `Suspend`, `Reactivate` and `Promote` exist now because the CLI needs the last and Phase 9 needs the others (their HTTP routes arrive there).
- **Moved to later phases:** the `user.promoted_from_cli` audit entry of `make-admin` (Phase 9, with the audit writer); the demo learner's finished lesson, assessment and roadmap (Phases 5 and 6, with the code that builds them; `db:seed` creates the two accounts and the learner's profile now); the purge of posts, labs, transfers and course maps in `cybercompass:e2e-users --purge` (each arrives with the module that creates them, plus `cybercompass:e2e-course-map`, which `global-setup.ts` stops calling until Phase 3).
- **Language of the server.** `platform/i18n` only picks `en` or `vi` from `Accept-Language` (the profile starts in it). The email strings arrive with the mail package in 2b.
- **Playwright.** `auth.spec.ts:17` (wrong password) and the new `account.spec.ts` (register, taken email, profile and preferences, change password with a second device, lockout countdown) are in `phase-specs.txt`; the other `auth.spec.ts` tests land on the dashboard or the roadmap and join with Phases 5 and 6. `e2e/support/artisan.ts` became `cli.ts` (`E2E_BACKEND_CLI` replaces `E2E_ARTISAN`).
- **Frontend.** The Sanctum calls, the XSRF cookie and header are gone (E1); `User` types come from the generated schema; `useErrorMessage` and the auth and profile forms word issues through `useIssueText` (new codes in `errors.issues.*`, en and vi); changing the password signs the learner out and shows a notice on `/login` (E21).
- **Table ownership.** `rate_limits` is written by `platform/ratelimit` (no module owns it); `password_reset_tokens` is owned by auth and unused until 2b.
- **Review fixes (2026-11-30):** the login attempt is counted before the password is compared (parallel guesses cannot slip under the limit; `TestParallelGuessesCannotSlipUnderTheLockout`) and its key uses the SHA-256 of the email (the key column holds 191 characters; a 200-character email gave a 500); `db:seed` refuses production and, like any password or role reset, ends the sessions of the seeded account and lifts a suspension. Left as noted: pruning of sessions and rate-limit rows waits for the Phase 6 scheduler; trimming happens after the length check (Laravel trims first); the client address is only trustworthy behind the ALB (S9).

### J.4 Phase 2b scope notes (2026-11-30)

- **Owner fix 1, the client address.** `TRUSTED_PROXIES` (CIDRs or addresses, `config.TrustedProxies`) decides whether `X-Forwarded-For` is read at all: only when the direct peer is inside the list, and then the client is the rightmost entry that is not itself trusted (never the leftmost). From any other peer the header is ignored. Tests: the table in `middleware_test.go` (forged left entries, a second trusted proxy, several header lines, IPv6 and IPv4-mapped, garbage, an untrusted peer), and through the router: rotating `X-Forwarded-For` cannot escape a lockout, and behind a trusted proxy the right entry is picked while an untrusted peer is judged by its own address. Documented in `.env.example`, `.env.production.example`, DEPLOYMENT_AWS.md ("Trusted proxies", step 4) and the API task template (`ALB_SUBNET_CIDRS`).
- **Owner fix 2, trim first.** A string property marked `x-trim: true` in the spec is trimmed by `httpx.ValidateRequests` before anything else is checked (register name and email, login and forgot-password email, profile name and phone), so length and format judge the stored text: `TestTextIsTrimmedBeforeLengthAndFormatChecks` sends 120-character names, 32-character phones and 255-character emails padded with whitespace, and one character over still fails. The services still trim for callers that do not come through HTTP. The trim is Unicode whitespace (`strings.TrimSpace`), not PHP's narrower set.
- **Queue.** `platform/queue` is the whole worker the plan described for Phase 6 except the scheduler and the health endpoint: `Enqueue` in the causing transaction, claiming with `FOR UPDATE SKIP LOCKED` and a lease (the kind's timeout plus 30 s), retries with exponential backoff (5 s doubling to 5 min), `failed_jobs` after 3 attempts, panics and unknown kinds failing the job, concurrency, and a shutdown that stops claiming, waits up to `--grace` (110 s) and then cancels (`TestShutdownWaits...`, `TestEveryJobRunsOnceAcrossWorkers`). `cybercompass worker [--concurrency --grace]` and the compose `worker` service (air, `.air.worker.toml`) run it. Left for Phase 6: `cybercompass scheduler`, `GET /healthz` on the worker, the queue metrics line (`queue.Metrics` exists and is tested).
- **Mail.** `platform/mail`: `Mailer` with SMTP (Mailpit), SES v2 and log implementations, a renderer over embedded `html/template` and `text/template` files, and the `mail.send` job. A job carries the template name and data, never rendered text. The en and vi strings are embedded in `platform/i18n/lang/` (not a root `lang/` directory: a platform package may not import data packages), with a test that both languages have the same keys and placeholders. SES is checked only by the request it builds (a fake client); it was not run against AWS.
- **Password reset.** `POST /auth/forgot-password` (always 202; one link a minute per account; the token is 32 random bytes, only its SHA-256 is stored, expiry 60 minutes; the email job is enqueued in the transaction that stores the token, in the account's saved language) and `POST /auth/reset-password` (an unknown email, a wrong token and an expired link are all 422 `invalid_reset_token` on `email`; the link works once; every session of the account ends, J5). Both share the stored `password` limit with the password change. `auth.Service.AdminReset` sends a link for an admin (Phase 9 routes it) and refuses a suspended account, as Laravel did.
- **J5 acceptance:** `TestAnAdminTriggeredResetRevokesAllSessions` (the link alone ends nothing; using it ends every session), next to the self-service `TestResetEndsEverySessionAndTheLinkWorksOnce`.
- **Storage and images.** `platform/storage.S3` (no ACL, `Cache-Control: public, max-age=31536000, immutable`, a CloudFront or bucket URL), `UPLOADS_DISK=s3` with `AWS_BUCKET`, `AWS_ENDPOINT`, `AWS_USE_PATH_STYLE_ENDPOINT`, `AWS_URL`; `platform/imaging` `Inspect` and `SquareWebP`. The S3 disk was run against a real S3-compatible store (SeaweedFS of `docker-compose.prod.yml`): put with no ACL, anonymous read with the right headers, delete (`TestS3AgainstARealStore`, set `S3_TEST_ENDPOINT`; skipped otherwise). Not run against AWS S3 itself. `app.Disk` builds the disk for content and avatars; the local disk is served under `/storage` outside production.
- **Avatar.** `POST /me/avatar` (multipart through the strict server, described in the spec, validated by the contract, `uploads` limit) and `DELETE /me/avatar`: at most 2 MB, JPEG, PNG or WebP only (no GIF, no SVG), 64 to 6000 px, decoded and re-encoded as a 256 px square WebP under a random name, the previous file deleted, a file that no profile points at never left behind on a failed save. Issues on `avatar`: `required`, `max_size`, `image`, `image_dimensions` (E13).
- **Compose and CI.** The dev stack has a `worker`; `docker-compose.prod.yml` uses `UPLOADS_DISK=s3` (SeaweedFS), a `worker`, and `TRUSTED_PROXIES` empty (the API port is reached directly there); CI starts `mailpit api worker`. `playwright.config.ts` waits for `/login` instead of the home page (which needs the catalog API) since Phase 2a.
- **Playwright.** `password-reset.spec.ts` (forgot, the worker sends the mail to Mailpit, the link resets, the other device is signed out, the old password fails, the link works once, a wrong token) and `uploads.spec.ts` (avatar upload, served as a 256 px image from the uploads origin, removed) join `phase-specs.txt`; `e2e/support/mailpit.ts` reads Mailpit.
- **Moved on:** the S3 transfers bucket and presigned multipart arrive in Phase 11 with the transfers; pruning of sessions, windows and expired reset tokens (`Service.Prune`, `PruneResets`, `Window.Prune` exist and are tested) waits for the Phase 6 scheduler.
- **Review fixes (2026-11-30):** a job whose worker died on its last attempt is moved to `failed_jobs` instead of being claimed for ever; queue error texts are cut on a character boundary; `trimBody` leaves a body with anything after the object alone (invalid JSON stays invalid); SMTP sends over a connection with the job's deadline (a hung server no longer leaves a send running after the job was retried) and the recipient must be one plain address; at most three avatars are decoded at once in a process. Accepted and noted: forgot-password answers the same but a known email does a little more work than an unknown one (a timing difference the 5 a minute limit slows but does not remove); the avatar swap reads the previous path without a row lock, so two simultaneous uploads from one user can orphan a file; IPv6 clients are limited per /128, not per /64; the reset link stays in `failed_jobs.payload` after a failed send; and the ECS templates other than the API's still describe Laravel until Phase 12. The owner should accept that trimming uses Unicode whitespace (`strings.TrimSpace`), where Laravel trims a narrower set.
- **Owner review of 2b (2026-12-01), accepted:** Unicode whitespace trimming of form fields (recorded in CLAUDE.md beside the content-trim rule) and the forgot-password timing difference (reasoning in SECURITY_REVIEW). **Fixed at the start of Phase 3:** IPv6 clients are keyed by their /64 for every IP-based limit (`middleware.NetKey`, `ClientKey`); a per-account login limit (30 failures an hour per email from any address, expiring, cleared by a correct login or a completed reset); `failed_jobs` payloads are redacted per kind (`queue.Worker.Redact`, `mail.Redact`) so a failed reset mail keeps no usable token; the E2E purge clears `rate_limits` and only in local and testing.

### J.5 Phase 3 scope notes (2026-12-01)

- **Search matching** is `platform/like` (one pattern builder) instead of a `search.Like` that catalog would call through an interface: a module-to-module call for a four-line function was more machinery than the rule. Catalog and search both use it.
- **Readers of content tables** (catalog, careers, blog, search) read the content module's tables directly, each table listed with its reason in `tables.yaml`; what has logic (the course map for readers, a post's sections with images and withheld 3D code) is `content.Service`, called through `deps.go`. The learner visibility rule (a published lesson of a published course) is repeated as SQL in each reader's queries, as the sqlc files cannot share a fragment; the tests that flip a lesson or course to draft guard it.
- **E15:** sort and difficulty are enums in the spec; an unknown domain slug is a 422 `exists` issue on `filter.domain` (the domains are data, not an enum).
- **E4 in shared types:** the shared `Paginated` type changed to `meta.page`, so the admin list views (users, audit, lessons, posts) were renamed in the same commit though their endpoints return in Phases 9 and 10.
- **Moved on:** `blog.spec.ts` (authoring) to Phase 10, `performance.spec.ts` to Phase 6 or later when the dashboard returns; `blog-reader.spec.ts` covers the reader on the seeded post meanwhile.

### J.6 Revision 3: correctness from the docs, not from PHP (owner, 2026-12-01)

Binding from Phase 4 on; recorded in CLAUDE.md and backend/CLAUDE.md.

1. **No requirement to match PHP/Laravel behaviour anywhere, business logic included.** The PHP code on `main-php` is reading material, used only when the docs are unclear.
2. **Business logic must be correct as defined in `docs/`** (ARCHITECTURE and the D-decisions, API_SPECIFICATION, the content and lab guides). Before implementing a rule area, check that the rule is written down; if it is not, or is ambiguous, write it into the docs first, then derive the Go tests from the doc. A rule that looks wrong or needlessly complex is proposed to the owner as a simpler rule.
3. **No more oracle or differential work** (no recordings, no differential fuzzing). The Phase 1 content fixtures stay as regression tests; if Go intentionally differs, the fixture is updated and the reason documented.
4. **Labs:** correctness is each lab's own solutions passing and its decoys failing, plus engine unit tests.
5. **Module structure stays** as decided: 1:1 modules, layering, no cross-module imports, one place per rule.
6. **Frontend:** keep frontend logic changes minimal, but change the frontend when that makes the Go code shorter or simpler (simpler response shapes, fewer endpoints, pure presentation logic moved to the frontend). Each such change is listed in section E with its phase.

**Phase 3 decisions (same review):** the per-account login limit stays at 30 failures an hour, and its error (`account_throttled`, worded in en and vi) tells the learner that resetting the password unlocks the account at once, with a link to `/forgot-password`; no differential check for lists, related courses or search; the admin views' `meta.page` rename is accepted; **`APP_ENV` fails safe**: no default, and an unset or unknown value (not local, testing, staging or production) stops every subcommand except `version` and `healthcheck`.

### J.7 Phase 4 scope notes (2026-12-01)

- **Rules first (J.6).** D31, D33 and API_SPECIFICATION already said most of it; ARCHITECTURE §6.4 now writes down what they left open: the 4-hour cap per call, the score rounded half up, blank normalisation, repeat completions as `study_session`, a failing attempt starting the lesson, the enrolment stamped once, the activity table (type, duration, subject) and the learner's local date. The Go tests (`questiontypes/grade_test.go`, `internal/app/learning_test.go`, `internal/progress`) are derived from that section.
- **Events.** `platform/events.Bus` (in process, after commit, listener errors logged) with payloads in `internal/shared/events`; `app.listen` registers the `progress` listeners. Phase 6 adds milestones and notifications there.
- **Simplified with the frontend (J.6 rule 6):** E22.
- **Practice labs** on the lesson are an interface (`learning.PracticeLabs`) answered with none until the labs module returns in Phase 8.
- **Not ported here:** `progress:backfill` (no history to fill on the fresh database; it returns with Phase 6 only if still needed) and the `Clock`'s users beyond the local date and Monday weeks (streaks and weekly figures, Phase 6).
- **Playwright:** `lesson-exercise.spec.ts` (new) runs the exercise part of the learner journey, signed in straight to the lesson; the bell's `/notifications/unread-count` is a 404 until Phase 6, so that spec allows 404 console lines. `learner-journey.spec.ts` joins with Phases 5 and 6.

### J.8 Owner changes after the Phase 4 review (2026-12-01), done first in Phase 5

- **Attempt idempotency:** `learning.Submit` builds the result inside the transaction, before the commit; when building it fails nothing is stored and no event is raised (`TestAFailedResultRollsTheWholeAttemptBack`, for a passing and a failing attempt). ARCHITECTURE §6.4 step 7.
- **`case_sensitive` blanks:** optional per fill_blank question in `exercises.schema.json` (YAML and, from Phase 11, packages: one schema); default false. §6.4, the grading tests, CONTENT_AUTHORING_GUIDE §4a (when to set it) and the learner's hint ("upper and lower case matter") are updated.
- **Phase 6:** the bell's 404 allowance in the lesson spec is removed once the endpoint exists (phase-specs.txt and the Phase 6 row).

### J.9 Phase 5 scope notes (2026-12-02)

- **Rules first (J.6).** §6.1 to §6.3 were precise about thresholds but not about arithmetic and ordering; they now state them (the denominator of a domain score includes unanswered questions, half-up rounding, the result lists, foundations among visible topics only, node order, `outdated`, percent, estimate). One small simplification of the old behaviour, recorded for the owner: the lowest level of a domain, for foundations, counts only topics that have a lesson learners can see (before, an invisible lowest topic silently produced no foundations).
- **No API shape changes**; the 409 and 422 answers carry issue codes `already_submitted`, `not_submitted` and `career_required`, worded in en and vi.
- **Moved on:** the full `learner-journey.spec.ts` (dashboard, bell) joins with Phase 6; `assessment-roadmap.spec.ts` runs its middle steps meanwhile.

### J.10 Phase 6 scope notes (2026-12-02)

- **First, the owner's two changes after Phase 5:** (1) a submitted assessment attempt keeps its own result (`assessment_attempts.domain_snapshot` and `review_snapshot`, migration 00002): past results, the history and the roadmap's scores read it, never the questions as they are now (ARCHITECTURE §6.1, "The snapshot"; `TestAnEditedQuestionNeverChangesASubmittedResult`); an attempt submitted before snapshots existed gets its snapshot built once, the first time it is read; (2) the frontend assessment and roadmap types are aliases of the generated ones.
- **Rules first (J.6):** ARCHITECTURE §6.5 now holds streaks, the dashboard figures, the feed, what to study next, milestones and keys, the notification types, channels and defaults, recommendations, reminders and the scheduler. Simplifications against the old behaviour, recorded for the owner: `completed_lessons` counts the lessons completed in the courses the learner is enrolled in (one visibility rule, in the catalog); a roadmap milestone key uses the career's slug; `/progress/skills` and `/progress/assessments` are gone (E23).
- **Dropped:** `progress:backfill`. The Go database is the Laravel one with its activity rows already filled, and a fresh database has no history; the command would have no input.
- **Not yet reachable:** `LessonPublished` (the recommendation fan-out) is raised by authoring in Phase 10 and `LabCompleted` by labs in Phase 8; the listeners and the job exist and are tested with the event raised by hand.
- **Deployment:** the compose files run a `scheduler` service next to the `worker` (one instance); the ECS task template still names Laravel's `schedule:work` and is changed with the deployment templates in Phase 12.
- **Review fixes:** the scheduler runs every task once at start, so a restart mid-hour does not skip that hour's reminders; a milestone's key is claimed by `Notify` in the transaction that sends it (a failed or suspended delivery is retried, and a milestone type switched off does not use the key up); `page` has a maximum of 100000. Noted, not changed: the recommendation fan-out notifies one learner at a time inside its 5-minute job (a retry skips those already told), it also reaches non-learner enrolments, a scheduler task has no timeout, the worker's `/healthz` only proves the process is alive, and a milestone and a lesson-completed notification created in the same second have no fixed order.

### J.11 Phase 7 scope notes (2026-12-02)

- **First, the owner's four items after Phase 6:** (1) completing a lesson needs no enrolment (verified: nothing in `learning` checks one), so the dashboard's `completed_lessons` counts every visible completed lesson (`catalog.Service.CompletedLessons`; ARCHITECTURE §6.4 and §6.5; `TestTheDashboardCountsALessonCompletedWithoutAnEnrolment`, which also checks that an unpublished lesson stops counting); (2) every scheduled task runs under a deadline (`SCHEDULER_REMINDERS_TIMEOUT_SECONDS` 600, `SCHEDULER_PRUNE_TIMEOUT_SECONDS` 300, `SCHEDULER_METRICS_TIMEOUT_SECONDS` 20) and a MySQL `GET_LOCK` named for the task, released on timeout, with the timeout logged (`TestAHangingTaskIsCancelledItsLockReleasedAndTheNextRunProceeds`, `TestAHeldLockMakesAnotherInstanceSkip`); (3) the worker's `/healthz` is 503 when its claim loop has not turned for `--health-max-age` (30 s) or the database does not answer, and the compose files use it as the container health check (`TestHealthFollowsTheClaimLoopAndTheDatabase`); (4) the whole `phase-specs.txt` list now runs in one Playwright run before each phase commit.
- **CI follow-up (Phase 6):** the first CI run of Phase 6 failed on a 429: the suite shares one client address and the login limit is 20 a minute. `cybercompass:e2e-users --clear-limits` (local and testing only) clears the stored windows, and the specs that log in repeatedly call it first. No limit was loosened. `search.spec.ts` presses `/` until the page has hydrated.
- **Lab engines in Go, rules from the lab guide and ARCHITECTURE §7 and §7.1:** `internal/labs` (provider, definition validator, replay), `labs/engine`, `labs/engines/{shell,firewall,httpinspector,evidence,incident}` (the incident state graph is cached by the fingerprint of everything it is built from). Engines work on decoded JSON, so a state is stored as it is. The lab files are proven by their own reference solutions and decoys (`TestEveryLabOfTheContentFiles...`, with a control that a mutated solution fails), every engine's starter fixture is replayed, every `invalid.json` fixture is refused at the path it names, and engine behaviour has table tests.
- **Differences from Laravel, all deliberate:** `grep -E` runs on RE2 (D88); the shell's `find -name` uses Go's path matching; the evidence label cuts text by characters, not display width. The domain and lesson checks of a lab definition need the database and arrive with the lab module's HTTP layer in Phase 8.
- **Added:** `cybercompass content:check-labs [--dir]`.
- **Review fixes:** one shell stage reads at most 1 MB (a file named 200 times no longer multiplies into minutes of work), `sort -u` uses a map and `sort -n` reads each number once; counted repetition in `grep -E` is limited to 20 (`x{1000}` inside 100 characters compiled to a huge program); `find ~` prints paths relative to the real home; the stored-state cap measures text without HTML escaping (a log full of `&` no longer fills it six times faster); an engine that has been removed is an error, not a panic; action output is a copy (never a part of the scenario); decoys are checked even when a lab has no solutions yet. Tests added for each, plus no engine showing an answer, indicator explanation, hidden packet, route or trade-off before completion, no action changing the scenario, and the conclusion rules (right option, available evidence, enough of it, tries counted). Noted, not changed: a `read` checkpoint is also marked by `sort`, `uniq`, `cut` and by a failed multi-file `cat` that read the first file; an incident whose shortest completing path is longer than 60 choices validates but cannot be finished; the first route matching method and path answers (a lab cannot define two session variants of one path).

### J.12 Phase 8 scope notes (2026-12-02)

- **First, the owner's items after Phase 7:** (1) an incident whose shortest way to finish passes the 60-choice cap is refused by the validator, with the length in the message (`TestAnIncidentWhoseShortestWayToFinishPassesTheChoiceCapIsRefused`: 60 allowed, 63 refused, 30 allowed; the walk is breadth first, so a state's depth is its shortest way); (2) two HTTP-inspector routes with one method and path are refused at the later route (`TestTwoRoutesWithOneMethodAndPathAreRefusedAtTheLaterOne`); (3) the lab guide now says what marks a `read` checkpoint (any of `cat`, `head`, `tail`, `grep`, `wc`, `sort`, `uniq`, `cut` naming the file, even when the command shows nothing of it or fails on another file), the 60-choice cap and the one-route rule; (4) `docs/labs/ADDING_AN_ENGINE.md`, linked from CLAUDE.md §3. The validator's messages are keyed by path; the file name names the lab (`content:check-labs`, the loader's `lab <slug>:` prefix).
- **Built:** `internal/labs` learner side: `Service` (list, detail, start, actions with the row lock and version check, reset, notice-seen, the scenario-version restart of D75, `LabCompleted` after the commit), the presenter shapes (checkpoints with `starts_true`, conclusion options in an order of their own per attempt), `Loader` (idempotent upsert by slug, validation of every file with every solution and decoy replayed before anything is written, D73 ownership, archive never delete, the breaking-change key of D75), routes in `labs/openapi.yaml` (the `lab-actions` limit on actions), `content:import-labs`, labs in `content:import` and `db:seed`, `lab_completed` activity through the progress listener, and the lesson reader's `labs` through `learning.PracticeLabs`. Tables: `labs`, `lab_attempts` (and, for Phase 11, `lab_drafts` and `lab_revisions`) are owned by `labs`.
- **E17:** `notice-seen` is documented. **E24 (frontend):** the lab types are the generated ones except the engine-specific scenario and state, which the contract leaves open; `errors.issues.action_rejected` and `lab_changed` are worded in en and vi (engine messages stay English).
- **Not in this phase:** the admin side of labs (drafts, revisions, publish, preview, packages) is Phase 11; the loader and the learner side are what the admin later builds on.
- **Review fixes:** `notice-seen` no longer restarts the attempt it is acknowledging (a restart in the same request left no notice); the list shows no progress for an attempt that a changed lab will restart; the version check also compares the scenario version after the row lock; `version` has a maximum (it wrapped when cast); `newly_passed` leaves out checkpoints that held from the start; a lab on an engine that is no longer registered is not offered (it would have panicked); API_SPECIFICATION lists the fields the code sends (`holds`, `starts_true`, `restarted`, `debrief`) and the `action_rejected` issue; ADDING_AN_ENGINE.md names the OpenAPI engine enums and the action limits. A test fires six actions at one version at once: exactly one wins. Noted, not changed: each lab request loads every offered lab (five today; a by-slug query when the list grows), `--force` does not bump a lab's `lock_version` (admin drafts arrive in Phase 11, which must bump it), and a new lab takes the file's `position`.

### J.13 Phase 9 scope notes (2026-12-02)

- **First, the owner's items after Phase 8:** (1) every per-lab request loads the one lab it needs (`OfferedLabBySlug`, `OfferedLabByID`) and the learner's one attempt (`AttemptOfLab`); the list is bounded at 200 labs and reads no attempt state. `TestADetailRequestReadsOneLabNotAll` counts the SELECTs of a detail request on one connection: the same number with 5 labs and with 65, at most 8. (2) `content:import-labs --force` (and a changed file-owned lab) bumps `labs.lock_version` and the lock version of an open lab working copy (`lab_drafts`), so an admin saving that copy gets a 409; `content:import --force` now does the same for the working copies of lessons and posts (`lesson_drafts`, `post_drafts`), which it did not before; course maps already bumped theirs. Tests: `TestTheLabLoaderIsIdempotent...` (the lab and its draft) and `TestAForcedImportInvalidatesTheAdminsOpenWorkingCopy` (a lesson and a post). (3) The Vietnamese follow-up above now also names the English-only engine messages of `action_rejected`.
- **Rules first (J.6):** ARCHITECTURE §6.6 (access, the list, the detail, the guards that keep the platform administrable, each action and its issue code, the audit log). Decisions inside it: an admin's password-reset link is limited to one a minute like the user's own (the API specification said so; the Phase 2b code did not), so `AdminReset` returns 429; the `last_admin` guard locks the active admins so two admins demoting each other at once cannot both succeed (`TestTwoAdminsDemotingEachOtherAtOnceCannotRemoveEveryAdmin`).
- **Built:** `internal/admin` (overview, user list, detail, role, suspend, reactivate, password reset, audit log; owns `admin_audit_logs`; `Service.Record` is the `AuditWriter` other modules use, and it redacts secrets at any depth), `auth.Service.{ChangeRole, AdminSuspend, AdminReactivate, AdminResetIn, PromoteIn}` taking the caller's transaction so the audit entry is written in the same one, `make-admin` writes `user.promoted_from_cli` (no actor, no address) in its transaction, frontend admin types from the contract, `e2e/admin-users.spec.ts`. E20: the issue codes `self_change`, `last_admin`, `already_suspended`, `not_suspended`, `suspended` and `too_many_requests` on `role` or `user`.
- **Not in this phase:** the admin lesson, course, post and lab screens (Phases 10 and 11): their API calls still answer 404, so `admin.spec.ts` and the admin sweep wait for them. An audit entry's subject label already knows lessons, chapters, courses and media for those phases.

### J.14 Phase 10 scope notes (2026-12-03)

- **First, the owner's items after Phase 9:** (1) Vitest: 60 files, 656 tests passed. (2) `auth.Service.AdminReset` is gone; the admin reset test goes through `POST /admin/users/{id}/password-reset` (audited). (3) `user.promoted_from_cli` records `{role: [previous, admin], suspension_lifted}`. (4) The learner lab list is paginated (E24, 12 a page, engines this build lacks are filtered in SQL so `meta.total` is exact); `TestADetailRequestReadsOneLabNotAll` checks the pages. (5) **Promote is unreachable from any route or production command.** `auth.Service.Promote` is removed; the only way left is `PromoteIn`, called by `make-admin` (writes `user.promoted_from_cli`) and, through the same audited `App.promote`, by `cybercompass:e2e-users`, which refuses every environment but local and testing. `Seed` (db:seed demo accounts) stays unaudited as accepted. The one-admin assumption is recorded in ARCHITECTURE §6.6. "Audit subject labels for posts" is an acceptance item of this phase (done: `PostTitles`); the one for labs is on Phase 11.
- **Rules first (J.6):** ARCHITECTURE §6.7 (working copies, validation keyed by body path, publishing, revisions, archive, delete, ordering, ownership, audit actions, posts' differences, media) and §6.8 (the course map admin: ownership, lock, issues, history, restore, suggestions).
- **Built (the `content` module gains its HTTP side):** `content/authoring` (one `Workflow` over a per-type `Repo` and `Copy`, so lessons and posts share every rule), lesson admin and course structure routes, posts admin, media list and upload, block types, the course map panel with save, restore and suggestions (`coursemap.Suggest`, also feeding the lesson editor and `content:check-graphs`), `AuditWriter` in `content/deps.go` implemented in `internal/app` over `admin.Service.Record`, `LessonPublished` raised after the commit on a lesson's first publication. Tests: `authoring_test.go`, `posts_test.go`, `graph_test.go`, `core_test.go`, `suggestions_test.go`. Frontend: `schema.d.ts` regenerated; `admin.spec`, `blog.spec` (authoring) and `course-map-suggestions.spec` join `phase-specs.txt`.
- **Deliberate differences from PHP (all written in the rules):** an id of another lesson's live section is always refused; no-op orders, renames and discards write no audit entry; `cover: ""` is 422 (send null); the media upload carries only the `uploads` limit; an unknown restore entry is 422 `entry`.
- **Not in this phase:** lab admin, packages, transfers, guides (Phase 11); `performance.spec` and the admin sweep (they open the lab admin); a lesson-publish deadlock is possible only with several admins (§6.6).

### J.15 Phase 11 scope notes (2026-12-03)

- **First, the owner's items after Phase 10:** (1) `e2e-users --clear-limits` now clears only the address-wide windows (`register:`, `password:`, `login:<address>`); the per-email lockout windows stay, so a spec counting failures no longer loses them to another worker (`TestClearLimitsKeepsTheEmailLockouts`); the "fresh email" retry workaround is gone from `account.spec`; no limit is loosened and it stays local and testing only. (2) The learner lab list past its last page shows "There are no labs on this page any more." with a button to the last page (pure render, Vitest test). (3) The media upload and a package transfer were run against SeaweedFS of `docker-compose.prod.yml`: see the report of this phase (the compose file now creates a private `transfers` bucket and sets `TRANSFERS_DISK=s3`).
- **Rules first (J.6):** ARCHITECTURE §7.2 (lab management), §6.9 (content packages), §6.10 (content transfers).
- **Built:** the lab admin in `internal/labs` (`Admin`: working copy, check, publish with replay, preview, revisions, order, overview; `ImportDraft`/`WorkingCopy` for packages), `content/packages` (reader, planner, importer to drafts, exporter, overview, fingerprint; kinds registry: lesson, post, lab, course), `content/transfers` (chunked local and S3 presigned multipart, jobs `transfer.validate|apply|export`, `content:prune-transfers` and its hourly task), `content:package`, `content:format-guide` (both AI guides generated from the registry, schemas and engines; `--check` and tests fail on drift), guide-sync tests for both guides.
- **Owner priority (E19):** every package, lab and zip error is `{path, code, message, params{expected, found, example?}}`, at most 100 plus `more_issues`; the message alone says what was expected and found, so the frontend's "copy for the chatbot" text is the list of `path: message`. Block, source and lab messages were improved at their source so YAML imports benefit too.
- **Deliberate differences from PHP (written in the rules):** a stale package base is a warning, not a refusal; GIF is refused; course packages are zip-only; an admin's save sets `updated_by` at once (the lab stays database-owned even after a discard); preview state is in the process memory (several API tasks would restart a preview on a request that lands elsewhere); a step failure of a transfer is recorded on it and not retried.
- **Frontend:** `PackageReport` now has `issues` and `more_issues`; relative export download links are resolved at the API origin; the lab overview now carries `Content-Disposition`; conditions that hold from the start show as passed in a new, reset or restarted attempt (was empty until the first action).
- **Not done:** real AWS (S3 CORS for the browser's presigned PUT, preflight and ECS templates for `TRANSFERS_*`) goes on the Phase 12 pre-cutover checklist; the lab guide route and package routes are covered by the content module's OpenAPI.
- **Review of Phase 11 (fixed):** `$file` references have a total budget (`file_budget`, 32 MB); the zip entry count is checked from the end record before the directory is loaded; echoed names are cut at 120 characters; a failed section no longer causes cascading "cannot be removed" or minimum errors; S3 `EntityTooSmall` and similar come back as a `parts` issue. **Noted, not changed (single admin, local first):** a worker that dies mid-step leaves a transfer in a running state until `content:prune-transfers` removes it at its expiry (7 days); a retried apply after a crash between commit and the status write fails with 409 (the content is in); the same image referenced many times is decoded each time; the preview mutex is global; the lab guide's literal limits (checkpoints, actions) are not generated.
- **Found while checking SeaweedFS:** the production image linked dynamically (`gen2brain/webp` pulls in purego on Linux), so distroless could not start it; the Dockerfile now builds with `-tags nodynamic` (WebP through wasm only). Presigned part URLs carry the S3 endpoint host (`http://s3:8333` in the compose stack): that works from a browser only where the endpoint is public (AWS), so the local prod stack is checked from inside its network. Phase 12 adds the S3 CORS rule for the browser's PUT and the `ETag` header exposure.

### J.16 Phase 12 scope notes (2026-12-04)

- **First, the owner's five items after Phase 11 (package import is the daily workflow):** (1) an apply writes the transfer's `applied` status inside the import's own transaction (`ImportSource` takes a commit hook; `FinishApplied`), so a retried apply after a crash answers "already applied" and changes nothing (`TestARetriedApplyAfterACrashAnswersAlreadyAppliedAndChangesNothing` fails after the commit point); (2) a transfer whose job exhausts its attempts or whose lease expires is marked failed with a reason the admin screen shows: `queue.Worker.OnFail` runs in the transaction that moves the job to `failed_jobs` (`Service.FailJob`, `TestATransferWhoseJobDiedIsFailedWithAReasonAndCanBeCheckedAgain`); transfer jobs run once (`queue.EnqueueWith(..., 1)`); (3) `TestAFailedSectionAddsNoCascadingErrors`; (4) the literal limits in the lab guide are placeholders (`{{name}}`) in `LAB_AUTHORING_GUIDE.source.md`, filled from the Go constants and schema by `labs.Guide.Limits`, and the sync test fails when a constant changes before the guide is regenerated (`TestTheLabGuideNumbersAreGeneratedFromTheLimits`); (5) a full independent review of the guide generator and three test files: a lab's own `max_cited` is honored by the engine's check (`TestAConclusionMayAllowMoreCitationsThanTheDefault`), a leftover `{{...}}` in a guide is an error, and the weaker tests were strengthened.
- **Built for the cutover:** `cybercompass cybercompass:preflight` (a pure function over the configuration, `internal/app/preflight.go`) and `cybercompass cybercompass:release` (preflight, migrate, content import, course map check as warnings, lab replay); the task templates (`task-api`, `task-worker`, `task-release`) rewritten for the Go image with the same variables, `stopTimeout` 120 for the worker, transfers bucket CORS and lifecycle templates, the task role's statements, the web task's `CSP_TRANSFERS_ORIGIN` (found missing: the browser could not have PUT a part to S3 under the CSP); `.env.production.example` complete and guarded by `TestEveryConfigVariableIsInTheProductionExample`; `internal/app/budget_test.go` (query budgets over the counting driver in `testkit/counting.go`, growth checked between 3 and 9 lessons); `TestExpensiveRoutesHaveTheirLimiters` and the access-list test as the route inventory; the CI e2e job runs the whole suite (`phase-specs.txt` deleted); the Dockerfile builds with `-tags nodynamic`.
- **Docs:** CLAUDE.md §3 rewritten (every backend row has its Go home; the frontend and infrastructure rows are kept, shorter), ARCHITECTURE §1 to §4 and §8 rewritten for Go with a note above D1 to D81, DEPLOYMENT_AWS, SECURITY_REVIEW, PERFORMANCE, DATABASE_SCHEMA, API_SPECIFICATION, HANDOFF, README, backend README and CLAUDE.md. **E6 stays as written:** `Accept-Language` is read for the register locale and emails, not for API texts.
- **Removed:** `frontend/e2e/phase-specs.txt`, `backend/tools/content2yaml` (the one-off converter; its PHP source is only on `main-php`). **Kept on purpose:** `backend/test/oracle` (a regression fixture, CLAUDE.md §3), the PHP-trim helpers and their tests (content must keep storing what the Laravel importer stored), comments that say "as PHP did" where a rule exists only for that reason, `main-php` as the reference.
- **Fixed on the way:** `e2e/admin-users.spec.ts` clicked a result before the search had written its query to the address, which overtook the click (the spec now waits for the address); two `errorlint` and one `nilerr` finding; a leftover `APP_DEBUG` in the production compose.
- **Pre-cutover checklist (owner, before the first deployment).** Done here on `docker-compose.prod.yml`: an S3 export end to end (queued, written to SeaweedFS, downloaded through the presigned URL, a valid zip) and `content:package validate|import` from the CLI for a lesson and a lab package (stdin, `--as` an admin, against the production image; the distroless image has no shell, so files go in through stdin). **Left for real AWS:** the transfers bucket created from the templates; a multi-part package uploaded from a browser through the real S3 CORS and CSP; the presigned host being the public endpoint; a 413 through the ALB and CloudFront; the WAF Count-mode trial; the release task's duration (lab replay).
- **Found by the production-compose run:** the two package specs failed there because the browser could not reach the presigned host (`http://s3:8333` is only the Docker name) and then because SeaweedFS had no CORS rule. Fixed: `AWS_PUBLIC_ENDPOINT` (optional, local S3 only) builds presigned URLs on the address browsers reach (`config.S3.PublicEndpoint`, `S3Blobs`), `docker-compose.prod.yml` sets it to `http://localhost:9000` with `CSP_TRANSFERS_ORIGIN`, and an `s3-cors` one-shot service applies the same rule as the AWS template. The browser's multipart upload, apply and export now run on the production compose (both package specs pass).
- **Noted, not changed:** the preview state is in the process memory (one API instance serves the single admin; several tasks would restart a preview that lands elsewhere).

