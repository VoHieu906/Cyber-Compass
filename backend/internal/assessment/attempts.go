package assessment

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/oapi-codegen/nullable"

	"cybercompass/internal/assessment/apigen"
	"cybercompass/internal/assessment/scoring"
	"cybercompass/internal/assessment/store"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/httpx/apicommon"
	"cybercompass/internal/shared/events"
)

// Interests is what the result needs from the profile module: the learner's areas of interest
// (domain slugs), which order the next steps inside a band.
type Interests interface {
	Interests(ctx context.Context, userID uint64) ([]string, error)
}

// Publisher raises domain events after a commit (platform/events.Bus).
type Publisher interface {
	Publish(ctx context.Context, event any)
}

// Service is the assessment use cases (ARCHITECTURE §6.1).
type Service struct {
	db        *sql.DB
	q         *store.Queries
	interests Interests
	events    Publisher
	now       func() time.Time
	// resultFailure is set by tests to make building the result fail.
	resultFailure func() error
}

// New builds the service.
func New(db *sql.DB, interests Interests, events Publisher) *Service {
	return &Service{db: db, q: store.New(db), interests: interests, events: events, now: time.Now}
}

func formula() apigen.Formula {
	w := map[string]int{}
	for d, points := range scoring.Weights {
		w[strconv.Itoa(d)] = points
	}
	return apigen.Formula{Weights: w, Unanswered: "incorrect", DevelopingFrom: scoring.DevelopingFrom, StrengthFrom: scoring.StrengthFrom}
}

func nullNum[T ~int](v sql.NullInt64) nullable.Nullable[T] {
	var n nullable.Nullable[T]
	if !v.Valid {
		n.SetNull()
		return n
	}
	return nullable.NewNullableWithValue(T(v.Int64))
}

func nullStr(v sql.NullString) nullable.Nullable[string] {
	var n nullable.Nullable[string]
	if !v.Valid {
		n.SetNull()
		return n
	}
	return nullable.NewNullableWithValue(v.String)
}

// Active is the active assessment with the learner's open attempt and latest result.
func (s *Service) Active(ctx context.Context, userID uint64) (apigen.ActiveAssessment, error) {
	a, err := s.q.ActiveAssessment(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return apigen.ActiveAssessment{}, httpx.ErrNotFound
	}
	if err != nil {
		return apigen.ActiveAssessment{}, err
	}
	counts, err := s.q.DomainQuestionCounts(ctx, a.ID)
	if err != nil {
		return apigen.ActiveAssessment{}, err
	}
	out := apigen.ActiveAssessment{
		Slug: a.Slug, Title: a.Title, Description: a.Description, Formula: formula(),
		Domains: make([]apigen.DomainQuestions, len(counts)),
	}
	if a.TimeLimitMinutes.Valid {
		out.TimeLimitMinutes = nullable.NewNullableWithValue(int(a.TimeLimitMinutes.Int16))
	} else {
		out.TimeLimitMinutes.SetNull()
	}
	for i, c := range counts {
		out.Domains[i] = apigen.DomainQuestions{Slug: c.Slug, Name: c.Name, QuestionCount: int(c.QuestionCount)}
		out.QuestionCount += int(c.QuestionCount)
	}
	out.OpenAttempt.SetNull()
	if id, err := s.q.OpenAttemptID(ctx, store.OpenAttemptIDParams{UserID: userID, AssessmentID: a.ID}); err == nil {
		answered, err := s.q.AnsweredCount(ctx, id)
		if err != nil {
			return out, err
		}
		total, err := s.q.CountDrawn(ctx, id)
		if err != nil {
			return out, err
		}
		out.OpenAttempt = nullable.NewNullableWithValue(apigen.OpenAttempt{Id: int(id), Answered: int(answered), Total: int(total)}) //nolint:gosec // an auto-increment id
	} else if !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}
	out.LatestResult.SetNull()
	if l, err := s.q.LatestSubmitted(ctx, userID); err == nil {
		score := int(l.ScorePercent.Int16)
		out.LatestResult = nullable.NewNullableWithValue(apigen.LatestResult{Id: int(l.ID), Score: score, Band: apigen.Band(scoring.Band(score)), SubmittedAt: l.SubmittedAt.Time}) //nolint:gosec // an auto-increment id
	} else if !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}
	return out, nil
}

