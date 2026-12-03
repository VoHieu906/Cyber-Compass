-- Labs, their attempts and the lab loader (ARCHITECTURE §7, D73 to D79). labs, lab_attempts,
-- lab_drafts and lab_revisions are this module's; domains and lessons are read.

-- name: OfferedLabs :many
-- Labs a learner is offered, in order, one page at a time: published, not archived, on an engine this
-- build has (every other request loads its one lab by slug or id). The lesson is named only when
-- learners can see it (published, in a published course).
SELECT l.id, l.slug, l.title, l.summary, l.briefing, l.engine, l.difficulty, l.estimated_minutes, l.scenario, l.scenario_version,
  d.slug AS domain_slug, d.name AS domain_name,
  COALESCE(ls.slug, '') AS lesson_slug, COALESCE(ls.title, '') AS lesson_title
FROM labs l
JOIN domains d ON d.id = l.domain_id
LEFT JOIN (SELECT les.id, les.slug, les.title FROM lessons les
  JOIN course_chapters ch ON ch.id = les.course_chapter_id JOIN courses c ON c.id = ch.course_id
  WHERE les.status = 'published' AND c.is_published = 1) ls ON ls.id = l.lesson_id
WHERE l.status = 'published' AND l.is_archived = 0 AND l.engine IN (sqlc.slice('engines'))
ORDER BY l.position, l.id LIMIT ? OFFSET ?;

-- name: CountOfferedLabs :one
SELECT COUNT(*) FROM labs l
WHERE l.status = 'published' AND l.is_archived = 0 AND l.engine IN (sqlc.slice('engines'));

-- name: OfferedLabBySlug :one
SELECT l.id, l.slug, l.title, l.summary, l.briefing, l.engine, l.difficulty, l.estimated_minutes, l.scenario, l.scenario_version,
  d.slug AS domain_slug, d.name AS domain_name,
  COALESCE(ls.slug, '') AS lesson_slug, COALESCE(ls.title, '') AS lesson_title
FROM labs l
JOIN domains d ON d.id = l.domain_id
LEFT JOIN (SELECT les.id, les.slug, les.title FROM lessons les
  JOIN course_chapters ch ON ch.id = les.course_chapter_id JOIN courses c ON c.id = ch.course_id
  WHERE les.status = 'published' AND c.is_published = 1) ls ON ls.id = l.lesson_id
WHERE l.status = 'published' AND l.is_archived = 0 AND l.slug = ?;

-- name: OfferedLabByID :one
SELECT l.id, l.slug, l.title, l.summary, l.briefing, l.engine, l.difficulty, l.estimated_minutes, l.scenario, l.scenario_version,
  d.slug AS domain_slug, d.name AS domain_name,
  COALESCE(ls.slug, '') AS lesson_slug, COALESCE(ls.title, '') AS lesson_title
FROM labs l
JOIN domains d ON d.id = l.domain_id
LEFT JOIN (SELECT les.id, les.slug, les.title FROM lessons les
  JOIN course_chapters ch ON ch.id = les.course_chapter_id JOIN courses c ON c.id = ch.course_id
  WHERE les.status = 'published' AND c.is_published = 1) ls ON ls.id = l.lesson_id
WHERE l.status = 'published' AND l.is_archived = 0 AND l.id = ?;

-- name: LabsOfLesson :many
SELECT slug, title FROM labs WHERE lesson_id = ? AND status = 'published' AND is_archived = 0 ORDER BY position, id;

-- name: AttemptSummariesOfLearner :many
-- Without the state: the list needs only what progress counts.
SELECT id, lab_id, state_version, scenario_version, checkpoints_passed, completed_at, restarted_at
FROM lab_attempts WHERE user_id = ?;

-- name: AttemptOfLab :one
SELECT id, user_id, lab_id, state, state_version, scenario_version, action_count, checkpoints_passed, completed_at, restarted_at, COALESCE(debrief, CAST('null' AS JSON)) AS debrief
FROM lab_attempts WHERE user_id = ? AND lab_id = ?;

