-- Learning activity (D33): append-only, written only from the domain events (ARCHITECTURE §6.4).

-- name: InsertActivity :exec
INSERT INTO learning_activities (user_id, type, subject_type, subject_id, duration_seconds, occurred_at)
VALUES (?, ?, ?, ?, ?, ?);

-- Figures and feeds (ARCHITECTURE §6.5). Reads of other modules' tables are listed in tables.yaml.

-- name: ProfileZone :one
SELECT COALESCE(timezone, '') AS timezone FROM user_profiles WHERE user_id = ?;

-- name: WeeklyGoal :one
SELECT weekly_minutes FROM learning_goals WHERE user_id = ?;

-- name: TotalSeconds :one
SELECT CAST(COALESCE(SUM(duration_seconds), 0) AS SIGNED) FROM learning_activities WHERE user_id = ?;

-- name: SecondsSince :one
SELECT CAST(COALESCE(SUM(duration_seconds), 0) AS SIGNED) FROM learning_activities WHERE user_id = ? AND occurred_at >= ?;

-- name: ActivityMoments :many
-- Every moment the learner was active: the local days are worked out from these (a streak needs them all).
SELECT occurred_at FROM learning_activities WHERE user_id = ? ORDER BY occurred_at;

-- name: ActivitiesSince :many
SELECT type, duration_seconds, occurred_at FROM learning_activities WHERE user_id = ? AND occurred_at >= ?;

-- name: CompletionsBefore :one
SELECT COUNT(*) FROM learning_activities WHERE user_id = ? AND type = 'lesson_completed' AND occurred_at < ?;

-- name: ActiveSince :one
SELECT COUNT(*) FROM learning_activities WHERE user_id = ? AND occurred_at >= ?;

-- name: RecentActivities :many
-- Opening a lesson is left out: it would double every completion.
SELECT id, type, subject_type, subject_id, duration_seconds, occurred_at FROM learning_activities
WHERE user_id = ? AND type <> 'lesson_started' ORDER BY occurred_at DESC, id DESC LIMIT ?;

-- name: LessonSubjects :many
SELECT id, slug, title FROM lessons WHERE id IN (sqlc.slice('ids'));

-- name: LabSubjects :many
SELECT id, slug, title FROM labs WHERE id IN (sqlc.slice('ids'));

-- name: ExerciseSubjects :many
SELECT a.id, a.score_percent, a.passed, l.slug, l.title
FROM exercise_attempts a JOIN exercises e ON e.id = a.exercise_id JOIN lessons l ON l.id = e.lesson_id
WHERE a.id IN (sqlc.slice('ids'));

-- name: AssessmentSubjects :many
SELECT a.id, s.title, a.score_percent FROM assessment_attempts a JOIN assessments s ON s.id = a.assessment_id
WHERE a.id IN (sqlc.slice('ids'));

-- name: CompletedCourseOfLesson :one
-- The course the lesson belongs to, when the learner's enrolment in it is complete.
SELECT c.id, c.slug, c.title FROM lessons l
JOIN course_chapters ch ON ch.id = l.course_chapter_id
JOIN courses c ON c.id = ch.course_id
JOIN enrollments e ON e.course_id = c.id AND e.user_id = ?
WHERE l.id = ? AND e.completed_at IS NOT NULL;