// Start starts an attempt or returns the learner's open one (created says which).
func (s *Service) Start(ctx context.Context, userID uint64, slug string) (a apigen.Attempt, created bool, err error) {
	as, err := s.q.AssessmentBySlug(ctx, slug)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !as.IsActive) {
		return a, false, httpx.ErrNotFound
	}
	if err != nil {
		return a, false, err
	}
	open := func() (uint64, bool, error) {
		id, err := s.q.OpenAttemptID(ctx, store.OpenAttemptIDParams{UserID: userID, AssessmentID: as.ID})
		if errors.Is(err, sql.ErrNoRows) {
			return 0, false, nil
		}
		return id, err == nil, err
	}
	id, found, err := open()
	if err != nil {
		return a, false, err
	}
	if !found {
		id, err = s.draw(ctx, userID, as.ID)
		var dup *mysql.MySQLError
		if errors.As(err, &dup) && (dup.Number == 1062 || dup.Number == 1213) { // a request racing this one created it first (duplicate key, or the deadlock between two such inserts)
			id, found, err = open()
			if err == nil && !found {
				err = errors.New("the open attempt vanished")
			}
		} else {
			created = err == nil
		}
		if err != nil {
			return a, false, err
		}
	}
	a, err = s.attempt(ctx, s.q, id)
	return a, created, err
}

// draw creates an attempt with the assessment's active questions as unanswered rows.
func (s *Service) draw(ctx context.Context, userID, assessmentID uint64) (uint64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	q := s.q.WithTx(tx)
	id, err := q.InsertAttempt(ctx, store.InsertAttemptParams{UserID: userID, AssessmentID: assessmentID})
	if err != nil {
		return 0, err
	}
	questions, err := q.ActiveQuestionIDs(ctx, assessmentID)
	if err != nil {
		return 0, err
	}
	if len(questions) == 0 { // nothing to take: no empty attempt that would score as a gap
		return 0, httpx.ErrNotFound
	}
	for i, qid := range questions {
		if err := q.InsertDrawnQuestion(ctx, store.InsertDrawnQuestionParams{AssessmentAttemptID: uint64(id), AssessmentQuestionID: qid, Position: uint16(i + 1)}); err != nil { //nolint:gosec // an auto-increment id; a bank has dozens of questions
			return 0, err
		}
	}
	return uint64(id), tx.Commit() //nolint:gosec // an auto-increment id
}

// owned is the learner's own attempt; anyone else's is 404.
func (s *Service) owned(ctx context.Context, q *store.Queries, userID, id uint64) (store.AttemptByIDRow, error) {
	a, err := q.AttemptByID(ctx, id)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && a.UserID != userID) {
		return a, httpx.ErrNotFound
	}
	return a, err
}

// Attempt is the learner's attempt with its questions and no answer key.
func (s *Service) Attempt(ctx context.Context, userID, id uint64) (apigen.Attempt, error) {
	if _, err := s.owned(ctx, s.q, userID, id); err != nil {
		return apigen.Attempt{}, err
	}
	return s.attempt(ctx, s.q, id)
}

func (s *Service) attempt(ctx context.Context, q *store.Queries, id uint64) (apigen.Attempt, error) {
	a, err := q.AttemptByID(ctx, id)
	if err != nil {
		return apigen.Attempt{}, err
	}
	qs, err := q.AttemptQuestions(ctx, id)
	if err != nil {
		return apigen.Attempt{}, err
	}
	opts, err := q.AttemptOptions(ctx, id)
	if err != nil {
		return apigen.Attempt{}, err
	}
	byQuestion := map[uint64][]apigen.Option{}
	for _, o := range opts {
		byQuestion[o.QuestionID] = append(byQuestion[o.QuestionID], apigen.Option{Id: int(o.ID), Label: o.Label}) //nolint:gosec // an auto-increment id
	}
	out := apigen.Attempt{
		Id: int(a.ID), Assessment: apigen.AssessmentRef{Slug: a.AssessmentSlug, Title: a.AssessmentTitle}, //nolint:gosec // an auto-increment id
		StartedAt: a.StartedAt, Total: len(qs), Status: "in_progress", Questions: make([]apigen.AttemptQuestion, len(qs)),
	}
	out.SubmittedAt.SetNull()
	if a.SubmittedAt.Valid {
		out.Status = "submitted"
		out.SubmittedAt = nullable.NewNullableWithValue(a.SubmittedAt.Time)
	}
	for i, r := range qs {
		if r.AssessmentOptionID.Valid {
			out.Answered++
		}
		out.Questions[i] = apigen.AttemptQuestion{
			Id: int(r.ID), Position: int(r.Position), Domain: apicommon.DomainRef{Slug: r.DomainSlug, Name: r.DomainName}, //nolint:gosec // an auto-increment id
			Difficulty: apigen.AttemptQuestionDifficulty(r.Difficulty), Prompt: r.Prompt, Code: nullStr(r.Code),
			Options: orEmpty(byQuestion[r.ID]), SelectedOptionId: nullNum[int](r.AssessmentOptionID),
		}
	}
	return out, nil
}

