-- A package's image with the bytes of a stored one reuses its row (F21, D123; ARCHITECTURE §6.9):
-- the SHA-256 of the stored file. `content:hash-media` fills the rows from before; it stays NULL
-- for a row whose file is missing.

-- +goose Up
ALTER TABLE `lesson_media` ADD COLUMN `content_sha256` char(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL AFTER `size_bytes`,
  ADD KEY `lesson_media_content_sha256_index` (`content_sha256`);

-- +goose Down
ALTER TABLE `lesson_media` DROP KEY `lesson_media_content_sha256_index`, DROP COLUMN `content_sha256`;
