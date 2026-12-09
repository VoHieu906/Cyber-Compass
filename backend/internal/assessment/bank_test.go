package assessment

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"testing/fstest"

	"cybercompass/contracts"
	"cybercompass/internal/platform/jsonschema"
	"cybercompass/testkit"
)

func bank(slug string, questions ...string) fstest.MapFS {
	return fstest.MapFS{"assessment.yaml": {Data: []byte("assessment:\n  slug: " + slug + "\n  title: T\n  description: D\nquestions:\n" + strings.Join(questions, ""))}}
}

func question(key, prompt string, options ...string) string {
	return "  - key: " + key + "\n    domain: bank-domain\n    difficulty: 1\n    prompt: \"" + prompt + "\"\n    options: [" + strings.Join(options, ", ") + "]\n    answer: 0\n    explanation: E\n"
}

func TestBankLoader(t *testing.T) {
	db := testkit.NewDB(t)
	if _, err := db.Exec(`INSERT INTO domains (slug, name, description, position, created_at, updated_at) VALUES ('bank-domain', 'D', 'D', 0, NOW(), NOW())`); err != nil {
		t.Fatal(err)
	}
	l := NewBankLoader(db, jsonschema.NewSet(contracts.FS))
	ctx := context.Background()

	if _, err := l.Load(ctx, bank("first", question("q1", "P", "a", "b"))); err != nil {
		t.Fatal(err)
	}
	report, err := l.Load(ctx, bank("second", question("q1", "P", "a", "b"), question("q2", "P", "a", "b", "c")))
	if err != nil || report.Questions != 2 {
		t.Fatalf("%v %+v", err, report)
	}
	var active int
	if err := db.QueryRow(`SELECT COUNT(*) FROM assessments WHERE is_active = 1`).Scan(&active); err != nil || active != 1 {
		t.Fatalf("%d active assessments (%v): only one is offered at a time", active, err)
	}

	report, err = l.Load(ctx, bank("second", question("q2", "P", "a", "b", "c")))
	if err != nil || len(report.Archived) != 1 || report.Archived[0] != "q1" {
		t.Fatalf("%v %+v", err, report)
	}

	// An answered question keeps its number of options.
	for _, stmt := range []string{
		`INSERT INTO users (name, email, password, role, created_at, updated_at) VALUES ('L', 'bank@example.test', 'x', 'learner', NOW(), NOW())`,
		`INSERT INTO assessment_attempts (user_id, assessment_id, started_at, created_at, updated_at)
		 SELECT u.id, a.id, NOW(), NOW(), NOW() FROM users u, assessments a WHERE u.email = 'bank@example.test' AND a.slug = 'second'`,
		`INSERT INTO assessment_answers (assessment_attempt_id, assessment_question_id, position, created_at, updated_at)
		 SELECT t.id, q.id, 1, NOW(), NOW() FROM assessment_attempts t, assessment_questions q WHERE q.` + "`key`" + ` = 'q2'`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := l.Load(ctx, bank("second", question("q2", "P", "a", "b"))); err == nil || !strings.Contains(err.Error(), "has been answered") {
		t.Fatalf("got %v", err)
	}

	// A prompt of spaces is blank.
	if _, err := l.Load(ctx, bank("second", question("q2", "   ", "a", "b", "c"))); err == nil || !strings.Contains(err.Error(), "blank") {
		t.Fatalf("got %v", err)
	}

	// A code language is stored with its snippet, needs one, and keeps to the schema's pattern.
	withCode := func(extra string) string {
		return question("q2", "P", "a", "b", "c") + "    code: ls -la\n" + extra
	}
	if _, err := l.Load(ctx, bank("third", withCode("    code_language: bash\n"))); err != nil {
		t.Fatal(err)
	}
	var lang sql.NullString
	if err := db.QueryRow("SELECT code_language FROM assessment_questions WHERE `key` = 'q2' AND assessment_id = (SELECT id FROM assessments WHERE slug = 'third')").Scan(&lang); err != nil || lang.String != "bash" {
		t.Fatalf("%v %v", lang, err)
	}
	if _, err := l.Load(ctx, bank("third", question("q2", "P", "a", "b", "c")+"    code_language: bash\n")); err == nil || !strings.Contains(err.Error(), "needs a code snippet") {
		t.Fatalf("got %v", err)
	}
	if _, err := l.Load(ctx, bank("third", withCode("    code_language: Bash Script\n"))); err == nil {
		t.Fatal("a language the schema does not allow was accepted")
	}
}
