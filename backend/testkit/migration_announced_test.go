package testkit

import (
	"context"
	"testing"

	"github.com/pressly/goose/v3"

	"cybercompass/migrations"
)

// ARCHITECTURE §6.5: what the migration counts as announced without a message.
func TestTheMigrationMarksLessonsPublishedBeforeAsAnnounced(t *testing.T) {
	db := NewExtraDB(t, "announced")
	ctx := context.Background()
	provider, err := goose.NewProvider(goose.DialectMySQL, db, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 5); err != nil {
		t.Fatal(err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO domains (id, slug, name, description, position) VALUES (1, 'd', 'D', '', 1)`)
	const past = "2026-01-01 00:00:00"
	cases := []struct {
		name            string
		courseLive      bool
		courseWasLive   any
		status          string
		lessonWasLive   any
		wantAnnouncedAt bool
	}{
		{"visible", true, past, "published", past, true},
		{"visible without dates", true, nil, "published", nil, true},
		{"archived after learners saw it", true, past, "archived", past, true},
		{"course unpublished again", false, past, "published", past, true},
		{"published in a course never published", false, nil, "published", past, false},
		{"a draft in a live course", true, past, "draft", nil, false},
	}
	for index, c := range cases {
		id := index + 1
		exec(`INSERT INTO courses (id, domain_id, slug, title, summary, description, difficulty, objectives, is_published, published_at) VALUES (?, 1, ?, 'C', '', '', 1, '[]', ?, ?)`,
			id, c.name, c.courseLive, c.courseWasLive)
		exec(`INSERT INTO course_chapters (id, course_id, title, position) VALUES (?, ?, 'Ch', 1)`, id, id)
		exec(`INSERT INTO lessons (id, course_chapter_id, slug, title, summary, objectives, key_takeaways, resources, estimated_minutes, position, status, published_at)
			VALUES (?, ?, ?, 'L', '', '[]', '[]', '[]', 5, 1, ?, ?)`, id, id, c.name, c.status, c.lessonWasLive)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	for index, c := range cases {
		var announced bool
		if err := db.QueryRow(`SELECT announced_at IS NOT NULL FROM lessons WHERE id = ?`, index+1).Scan(&announced); err != nil {
			t.Fatal(err)
		}
		if announced != c.wantAnnouncedAt {
			t.Errorf("%s: announced %v", c.name, announced)
		}
	}
}
