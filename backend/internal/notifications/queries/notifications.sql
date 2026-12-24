-- Notifications (ARCHITECTURE §6.5, D34). The three tables are this module's; the rest is read.

-- name: Recipient :one
SELECT u.name, u.email, u.suspended_at IS NOT NULL AS suspended, CAST(COALESCE(p.locale, 'en') AS CHAR) AS locale
FROM users u LEFT JOIN user_profiles p ON p.user_id = u.id WHERE u.id = ?;

-- name: PreferencesOf :many
SELECT type, in_app, email FROM notification_preferences WHERE user_id = ?;

-- name: UpsertPreference :exec
INSERT INTO notification_preferences (user_id, type, in_app, email, created_at, updated_at) VALUES (?, ?, ?, ?, NOW(), NOW())
ON DUPLICATE KEY UPDATE in_app = VALUES(in_app), email = VALUES(email), updated_at = NOW();

-- name: InsertNotification :exec
INSERT INTO notifications (id, user_id, type, params, url, created_at) VALUES (?, ?, ?, ?, ?, ?);

-- name: ListNotifications :many
SELECT id, type, params, url, read_at, created_at FROM notifications
WHERE user_id = sqlc.arg('user_id') AND (sqlc.arg('all') = 1 OR read_at IS NULL)
ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?;

-- name: CountNotifications :one
SELECT COUNT(*) FROM notifications WHERE user_id = sqlc.arg('user_id') AND (sqlc.arg('all') = 1 OR read_at IS NULL);

-- name: GetNotification :one
SELECT id, type, params, url, read_at, created_at FROM notifications WHERE id = ? AND user_id = ?;

-- name: MarkRead :execrows
UPDATE notifications SET read_at = COALESCE(read_at, ?) WHERE id = ? AND user_id = ?;

-- name: MarkAllRead :execrows
UPDATE notifications SET read_at = ? WHERE user_id = ? AND read_at IS NULL;

-- name: DeleteNotification :execrows
DELETE FROM notifications WHERE id = ? AND user_id = ?;

-- name: ClaimSend :execrows
INSERT IGNORE INTO notification_sends (user_id, `key`, created_at) VALUES (?, ?, NOW());

-- name: LessonTitle :one
SELECT slug, title FROM lessons WHERE id = ?;

-- name: LessonsToRecommend :many
-- Those of the lessons that a learner can see, with their course.
SELECT l.id, l.slug, l.title, c.id AS course_id, c.slug AS course_slug, c.title AS course_title
FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id JOIN courses c ON c.id = ch.course_id
WHERE l.id IN (sqlc.slice('ids')) AND l.status = 'published' AND c.is_published = 1 ORDER BY l.id;

-- name: PathLearnersOfLessons :many
-- Learners whose active roadmap holds a topic of one of the lessons, with that topic's title.
SELECT lp.user_id, MIN(t.title) AS topic
FROM topic_lessons tl
JOIN learning_path_nodes n ON n.topic_id = tl.topic_id
JOIN learning_paths lp ON lp.id = n.learning_path_id AND lp.status = 'active'
JOIN topics t ON t.id = tl.topic_id
WHERE tl.lesson_id IN (sqlc.slice('ids')) GROUP BY lp.user_id;

-- name: EnrolledInCourse :many
SELECT user_id FROM enrollments WHERE course_id = ?;

-- name: LessonsCompletedBy :one
SELECT COUNT(*) FROM lesson_progress WHERE user_id = ? AND lesson_id IN (sqlc.slice('ids')) AND status = 'completed';

-- name: ReminderCandidates :many
-- Learners (not suspended) with a learning goal, by id after the given one.
SELECT u.id, CAST(COALESCE(p.timezone, '') AS CHAR) AS timezone
FROM users u LEFT JOIN user_profiles p ON p.user_id = u.id
WHERE u.role = 'learner' AND u.suspended_at IS NULL AND u.id > ?
  AND EXISTS (SELECT 1 FROM learning_goals g WHERE g.user_id = u.id)
ORDER BY u.id LIMIT ?;

-- name: ActiveSince :one
SELECT COUNT(*) FROM learning_activities WHERE user_id = ? AND occurred_at >= ?;
