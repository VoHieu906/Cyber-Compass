-- Career paths (careers, their domains, skills and roadmap topics belong to the content module;
-- careers only reads them).

-- name: ListCareers :many
SELECT c.id, c.slug, c.title, c.summary,
  (SELECT COUNT(*) FROM career_topics ct WHERE ct.career_id = c.id) AS topic_count
FROM careers c WHERE c.is_published = 1 ORDER BY c.position, c.id;

-- name: CareerDomainsOfPublished :many
-- Every published career's domains, most required first.
SELECT cd.career_id, d.id AS domain_id, d.slug, d.name, cd.required_level
FROM career_domains cd
JOIN careers c ON c.id = cd.career_id AND c.is_published = 1
JOIN domains d ON d.id = cd.domain_id
ORDER BY cd.career_id, cd.required_level DESC, d.id;

-- name: PublishedCareerBySlug :one
SELECT c.id, c.slug, c.title, c.summary, c.description, c.responsibilities,
  (SELECT COUNT(*) FROM career_topics ct WHERE ct.career_id = c.id) AS topic_count
FROM careers c WHERE c.slug = ? AND c.is_published = 1;

-- name: CareerSkills :many
SELECT s.slug, s.name FROM career_skills cs JOIN skills s ON s.id = cs.skill_id
WHERE cs.career_id = ? ORDER BY cs.skill_id;

-- name: CareerTopics :many
-- The roadmap template in stage then position order. lesson_count is the lessons a learner may
-- see: published lessons of a published course.
SELECT t.id, t.slug, t.title, t.summary, d.slug AS domain_slug, d.name AS domain_name, ct.stage,
  (SELECT COUNT(*) FROM topic_lessons tl
     JOIN lessons l ON l.id = tl.lesson_id
     JOIN course_chapters ch ON ch.id = l.course_chapter_id
     JOIN courses co ON co.id = ch.course_id
   WHERE tl.topic_id = t.id AND l.status = 'published' AND co.is_published = 1) AS lesson_count
FROM career_topics ct
JOIN topics t ON t.id = ct.topic_id
JOIN domains d ON d.id = t.domain_id
WHERE ct.career_id = ?
ORDER BY ct.stage, ct.position, t.id;

-- name: TopicRequirements :many
-- The slugs of the topics each topic of a career requires.
SELECT tp.topic_id, p.slug
FROM topic_prerequisites tp
JOIN topics p ON p.id = tp.prerequisite_topic_id
JOIN career_topics ct ON ct.topic_id = tp.topic_id
WHERE ct.career_id = ?
ORDER BY tp.topic_id, p.id;
