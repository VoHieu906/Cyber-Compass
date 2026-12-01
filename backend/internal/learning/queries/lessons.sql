-- Reading lessons and the learner's progress in them (ARCHITECTURE §6.4). Lessons, chapters,
-- courses and domains are the content module's; lesson_progress and the exercise tables are
-- learning's. A learner sees a published lesson of a published course.

-- name: VisibleLesson :one
SELECT l.id, l.slug, l.title, l.summary, l.estimated_minutes, l.objectives, l.key_takeaways, l.resources,
  ch.title AS chapter_title, ch.position AS chapter_position, co.id AS course_id, co.slug AS course_slug,
  co.title AS course_title, d.name AS domain_name
FROM lessons l
JOIN course_chapters ch ON ch.id = l.course_chapter_id
JOIN courses co ON co.id = ch.course_id
JOIN domains d ON d.id = co.domain_id
WHERE l.slug = ? AND l.status = 'published' AND co.is_published = 1;

-- name: CourseLessonsInOrder :many
SELECT l.id, l.slug, l.title FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id
WHERE ch.course_id = ? AND l.status = 'published'
ORDER BY ch.position, ch.id, l.position, l.id;

-- name: CoursePrerequisites :many
SELECT c.slug, c.title FROM course_prerequisites p JOIN courses c ON c.id = p.prerequisite_course_id
WHERE p.course_id = ? ORDER BY c.id;

-- name: ProgressOf :one
SELECT status, completed_at FROM lesson_progress WHERE user_id = ? AND lesson_id = ?;

-- name: ProgressForUpdate :one
SELECT id, status FROM lesson_progress WHERE user_id = ? AND lesson_id = ? FOR UPDATE;

-- name: StartProgress :execrows
INSERT IGNORE INTO lesson_progress (user_id, lesson_id, status, started_at, time_spent_seconds, created_at, updated_at)
VALUES (?, ?, 'started', NOW(), 0, NOW(), NOW());

-- name: CompleteProgress :exec
UPDATE lesson_progress SET
  time_spent_seconds = time_spent_seconds + sqlc.arg('seconds'),
  completed_at = IF(status = 'completed', completed_at, NOW()),
  status = 'completed',
  updated_at = NOW()
WHERE id = sqlc.arg('id');

-- name: ExerciseOfLesson :one
-- An exercise counts only with at least one active question.
SELECT e.id, e.pass_percent,
  (SELECT COUNT(*) FROM exercise_questions q WHERE q.exercise_id = e.id AND q.is_archived = 0) AS question_count
FROM exercises e WHERE e.lesson_id = ?;

-- name: AttemptStats :one
SELECT COUNT(*) AS attempts, CAST(COALESCE(MAX(score_percent), -1) AS SIGNED) AS best,
  CAST(COALESCE(MAX(passed), 0) AS SIGNED) AS passed
FROM exercise_attempts WHERE user_id = ? AND exercise_id = ?;

-- name: ActiveQuestions :many
SELECT q.id, q.position, q.type, q.prompt, q.payload, q.answer, q.explanation, s.uuid AS section_uuid, s.heading AS section_heading
FROM exercise_questions q LEFT JOIN lesson_sections s ON s.id = q.lesson_section_id
WHERE q.exercise_id = ? AND q.is_archived = 0
ORDER BY q.position, q.id;

-- name: InsertAttempt :execlastid
INSERT INTO exercise_attempts (user_id, exercise_id, score_percent, passed, time_spent_seconds, submitted_at, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, NOW(), NOW());

-- name: InsertAnswer :exec
INSERT INTO exercise_attempt_answers (exercise_attempt_id, exercise_question_id, response, is_correct, created_at, updated_at)
VALUES (?, ?, ?, ?, NOW(), NOW());

-- name: AttemptByID :one
SELECT a.id, a.user_id, a.score_percent, a.passed, a.submitted_at, e.pass_percent, l.id AS lesson_id, l.slug AS lesson_slug, l.title AS lesson_title
FROM exercise_attempts a JOIN exercises e ON e.id = a.exercise_id JOIN lessons l ON l.id = e.lesson_id
WHERE a.id = ?;

-- name: AttemptAnswers :many
SELECT q.id, q.position, q.type, q.prompt, q.payload, q.answer, q.explanation, s.uuid AS section_uuid, s.heading AS section_heading,
  COALESCE(aa.response, CAST('null' AS JSON)) AS response, aa.is_correct
FROM exercise_attempt_answers aa
JOIN exercise_questions q ON q.id = aa.exercise_question_id
LEFT JOIN lesson_sections s ON s.id = q.lesson_section_id
WHERE aa.exercise_attempt_id = ?
ORDER BY q.position, q.id;
