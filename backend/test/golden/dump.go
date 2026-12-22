// Package golden holds the golden tests of the content import: the rows the importer writes from
// the YAML content files (and the labs) are dumped with ids replaced by natural keys (slugs, UUIDs,
// keys and positions) and compared with testdata/content.golden.json. Run
// `go test ./test/golden -update` after an intended change to the content files or the importer,
// and review the diff of the golden file. Timestamps other than publication dates are left out;
// JSON columns are compared by value (MySQL keeps 2.0 and 2 apart, JSON does not); a stored
// image's byte size is left out (its path, size in pixels and alt text are compared).
package golden

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

// Tables are dumped in this order, each by its query (natural keys first, rows sorted by them).
var Tables = []struct {
	Name, Query string
	JSON        []string // columns holding JSON
}{
	{"domains", `SELECT slug, name, description, position FROM domains ORDER BY slug`, nil},
	{"skills", `SELECT s.slug, d.slug AS domain, s.name FROM skills s JOIN domains d ON d.id = s.domain_id ORDER BY s.slug`, nil},
	{"courses", `SELECT c.slug, d.slug AS domain, c.title, c.summary, c.description, c.difficulty, c.thumbnail_path, c.objectives, c.is_published, c.published_at
		FROM courses c JOIN domains d ON d.id = c.domain_id ORDER BY c.slug`, []string{"objectives"}},
	{"course_prerequisites", `SELECT c.slug AS course, p.slug AS prerequisite FROM course_prerequisites x
		JOIN courses c ON c.id = x.course_id JOIN courses p ON p.id = x.prerequisite_course_id ORDER BY c.slug, p.slug`, nil},
	{"course_skills", `SELECT c.slug AS course, s.slug AS skill FROM course_skills x JOIN courses c ON c.id = x.course_id
		JOIN skills s ON s.id = x.skill_id ORDER BY c.slug, s.slug`, nil},
	{"course_chapters", `SELECT c.slug AS course, ch.position, ch.title FROM course_chapters ch JOIN courses c ON c.id = ch.course_id ORDER BY c.slug, ch.position`, nil},
	{"lessons", `SELECT l.slug, c.slug AS course, ch.position AS chapter, l.position, l.title, l.summary, l.objectives, l.key_takeaways, l.resources,
		l.estimated_minutes, l.status, l.published_at, l.created_by, l.updated_by
		FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id JOIN courses c ON c.id = ch.course_id ORDER BY l.slug`,
		[]string{"objectives", "key_takeaways", "resources"}},
	{"lesson_sections", `SELECT s.uuid, l.slug AS lesson, s.position, s.type, s.heading, s.heading_level, s.payload, s.sources
		FROM lesson_sections s JOIN lessons l ON l.id = s.lesson_id ORDER BY s.uuid`, []string{"payload", "sources"}},
	{"lesson_architectures", `SELECT l.slug AS lesson, a.architecture FROM lesson_architectures a JOIN lessons l ON l.id = a.lesson_id ORDER BY l.slug`,
		[]string{"architecture"}},
	{"course_graphs", `SELECT c.slug AS course, g.graph, g.lock_version, g.updated_by FROM course_graphs g JOIN courses c ON c.id = g.course_id ORDER BY c.slug`,
		[]string{"graph"}},
	{"topics", `SELECT t.slug, d.slug AS domain, t.title, t.summary, t.level FROM topics t JOIN domains d ON d.id = t.domain_id ORDER BY t.slug`, nil},
	{"topic_prerequisites", `SELECT t.slug AS topic, p.slug AS prerequisite FROM topic_prerequisites x JOIN topics t ON t.id = x.topic_id
		JOIN topics p ON p.id = x.prerequisite_topic_id ORDER BY t.slug, p.slug`, nil},
	{"topic_lessons", `SELECT t.slug AS topic, l.slug AS lesson, x.position, x.is_required FROM topic_lessons x JOIN topics t ON t.id = x.topic_id
		JOIN lessons l ON l.id = x.lesson_id ORDER BY t.slug, l.slug`, nil},
	{"careers", `SELECT slug, title, summary, description, responsibilities, is_published, position FROM careers ORDER BY slug`, []string{"responsibilities"}},
	{"career_domains", `SELECT c.slug AS career, d.slug AS domain, x.required_level FROM career_domains x JOIN careers c ON c.id = x.career_id
		JOIN domains d ON d.id = x.domain_id ORDER BY c.slug, d.slug`, nil},
	{"career_skills", `SELECT c.slug AS career, s.slug AS skill FROM career_skills x JOIN careers c ON c.id = x.career_id
		JOIN skills s ON s.id = x.skill_id ORDER BY c.slug, s.slug`, nil},
	{"career_topics", `SELECT c.slug AS career, t.slug AS topic, x.stage, x.position FROM career_topics x JOIN careers c ON c.id = x.career_id
		JOIN topics t ON t.id = x.topic_id ORDER BY c.slug, t.slug`, nil},
	{"posts", `SELECT slug, title, summary, cover, tags, estimated_minutes, status, published_at, created_by, updated_by FROM posts ORDER BY slug`, []string{"tags"}},
	{"post_sections", `SELECT s.uuid, p.slug AS post, s.position, s.type, s.heading, s.heading_level, s.payload, s.sources
		FROM post_sections s JOIN posts p ON p.id = s.post_id ORDER BY s.uuid`, []string{"payload", "sources"}},
	{"lesson_media", `SELECT uuid, path, source, alt, width, height, uploaded_by FROM lesson_media ORDER BY uuid`, nil},
	{"assessments", `SELECT slug, title, description, is_active, time_limit_minutes FROM assessments ORDER BY slug`, nil},
	{"assessment_questions", `SELECT a.slug AS assessment, q.` + "`key`" + `, d.slug AS domain, q.difficulty, q.prompt, q.code, q.explanation, q.position, q.is_archived
		FROM assessment_questions q JOIN assessments a ON a.id = q.assessment_id JOIN domains d ON d.id = q.domain_id ORDER BY a.slug, q.` + "`key`", nil},
	{"assessment_options", `SELECT a.slug AS assessment, q.` + "`key`" + ` AS question, o.position, o.label, o.is_correct
		FROM assessment_options o JOIN assessment_questions q ON q.id = o.assessment_question_id JOIN assessments a ON a.id = q.assessment_id
		ORDER BY a.slug, q.` + "`key`" + `, o.position`, nil},
	{"labs", `SELECT b.slug, d.slug AS domain, l.slug AS lesson, b.title, b.summary, b.briefing, b.engine, b.provider, b.status, b.scenario_version,
		b.lock_version, b.scenario, b.solutions, b.difficulty, b.estimated_minutes, b.position, b.is_archived, b.updated_by
		FROM labs b LEFT JOIN domains d ON d.id = b.domain_id LEFT JOIN lessons l ON l.id = b.lesson_id ORDER BY b.slug`, []string{"scenario", "solutions"}},
	{"exercises", `SELECT l.slug AS lesson, e.pass_percent FROM exercises e JOIN lessons l ON l.id = e.lesson_id ORDER BY l.slug`, nil},
	{"exercise_questions", `SELECT l.slug AS lesson, q.` + "`key`" + `, q.position, q.type, q.prompt, q.payload, q.answer, q.explanation, s.uuid AS section, q.is_archived
		FROM exercise_questions q JOIN exercises e ON e.id = q.exercise_id JOIN lessons l ON l.id = e.lesson_id
		LEFT JOIN lesson_sections s ON s.id = q.lesson_section_id ORDER BY l.slug, q.` + "`key`", []string{"payload", "answer"}},
}

