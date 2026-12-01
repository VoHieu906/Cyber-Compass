-- The personal roadmap and the knowledge map (ARCHITECTURE §6.2 and §6.3). learning_paths and
-- learning_path_nodes are roadmap's; topics, lessons, careers and domains are the content module's;
-- lesson progress and exercise attempts are learning's.

-- name: GoalOf :one
SELECT career_id, weekly_minutes FROM learning_goals WHERE user_id = ?;

-- name: PublishedCareer :one
SELECT id, slug, title FROM careers WHERE id = ? AND is_published = 1;

-- name: CareerTemplate :many
SELECT topic_id, stage FROM career_topics WHERE career_id = ? ORDER BY stage, position, topic_id;

-- name: AllTopics :many
-- Every topic with how many lessons a learner may see, and its domain.
SELECT t.id, t.slug, t.title, t.summary, t.level, t.domain_id, d.slug AS domain_slug, d.name AS domain_name, d.position AS domain_position,
  (SELECT COUNT(*) FROM topic_lessons tl
     JOIN lessons l ON l.id = tl.lesson_id
     JOIN course_chapters ch ON ch.id = l.course_chapter_id
     JOIN courses co ON co.id = ch.course_id
   WHERE tl.topic_id = t.id AND l.status = 'published' AND co.is_published = 1) AS visible_lessons
FROM topics t JOIN domains d ON d.id = t.domain_id
ORDER BY t.level, t.id;

-- name: AllPrerequisites :many
SELECT topic_id, prerequisite_topic_id FROM topic_prerequisites ORDER BY topic_id, prerequisite_topic_id;

-- name: VisibleTopicLessons :many
-- The lessons a learner may see in each topic, in the topic's order.
SELECT tl.topic_id, l.id AS lesson_id, l.slug, l.title, l.summary, l.estimated_minutes, tl.is_required
FROM topic_lessons tl
JOIN lessons l ON l.id = tl.lesson_id
JOIN course_chapters ch ON ch.id = l.course_chapter_id
JOIN courses co ON co.id = ch.course_id
WHERE l.status = 'published' AND co.is_published = 1
ORDER BY tl.topic_id, tl.position, l.id;

-- name: LessonProgressOf :many
SELECT lesson_id, status FROM lesson_progress WHERE user_id = ?;

-- name: ExerciseStates :many
-- Lessons with an exercise that has an active question, and whether the learner passed it.
SELECT e.lesson_id, EXISTS (SELECT 1 FROM exercise_attempts a WHERE a.exercise_id = e.id AND a.user_id = ? AND a.passed = 1) AS passed
FROM exercises e
WHERE EXISTS (SELECT 1 FROM exercise_questions q WHERE q.exercise_id = e.id AND q.is_archived = 0);

-- name: LockLearner :one
-- Serialises generating a roadmap for the same learner.
SELECT id FROM users WHERE id = ? FOR UPDATE;

-- name: ArchiveActivePaths :exec
UPDATE learning_paths SET status = 'archived', updated_at = NOW() WHERE user_id = ? AND status = 'active';

-- name: MaxVersion :one
SELECT CAST(COALESCE(MAX(version), 0) AS SIGNED) FROM learning_paths WHERE user_id = ?;

-- name: InsertPath :execlastid
INSERT INTO learning_paths (user_id, career_id, assessment_attempt_id, version, status, generated_at, created_at, updated_at)
VALUES (?, ?, ?, ?, 'active', NOW(), NOW(), NOW());

-- name: InsertNode :exec
INSERT INTO learning_path_nodes (learning_path_id, topic_id, stage, position, recommendation, reason_key, reason_params, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, NOW(), NOW());

-- name: ActivePath :one
SELECT p.id, p.version, p.status, p.generated_at, p.career_id, p.assessment_attempt_id, c.slug AS career_slug, c.title AS career_title
FROM learning_paths p JOIN careers c ON c.id = p.career_id
WHERE p.user_id = ? AND p.status = 'active';

-- name: PathByID :one
SELECT p.id, p.version, p.status, p.generated_at, p.career_id, p.assessment_attempt_id, c.slug AS career_slug, c.title AS career_title
FROM learning_paths p JOIN careers c ON c.id = p.career_id WHERE p.id = ?;

-- name: PathNodes :many
SELECT topic_id, stage, position, recommendation, reason_key, reason_params
FROM learning_path_nodes WHERE learning_path_id = ? ORDER BY stage, position, id;

-- name: PathAttempt :one
SELECT id, score_percent, submitted_at FROM assessment_attempts WHERE id = ?;

-- name: PathVersions :many
SELECT p.id, p.version, p.status, p.generated_at, c.slug AS career_slug, c.title AS career_title,
  a.score_percent AS assessment_score,
  (SELECT COUNT(*) FROM learning_path_nodes n WHERE n.learning_path_id = p.id) AS topic_count
FROM learning_paths p JOIN careers c ON c.id = p.career_id
LEFT JOIN assessment_attempts a ON a.id = p.assessment_attempt_id
WHERE p.user_id = ? ORDER BY p.version DESC;

-- name: ActivePathTopics :many
SELECT n.topic_id FROM learning_path_nodes n JOIN learning_paths p ON p.id = n.learning_path_id
WHERE p.user_id = ? AND p.status = 'active';

-- name: AllDomains :many
SELECT id, slug, name FROM domains ORDER BY position, id;
