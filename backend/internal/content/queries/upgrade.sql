-- content:upgrade-blocks (F20, D105): every stored section, live and in snapshots, is converted from a
-- retired block type or marked broken. Rows are read in full and written back only when they change.

-- name: UpgradeLessonSections :many
SELECT s.id, l.slug, s.position, s.type, s.payload, COALESCE(s.issues, CAST('null' AS JSON)) AS issues
FROM lesson_sections s JOIN lessons l ON l.id = s.lesson_id ORDER BY l.id, s.position FOR UPDATE;

-- name: UpgradePostSections :many
SELECT s.id, p.slug, s.position, s.type, s.payload, COALESCE(s.issues, CAST('null' AS JSON)) AS issues
FROM post_sections s JOIN posts p ON p.id = s.post_id ORDER BY p.id, s.position FOR UPDATE;

-- name: SetLessonSectionBlock :exec
UPDATE lesson_sections SET type = ?, payload = ?, issues = ?, updated_at = NOW() WHERE id = ?;

-- name: SetPostSectionBlock :exec
UPDATE post_sections SET type = ?, payload = ?, issues = ?, updated_at = NOW() WHERE id = ?;

-- name: UpgradeLessonDrafts :many
SELECT d.lesson_id, l.slug, d.snapshot FROM lesson_drafts d JOIN lessons l ON l.id = d.lesson_id ORDER BY d.lesson_id FOR UPDATE;

-- name: UpgradePostDrafts :many
SELECT d.post_id, p.slug, d.snapshot FROM post_drafts d JOIN posts p ON p.id = d.post_id ORDER BY d.post_id FOR UPDATE;

-- An editor open on the draft gets a conflict and reloads, rather than sending back the old block.
-- name: SetLessonDraftSnapshot :exec
UPDATE lesson_drafts SET snapshot = ?, lock_version = lock_version + 1, updated_at = NOW() WHERE lesson_id = ?;

-- name: SetPostDraftSnapshot :exec
UPDATE post_drafts SET snapshot = ?, lock_version = lock_version + 1, updated_at = NOW() WHERE post_id = ?;

-- name: UpgradeLessonRevisions :many
SELECT r.id, l.slug, r.version, r.snapshot FROM lesson_revisions r JOIN lessons l ON l.id = r.lesson_id ORDER BY r.id FOR UPDATE;

-- name: UpgradePostRevisions :many
SELECT r.id, p.slug, r.version, r.snapshot FROM post_revisions r JOIN posts p ON p.id = r.post_id ORDER BY r.id FOR UPDATE;

-- name: SetLessonRevisionSnapshot :exec
UPDATE lesson_revisions SET snapshot = ? WHERE id = ?;

-- name: SetPostRevisionSnapshot :exec
UPDATE post_revisions SET snapshot = ? WHERE id = ?;
