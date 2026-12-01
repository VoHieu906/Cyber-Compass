package learning

//go:generate go tool oapi-codegen -config oapi-codegen.yaml openapi.yaml

import (
	"context"

	"github.com/go-chi/chi/v5"

	"cybercompass/internal/learning/apigen"
	pauth "cybercompass/internal/platform/auth"
	"cybercompass/internal/platform/httpx"
)

// Handler implements the generated contract (openapi.yaml).
type Handler struct{ svc *Service }

var _ apigen.StrictServerInterface = (*Handler)(nil)

func me(ctx context.Context) (uint64, error) {
	p, ok := pauth.From(ctx)
	if !ok {
		return 0, httpx.ErrUnauthorized
	}
	return p.UserID, nil
}

func (h *Handler) GetLesson(ctx context.Context, req apigen.GetLessonRequestObject) (apigen.GetLessonResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	l, err := h.svc.Lesson(ctx, id, req.Slug)
	if err != nil {
		return nil, err
	}
	return apigen.GetLesson200JSONResponse{Data: l}, nil
}

func (h *Handler) StartLesson(ctx context.Context, req apigen.StartLessonRequestObject) (apigen.StartLessonResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	p, err := h.svc.Start(ctx, id, req.Slug)
	if err != nil {
		return nil, err
	}
	return apigen.StartLesson200JSONResponse{Data: p}, nil
}

func (h *Handler) CompleteLesson(ctx context.Context, req apigen.CompleteLessonRequestObject) (apigen.CompleteLessonResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	p, err := h.svc.Complete(ctx, id, req.Slug, req.Body.TimeSpentSeconds)
	if err != nil {
		return nil, err
	}
	return apigen.CompleteLesson200JSONResponse{Data: p}, nil
}

func (h *Handler) GetExercise(ctx context.Context, req apigen.GetExerciseRequestObject) (apigen.GetExerciseResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	e, err := h.svc.Exercise(ctx, id, req.Slug)
	if err != nil {
		return nil, err
	}
	return apigen.GetExercise200JSONResponse{Data: e}, nil
}

func (h *Handler) SubmitExercise(ctx context.Context, req apigen.SubmitExerciseRequestObject) (apigen.SubmitExerciseResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	answers := make([]Answer, len(req.Body.Answers))
	for i, a := range req.Body.Answers {
		answers[i] = Answer{QuestionID: uint64(a.QuestionId)} //nolint:gosec // minimum 1 in the spec
		if r, err := a.Response.Get(); err == nil {
			answers[i].Response = r
		}
	}
	seconds := 0
	if req.Body.TimeSpentSeconds != nil {
		seconds = *req.Body.TimeSpentSeconds
	}
	attempt, err := h.svc.Submit(ctx, id, req.Slug, answers, seconds)
	if err != nil {
		return nil, err
	}
	r, err := h.svc.Result(ctx, id, attempt)
	if err != nil {
		return nil, err
	}
	return apigen.SubmitExercise201JSONResponse{Data: r}, nil
}

func (h *Handler) GetExerciseAttempt(ctx context.Context, req apigen.GetExerciseAttemptRequestObject) (apigen.GetExerciseAttemptResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	r, err := h.svc.Result(ctx, id, uint64(req.Id)) //nolint:gosec // minimum 1 in the spec
	if err != nil {
		return nil, err
	}
	return apigen.GetExerciseAttempt200JSONResponse{Data: r}, nil
}

// Mount adds the module's routes to r.
func Mount(r chi.Router, svc *Service) {
	strict := apigen.NewStrictHandlerWithOptions(&Handler{svc: svc}, nil, apigen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpx.WriteBadRequest,
		ResponseErrorHandlerFunc: httpx.WriteError,
	})
	apigen.HandlerWithOptions(strict, apigen.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.WriteBadRequest})
}
