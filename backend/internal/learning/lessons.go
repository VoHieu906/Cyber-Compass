package learning

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/oapi-codegen/nullable"

	"cybercompass/internal/learning/apigen"
	"cybercompass/internal/learning/questiontypes"
	"cybercompass/internal/learning/store"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/shared/events"
)

// MaxSecondsPerVisit caps the study time one call reports, so a tab left open overnight does not
// count as study (ARCHITECTURE §6.4).
const MaxSecondsPerVisit = 4 * 60 * 60

// Service is reading lessons, recording progress in them and lesson exercises.
type Service struct {
	db          *sql.DB
	q           *store.Queries
	sections    Sections
	enrollments Enrollments
	labs        PracticeLabs
	events      Publisher
	now         func() time.Time
	// resultFailure is set by tests to make building the result fail.
	resultFailure func() error
}

// New builds the service.
func New(db *sql.DB, sections Sections, enrollments Enrollments, labs PracticeLabs, events Publisher) *Service {
	return &Service{db: db, q: store.New(db), sections: sections, enrollments: enrollments, labs: labs, events: events, now: time.Now}
}

func capSeconds(s int) int { return min(max(s, 0), MaxSecondsPerVisit) }

func textList(raw json.RawMessage) []string {
	var out []string
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		out = []string{}
	}
	return out
}

func (s *Service) visible(ctx context.Context, slug string) (store.VisibleLessonRow, error) {
	l, err := s.q.VisibleLesson(ctx, slug)
	if errors.Is(err, sql.ErrNoRows) {
		return l, httpx.ErrNotFound
	}
	return l, err
}

func (s *Service) progress(ctx context.Context, userID, lessonID uint64) (apigen.LessonProgress, error) {
	return progressOf(ctx, s.q, userID, lessonID)
}

