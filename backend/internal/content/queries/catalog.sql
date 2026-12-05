-- Domains, skills, courses, chapters, topics, careers and their links: the curriculum catalog the
-- content module owns (written by content:import and the admin; read by catalog, careers, roadmap).

-- name: UpsertDomain :exec
INSERT INTO domains (slug, name, description, position, created_at, updated_at)
VALUES (?, ?, ?, ?, NOW(), NOW())
ON DUPLICATE KEY UPDATE name = VALUES(name), description = VALUES(description), position = VALUES(position), updated_at = NOW();

-- name: DomainIDs :many
SELECT id, slug FROM domains;

-- name: UpsertSkill :exec
INSERT INTO skills (domain_id, slug, name, created_at, updated_at)
VALUES (?, ?, ?, NOW(), NOW())
ON DUPLICATE KEY UPDATE domain_id = VALUES(domain_id), name = VALUES(name), updated_at = NOW();

-- name: SkillIDs :many
SELECT id, slug FROM skills;

-- name: CourseIDs :many
SELECT id, slug FROM courses;

-- name: UpsertCourse :exec
INSERT INTO courses (domain_id, slug, title, summary, description, difficulty, objectives, is_published, published_at, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, 1, ?, NOW(), NOW())
ON DUPLICATE KEY UPDATE domain_id = VALUES(domain_id), title = VALUES(title), summary = VALUES(summary),
  description = VALUES(description), difficulty = VALUES(difficulty), objectives = VALUES(objectives),
  is_published = 1, published_at = VALUES(published_at), updated_by = NULL, updated_at = NOW();

-- name: CourseOwner :one
-- The admin who owns a course written outside the content files; NULL when the files own it.
SELECT updated_by FROM courses WHERE slug = ?;

-- name: CourseIDBySlug :one
SELECT id FROM courses WHERE slug = ?;

-- name: DeleteCourseSkills :exec
DELETE FROM course_skills WHERE course_id = ?;

-- name: InsertCourseSkill :exec
INSERT INTO course_skills (course_id, skill_id) VALUES (?, ?);

-- name: DeleteCoursePrerequisites :exec
DELETE FROM course_prerequisites WHERE course_id = ?;

-- name: InsertCoursePrerequisite :exec
INSERT INTO course_prerequisites (course_id, prerequisite_course_id) VALUES (?, ?);

-- name: UpsertChapter :exec
INSERT INTO course_chapters (course_id, title, position, created_at, updated_at)
VALUES (?, ?, ?, NOW(), NOW())
ON DUPLICATE KEY UPDATE title = VALUES(title), updated_at = NOW();

-- name: ChaptersOfCourse :many
SELECT id, position FROM course_chapters WHERE course_id = ? ORDER BY position;

-- name: UpsertTopic :exec
INSERT INTO topics (domain_id, slug, title, summary, level, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, NOW(), NOW())
ON DUPLICATE KEY UPDATE domain_id = VALUES(domain_id), title = VALUES(title), summary = VALUES(summary), level = VALUES(level), updated_at = NOW();

-- name: TopicIDs :many
SELECT id, slug FROM topics;

-- name: LessonOwners :many
SELECT id, slug, created_by, updated_by FROM lessons;

-- name: UpsertTopicLesson :exec
INSERT INTO topic_lessons (topic_id, lesson_id, position, is_required)
VALUES (?, ?, ?, 1)
ON DUPLICATE KEY UPDATE position = VALUES(position), is_required = 1;

-- name: TopicLessonIDs :many
SELECT lesson_id FROM topic_lessons WHERE topic_id = ?;

-- name: DeleteTopicLesson :exec
DELETE FROM topic_lessons WHERE topic_id = ? AND lesson_id = ?;

-- name: DeleteTopicPrerequisites :exec
DELETE FROM topic_prerequisites WHERE topic_id = ?;

-- name: InsertTopicPrerequisite :exec
INSERT INTO topic_prerequisites (topic_id, prerequisite_topic_id) VALUES (?, ?);

-- name: UpsertCareer :exec
INSERT INTO careers (slug, title, summary, description, responsibilities, is_published, position, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, 1, ?, NOW(), NOW())
ON DUPLICATE KEY UPDATE title = VALUES(title), summary = VALUES(summary), description = VALUES(description),
  responsibilities = VALUES(responsibilities), is_published = 1, position = VALUES(position), updated_at = NOW();

-- name: CareerIDBySlug :one
SELECT id FROM careers WHERE slug = ?;

-- name: DeleteCareerDomains :exec
DELETE FROM career_domains WHERE career_id = ?;

-- name: InsertCareerDomain :exec
INSERT INTO career_domains (career_id, domain_id, required_level) VALUES (?, ?, ?);

-- name: DeleteCareerSkills :exec
DELETE FROM career_skills WHERE career_id = ?;

-- name: InsertCareerSkill :exec
INSERT INTO career_skills (career_id, skill_id) VALUES (?, ?);

-- name: DeleteCareerTopics :exec
DELETE FROM career_topics WHERE career_id = ?;

-- name: InsertCareerTopic :exec
INSERT INTO career_topics (career_id, topic_id, stage, position) VALUES (?, ?, ?, ?);
