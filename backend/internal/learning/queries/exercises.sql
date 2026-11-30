-- Exercises and their questions (D29 to D31), owned by the learning module.

-- name: LessonIDsBySlugs :many
-- Lessons are the content module's; an exercise points at one by slug.
SELECT id, slug FROM lessons WHERE slug IN (sqlc.slice('slugs'));

-- name: SectionsByUUIDs :many
SELECT id, uuid, lesson_id FROM lesson_sections WHERE uuid IN (sqlc.slice('uuids'));

-- name: UpsertExercise :exec
INSERT INTO exercises (lesson_id, pass_percent, created_at, updated_at) VALUES (?, ?, NOW(), NOW())
ON DUPLICATE KEY UPDATE pass_percent = VALUES(pass_percent), updated_at = NOW();

-- name: ExerciseIDByLesson :one
SELECT id FROM exercises WHERE lesson_id = ?;

-- name: QuestionByKey :one
SELECT id, type FROM exercise_questions WHERE exercise_id = ? AND `key` = ?;

-- name: QuestionAnswered :one
SELECT EXISTS (SELECT 1 FROM exercise_attempt_answers WHERE exercise_question_id = ?) AS answered;

-- name: UpsertQuestion :exec
INSERT INTO exercise_questions (exercise_id, `key`, position, type, prompt, payload, answer, explanation, lesson_section_id, is_archived, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0, NOW(), NOW())
ON DUPLICATE KEY UPDATE position = VALUES(position), type = VALUES(type), prompt = VALUES(prompt), payload = VALUES(payload),
  answer = VALUES(answer), explanation = VALUES(explanation), lesson_section_id = VALUES(lesson_section_id), is_archived = 0, updated_at = NOW();

-- name: ActiveQuestionKeys :many
SELECT q.id, q.`key`, l.slug FROM exercise_questions q
JOIN exercises e ON e.id = q.exercise_id JOIN lessons l ON l.id = e.lesson_id
WHERE q.exercise_id = ? AND q.is_archived = 0 ORDER BY q.id;

-- name: ActiveQuestionsOutside :many
SELECT q.id, q.`key`, l.slug FROM exercise_questions q
JOIN exercises e ON e.id = q.exercise_id JOIN lessons l ON l.id = e.lesson_id
WHERE q.exercise_id NOT IN (sqlc.slice('exercises')) AND q.is_archived = 0 ORDER BY q.id;

-- name: ArchiveQuestion :exec
UPDATE exercise_questions SET is_archived = 1, updated_at = NOW() WHERE id = ?;
