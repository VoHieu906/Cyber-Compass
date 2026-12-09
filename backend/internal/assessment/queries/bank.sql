-- The assessment question bank (D24), owned by the assessment module.

-- name: DomainIDs :many
-- Domains are the content module's; questions point at one by slug.
SELECT id, slug FROM domains;

-- name: UpsertAssessment :exec
INSERT INTO assessments (slug, title, description, is_active, time_limit_minutes, created_at, updated_at)
VALUES (?, ?, ?, 1, ?, NOW(), NOW())
ON DUPLICATE KEY UPDATE title = VALUES(title), description = VALUES(description), is_active = 1,
  time_limit_minutes = VALUES(time_limit_minutes), updated_at = NOW();

-- name: AssessmentIDBySlug :one
SELECT id FROM assessments WHERE slug = ?;

-- name: UpsertQuestion :exec
INSERT INTO assessment_questions (assessment_id, domain_id, `key`, difficulty, prompt, code, code_language, explanation, position, is_archived, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0, NOW(), NOW())
ON DUPLICATE KEY UPDATE domain_id = VALUES(domain_id), difficulty = VALUES(difficulty), prompt = VALUES(prompt), code = VALUES(code), code_language = VALUES(code_language),
  explanation = VALUES(explanation), position = VALUES(position), is_archived = 0, updated_at = NOW();

-- name: QuestionIDByKey :one
SELECT id FROM assessment_questions WHERE assessment_id = ? AND `key` = ?;

-- name: OptionCount :one
SELECT COUNT(*) FROM assessment_options WHERE assessment_question_id = ?;

-- name: QuestionAnswered :one
SELECT EXISTS (SELECT 1 FROM assessment_answers WHERE assessment_question_id = ?) AS answered;

-- name: UpsertOption :exec
INSERT INTO assessment_options (assessment_question_id, label, is_correct, position, created_at, updated_at)
VALUES (?, ?, ?, ?, NOW(), NOW())
ON DUPLICATE KEY UPDATE label = VALUES(label), is_correct = VALUES(is_correct), updated_at = NOW();

-- name: DeleteOptionsAfter :exec
DELETE FROM assessment_options WHERE assessment_question_id = ? AND position > ?;

-- name: ActiveQuestionKeys :many
SELECT id, `key` FROM assessment_questions WHERE assessment_id = ? AND is_archived = 0 ORDER BY id;

-- name: ArchiveQuestion :exec
UPDATE assessment_questions SET is_archived = 1, updated_at = NOW() WHERE id = ?;

-- name: DeactivateOtherAssessments :exec
UPDATE assessments SET is_active = 0, updated_at = NOW() WHERE id <> ? AND is_active = 1;
