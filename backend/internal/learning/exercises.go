// Package learning owns lessons as learners use them: lesson progress (from F8 Phase 4) and the
// graded exercises (D29 to D31). Lessons themselves are the content module's.
package learning

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"cybercompass/internal/learning/questiontypes"
	"cybercompass/internal/learning/store"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/jsonschema"
	"cybercompass/internal/platform/yamlx"
)

const defaultPassPercent = 70

type exercisesFile struct {
	Exercises []struct {
		Lesson      string           `yaml:"lesson"`
		PassPercent *int             `yaml:"pass_percent"`
		Questions   []map[string]any `yaml:"questions"`
	} `yaml:"exercises"`
}

// ExerciseLoader loads the exercises from content/exercises/*.yaml (ExerciseLoader in Laravel):
// questions are upserted by lesson and key, every question points at the section that teaches it,
// and questions that leave the files are archived, never deleted (D30).
type ExerciseLoader struct {
	db       *sql.DB
	schemas  *jsonschema.Set
	sections SectionUUIDs
}

func NewExerciseLoader(db *sql.DB, schemas *jsonschema.Set, sections SectionUUIDs) *ExerciseLoader {
	return &ExerciseLoader{db: db, schemas: schemas, sections: sections}
}

// ExerciseReport says what a load did.
type ExerciseReport struct {
	Exercises, Questions int
	Archived             []string // lesson/question keys
}

type exerciseEntry struct {
	file        yamlx.File
	index       int
	lesson      string
	passPercent int
	questions   []map[string]any
}

// Load validates every exercise file in fsys and writes them in one transaction.
func (l *ExerciseLoader) Load(ctx context.Context, fsys fs.FS) (*ExerciseReport, error) {
	names, err := fs.Glob(fsys, path.Join("exercises", "*.yaml"))
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	var entries []exerciseEntry
	var problems yamlx.Problems
	where := map[string]string{}
	for _, name := range names {
		var f exercisesFile
		file, err := yamlx.Read(fsys, name, l.schemas, "content/exercises.schema.json", &f)
		var ps yamlx.Problems
		if errors.As(err, &ps) {
			problems = append(problems, ps...)
			continue
		} else if err != nil {
			return nil, err
		}
		for i, e := range f.Exercises {
			if other, dup := where[e.Lesson]; dup {
				problems = append(problems, file.Locate([]httpx.Issue{{Path: fmt.Sprintf("exercises.%d.lesson", i), Code: "duplicate_lesson",
					Message: "Exercise for " + e.Lesson + " is also defined in " + other + "."}})...)
				continue
			}
			where[e.Lesson] = name
			pass := defaultPassPercent
			if e.PassPercent != nil {
				pass = *e.PassPercent
			}
			entries = append(entries, exerciseEntry{file: file, index: i, lesson: e.Lesson, passPercent: pass, questions: e.Questions})
		}
	}
	if len(problems) > 0 {
		return nil, problems
	}

	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	q := store.New(tx)
	sectionIDs, lessonIDs, err := l.validate(ctx, q, entries)
	if err != nil {
		return nil, err
	}
	report := &ExerciseReport{}
	var loaded []uint64
	for _, e := range entries {
		lessonID := lessonIDs[e.lesson]
		if err := q.UpsertExercise(ctx, store.UpsertExerciseParams{LessonID: lessonID, PassPercent: uint8(e.passPercent)}); err != nil { //nolint:gosec // 1 to 100
			return nil, err
		}
		exerciseID, err := q.ExerciseIDByLesson(ctx, lessonID)
		if err != nil {
			return nil, err
		}
		loaded = append(loaded, exerciseID)
		keep := map[string]bool{}
		for i, question := range e.questions {
			key := fmt.Sprint(question["key"])
			keep[key] = true
			ref := e.lesson + "/" + key
			existing, err := q.QuestionByKey(ctx, store.QuestionByKeyParams{ExerciseID: exerciseID, Key: key})
			if err == nil && existing.Type != question["type"] {
				answered, err := q.QuestionAnswered(ctx, existing.ID)
				if err != nil {
					return nil, err
				}
				if answered {
					return nil, fmt.Errorf("exercise question %s has been answered, so its type cannot change: give the changed question a new key", ref)
				}
			} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
			compiled := questiontypes.Compile(ref, question)
			payload, err := json.Marshal(compiled.Payload)
			if err != nil {
				return nil, err
			}
			answer, err := json.Marshal(compiled.Answer)
			if err != nil {
				return nil, err
			}
			if err := q.UpsertQuestion(ctx, store.UpsertQuestionParams{
				ExerciseID: exerciseID, Key: key, Position: uint16(i + 1), Type: fmt.Sprint(question["type"]), //nolint:gosec // few questions
				Prompt: fmt.Sprint(question["prompt"]), Payload: payload, Answer: answer, Explanation: fmt.Sprint(question["explanation"]),
				LessonSectionID: sql.NullInt64{Int64: int64(sectionIDs[ref]), Valid: true}, //nolint:gosec // auto-increment ids
			}); err != nil {
				return nil, err
			}
			report.Questions++
		}
		active, err := q.ActiveQuestionKeys(ctx, exerciseID)
		if err != nil {
			return nil, err
		}
		for _, a := range active {
			if !keep[a.Key] {
				if err := q.ArchiveQuestion(ctx, a.ID); err != nil {
					return nil, err
				}
				report.Archived = append(report.Archived, e.lesson+"/"+a.Key)
			}
		}
	}
	// Exercises whose lesson left the files keep their history; their questions are archived.
	if len(loaded) == 0 {
		loaded = []uint64{0} // no exercise loaded: every active question is outside (no id is 0)
	}
	outside, err := q.ActiveQuestionsOutside(ctx, loaded)
	if err != nil {
		return nil, err
	}
	for _, a := range outside {
		if err := q.ArchiveQuestion(ctx, a.ID); err != nil {
			return nil, err
		}
		report.Archived = append(report.Archived, a.Slug+"/"+a.Key)
	}
	report.Exercises = len(entries)
	return report, tx.Commit()
}

