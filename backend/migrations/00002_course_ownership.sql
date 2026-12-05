-- A course written in the admin (or changed by a content package) is owned by the database, like a
-- lesson (D19) or a course map (D58): `content:import` skips its metadata unless forced. NULL means the
-- content files own the course.

-- +goose Up
ALTER TABLE `courses`
  ADD COLUMN `updated_by` bigint unsigned DEFAULT NULL AFTER `published_at`,
  ADD KEY `courses_updated_by_foreign` (`updated_by`),
  ADD CONSTRAINT `courses_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE `courses`
  DROP FOREIGN KEY `courses_updated_by_foreign`,
  DROP KEY `courses_updated_by_foreign`,
  DROP COLUMN `updated_by`;
