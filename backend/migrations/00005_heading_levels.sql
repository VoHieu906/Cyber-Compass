-- Heading levels (F26, D113): a section heading is level 1, 2 or 3 (an H2 belongs to the H1 above
-- it, an H3 to the H2 above it). Every existing row is level 1 through the default, so no data is
-- rewritten. A level only means something on a section with a heading that is not a callout; the
-- rule "at most one deeper than the previous heading" is checked in blocks.ValidateSections.
-- Drafts and revisions keep `heading_level` inside their snapshot JSON, only when it is not 1.

-- +goose Up
ALTER TABLE `lesson_sections` ADD COLUMN `heading_level` tinyint unsigned NOT NULL DEFAULT 1 AFTER `heading`;
ALTER TABLE `post_sections` ADD COLUMN `heading_level` tinyint unsigned NOT NULL DEFAULT 1 AFTER `heading`;

-- +goose Down
ALTER TABLE `post_sections` DROP COLUMN `heading_level`;
ALTER TABLE `lesson_sections` DROP COLUMN `heading_level`;
