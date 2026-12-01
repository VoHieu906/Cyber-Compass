-- A submitted attempt keeps its own result (ARCHITECTURE §6.1): the per-domain figures and the
-- review, as they were when it was submitted, so editing questions later never changes it.

-- +goose Up
ALTER TABLE `assessment_attempts`
  ADD COLUMN `domain_snapshot` json NULL AFTER `score_percent`,
  ADD COLUMN `review_snapshot` json NULL AFTER `domain_snapshot`;

-- +goose Down
ALTER TABLE `assessment_attempts` DROP COLUMN `review_snapshot`, DROP COLUMN `domain_snapshot`;