func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func conflict(msg string) *httpx.Problem {
	return httpx.NewProblem(409, httpx.Issue{Path: "attempt", Code: "already_submitted", Message: msg})
}

// Save stores one answer (nil clears it). Saves and submission are serialised by the attempt's row
// lock, so no answer lands after scoring.
func (s *Service) Save(ctx context.Context, userID, id, questionID uint64, option *uint64) (apigen.SavedAnswer, error) {
	if _, err := s.owned(ctx, s.q, userID, id); err != nil {
		return apigen.SavedAnswer{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return apigen.SavedAnswer{}, err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	q := s.q.WithTx(tx)
	locked, err := q.LockAttempt(ctx, id)
	if err != nil {
		return apigen.SavedAnswer{}, err
	}
	if locked.SubmittedAt.Valid {
		return apigen.SavedAnswer{}, conflict("This attempt has already been submitted.")
	}
	answer, err := q.AnswerOfAttempt(ctx, store.AnswerOfAttemptParams{AssessmentAttemptID: id, AssessmentQuestionID: questionID})
	if errors.Is(err, sql.ErrNoRows) {
		return apigen.SavedAnswer{}, httpx.ErrNotFound
	}
	if err != nil {
		return apigen.SavedAnswer{}, err
	}
	if option != nil {
		ok, err := q.OptionBelongsToQuestion(ctx, store.OptionBelongsToQuestionParams{ID: *option, AssessmentQuestionID: questionID})
		if err != nil {
			return apigen.SavedAnswer{}, err
		}
		if ok == 0 {
			return apigen.SavedAnswer{}, httpx.Validation(httpx.Issue{Path: "option_id", Code: "invalid", Message: "Choose one of the options for this question."})
		}
	}
	chosen := sql.NullInt64{}
	if option != nil {
		chosen = sql.NullInt64{Int64: int64(*option), Valid: true} //nolint:gosec // an auto-increment id
	}
	if err := q.SetAnswer(ctx, store.SetAnswerParams{AssessmentOptionID: chosen, ID: answer}); err != nil {
		return apigen.SavedAnswer{}, err
	}
	answered, err := q.AnsweredCount(ctx, id)
	if err != nil {
		return apigen.SavedAnswer{}, err
	}
	if err := tx.Commit(); err != nil {
		return apigen.SavedAnswer{}, err
	}
	out := apigen.SavedAnswer{QuestionId: int(questionID), Answered: int(answered)} //nolint:gosec // an auto-increment id
	out.SelectedOptionId = nullNum[int](chosen)
	return out, nil
}

// Submit scores the attempt (§6.1, "An attempt"): marks every answer, stores the overall score and
// the time, builds the result inside the transaction and raises AssessmentSubmitted after the
// commit. If building the result fails nothing is stored.
func (s *Service) Submit(ctx context.Context, userID, id uint64) (apigen.AssessmentResult, error) {
	if _, err := s.owned(ctx, s.q, userID, id); err != nil {
		return apigen.AssessmentResult{}, err
	}
	interests, err := s.interests.Interests(ctx, userID) // before the transaction: it uses its own connection
	if err != nil {
		return apigen.AssessmentResult{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return apigen.AssessmentResult{}, err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	q := s.q.WithTx(tx)
	locked, err := q.LockAttempt(ctx, id)
	if err != nil {
		return apigen.AssessmentResult{}, err
	}
	if locked.SubmittedAt.Valid {
		return apigen.AssessmentResult{}, conflict("This attempt has already been submitted.")
	}
	if err := q.MarkAnswers(ctx, id); err != nil {
		return apigen.AssessmentResult{}, err
	}
	tally, err := q.ScoreTally(ctx, []uint64{id})
	if err != nil {
		return apigen.AssessmentResult{}, err
	}
	overall := scoring.Tally{}
	for _, r := range tally {
		overall = overall.Add(rowTally(r))
	}
	if err := q.FinishAttempt(ctx, store.FinishAttemptParams{ScorePercent: sql.NullInt16{Int16: int16(overall.Score()), Valid: true}, ID: id}); err != nil { //nolint:gosec // 0 to 100
		return apigen.AssessmentResult{}, err
	}
	if s.resultFailure != nil {
		if err := s.resultFailure(); err != nil {
			return apigen.AssessmentResult{}, err
		}
	}
	result, err := s.result(ctx, q, id, interests)
	if err != nil {
		return apigen.AssessmentResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return apigen.AssessmentResult{}, err
	}
	s.events.Publish(context.WithoutCancel(ctx), events.AssessmentSubmitted{UserID: userID, AttemptID: id, At: s.now()})
	return result, nil
}

// Result is the result of a submitted attempt; 409 while it is open.
func (s *Service) Result(ctx context.Context, userID, id uint64) (apigen.AssessmentResult, error) {
	a, err := s.owned(ctx, s.q, userID, id)
	if err != nil {
		return apigen.AssessmentResult{}, err
	}
	if !a.SubmittedAt.Valid {
		return apigen.AssessmentResult{}, httpx.NewProblem(409, httpx.Issue{Path: "attempt", Code: "not_submitted", Message: "This attempt has not been submitted yet."})
	}
	interests, err := s.interests.Interests(ctx, userID)
	if err != nil {
		return apigen.AssessmentResult{}, err
	}
	return s.result(ctx, s.q, id, interests)
}

func rowTally(r store.ScoreTallyRow) scoring.Tally {
	return scoring.Tally{Earned: int(r.Earned), Possible: int(r.Possible), Correct: int(r.Correct), Answered: int(r.Answered), Total: int(r.Total)}
}

func scoreRow(t scoring.Tally) apigen.ScoreRow {
	score := t.Score()
	return apigen.ScoreRow{Score: score, Band: apigen.Band(scoring.Band(score)), Earned: t.Earned, Possible: t.Possible, Correct: t.Correct, Answered: t.Answered, Total: t.Total}
}

// result builds the result of a scored attempt from q (the service's queries or the submitting
// transaction's). The key (correct option, explanation) is revealed only for wrong or unanswered
// questions (D26).
func (s *Service) result(ctx context.Context, q *store.Queries, id uint64, interests []string) (apigen.AssessmentResult, error) {
	a, err := q.AttemptByID(ctx, id)
	if err != nil {
		return apigen.AssessmentResult{}, err
	}
	tally, err := q.ScoreTally(ctx, []uint64{id})
	if err != nil {
		return apigen.AssessmentResult{}, err
	}
	out := apigen.AssessmentResult{
		Id: int(a.ID), Assessment: apigen.AssessmentRef{Slug: a.AssessmentSlug, Title: a.AssessmentTitle}, //nolint:gosec // an auto-increment id
		StartedAt: a.StartedAt, SubmittedAt: a.SubmittedAt.Time, Formula: formula(),
		Domains: make([]apigen.DomainScore, len(tally)), Strengths: []string{}, Gaps: []string{},
	}
	var overall scoring.Tally
	var candidates []scoring.Candidate
	scores := map[string]int{}
	names := map[string]string{}
	for i, r := range tally {
		t := rowTally(r)
		overall = overall.Add(t)
		row := scoreRow(t)
		out.Domains[i] = apigen.DomainScore{
			Domain: apicommon.DomainRef{Slug: r.DomainSlug, Name: r.DomainName}, Score: row.Score, Band: row.Band, Earned: row.Earned,
			Possible: row.Possible, Correct: row.Correct, Answered: row.Answered, Total: row.Total,
		}
		switch row.Band {
		case "strength":
			out.Strengths = append(out.Strengths, r.DomainSlug)
		case "gap":
			out.Gaps = append(out.Gaps, r.DomainSlug)
		}
		scores[r.DomainSlug], names[r.DomainSlug] = row.Score, r.DomainName
		candidates = append(candidates, scoring.Candidate{
			Slug: r.DomainSlug, Band: string(row.Band), Score: row.Score, Order: i,
			Interest: contains(interests, r.DomainSlug),
		})
	}
	out.Overall = scoreRow(overall)

	courses, err := q.IntroductoryCourses(ctx)
	if err != nil {
		return out, err
	}
	intro := map[string]store.IntroductoryCoursesRow{}
	for _, c := range courses {
		if _, ok := intro[c.DomainSlug]; !ok {
			intro[c.DomainSlug] = c
		}
	}
	out.NextSteps = []apigen.NextStep{}
	for _, d := range scoring.NextSteps(candidates, func(slug string) bool { _, ok := intro[slug]; return ok }) {
		c := intro[d.Slug]
		out.NextSteps = append(out.NextSteps, apigen.NextStep{
			Kind: "course", Reason: apigen.NextStepReason(d.Band), Score: d.Score,
			Domain: apicommon.DomainRef{Slug: d.Slug, Name: names[d.Slug]}, Course: apigen.CourseLink{Slug: c.Slug, Title: c.Title},
		})
	}

	out.Review, err = s.review(ctx, q, id)
	return out, err
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func (s *Service) review(ctx context.Context, q *store.Queries, id uint64) ([]apigen.ReviewItem, error) {
	rows, err := q.ReviewRows(ctx, id)
	if err != nil {
		return nil, err
	}
	keys, err := q.CorrectOptions(ctx, id)
	if err != nil {
		return nil, err
	}
	key := map[uint64]store.CorrectOptionsRow{}
	for _, k := range keys {
		key[k.QuestionID] = k
	}
	out := make([]apigen.ReviewItem, len(rows))
	for i, r := range rows {
		correct := r.IsCorrect
		item := apigen.ReviewItem{
			QuestionId: int(r.QuestionID), Position: int(r.Position), Domain: r.DomainSlug, Difficulty: apigen.ReviewItemDifficulty(r.Difficulty), //nolint:gosec // an auto-increment id
			Prompt: r.Prompt, Code: nullStr(r.Code), IsCorrect: correct,
		}
		item.YourOption.SetNull()
		if r.AssessmentOptionID.Valid {
			item.YourOption = nullable.NewNullableWithValue(apigen.Option{Id: int(r.AssessmentOptionID.Int64), Label: r.ChosenLabel.String})
		}
		item.CorrectOption.SetNull()
		item.Explanation.SetNull()
		if !correct { // D26: the key only for wrong or unanswered questions
			if k, ok := key[r.QuestionID]; ok {
				item.CorrectOption = nullable.NewNullableWithValue(apigen.Option{Id: int(k.ID), Label: k.Label}) //nolint:gosec // an auto-increment id
			}
			item.Explanation = nullable.NewNullableWithValue(r.Explanation)
		}
		out[i] = item
	}
	return out, nil
}

// History is the learner's submitted attempts, newest first, with their domain bands.
func (s *Service) History(ctx context.Context, userID uint64, page, perPage int) ([]apigen.AttemptSummary, apicommon.PageMeta, error) {
	total, err := s.q.CountSubmitted(ctx, userID)
	if err != nil {
		return nil, apicommon.PageMeta{}, err
	}
	rows, err := s.q.ListSubmitted(ctx, store.ListSubmittedParams{UserID: userID, Limit: int32(perPage), Offset: int32((page - 1) * perPage)}) //nolint:gosec // bounded by the spec
	if err != nil {
		return nil, apicommon.PageMeta{}, err
	}
	out := make([]apigen.AttemptSummary, len(rows))
	var ids []uint64
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	byAttempt := map[uint64][]apigen.DomainBand{}
	if len(ids) > 0 {
		tally, err := s.q.ScoreTally(ctx, ids)
		if err != nil {
			return nil, apicommon.PageMeta{}, err
		}
		for _, t := range tally {
			score := rowTally(t).Score()
			byAttempt[t.AttemptID] = append(byAttempt[t.AttemptID], apigen.DomainBand{Slug: t.DomainSlug, Score: score, Band: apigen.Band(scoring.Band(score))})
		}
	}
	for i, r := range rows {
		score := int(r.ScorePercent.Int16)
		out[i] = apigen.AttemptSummary{
			Id: int(r.ID), Assessment: apigen.AssessmentRef{Slug: r.AssessmentSlug, Title: r.AssessmentTitle}, //nolint:gosec // an auto-increment id
			SubmittedAt: r.SubmittedAt.Time, Score: score, Band: apigen.Band(scoring.Band(score)), Domains: orEmpty(byAttempt[r.ID]),
		}
	}
	meta := apicommon.PageMeta{Page: page, PerPage: perPage, Total: int(total), LastPage: max(1, (int(total)+perPage-1)/perPage)}
	return out, meta, nil
}

// DomainScore is a domain's score and band in an attempt.
type DomainScore struct {
	Score int
	Band  string
}

// Latest is the learner's latest submitted attempt and its domain scores (§6.1).
type Latest struct {
	AttemptID uint64
	Domains   map[string]DomainScore
}

// LatestScores returns the learner's latest submitted attempt, or nil before the first one. The
// roadmap and the knowledge map read it through an interface.
func (s *Service) LatestScores(ctx context.Context, userID uint64) (*Latest, error) {
	l, err := s.q.LatestSubmitted(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	tally, err := s.q.ScoreTally(ctx, []uint64{l.ID})
	if err != nil {
		return nil, err
	}
	out := &Latest{AttemptID: l.ID, Domains: map[string]DomainScore{}}
	for _, t := range tally {
		score := rowTally(t).Score()
		out.Domains[t.DomainSlug] = DomainScore{Score: score, Band: scoring.Band(score)}
	}
	return out, nil
}
