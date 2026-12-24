-- "On this page" folds with the content unless the learner turns it off (D113). On for everyone.

-- +goose Up
ALTER TABLE `user_profiles` ADD COLUMN `sync_outline_folding` tinyint(1) NOT NULL DEFAULT '1' AFTER `compass_enabled`;

-- +goose Down
ALTER TABLE `user_profiles` DROP COLUMN `sync_outline_folding`;
