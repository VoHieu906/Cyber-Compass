package assessment

//go:generate go tool oapi-codegen -config oapi-codegen.yaml openapi.yaml

import (
	"context"

	"github.com/go-chi/chi/v5"

	"cybercompass/internal/assessment/apigen"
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

func (h *Handler) GetActiveAssessment(ctx context.Context, _ apigen.GetActiveAssessmentRequestObject) (apigen.GetActiveAssessmentResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	a, err := h.svc.Active(ctx, id)
	if err != nil {
		return nil, err
	}
	return apigen.GetActiveAssessment200JSONResponse{Data: a}, nil
}

func (h *Handler) StartAttempt(ctx context.Context, req apigen.StartAttemptRequestObject) (apigen.StartAttemptResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	a, created, err := h.svc.Start(ctx, id, req.Slug)
	if err != nil {
		return nil, err
	}
	if created {
		return apigen.StartAttempt201JSONResponse{Data: a}, nil
	}
	return apigen.StartAttempt200JSONResponse{Data: a}, nil
}

func (h *Handler) ListAttempts(ctx context.Context, req apigen.ListAttemptsRequestObject) (apigen.ListAttemptsResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	page, per := 1, 20
	if req.Params.Page != nil {
		page = *req.Params.Page
	}
	if req.Params.PerPage != nil {
		per = *req.Params.PerPage
	}
	list, meta, err := h.svc.History(ctx, id, page, per)
	if err != nil {
		return nil, err
	}
	return apigen.ListAttempts200JSONResponse{Data: list, Meta: meta}, nil
}

func (h *Handler) GetAttempt(ctx context.Context, req apigen.GetAttemptRequestObject) (apigen.GetAttemptResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	a, err := h.svc.Attempt(ctx, id, uint64(req.Id)) //nolint:gosec // minimum 1 in the spec
	if err != nil {
		return nil, err
	}
	return apigen.GetAttempt200JSONResponse{Data: a}, nil
}

func (h *Handler) SaveAnswer(ctx context.Context, req apigen.SaveAnswerRequestObject) (apigen.SaveAnswerResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	var option *uint64
	if v, err := req.Body.OptionId.Get(); err == nil {
		o := uint64(v) //nolint:gosec // minimum 1 in the spec
		option = &o
	}
	saved, err := h.svc.Save(ctx, id, uint64(req.Id), uint64(req.QuestionId), option) //nolint:gosec // minimum 1 in the spec
	if err != nil {
		return nil, err
	}
	return apigen.SaveAnswer200JSONResponse{Data: saved}, nil
}

func (h *Handler) SubmitAttempt(ctx context.Context, req apigen.SubmitAttemptRequestObject) (apigen.SubmitAttemptResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	r, err := h.svc.Submit(ctx, id, uint64(req.Id)) //nolint:gosec // minimum 1 in the spec
	if err != nil {
		return nil, err
	}
	return apigen.SubmitAttempt200JSONResponse{Data: r}, nil
}

func (h *Handler) GetResult(ctx context.Context, req apigen.GetResultRequestObject) (apigen.GetResultResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	r, err := h.svc.Result(ctx, id, uint64(req.Id)) //nolint:gosec // minimum 1 in the spec
	if err != nil {
		return nil, err
	}
	return apigen.GetResult200JSONResponse{Data: r}, nil
}

// Mount adds the module's routes to r.
func Mount(r chi.Router, svc *Service) {
	strict := apigen.NewStrictHandlerWithOptions(&Handler{svc: svc}, nil, apigen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpx.WriteBadRequest,
		ResponseErrorHandlerFunc: httpx.WriteError,
	})
	apigen.HandlerWithOptions(strict, apigen.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.WriteBadRequest})
}
