-- Attempts, autosave, scoring and results (ARCHITECTURE §6.1). Assessments, questions, options,
-- attempts and answers are assessment's; domains and courses are the content module's.

-- name: ActiveAssessment :one
SELECT id, slug, title, description, time_limit_minutes FROM assessments WHERE is_active = 1 ORDER BY id DESC LIMIT 1;

-- name: AssessmentBySlug :one
SELECT id, slug, title, is_active FROM assessments WHERE slug = ?;

-- name: DomainQuestionCounts :many
SELECT d.slug, d.name, COUNT(*) AS question_count
FROM assessment_questions q JOIN domains d ON d.id = q.domain_id
WHERE q.assessment_id = ? AND q.is_archived = 0
GROUP BY d.id, d.slug, d.name, d.position ORDER BY d.position, d.id;

-- name: ActiveQuestionIDs :many
SELECT id FROM assessment_questions WHERE assessment_id = ? AND is_archived = 0 ORDER BY position, id;

-- name: OpenAttemptID :one
SELECT id FROM assessment_attempts WHERE user_id = ? AND assessment_id = ? AND submitted_at IS NULL;

-- name: InsertAttempt :execlastid
INSERT INTO assessment_attempts (user_id, assessment_id, started_at, created_at, updated_at) VALUES (?, ?, NOW(), NOW(), NOW());

-- name: InsertDrawnQuestion :exec
INSERT INTO assessment_answers (assessment_attempt_id, assessment_question_id, position, created_at, updated_at) VALUES (?, ?, ?, NOW(), NOW());

-- name: AttemptByID :one
SELECT a.id, a.user_id, a.assessment_id, a.started_at, a.submitted_at, a.score_percent, s.slug AS assessment_slug, s.title AS assessment_title
FROM assessment_attempts a JOIN assessments s ON s.id = a.assessment_id WHERE a.id = ?;

-- name: LockAttempt :one
SELECT id, submitted_at FROM assessment_attempts WHERE id = ? FOR UPDATE;

-- name: AttemptQuestions :many
SELECT q.id, aa.position, d.slug AS domain_slug, d.name AS domain_name, q.difficulty, q.prompt, q.code, q.code_language, aa.assessment_option_id
FROM assessment_answers aa
JOIN assessment_questions q ON q.id = aa.assessment_question_id
JOIN domains d ON d.id = q.domain_id
WHERE aa.assessment_attempt_id = ? ORDER BY aa.position;

-- name: AttemptOptions :many
SELECT o.assessment_question_id AS question_id, o.id, o.label
FROM assessment_options o
WHERE o.assessment_question_id IN (SELECT assessment_question_id FROM assessment_answers WHERE assessment_attempt_id = ?)
ORDER BY o.assessment_question_id, o.position;

-- name: AnswerOfAttempt :one
SELECT id FROM assessment_answers WHERE assessment_attempt_id = ? AND assessment_question_id = ?;

-- name: OptionBelongsToQuestion :one
SELECT COUNT(*) FROM assessment_options WHERE id = ? AND assessment_question_id = ?;

-- name: SetAnswer :exec
UPDATE assessment_answers SET assessment_option_id = ?, updated_at = NOW() WHERE id = ?;

-- name: AnsweredCount :one
SELECT COUNT(*) FROM assessment_answers WHERE assessment_attempt_id = ? AND assessment_option_id IS NOT NULL;

-- name: CountDrawn :one
SELECT COUNT(*) FROM assessment_answers WHERE assessment_attempt_id = ?;

-- name: MarkAnswers :exec
UPDATE assessment_answers SET is_correct = EXISTS (
  SELECT 1 FROM assessment_options o WHERE o.id = assessment_answers.assessment_option_id AND o.is_correct = 1), updated_at = NOW()
WHERE assessment_attempt_id = ?;

