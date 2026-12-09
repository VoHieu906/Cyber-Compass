// Package assessment owns the initial assessment: the question bank (D24) and, from F8 Phase 5,
// attempts and scoring.
package assessment

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"

	"cybercompass/internal/assessment/store"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/jsonschema"
	"cybercompass/internal/platform/texts"
	"cybercompass/internal/platform/yamlx"
)

type bankFile struct {
	Assessment struct {
		Slug             string `yaml:"slug"`
		Title            string `yaml:"title"`
		Description      string `yaml:"description"`
		TimeLimitMinutes *int   `yaml:"time_limit_minutes"`
	} `yaml:"assessment"`
	Questions []struct {
		Key          string   `yaml:"key"`
		Domain       string   `yaml:"domain"`
		Difficulty   int      `yaml:"difficulty"`
		Prompt       string   `yaml:"prompt"`
		Code         *string  `yaml:"code"`
		CodeLanguage *string  `yaml:"code_language"`
		Options      []string `yaml:"options"`
		Answer       int      `yaml:"answer"`
		Explanation  string   `yaml:"explanation"`
	} `yaml:"questions"`
}

// BankLoader loads content/assessment.yaml: questions are upserted by
// key, a question that leaves the file is archived, an answered question keeps its number of
// options, and the loaded assessment becomes the only active one.
type BankLoader struct {
	db      *sql.DB
	schemas *jsonschema.Set
}

func NewBankLoader(db *sql.DB, schemas *jsonschema.Set) *BankLoader {
	return &BankLoader{db: db, schemas: schemas}
}

// BankReport says what a load did.
type BankReport struct {
	Assessment string
	Questions  int
	Archived   []string
}

func (l *BankLoader) Load(ctx context.Context, fsys fs.FS) (*BankReport, error) {
	var f bankFile
	file, err := yamlx.Read(fsys, "assessment.yaml", l.schemas, "content/assessment.schema.json", &f)
	if err != nil {
		return nil, err
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	q := store.New(tx)
	rows, err := q.DomainIDs(ctx)
	if err != nil {
		return nil, err
	}
	domains := map[string]uint64{}
	for _, r := range rows {
		domains[r.Slug] = r.ID
	}
	var issues []httpx.Issue
	blank := func(path, value string) {
		if texts.Blank(value) {
			issues = append(issues, httpx.Issue{Path: path, Code: "required", Message: "This can not be blank."})
		}
	}
	blank("assessment.slug", f.Assessment.Slug)
	blank("assessment.title", f.Assessment.Title)
	blank("assessment.description", f.Assessment.Description)
	seen := map[string]bool{}
	for i, question := range f.Questions {
		at := fmt.Sprintf("questions.%d", i)
		blank(at+".prompt", question.Prompt)
		blank(at+".explanation", question.Explanation)
		if question.Code != nil {
			blank(at+".code", *question.Code)
		}
		if question.CodeLanguage != nil && question.Code == nil {
			issues = append(issues, httpx.Issue{Path: at + ".code_language", Code: "no_code", Message: "A code language needs a code snippet."})
		}
		for j, o := range question.Options {
			blank(fmt.Sprintf("%s.options.%d", at, j), o)
		}
		if _, ok := domains[question.Domain]; !ok {
			issues = append(issues, httpx.Issue{Path: at + ".domain", Code: "unknown_domain", Message: "Unknown domain " + question.Domain + "."})
		}
		if seen[question.Key] {
			issues = append(issues, httpx.Issue{Path: at + ".key", Code: "duplicate_key", Message: "Duplicate question key."})
		}
		seen[question.Key] = true
		labels := map[string]bool{}
		for _, o := range question.Options {
			labels[o] = true
		}
		if len(labels) != len(question.Options) {
			issues = append(issues, httpx.Issue{Path: at + ".options", Code: "unique_items", Message: "Options must be different from each other."})
		}
		if question.Answer >= len(question.Options) {
			issues = append(issues, httpx.Issue{Path: at + ".answer", Code: "maximum", Message: "Answer must be the index of one of its options."})
		}
	}
	if len(issues) > 0 {
		return nil, file.Locate(issues)
	}

	a := f.Assessment
	limit := sql.NullInt16{}
	if a.TimeLimitMinutes != nil {
		limit = sql.NullInt16{Int16: int16(*a.TimeLimitMinutes), Valid: true} //nolint:gosec // minutes
	}
	if err := q.UpsertAssessment(ctx, store.UpsertAssessmentParams{Slug: a.Slug, Title: a.Title, Description: a.Description, TimeLimitMinutes: limit}); err != nil {
		return nil, err
	}
	id, err := q.AssessmentIDBySlug(ctx, a.Slug)
	if err != nil {
		return nil, err
	}
	report := &BankReport{Assessment: a.Slug}
	keep := map[string]bool{}
	for i, question := range f.Questions {
		keep[question.Key] = true
		code, codeLanguage := sql.NullString{}, sql.NullString{}
		if question.Code != nil {
			code = sql.NullString{String: *question.Code, Valid: true}
		}
		if question.CodeLanguage != nil {
			codeLanguage = sql.NullString{String: *question.CodeLanguage, Valid: true}
		}
		if err := q.UpsertQuestion(ctx, store.UpsertQuestionParams{
			AssessmentID: id, DomainID: domains[question.Domain], Key: question.Key, Difficulty: uint8(question.Difficulty), //nolint:gosec // 1 to 3
			Prompt: question.Prompt, Code: code, CodeLanguage: codeLanguage, Explanation: question.Explanation, Position: uint16(i + 1), //nolint:gosec // few questions
		}); err != nil {
			return nil, err
		}
		qid, err := q.QuestionIDByKey(ctx, store.QuestionIDByKeyParams{AssessmentID: id, Key: question.Key})
		if err != nil {
			return nil, err
		}
		if err := syncOptions(ctx, q, qid, question.Key, question.Options, question.Answer); err != nil {
			return nil, err
		}
		report.Questions++
	}
	active, err := q.ActiveQuestionKeys(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, row := range active {
		if !keep[row.Key] {
			if err := q.ArchiveQuestion(ctx, row.ID); err != nil {
				return nil, err
			}
			report.Archived = append(report.Archived, row.Key)
		}
	}
	// Only one assessment is offered at a time.
	if err := q.DeactivateOtherAssessments(ctx, id); err != nil {
		return nil, err
	}
	return report, tx.Commit()
}

func syncOptions(ctx context.Context, q *store.Queries, questionID uint64, key string, labels []string, answer int) error {
	count, err := q.OptionCount(ctx, questionID)
	if err != nil {
		return err
	}
	if count > 0 && int(count) != len(labels) {
		answered, err := q.QuestionAnswered(ctx, questionID)
		if err != nil {
			return err
		}
		if answered {
			return errors.New("question " + key + " has been answered, so its number of options cannot change: give the changed question a new key")
		}
	}
	for i, label := range labels {
		if err := q.UpsertOption(ctx, store.UpsertOptionParams{AssessmentQuestionID: questionID, Label: label, IsCorrect: i == answer, Position: uint8(i + 1)}); err != nil { //nolint:gosec // at most 6 options
			return err
		}
	}
	return q.DeleteOptionsAfter(ctx, store.DeleteOptionsAfterParams{AssessmentQuestionID: questionID, Position: uint8(len(labels))}) //nolint:gosec // see above
}
