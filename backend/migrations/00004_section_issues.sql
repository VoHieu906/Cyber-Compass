-- Broken blocks (F20, D105): a section kept exactly as it was, because its type is unknown, its
-- payload fails its schema or a retired type could not be converted, records why in `issues`
-- (a list of {path, code, message, params?}, paths relative to the section). NULL: the section is
-- valid. Only package import and `content:upgrade-blocks` store a section with issues; readers see
-- it as a placeholder, admins see the issues. Drafts and revisions keep the same list per section
-- inside their snapshot JSON.

-- +goose Up
ALTER TABLE `lesson_sections` ADD COLUMN `issues` json DEFAULT NULL AFTER `sources`;
ALTER TABLE `post_sections` ADD COLUMN `issues` json DEFAULT NULL AFTER `sources`;

-- +goose Down
ALTER TABLE `post_sections` DROP COLUMN `issues`;
ALTER TABLE `lesson_sections` DROP COLUMN `issues`;