-- name: FinishAttempt :exec
UPDATE assessment_attempts SET submitted_at = NOW(), score_percent = ?, updated_at = NOW() WHERE id = ?;

-- name: ScoreTally :many
-- Per attempt and domain: what the formula needs (weights are the difficulties).
SELECT aa.assessment_attempt_id AS attempt_id, d.slug AS domain_slug, d.name AS domain_name, d.position AS domain_position,
  CAST(SUM(q.difficulty) AS SIGNED) AS possible,
  CAST(SUM(IF(aa.is_correct = 1, q.difficulty, 0)) AS SIGNED) AS earned,
  CAST(SUM(IF(aa.is_correct = 1, 1, 0)) AS SIGNED) AS correct,
  CAST(SUM(IF(aa.assessment_option_id IS NULL, 0, 1)) AS SIGNED) AS answered,
  COUNT(*) AS total
FROM assessment_answers aa
JOIN assessment_questions q ON q.id = aa.assessment_question_id
JOIN domains d ON d.id = q.domain_id
WHERE aa.assessment_attempt_id IN (sqlc.slice('attempts'))
GROUP BY aa.assessment_attempt_id, d.id, d.slug, d.name, d.position
ORDER BY aa.assessment_attempt_id, d.position, d.id;

-- name: ReviewRows :many
SELECT aa.position, q.id AS question_id, d.slug AS domain_slug, q.difficulty, q.prompt, q.code, q.code_language, q.explanation,
  COALESCE(aa.is_correct, 0) AS is_correct, aa.assessment_option_id, o.label AS chosen_label
FROM assessment_answers aa
JOIN assessment_questions q ON q.id = aa.assessment_question_id
JOIN domains d ON d.id = q.domain_id
LEFT JOIN assessment_options o ON o.id = aa.assessment_option_id
WHERE aa.assessment_attempt_id = ? ORDER BY aa.position;

-- name: CorrectOptions :many
SELECT o.assessment_question_id AS question_id, o.id, o.label
FROM assessment_options o
WHERE o.is_correct = 1 AND o.assessment_question_id IN (SELECT assessment_question_id FROM assessment_answers WHERE assessment_attempt_id = ?);

-- name: LatestSubmitted :one
SELECT a.id, a.score_percent, a.submitted_at FROM assessment_attempts a
WHERE a.user_id = ? AND a.submitted_at IS NOT NULL ORDER BY a.submitted_at DESC, a.id DESC LIMIT 1;

-- name: CountSubmitted :one
SELECT COUNT(*) FROM assessment_attempts WHERE user_id = ? AND submitted_at IS NOT NULL;

-- name: ListSubmitted :many
SELECT a.id, a.score_percent, a.submitted_at, s.slug AS assessment_slug, s.title AS assessment_title
FROM assessment_attempts a JOIN assessments s ON s.id = a.assessment_id
WHERE a.user_id = ? AND a.submitted_at IS NOT NULL
ORDER BY a.submitted_at DESC, a.id DESC LIMIT ? OFFSET ?;

-- name: IntroductoryCourses :many
-- Published courses, easiest first: the first of a domain is its introductory course.
SELECT c.slug, c.title, d.slug AS domain_slug
FROM courses c JOIN domains d ON d.id = c.domain_id
WHERE c.is_published = 1 ORDER BY c.difficulty, c.id;

-- name: SaveSnapshot :exec
UPDATE assessment_attempts SET domain_snapshot = ?, review_snapshot = ?, updated_at = NOW() WHERE id = ?;

-- name: Snapshot :one
SELECT COALESCE(domain_snapshot, CAST('null' AS JSON)) AS domains, COALESCE(review_snapshot, CAST('null' AS JSON)) AS review
FROM assessment_attempts WHERE id = ?;

-- name: DomainSnapshots :many
SELECT id, COALESCE(domain_snapshot, CAST('null' AS JSON)) AS domains FROM assessment_attempts WHERE id IN (sqlc.slice('attempts'));
