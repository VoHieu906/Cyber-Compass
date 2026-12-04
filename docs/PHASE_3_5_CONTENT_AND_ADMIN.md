# Phase 3.5: Content Platform, Visual Learning Blocks and Admin Console


The design of the content platform and admin console (delivered). It is kept short: the module layout and data model are in the code, [ARCHITECTURE.md](ARCHITECTURE.md) and [DATABASE_SCHEMA.md](DATABASE_SCHEMA.md); this page keeps the decisions, the admin API outline, the block catalogue and the admin threat notes that other docs link to. The history is in [HISTORY.md](HISTORY.md).

## 0. Decisions that change the architecture

| # | Decision | Replaces | Recorded as |
|---|---|---|---|
| M1 | **An admin console exists.** Admins manage users and lessons through `/api/v1/admin/*` and a `/admin` area in the web app. | ARCHITECTURE §4: "Admin endpoints for content authoring are not in the MVP. Seeders write the content." | D16 |
| M2 | **One `Content` module owns every write to content tables.** The content import and the admin console both go through its block registry. | The import writing tables directly with its own checks | D17 |
| M3 | **JSON Schema is the canonical contract for each block type.** The backend validates every write against it. The frontend keeps zod for safe rendering, held in step by shared fixture files checked by both test suites. | Ad-hoc payload checks in the seeder, zod only on the frontend | D18 |
| M4 | **Once a lesson is edited in the admin, the database is its source of truth.** The import skips such lessons unless run with `--force`. An export command writes curated lessons back to the content files. | Import always overwrites | D19 |
| M5 | **Sections have stable UUIDs.** The API's section `id` becomes that UUID instead of `section-{position}`. | Position-based ids | D20 |
| M6 | **One MySQL schema, isolated by module table ownership**, not a separate database. | n/a (confirms the default) | D21 |

All six follow the prompt's recommended option. None blocks Phase 4.


## 5. API contract

### 5.1 Admin (`/api/v1/admin`, an admin session + the `admin` rate limiter of 120/min per admin)

| Method | Path | Notes |
|---|---|---|
| GET | `/overview` | User, admin and suspended counts; lessons by status |
| GET | `/users` | `q`, `filter[role]`, `filter[status]=active\|suspended`, `sort` (`name`, `-created_at`, `last_login_at`), standard pagination |
| GET | `/users/{id}` | Profile, role, status, `created_at`, `last_login_at`, enrollment count, completed lessons, last 10 audit entries about the user |
| PATCH | `/users/{id}/role` | `{ role }`. 422 for self-demotion or for demoting the last active admin. Ends the target's sessions. |
| POST | `/users/{id}/suspend` | `{ reason }`. Same guards. Ends sessions and rotates the remember token. |
| POST | `/users/{id}/reactivate` | |
| POST | `/users/{id}/password-reset` | Sends the existing reset email. Admins never see or set passwords. |
| GET | `/audit-logs` | `filter[actor]`, `filter[subject_type]`, `filter[subject_id]` |
| GET | `/content/block-types` | `key`, `label`, `description`, `schema` (JSON Schema), `example`, `editor` (`form` or `json`) |
| GET | `/content/courses` | Id, title, chapters (for pickers) |
| POST | `/content/courses/{course}/chapters` | `{ title }` |
| PATCH | `/content/chapters/{chapter}` | `{ title }` |
| PUT | `/content/courses/{course}/chapters/order` | `{ chapter_ids: [] }`, two-pass renumbering |
| GET | `/content/lessons` | `q`, `filter[course]`, `filter[chapter]`, `filter[status]`; includes section count, visual count and last edited by and at |
| POST | `/content/lessons` | Creates a draft |
| GET | `/content/lessons/{id}` | Metadata, ordered sections with UUIDs, `lock_version`, topics |
| PATCH | `/content/lessons/{id}` | Metadata plus `lock_version`, saved to the draft; 409 `conflict` if stale |
| PUT | `/content/lessons/{id}/sections` | Full ordered list plus `lock_version`, saved to the draft. New sections get UUIDs. 422 errors are keyed `sections.{index}.payload.{path}`. |
| DELETE | `/content/lessons/{id}/draft` | Discard unpublished changes |
| POST | `/content/lessons/{id}/publish` | `{ lock_version, note? }`. Applies the draft to the live rows in a transaction (sections upserted by UUID), writes revision `n+1`, sets `published_at` |
| POST | `/content/lessons/{id}/archive` | |
| DELETE | `/content/lessons/{id}` | Only a never-published draft with no progress or topic links; otherwise 409 |
| GET | `/content/lessons/{id}/revisions` | Version, author, time, note, and a summary of changed fields and sections |
| POST | `/content/lessons/{id}/revisions/{version}/restore` | Restores the snapshot into the lesson as a **draft** (published content is untouched until the next publish) |
| POST | `/content/media` | Multipart `image` plus `alt`; jpg, png or webp; re-encoded to WebP; SVG rejected |