-- name: AttemptByID :one
SELECT id, user_id, lab_id, state, state_version, scenario_version, action_count, checkpoints_passed, completed_at, restarted_at, COALESCE(debrief, CAST('null' AS JSON)) AS debrief
FROM lab_attempts WHERE id = ? AND user_id = ?;

-- name: LockAttempt :one
SELECT id, user_id, lab_id, state, state_version, scenario_version, action_count, checkpoints_passed, completed_at, restarted_at, COALESCE(debrief, CAST('null' AS JSON)) AS debrief
FROM lab_attempts WHERE id = ? FOR UPDATE;

-- name: InsertAttempt :execlastid
INSERT INTO lab_attempts (user_id, lab_id, state, state_version, scenario_version, action_count, checkpoints_passed, created_at, updated_at)
VALUES (?, ?, ?, 1, ?, 0, CAST('[]' AS JSON), NOW(), NOW());

-- name: SaveAttempt :exec
UPDATE lab_attempts SET state = ?, state_version = ?, scenario_version = ?, action_count = ?, checkpoints_passed = ?, completed_at = ?,
  restarted_at = ?, debrief = ?, updated_at = NOW() WHERE id = ?;

-- name: ClearRestartNotice :exec
UPDATE lab_attempts SET restarted_at = NULL WHERE id = ? AND user_id = ?;

-- name: LabsBySlugs :many
-- What the loader needs to decide whether the files may change a lab (D73): is it owned by the database?
SELECT l.id, l.slug, l.title, l.summary, l.briefing, l.domain_id, l.lesson_id, l.engine, l.scenario, l.scenario_version, l.is_archived,
  l.updated_by IS NOT NULL AS edited,
  EXISTS (SELECT 1 FROM lab_drafts d WHERE d.lab_id = l.id) AS has_draft,
  EXISTS (SELECT 1 FROM lab_revisions r WHERE r.lab_id = l.id) AS has_revisions
FROM labs l WHERE l.slug IN (sqlc.slice('slugs'));

-- name: FileOwnedLabs :many
-- Labs nobody owns but the files: the only ones the loader may archive.
SELECT l.slug FROM labs l
WHERE l.is_archived = 0 AND l.updated_by IS NULL
  AND NOT EXISTS (SELECT 1 FROM lab_drafts d WHERE d.lab_id = l.id)
  AND NOT EXISTS (SELECT 1 FROM lab_revisions r WHERE r.lab_id = l.id);

-- name: ArchiveLab :exec
UPDATE labs SET is_archived = 1, updated_at = NOW() WHERE slug = ?;

-- name: MaxLabPosition :one
SELECT CAST(COALESCE(MAX(position), 0) AS UNSIGNED) FROM labs;

-- name: InsertLab :exec
INSERT INTO labs (slug, title, summary, briefing, domain_id, lesson_id, engine, provider, status, scenario_version, lock_version, scenario, solutions,
  difficulty, estimated_minutes, position, is_archived, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, 'simulated', 'published', 1, 1, ?, ?, ?, ?, ?, 0, NOW(), NOW());

-- name: UpdateLab :exec
UPDATE labs SET title = ?, summary = ?, briefing = ?, domain_id = ?, lesson_id = ?, engine = ?, scenario = ?, solutions = ?, difficulty = ?,
  estimated_minutes = ?, scenario_version = ?, status = 'published', is_archived = 0, updated_by = NULL, lock_version = lock_version + sqlc.arg('bump'), updated_at = NOW() WHERE id = ?;

-- name: DomainIDs :many
SELECT id, slug FROM domains;

-- name: LessonIDs :many
SELECT id, slug FROM lessons WHERE slug IN (sqlc.slice('slugs'));

-- name: BumpLabDraft :exec
-- An import that overwrites a lab invalidates the working copy an admin has open (they get a 409).
UPDATE lab_drafts SET lock_version = lock_version + 1, updated_at = NOW() WHERE lab_id = ?;