// Dump reads every table of Tables from db.
func Dump(ctx context.Context, db *sql.DB) (map[string][]map[string]any, error) {
	out := map[string][]map[string]any{}
	for _, t := range Tables {
		rows, err := db.QueryContext(ctx, t.Query)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", t.Name, err)
		}
		list, err := scan(rows, t.JSON)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", t.Name, err)
		}
		out[t.Name] = list
	}
	return out, nil
}

func scan(rows *sql.Rows, jsonColumns []string) ([]map[string]any, error) {
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	isJSON := map[string]bool{}
	for _, c := range jsonColumns {
		isJSON[c] = true
	}
	list := []map[string]any{}
	for rows.Next() {
		values := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := map[string]any{}
		for i, c := range cols {
			row[c], err = value(values[i], isJSON[c])
			if err != nil {
				return nil, fmt.Errorf("%s: %w", c, err)
			}
		}
		list = append(list, row)
	}
	return list, rows.Err()
}

// value turns a scanned column into a comparable value: text, a number, a UTC timestamp, nil, or
// for JSON columns the decoded document with every number as float64.
func value(v any, isJSON bool) (any, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case []byte:
		if isJSON {
			var doc any
			if err := json.Unmarshal(x, &doc); err != nil {
				return nil, err
			}
			return doc, nil // encoding/json decodes every number as float64
		}
		return string(x), nil
	case time.Time:
		return x.UTC().Format(time.RFC3339), nil
	case int64:
		return float64(x), nil
	case uint64:
		return float64(x), nil
	case float64:
		return x, nil
	}
	return fmt.Sprint(v), nil
}