**Draft model.** All editing happens on a **draft**: one `lesson_drafts` row per lesson, holding a registry-validated snapshot of the lesson's metadata and ordered sections (with UUIDs).
- The live `lessons` and `lesson_sections` rows change **only on publish**. Publishing applies the draft in one transaction: it upserts sections by UUID, deletes the ones removed, writes revision `n+1` and drops the draft.
- A published lesson **stays live while it is being edited**. Learners never see half-finished work.
- A new lesson gets a `lessons` row with `status = draft`, which learners never see, plus its draft. Publishing it works exactly like publishing an edit.
- `GET /content/lessons/{id}` returns the draft when one exists, otherwise the live content, with a `has_unpublished_changes` flag. "Discard draft" deletes the draft row.
- **Restore a revision** writes that snapshot into the draft. The live lesson is untouched until it is published.

**Concurrency.** Draft writes carry `lock_version` (stored on `lesson_drafts`). The server increments it and returns 409 with code `conflict` when the version sent is stale. Publishing also checks the version, so an admin can't publish a draft someone else changed under them.

### 5.2 Learner endpoint change (additive)

`GET /api/v1/lessons/{slug}`: each section's `id` becomes its UUID, and new block types appear in `sections[]`. No field is removed.

## 6. Block catalogue

| Type | Knowledge shape | Pilot lessons | Renderer | Editor | This phase |
|---|---|---|---|---|---|
| `prose`, `callout`, `steps`, `code` | Text, notes, procedures, commands | All | existing | form | Schema-backed |
| `prose` (extended) | Adds inline links (`[text](https://…)`, https only, refused otherwise) and numbered lists | All | existing, extended | form | **Yes (C2)** |
| `layer-stack` | Ordered layers, encapsulation | OSI model (replaces bespoke), TCP/IP model, defense in depth | HTML tabs | json + preview | **Yes (C2)** |
| `sequence` | Messages between actors over time | TCP handshake (replaces bespoke), DNS resolution, DHCP DORA | SVG step-through | json + preview | **Yes (C2)** |
| `flow` | Process or decision flow | Risk response decision | SVG, dagre layout | json + preview | **Yes (C2)** |
| `tree` | Hierarchy | DNS hierarchy | SVG, dagre layout | json + preview | **Yes (C2)** |
| `topology` | Devices and links in space | LAN, router and firewall layout | SVG, author positions, zones | json + preview | **Yes (C2)** |
| `comparison` | Side-by-side attributes | TCP vs UDP; threat vs vulnerability vs risk | Semantic table, cards on phones | form + preview | **Yes (C2)** |
| `timeline` | Ordered events | Not needed in the pilot | HTML | form + preview | **Yes (C2)** |
| `bitfield` | Bits and fields | IPv4 address in binary, subnet mask | HTML grid | json + preview (C18) | **Yes (C2)** |
| `calculator` | Learner manipulates input | `cidr` (subnetting), `chmod` (Linux), `password-entropy` | Pure client logic, never sent | form + preview | **Yes (C2)**, 3 tools |
| `step-through` | Annotated walkthrough with state | Encapsulation, risk score worked example | HTML, changed values marked | json + preview | **Yes (C2)** |
| `media` | Screenshot with caption and alt text | Optional | `lesson_media` | form + media picker | Yes |
| `knowledge-check` | 1 to 3 ungraded questions | Every pilot lesson | Feedback after answering | form + preview | **Yes (C2)**, never affects progress |
| `diagram` (bespoke) | Concepts with no generic shape | CIA triad | existing | json | Kept |
| `scene-3d` | Spatial models, networks in 3D, guided tours | Optional | Sandboxed worker, Three.js | scene JSON + live preview | **Yes (C1)** |
| `script-3d` | Anything a scene can't express | Optional | Sandboxed worker, author Three.js | code + live preview | **Yes (C1)**, kill switch |

