package learning

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

// recorder is a Publisher that keeps what it was asked to raise.
type recorder struct{ got []any }

func (r *recorder) Publish(_ context.Context, e any) { r.got = append(r.got, e) }

type noEnrollments struct{}

func (noEnrollments) CompleteIfFinished(context.Context, uint64, uint64) error { return nil }

func count(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A retry after a failed submission must be safe (owner review of Phase 4): the result is built
// inside the transaction, before the commit, so when building it fails nothing is stored, no
// activity is written and no event is raised.
func TestAFailedResultRollsTheWholeAttemptBack(t *testing.T) {
	l, db := loader(t)
	if count(t, db, "SELECT COUNT(*) FROM lessons WHERE slug = 'ex-a'") == 0 { // the package shares one database
		lesson(t, db, "ex-a")
	}
	ctx := context.Background()
	if _, err := l.Load(ctx, exercises(trueFalse)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT IGNORE INTO users (name, email, password, role, created_at, updated_at) VALUES ('U', 'u@example.test', 'x', 'learner', NOW(), NOW())`); err != nil {
		t.Fatal(err)
	}
	var user, question uint64
	if err := db.QueryRow("SELECT id FROM users WHERE email = 'u@example.test'").Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT id FROM exercise_questions WHERE `key` = 'tf'").Scan(&question); err != nil {
		t.Fatal(err)
	}

	pub := &recorder{}
	svc := New(db, nil, noEnrollments{}, nil, pub)
	right := []Answer{{QuestionID: question, Response: map[string]any{"value": true}}}

	for name, answers := range map[string][]Answer{"a passing attempt": right, "a failing one": nil} {
		svc.resultFailure = func() error { return errors.New("the result could not be built") }
		if _, err := svc.Submit(ctx, user, "ex-a", answers, 30); err == nil {
			t.Fatalf("%s: the failure must reach the caller", name)
		}
		for table, query := range map[string]string{
			"exercise_attempts":        "SELECT COUNT(*) FROM exercise_attempts",
			"exercise_attempt_answers": "SELECT COUNT(*) FROM exercise_attempt_answers",
			"lesson_progress":          "SELECT COUNT(*) FROM lesson_progress",
			"learning_activities":      "SELECT COUNT(*) FROM learning_activities",
		} {
			if n := count(t, db, query); n != 0 {
				t.Errorf("%s: %s has %d rows after a rolled back attempt", name, table, n)
			}
		}
		if len(pub.got) != 0 {
			t.Fatalf("%s: events were raised: %+v", name, pub.got)
		}
	}

	// The retry works and stores exactly one attempt and raises its events.
	svc.resultFailure = nil
	result, err := svc.Submit(ctx, user, "ex-a", right, 30)
	if err != nil || !result.Passed || result.Score != 100 {
		t.Fatalf("%v %+v", err, result)
	}
	if n := count(t, db, "SELECT COUNT(*) FROM exercise_attempts"); n != 1 {
		t.Fatalf("one attempt: %d", n)
	}
	if len(pub.got) != 3 { // LessonStarted, LessonCompleted, ExerciseSubmitted
		t.Fatalf("events: %+v", pub.got)
	}
}
