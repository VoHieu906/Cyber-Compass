package learning

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/oapi-codegen/nullable"

	"cybercompass/internal/learning/apigen"
	"cybercompass/internal/platform/httpx"
)

// Result is one of the learner's attempts with its result (D31): every question shows whether it
// was right and its explanation; a wrong one also shows the correct answer. Anyone else's attempt
// is 404.
func (s *Service) Result(ctx context.Context, userID, attemptID uint64) (apigen.Result, error) {
	a, err := s.q.AttemptByID(ctx, attemptID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && a.UserID != userID) {
		return apigen.Result{}, httpx.ErrNotFound
	}
	if err != nil {
		return apigen.Result{}, err
	}
	rows, err := s.q.AttemptAnswers(ctx, a.ID)
	if err != nil {
		return apigen.Result{}, err
	}
	progress, err := s.progress(ctx, userID, a.LessonID)
	if err != nil {
		return apigen.Result{}, err
	}
	out := apigen.Result{
		Id: int(a.ID), Lesson: apigen.LessonLink{Slug: a.LessonSlug, Title: a.LessonTitle}, //nolint:gosec // an auto-increment id
		Score: int(a.ScorePercent), Passed: a.Passed, PassPercent: int(a.PassPercent),
		Total: len(rows), SubmittedAt: a.SubmittedAt, LessonStatus: progress.Status,
		Questions: make([]apigen.ResultQuestion, len(rows)),
	}
	for i, r := range rows {
		q := apigen.ResultQuestion{
			Id: int(r.ID), Position: int(r.Position), Type: apigen.QuestionType(r.Type), Prompt: r.Prompt, //nolint:gosec // an auto-increment id
			Payload: object(r.Payload), Section: sectionRef(r.SectionUuid, r.SectionHeading),
			IsCorrect: r.IsCorrect, Explanation: r.Explanation,
		}
		var response map[string]any
		if len(r.Response) > 0 && json.Unmarshal(r.Response, &response) == nil && response != nil {
			q.Response = nullable.NewNullableWithValue(response)
		} else {
			q.Response.SetNull()
		}
		if r.IsCorrect {
			out.Correct++
			q.CorrectAnswer.SetNull()
		} else {
			q.CorrectAnswer = nullable.NewNullableWithValue(object(r.Answer))
		}
		out.Questions[i] = q
	}
	return out, nil
}
