-- New lessons are announced once (F30, D116; ARCHITECTURE §6.5): `announced_at` is empty until
-- learners were told about a lesson, and is never cleared. A lesson published before, in a course
-- published before, counts as announced even if one of them is hidden now, so publishing it again
-- is not news.

-- +goose Up
ALTER TABLE `lessons` ADD COLUMN `announced_at` timestamp NULL DEFAULT NULL AFTER `published_at`;
UPDATE `lessons` JOIN `course_chapters` ON `course_chapters`.`id` = `lessons`.`course_chapter_id`
  JOIN `courses` ON `courses`.`id` = `course_chapters`.`course_id`
SET `lessons`.`announced_at` = NOW()
WHERE (`lessons`.`status` = 'published' AND `courses`.`is_published` = 1)
   OR (`lessons`.`published_at` IS NOT NULL AND `courses`.`published_at` IS NOT NULL);

-- +goose Down
ALTER TABLE `lessons` DROP COLUMN `announced_at`;
