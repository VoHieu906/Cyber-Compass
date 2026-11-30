package learning

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"cybercompass/contracts"
	"cybercompass/internal/platform/jsonschema"
	"cybercompass/internal/platform/yamlx"
	"cybercompass/testkit"
)

const sectionUUID = "11111111-2222-4333-8444-555555555555"

// lesson inserts a lesson with one section, as the content import would (this module cannot use it).
func lesson(t *testing.T, db *sql.DB, slug string) {
	t.Helper()
	for _, stmt := range []string{
		`INSERT IGNORE INTO domains (slug, name, description, position, created_at, updated_at) VALUES ('ex-domain', 'D', 'D', 0, NOW(), NOW())`,
		`INSERT IGNORE INTO courses (domain_id, slug, title, summary, description, difficulty, objectives, is_published, created_at, updated_at)
		 SELECT id, 'ex-course', 'C', 'C', 'C', 1, '[]', 1, NOW(), NOW() FROM domains WHERE slug = 'ex-domain'`,
		`INSERT IGNORE INTO course_chapters (course_id, title, position, created_at, updated_at) SELECT id, 'Ch', 1, NOW(), NOW() FROM courses WHERE slug = 'ex-course'`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO lessons (course_chapter_id, slug, title, summary, objectives, key_takeaways, resources, estimated_minutes, position, status, created_at, updated_at)
		SELECT ch.id, ?, 'L', 'L', '[]', '[]', '[]', 5, (SELECT COUNT(*) + 1 FROM lessons), 'published', NOW(), NOW()
		FROM course_chapters ch JOIN courses c ON c.id = ch.course_id WHERE c.slug = 'ex-course'`, slug); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO lesson_sections (uuid, lesson_id, position, type, heading, payload, created_at, updated_at)
		SELECT ?, id, 1, 'prose', 'Theory', '{"text": "T"}', NOW(), NOW() FROM lessons WHERE slug = ?`, sectionUUID, slug); err != nil {
		t.Fatal(err)
	}
}

func exercises(questions string) fstest.MapFS {
	return fstest.MapFS{"exercises/x.yaml": {Data: []byte("exercises:\n  - lesson: ex-a\n    questions:\n" + questions)}}
}

const trueFalse = `      - key: tf
        type: true_false
        prompt: Is it?
        answer: true
        explanation: Yes.
        section: theory
`

const ordering = `      - key: order
        type: ordering
        prompt: Put in order.
        items: [one, two, three, four]
        explanation: That order.
        section: theory
`

func loader(t *testing.T) (*ExerciseLoader, *sql.DB) {
	t.Helper()
	db := testkit.NewDB(t)
	return NewExerciseLoader(db, jsonschema.NewSet(contracts.FS), func(slug, key string) string {
		if slug == "ex-a" && key == "theory" {
			return sectionUUID
		}
		return "00000000-0000-4000-8000-000000000000"
	}), db
}

func TestLoadsArchivesAndRefuses(t *testing.T) {
	l, db := loader(t)
	lesson(t, db, "ex-a")
	ctx := context.Background()

	report, err := l.Load(ctx, exercises(trueFalse+ordering))
	if err != nil || report.Questions != 2 || report.Exercises != 1 {
		t.Fatalf("%v %+v", err, report)
	}
	var payload string
	if err := db.QueryRow("SELECT payload FROM exercise_questions WHERE `key` = 'order'").Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if strings.Index(payload, `"one"`) < strings.Index(payload, `"two"`) && strings.Index(payload, `"two"`) < strings.Index(payload, `"three"`) {
		t.Errorf("ordering items are stored in the right order: %s", payload)
	}

	// A question that leaves the file is archived, never deleted.
	report, err = l.Load(ctx, exercises(trueFalse))
	if err != nil || len(report.Archived) != 1 || report.Archived[0] != "ex-a/order" {
		t.Fatalf("%v %+v", err, report)
	}

	// The same key twice, and a section that is not in the lesson, are refused with their place.
	_, err = l.Load(ctx, exercises(trueFalse+trueFalse))
	var problems yamlx.Problems
	if !errors.As(err, &problems) || !strings.Contains(err.Error(), "used twice") || !strings.Contains(err.Error(), "exercises/x.yaml:") {
		t.Fatalf("got %v", err)
	}
	_, err = l.Load(ctx, exercises(strings.Replace(trueFalse, "section: theory", "section: elsewhere", 1)))
	if err == nil || !strings.Contains(err.Error(), "does not exist in this lesson") {
		t.Fatalf("got %v", err)
	}

	// With no exercise files at all, every active question is archived.
	report, err = l.Load(ctx, fstest.MapFS{})
	if err != nil || len(report.Archived) != 1 || report.Archived[0] != "ex-a/tf" {
		t.Fatalf("%v %+v", err, report)
	}
}
