-- The language of a question's code snippet (F15, D98): `bash`, `console` or `powershell` colour the
-- commands by role; NULL, or any other value, shows the snippet as plain text, as before.

-- +goose Up
ALTER TABLE `assessment_questions`
  ADD COLUMN `code_language` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT NULL AFTER `code`;

-- +goose Down
ALTER TABLE `assessment_questions` DROP COLUMN `code_language`;