func progressOf(ctx context.Context, q *store.Queries, userID, lessonID uint64) (apigen.LessonProgress, error) {
	p := apigen.LessonProgress{Status: "not_started"}
	p.CompletedAt.SetNull()
	row, err := q.ProgressOf(ctx, store.ProgressOfParams{UserID: userID, LessonID: lessonID})
	if errors.Is(err, sql.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	p.Status = apigen.ProgressStatus(row.Status)
	if row.CompletedAt.Valid {
		p.CompletedAt = nullable.NewNullableWithValue(row.CompletedAt.Time)
	}
	return p, nil
}

// exercise is the lesson's exercise, or ok false when it has none (no exercise, or no active
// question).
func (s *Service) exercise(ctx context.Context, q *store.Queries, lessonID uint64) (store.ExerciseOfLessonRow, bool, error) {
	e, err := q.ExerciseOfLesson(ctx, lessonID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && e.QuestionCount == 0) {
		return e, false, nil
	}
	return e, err == nil, err
}

// Lesson is the lesson for reading.
func (s *Service) Lesson(ctx context.Context, userID uint64, slug string) (apigen.Lesson, error) {
	l, err := s.visible(ctx, slug)
	if err != nil {
		return apigen.Lesson{}, err
	}
	out := apigen.Lesson{
		Slug: l.Slug, Title: l.Title, Summary: l.Summary, EstimatedMinutes: int(l.EstimatedMinutes),
		Objectives: textList(l.Objectives), KeyTakeaways: textList(l.KeyTakeaways), Resources: []map[string]any{},
		Course:        apigen.LessonCourse{Slug: l.CourseSlug, Title: l.CourseTitle, Domain: l.DomainName},
		Chapter:       apigen.LessonChapter{Title: l.ChapterTitle, Position: int(l.ChapterPosition)},
		Prerequisites: []apigen.LessonLink{}, Labs: []apigen.LessonLink{},
	}
	_ = json.Unmarshal(l.Resources, &out.Resources)
	if out.Resources == nil {
		out.Resources = []map[string]any{}
	}
	if out.Sections, err = s.sections.LessonSections(ctx, l.ID); err != nil {
		return out, err
	}
	prereqs, err := s.q.CoursePrerequisites(ctx, l.CourseID)
	if err != nil {
		return out, err
	}
	for _, p := range prereqs {
		out.Prerequisites = append(out.Prerequisites, apigen.LessonLink{Slug: p.Slug, Title: p.Title})
	}
	ordered, err := s.q.CourseLessonsInOrder(ctx, l.CourseID)
	if err != nil {
		return out, err
	}
	out.Navigation.Total = len(ordered)
	out.Navigation.Previous.SetNull()
	out.Navigation.Next.SetNull()
	for i, o := range ordered {
		if o.ID != l.ID {
			continue
		}
		out.Navigation.Position = i + 1
		if i > 0 {
			out.Navigation.Previous = nullable.NewNullableWithValue(apigen.LessonLink{Slug: ordered[i-1].Slug, Title: ordered[i-1].Title})
		}
		if i+1 < len(ordered) {
			out.Navigation.Next = nullable.NewNullableWithValue(apigen.LessonLink{Slug: ordered[i+1].Slug, Title: ordered[i+1].Title})
		}
	}
	if out.Progress, err = s.progress(ctx, userID, l.ID); err != nil {
		return out, err
	}
	out.Exercise.SetNull()
	if e, ok, err := s.exercise(ctx, s.q, l.ID); err != nil {
		return out, err
	} else if ok {
		stats, err := s.q.AttemptStats(ctx, store.AttemptStatsParams{UserID: userID, ExerciseID: e.ID})
		if err != nil {
			return out, err
		}
		out.Exercise = nullable.NewNullableWithValue(apigen.ExerciseSummary{QuestionCount: int(e.QuestionCount), PassPercent: int(e.PassPercent), Passed: stats.Passed == 1})
	}
	if s.labs != nil {
		labs, err := s.labs(ctx, l.ID)
		if err != nil {
			return out, err
		}
		for _, lab := range labs {
			out.Labs = append(out.Labs, apigen.LessonLink{Slug: lab.Slug, Title: lab.Title})
		}
	}
	return out, nil
}

// Start marks the lesson started. Idempotent; only the first call raises LessonStarted.
func (s *Service) Start(ctx context.Context, userID uint64, slug string) (apigen.LessonProgress, error) {
	l, err := s.visible(ctx, slug)
	if err != nil {
		return apigen.LessonProgress{}, err
	}
	n, err := s.q.StartProgress(ctx, store.StartProgressParams{UserID: userID, LessonID: l.ID})
	if err != nil {
		return apigen.LessonProgress{}, err
	}
	if n == 1 {
		s.events.Publish(context.WithoutCancel(ctx), events.LessonStarted{UserID: userID, LessonID: l.ID, At: s.now()})
	}
	return s.progress(ctx, userID, l.ID)
}

// Complete marks the lesson read to the end (ARCHITECTURE §6.4, "Completing by reading").
func (s *Service) Complete(ctx context.Context, userID uint64, slug string, seconds int) (apigen.LessonProgress, error) {
	l, err := s.visible(ctx, slug)
	if err != nil {
		return apigen.LessonProgress{}, err
	}
	counted := capSeconds(seconds)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return apigen.LessonProgress{}, err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	created, first, err := s.complete(ctx, tx, userID, l.ID, counted, true)
	if err != nil {
		return apigen.LessonProgress{}, err
	}
	if err := tx.Commit(); err != nil {
		return apigen.LessonProgress{}, err
	}
	if err := s.afterCompletion(ctx, userID, l.ID, l.CourseID, counted, created, first); err != nil {
		return apigen.LessonProgress{}, err
	}
	return s.progress(ctx, userID, l.ID)
}

// complete records a completion in tx. It says whether this call created the progress row
// (the lesson was never started) and whether it was the first completion. checkExercise refuses a
// lesson whose exercise is not passed yet (a passing attempt completes it without the check).
func (s *Service) complete(ctx context.Context, tx *sql.Tx, userID, lessonID uint64, seconds int, checkExercise bool) (created, first bool, err error) {
	q := s.q.WithTx(tx)
	n, err := q.StartProgress(ctx, store.StartProgressParams{UserID: userID, LessonID: lessonID})
	if err != nil {
		return false, false, err
	}
	created = n == 1
	row, err := q.ProgressForUpdate(ctx, store.ProgressForUpdateParams{UserID: userID, LessonID: lessonID})
	if err != nil {
		return false, false, err
	}
	first = row.Status != store.LessonProgressStatusCompleted
	if first && checkExercise {
		if e, ok, err := s.exercise(ctx, q, lessonID); err != nil {
			return false, false, err
		} else if ok {
			stats, err := q.AttemptStats(ctx, store.AttemptStatsParams{UserID: userID, ExerciseID: e.ID})
			if err != nil {
				return false, false, err
			}
			if stats.Passed != 1 {
				return false, false, httpx.Validation(httpx.Issue{Path: "exercise", Code: "exercise_required", Message: "Pass the lesson exercise to complete this lesson."})
			}
		}
	}
	if err := q.CompleteProgress(ctx, store.CompleteProgressParams{Seconds: uint32(seconds), ID: row.ID}); err != nil { //nolint:gosec // capped at 4 hours
		return false, false, err
	}
	return created, first, nil
}

// afterCompletion runs once a completion is committed: the enrolment is stamped if the course is
// now finished (its own statement, so two lessons completed at once both see each other, §6.4
// step 3), then the events are raised. Events use a context that the client leaving cannot cancel:
// the action has happened, so its activity must be recorded.
func (s *Service) afterCompletion(ctx context.Context, userID, lessonID, courseID uint64, seconds int, created, first bool) error {
	if err := s.enrollments.CompleteIfFinished(ctx, userID, courseID); err != nil {
		return err
	}
	ctx = context.WithoutCancel(ctx)
	now := s.now()
	if created {
		s.events.Publish(ctx, events.LessonStarted{UserID: userID, LessonID: lessonID, At: now})
	}
	s.events.Publish(ctx, events.LessonCompleted{UserID: userID, LessonID: lessonID, Seconds: seconds, FirstTime: first, At: now})
	return nil
}

func sectionRef(uuid, heading sql.NullString) nullable.Nullable[apigen.SectionRef] {
	var out nullable.Nullable[apigen.SectionRef]
	if !uuid.Valid {
		out.SetNull()
		return out
	}
	ref := apigen.SectionRef{Id: uuid.String}
	if heading.Valid {
		ref.Heading = nullable.NewNullableWithValue(heading.String)
	} else {
		ref.Heading.SetNull()
	}
	return nullable.NewNullableWithValue(ref)
}

// object decodes a stored payload; true_false's stored `[]` is shown as `{}`.
func object(raw json.RawMessage) map[string]any {
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil || m == nil {
		return map[string]any{}
	}
	return m
}

// Exercise is the lesson's exercise without its answers.
func (s *Service) Exercise(ctx context.Context, userID uint64, slug string) (apigen.Exercise, error) {
	l, err := s.visible(ctx, slug)
	if err != nil {
		return apigen.Exercise{}, err
	}
	e, ok, err := s.exercise(ctx, s.q, l.ID)
	if err != nil {
		return apigen.Exercise{}, err
	}
	if !ok {
		return apigen.Exercise{}, httpx.ErrNotFound
	}
	rows, err := s.q.ActiveQuestions(ctx, e.ID)
	if err != nil {
		return apigen.Exercise{}, err
	}
	stats, err := s.q.AttemptStats(ctx, store.AttemptStatsParams{UserID: userID, ExerciseID: e.ID})
	if err != nil {
		return apigen.Exercise{}, err
	}
	out := apigen.Exercise{
		Lesson: apigen.LessonLink{Slug: l.Slug, Title: l.Title}, PassPercent: int(e.PassPercent), QuestionCount: len(rows),
		Questions: make([]apigen.Question, len(rows)), Passed: stats.Passed == 1, AttemptCount: int(stats.Attempts),
	}
	if stats.Best >= 0 {
		out.BestScore = nullable.NewNullableWithValue(int(stats.Best))
	} else {
		out.BestScore.SetNull()
	}
	for i, r := range rows {
		out.Questions[i] = apigen.Question{
			Id: int(r.ID), Position: int(r.Position), Type: apigen.QuestionType(r.Type), Prompt: r.Prompt, //nolint:gosec // an auto-increment id
			Payload: object(r.Payload), Section: sectionRef(r.SectionUuid, r.SectionHeading),
		}
	}
	return out, nil
}

// Answer is one answer of a submitted attempt; a nil Response is unanswered.
type Answer struct {
	QuestionID uint64
	Response   any
}

// Submit scores an attempt (ARCHITECTURE §6.4, "An exercise attempt") and returns its result.
// The result is built inside the transaction, before the commit: if building it fails, nothing is
// stored, no event is raised and a retry is safe.
func (s *Service) Submit(ctx context.Context, userID uint64, slug string, answers []Answer, seconds int) (apigen.Result, error) {
	l, err := s.visible(ctx, slug)
	if err != nil {
		return apigen.Result{}, err
	}
	e, ok, err := s.exercise(ctx, s.q, l.ID)
	if err != nil {
		return apigen.Result{}, err
	}
	if !ok {
		return apigen.Result{}, httpx.ErrNotFound
	}
	questions, err := s.q.ActiveQuestions(ctx, e.ID)
	if err != nil {
		return apigen.Result{}, err
	}
	byID := map[uint64]store.ActiveQuestionsRow{}
	for _, q := range questions {
		byID[q.ID] = q
	}

	// Shape first: nothing is written when any answer is wrong.
	responses := map[uint64]any{}
	var issues []httpx.Issue
	for i, a := range answers {
		q, known := byID[a.QuestionID]
		_, twice := responses[a.QuestionID]
		switch {
		case !known:
			issues = append(issues, httpx.Issue{Path: fmt.Sprintf("answers.%d.question_id", i), Code: "invalid", Message: "This question is not part of the exercise."})
		case twice:
			issues = append(issues, httpx.Issue{Path: fmt.Sprintf("answers.%d.question_id", i), Code: "distinct", Message: "Each question can be answered once."})
		default:
			if msg := questiontypes.ResponseError(q.Type, object(q.Payload), a.Response); msg != "" {
				issues = append(issues, httpx.Issue{Path: fmt.Sprintf("answers.%d.response", i), Code: "invalid", Message: msg})
			} else {
				responses[a.QuestionID] = a.Response
			}
		}
	}
	if len(issues) > 0 {
		return apigen.Result{}, httpx.Validation(issues...)
	}

	correct := 0
	graded := make([]bool, len(questions))
	for i, q := range questions {
		var answer map[string]any
		_ = json.Unmarshal(q.Answer, &answer)
		graded[i] = questiontypes.IsCorrect(q.Type, answer, responses[q.ID])
		if graded[i] {
			correct++
		}
	}
	score := questiontypes.Score(correct, len(questions))
	passed := score >= int(e.PassPercent)
	counted := capSeconds(seconds)
	now := s.now()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return apigen.Result{}, err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	q := s.q.WithTx(tx)
	id, err := q.InsertAttempt(ctx, store.InsertAttemptParams{
		UserID: userID, ExerciseID: e.ID, ScorePercent: uint8(score), Passed: passed, //nolint:gosec // 0 to 100
		TimeSpentSeconds: uint32(counted), SubmittedAt: now.UTC().Truncate(time.Second), //nolint:gosec // capped at 4 hours
	})
	if err != nil {
		return apigen.Result{}, err
	}
	for i, qu := range questions {
		var raw json.RawMessage
		if r := responses[qu.ID]; r != nil {
			if raw, err = json.Marshal(r); err != nil {
				return apigen.Result{}, err
			}
		}
		if err := q.InsertAnswer(ctx, store.InsertAnswerParams{ExerciseAttemptID: uint64(id), ExerciseQuestionID: qu.ID, Response: raw, IsCorrect: graded[i]}); err != nil { //nolint:gosec // an auto-increment id
			return apigen.Result{}, err
		}
	}
	attempt := uint64(id) //nolint:gosec // an auto-increment id
	// A passing attempt completes the lesson; a failing one starts it if it was not started.
	var created, first bool
	if passed {
		if created, first, err = s.complete(ctx, tx, userID, l.ID, 0, false); err != nil {
			return apigen.Result{}, err
		}
	} else {
		n, err := q.StartProgress(ctx, store.StartProgressParams{UserID: userID, LessonID: l.ID})
		if err != nil {
			return apigen.Result{}, err
		}
		created = n == 1
	}
	// The result is built from what this transaction wrote, before anything is committed.
	if s.resultFailure != nil {
		if err := s.resultFailure(); err != nil {
			return apigen.Result{}, err
		}
	}
	result, err := s.result(ctx, q, userID, attempt)
	if err != nil {
		return apigen.Result{}, err
	}
	if err := tx.Commit(); err != nil {
		return apigen.Result{}, err
	}
	if passed {
		if err := s.afterCompletion(ctx, userID, l.ID, l.CourseID, 0, created, first); err != nil {
			return apigen.Result{}, err
		}
	} else if created {
		s.events.Publish(context.WithoutCancel(ctx), events.LessonStarted{UserID: userID, LessonID: l.ID, At: now})
	}
	s.events.Publish(context.WithoutCancel(ctx), events.ExerciseSubmitted{UserID: userID, AttemptID: attempt, LessonID: l.ID, Seconds: counted, Passed: passed, At: now})
	return result, nil
}
