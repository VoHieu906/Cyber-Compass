-- The admin side of labs (ARCHITECTURE §7.2, D73 to D79): the working copy, publishing, revisions,
-- order and the overview. Drafts and revisions are this module's tables. These rows hold answers
-- (the scenario and the solutions): only admin routes read them.

-- name: AdminLabs :many
SELECT l.id, l.slug, l.title, l.engine, l.status, l.is_archived, l.difficulty, d.slug AS domain_slug, d.name AS domain_name,
  EXISTS (SELECT 1 FROM lab_drafts dr WHERE dr.lab_id = l.id) AS has_draft,
  (l.updated_by IS NOT NULL OR EXISTS (SELECT 1 FROM lab_drafts dr WHERE dr.lab_id = l.id) OR EXISTS (SELECT 1 FROM lab_revisions r WHERE r.lab_id = l.id)) AS owned,
  (SELECT COUNT(*) FROM lab_attempts a WHERE a.lab_id = l.id AND a.action_count > 0) AS started,
  (SELECT COUNT(*) FROM lab_attempts a WHERE a.lab_id = l.id AND a.completed_at IS NOT NULL) AS completed
FROM labs l JOIN domains d ON d.id = l.domain_id ORDER BY l.position, l.id;

-- name: AdminLabByID :one
SELECT l.id, l.slug, l.title, l.summary, l.briefing, l.domain_id, l.lesson_id, l.engine, l.status, l.is_archived, l.scenario_version, l.lock_version, l.position, l.scenario,
  COALESCE(l.solutions, CAST('null' AS JSON)) AS solutions, l.difficulty, l.estimated_minutes, l.updated_by IS NOT NULL AS edited,
  EXISTS (SELECT 1 FROM lab_revisions r WHERE r.lab_id = l.id) AS has_revisions
FROM labs l WHERE l.id = ?;

-- name: LockAdminLab :one
-- The same row, locked: every change to a lab takes this first, so two saves are served one after the other.
SELECT l.id, l.slug, l.title, l.summary, l.briefing, l.domain_id, l.lesson_id, l.engine, l.status, l.is_archived, l.scenario_version, l.lock_version, l.position, l.scenario,
  COALESCE(l.solutions, CAST('null' AS JSON)) AS solutions, l.difficulty, l.estimated_minutes, l.updated_by IS NOT NULL AS edited,
  EXISTS (SELECT 1 FROM lab_revisions r WHERE r.lab_id = l.id) AS has_revisions
FROM labs l WHERE l.id = ? FOR UPDATE;

-- name: AdminDomains :many
SELECT id, slug, name FROM domains ORDER BY name;

-- name: LessonSlugByID :one
SELECT slug FROM lessons WHERE id = ?;

-- name: LabIDBySlug :one
SELECT id FROM labs WHERE slug = ?;

-- name: LabDraftOf :one
SELECT snapshot, lock_version FROM lab_drafts WHERE lab_id = ?;

-- name: InsertLabDraft :exec
INSERT INTO lab_drafts (lab_id, snapshot, lock_version, updated_by, created_at, updated_at) VALUES (?, ?, 1, ?, NOW(), NOW());

-- name: SaveLabDraft :exec
UPDATE lab_drafts SET snapshot = ?, lock_version = lock_version + 1, updated_by = ?, updated_at = NOW() WHERE lab_id = ?;

-- name: DeleteLabDraft :exec
DELETE FROM lab_drafts WHERE lab_id = ?;

-- name: LabRevisionList :many
SELECT id, version, note, created_by, created_at FROM lab_revisions WHERE lab_id = ? ORDER BY version DESC;

-- name: LabRevisionSnapshot :one
SELECT snapshot FROM lab_revisions WHERE lab_id = ? AND version = ?;

-- name: LastLabRevision :one
SELECT CAST(COALESCE(MAX(version), 0) AS UNSIGNED) FROM lab_revisions WHERE lab_id = ?;

-- name: InsertLabRevision :exec
INSERT INTO lab_revisions (lab_id, version, snapshot, note, created_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, NOW(), NOW());

-- name: InsertAdminLab :execlastid
-- A new lab: status draft, never offered. Its row holds the definition too (the columns are not null).
INSERT INTO labs (slug, title, summary, briefing, domain_id, lesson_id, engine, provider, status, updated_by, scenario_version, lock_version, scenario, solutions,
  difficulty, estimated_minutes, position, is_archived, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, 'simulated', 'draft', ?, 1, 1, ?, ?, ?, ?, ?, 0, NOW(), NOW());

-- name: PublishLabRow :exec
UPDATE labs SET title = ?, summary = ?, briefing = ?, domain_id = ?, lesson_id = ?, engine = ?, scenario = ?, solutions = ?, difficulty = ?,
  estimated_minutes = ?, status = 'published', updated_by = ?, scenario_version = ?, lock_version = lock_version + 1, updated_at = NOW() WHERE id = ?;

-- name: TouchLab :exec
-- An admin write makes the database own the lab (D73).
UPDATE labs SET updated_by = ?, updated_at = NOW() WHERE id = ?;

-- name: SetLabArchived :exec
UPDATE labs SET is_archived = ?, updated_by = ?, updated_at = NOW() WHERE id = ?;

-- name: LabAttemptCounts :one
SELECT CAST(COALESCE(SUM(completed_at IS NULL), 0) AS UNSIGNED) AS in_progress, CAST(COALESCE(SUM(completed_at IS NOT NULL), 0) AS UNSIGNED) AS completed
FROM lab_attempts WHERE lab_id = ? AND action_count > 0;

-- name: LockLabOrder :many
SELECT id FROM labs ORDER BY position, id FOR UPDATE;

-- name: SetLabPosition :exec
UPDATE labs SET position = ? WHERE id = ?;

-- name: OverviewLabs :many
-- Every lab with its live fields and, when there is one, the draft's snapshot (the overview shows the working copy).
SELECT l.slug, l.title, l.summary, l.engine, l.difficulty, l.status, l.is_archived, d.slug AS domain_slug, COALESCE(ls.slug, '') AS lesson_slug,
  COALESCE(dr.snapshot, CAST('null' AS JSON)) AS draft
FROM labs l JOIN domains d ON d.id = l.domain_id LEFT JOIN lessons ls ON ls.id = l.lesson_id LEFT JOIN lab_drafts dr ON dr.lab_id = l.id
ORDER BY l.position, l.id;

-- name: OverviewLessons :many
SELECT les.slug, les.title, c.slug AS course_slug FROM lessons les
JOIN course_chapters ch ON ch.id = les.course_chapter_id JOIN courses c ON c.id = ch.course_id ORDER BY les.id;