// validate checks every question and resolves the section each one points at.
func (l *ExerciseLoader) validate(ctx context.Context, q *store.Queries, entries []exerciseEntry) (map[string]uint64, map[string]uint64, error) {
	slugs := make([]string, len(entries))
	for i, e := range entries {
		slugs[i] = e.lesson
	}
	lessonIDs := map[string]uint64{}
	if len(slugs) > 0 {
		rows, err := q.LessonIDsBySlugs(ctx, slugs)
		if err != nil {
			return nil, nil, err
		}
		for _, r := range rows {
			lessonIDs[r.Slug] = r.ID
		}
	}
	type ref struct {
		uuid, named, path string
		lessonID          uint64
		file              yamlx.File
	}
	var problems yamlx.Problems
	refs := map[string]ref{}
	var order []string
	for _, e := range entries {
		base := fmt.Sprintf("exercises.%d", e.index)
		var issues []httpx.Issue
		lessonID, ok := lessonIDs[e.lesson]
		if !ok {
			problems = append(problems, e.file.Locate([]httpx.Issue{{Path: base + ".lesson", Code: "unknown_lesson", Message: "No lesson with this slug."}})...)
			continue
		}
		keys := map[string]bool{}
		for i, question := range e.questions {
			at := fmt.Sprintf("%s.questions.%d", base, i)
			if k := fmt.Sprint(question["key"]); keys[k] {
				issues = append(issues, httpx.Issue{Path: at + ".key", Code: "duplicate_key", Message: "This question key is used twice in the lesson."})
			} else {
				keys[k] = true
			}
			for _, field := range []string{"prompt", "explanation"} {
				if s, _ := question[field].(string); strings.Trim(s, " \t\n\r\x00\x0b") == "" {
					issues = append(issues, httpx.Issue{Path: at + "." + field, Code: "required", Message: field + " is required"})
				}
			}
			for _, m := range questiontypes.Validate(question) {
				issues = append(issues, httpx.Issue{Path: at, Code: "invalid", Message: m})
			}
			r := ref{lessonID: lessonID, file: e.file, path: at}
			if s, ok := question["section_uuid"].(string); ok {
				r.uuid, r.named = strings.ToLower(s), s
			} else if s, ok := question["section"].(string); ok {
				r.uuid, r.named = l.sections(e.lesson, s), s
			} else {
				issues = append(issues, httpx.Issue{Path: at, Code: "required",
					Message: "section (a section key) or section_uuid is required: every question points at the theory that teaches it"})
				continue
			}
			key := e.lesson + "/" + fmt.Sprint(question["key"])
			refs[key] = r
			order = append(order, key)
		}
		problems = append(problems, e.file.Locate(issues)...)
	}
	sectionIDs := map[string]uint64{}
	if len(order) > 0 {
		uuids := make([]string, 0, len(order))
		for _, k := range order {
			uuids = append(uuids, refs[k].uuid)
		}
		rows, err := q.SectionsByUUIDs(ctx, uuids)
		if err != nil {
			return nil, nil, err
		}
		found := map[string]store.SectionsByUUIDsRow{}
		for _, r := range rows {
			found[r.Uuid] = r
		}
		for _, k := range order {
			r := refs[k]
			s, ok := found[r.uuid]
			if !ok || s.LessonID != r.lessonID {
				problems = append(problems, r.file.Locate([]httpx.Issue{{Path: r.path, Code: "unknown_section",
					Message: fmt.Sprintf("Section %q does not exist in this lesson.", r.named)}})...)
				continue
			}
			sectionIDs[k] = s.ID
		}
	}
	if len(problems) > 0 {
		return nil, nil, problems
	}
	return sectionIDs, lessonIDs, nil
}