**Shared graph setup:** one `lib/graph` module (pure dagre layout plus a themed SVG view, D23) serves `flow` and `tree`; `topology` draws at author positions. Every graph block has a text version. The Phase 5 roadmap graph reuses the layout.

**Contract fixtures:** `docs/content-blocks/fixtures/<type>.valid.json` and `.invalid.json`, checked by Go tests (JSON Schema via the registry) and by Vitest (zod plus render). A type counts as done only when both suites pass the same fixtures. Since C2, Vitest also fails if a fixture set has no zod schema or the reverse, and renders every valid fixture through the learner component.

## 7. Impact on later phases

| Phase | Risk | Handled by |
|---|---|---|
| 4: roadmap generator | Draft or archived lessons enter roadmaps | every learner query lists only published lessons of published courses; archive, never delete |
| 4: question admin | Admin shell rework | Generic shell: adding an area is a route group plus one nav entry |
| 5: exercise theory references | References break on reorder or reseed | Section UUIDs; the import upserts by UUID; no delete-and-recreate |
| 5: roadmap graph | Two graph setups | One `lib/graph` |
| 5: 3D visual | Bundle size, server-rendering errors | `visual-3d` pattern: `next/dynamic` with `ssr:false`, 2D fallback, reduced motion |
| 5: completion rules | Knowledge checks mistaken for exercises | `knowledge-check` is ungraded and excluded from completion by design |
| 6: activities, dashboard | Records pointing at deleted lessons | No hard delete of referenced lessons |
| 6: global search | Drafts leak into search | Search must use the same scope (noted in API_SPECIFICATION) |
| 7: security review | Admin surface unreviewed | Threat notes in §8, tests in Part A |
| 7: AWS | Media on local disk | Everything goes through `uploads_disk`; no new AWS service |

## 8. Admin threat notes

| Threat | Control |
|---|---|
| A learner reaches admin endpoints | `EnsureAdmin` on the route group plus a policy per action; tests for guest 401, learner 403 and admin 200 on every group |
| An admin locks everyone out | No self-demotion or self-suspension; the last active admin is protected; `make-admin` command for recovery |
| Privilege escalation through mass assignment | `role` is not fillable; role changes go through one action only |
| A suspended user keeps a session | Sessions deleted, remember token rotated, and middleware rejects suspended users on every request |
| XSS through authored content | Prose renders as React text plus https-only links; no HTML; media is raster only, re-encoded |
| Lost edits | `lock_version` conflicts (409); revisions; unsaved-changes guard |
| Repudiation | Append-only audit log of every mutating admin action, with no secrets in `changes` |
| Brute force or scraping of admin APIs | Dedicated rate limiter |

Optional later hardening (documented, not built): an ALB rule or AWS WAF IP allow-list on `/api/v1/admin/*`.
