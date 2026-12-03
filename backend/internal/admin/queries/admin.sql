-- Admin user administration and the audit log (ARCHITECTURE §6.6). admin_audit_logs is this
-- module's; users and the rest are read here and changed by their owners.

-- name: ListUsers :many
SELECT u.id, u.name, u.email, u.role, u.suspended_at, u.email_verified_at, u.created_at, u.last_login_at, p.avatar_path
FROM users u LEFT JOIN user_profiles p ON p.user_id = u.id
WHERE (sqlc.arg('q') = '' OR u.name LIKE sqlc.arg('pattern') OR u.email LIKE sqlc.arg('pattern'))
  AND (sqlc.arg('role') = '' OR u.role = sqlc.arg('role'))
  AND (sqlc.arg('status') = ''
    OR (sqlc.arg('status') = 'active' AND u.suspended_at IS NULL)
    OR (sqlc.arg('status') = 'suspended' AND u.suspended_at IS NOT NULL))
ORDER BY
  -- an account that never signed in is last in both directions
  CASE WHEN (sqlc.arg('sort') = 'last_login_at' OR sqlc.arg('sort') = '-last_login_at') THEN u.last_login_at IS NULL ELSE 0 END,
  CASE WHEN sqlc.arg('sort') = 'name' THEN u.name END ASC,
  CASE WHEN sqlc.arg('sort') = '-name' THEN u.name END DESC,
  CASE WHEN sqlc.arg('sort') = 'created_at' THEN u.created_at END ASC,
  CASE WHEN sqlc.arg('sort') = '-created_at' THEN u.created_at END DESC,
  CASE WHEN sqlc.arg('sort') = 'last_login_at' THEN u.last_login_at END ASC,
  CASE WHEN sqlc.arg('sort') = '-last_login_at' THEN u.last_login_at END DESC,
  u.id
LIMIT ? OFFSET ?;

-- name: CountUsers :one
SELECT COUNT(*) FROM users u
WHERE (sqlc.arg('q') = '' OR u.name LIKE sqlc.arg('pattern') OR u.email LIKE sqlc.arg('pattern'))
  AND (sqlc.arg('role') = '' OR u.role = sqlc.arg('role'))
  AND (sqlc.arg('status') = ''
    OR (sqlc.arg('status') = 'active' AND u.suspended_at IS NULL)
    OR (sqlc.arg('status') = 'suspended' AND u.suspended_at IS NOT NULL));

-- name: UserDetail :one
SELECT u.id, u.name, u.email, u.role, u.suspended_at, u.suspension_reason, u.email_verified_at, u.created_at, u.last_login_at,
  p.avatar_path, CAST(COALESCE(p.locale, 'en') AS CHAR) AS locale, p.education_level
FROM users u LEFT JOIN user_profiles p ON p.user_id = u.id WHERE u.id = ?;

-- name: UserEnrollments :one
SELECT COUNT(*) FROM enrollments WHERE user_id = ?;

-- name: UserCompletedLessons :one
-- Lessons the user completed that learners can still see.
SELECT COUNT(*) FROM lesson_progress lp
JOIN lessons l ON l.id = lp.lesson_id JOIN course_chapters ch ON ch.id = l.course_chapter_id JOIN courses c ON c.id = ch.course_id
WHERE lp.user_id = ? AND lp.status = 'completed' AND l.status = 'published' AND c.is_published = 1;

-- name: ActiveAdminCount :one
SELECT COUNT(*) FROM users WHERE role = 'admin' AND suspended_at IS NULL;

-- name: UserCounts :one
SELECT COUNT(*) AS total,
  CAST(COALESCE(SUM(role = 'admin'), 0) AS SIGNED) AS admins,
  CAST(COALESCE(SUM(suspended_at IS NOT NULL), 0) AS SIGNED) AS suspended,
  CAST(COALESCE(SUM(created_at >= DATE_SUB(NOW(), INTERVAL 7 DAY)), 0) AS SIGNED) AS new_last_7_days,
  CAST(COALESCE(SUM(last_login_at >= DATE_SUB(NOW(), INTERVAL 7 DAY)), 0) AS SIGNED) AS active_last_7_days
FROM users;

-- name: LessonCountsByStatus :many
SELECT status, COUNT(*) AS total FROM lessons GROUP BY status;

-- name: InsertAudit :exec
INSERT INTO admin_audit_logs (actor_id, action, subject_type, subject_id, changes, ip, created_at) VALUES (?, ?, ?, ?, ?, ?, NOW());

-- name: ListAudit :many
SELECT a.id, a.actor_id, u.name AS actor_name, a.action, a.subject_type, a.subject_id, COALESCE(a.changes, CAST('null' AS JSON)) AS changes, a.created_at
FROM admin_audit_logs a LEFT JOIN users u ON u.id = a.actor_id
WHERE (sqlc.arg('actor') = 0 OR a.actor_id = sqlc.arg('actor'))
  AND (sqlc.arg('subject_type') = '' OR a.subject_type = sqlc.arg('subject_type'))
  AND (sqlc.arg('subject_id') = 0 OR a.subject_id = sqlc.arg('subject_id'))
  AND (sqlc.arg('action') = '' OR a.action = sqlc.arg('action'))
ORDER BY a.id DESC LIMIT ? OFFSET ?;

-- name: CountAudit :one
SELECT COUNT(*) FROM admin_audit_logs a
WHERE (sqlc.arg('actor') = 0 OR a.actor_id = sqlc.arg('actor'))
  AND (sqlc.arg('subject_type') = '' OR a.subject_type = sqlc.arg('subject_type'))
  AND (sqlc.arg('subject_id') = 0 OR a.subject_id = sqlc.arg('subject_id'))
  AND (sqlc.arg('action') = '' OR a.action = sqlc.arg('action'));

-- name: UserNames :many
SELECT id, name AS label FROM users WHERE id IN (sqlc.slice('ids'));

-- name: LessonTitles :many
SELECT id, title AS label FROM lessons WHERE id IN (sqlc.slice('ids'));

-- name: PostTitles :many
SELECT id, title AS label FROM posts WHERE id IN (sqlc.slice('ids'));

-- name: LabTitles :many
SELECT id, title AS label FROM labs WHERE id IN (sqlc.slice('ids'));

-- name: ChapterTitles :many
SELECT id, title AS label FROM course_chapters WHERE id IN (sqlc.slice('ids'));

-- name: CourseTitles :many
SELECT id, title AS label FROM courses WHERE id IN (sqlc.slice('ids'));

-- name: MediaAlts :many
SELECT id, alt AS label FROM lesson_media WHERE id IN (sqlc.slice('ids'));
