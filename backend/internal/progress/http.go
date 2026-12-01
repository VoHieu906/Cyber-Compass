package progress

//go:generate go tool oapi-codegen -config oapi-codegen.yaml openapi.yaml

import (
	"context"
	"strconv"

	"github.com/go-chi/chi/v5"

	pauth "cybercompass/internal/platform/auth"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/progress/apigen"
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

func (h *Handler) GetProgressSummary(ctx context.Context, _ apigen.GetProgressSummaryRequestObject) (apigen.GetProgressSummaryResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	d, err := h.svc.Summary(ctx, id)
	if err != nil {
		return nil, err
	}
	return apigen.GetProgressSummary200JSONResponse{Data: d}, nil
}

func (h *Handler) GetWeeklyActivity(ctx context.Context, req apigen.GetWeeklyActivityRequestObject) (apigen.GetWeeklyActivityResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	weeks := 12
	if req.Params.Range != nil { // the spec's pattern guarantees "<4 to 52>w"
		weeks, _ = strconv.Atoi((*req.Params.Range)[:len(*req.Params.Range)-1])
	}
	d, err := h.svc.Weekly(ctx, id, weeks)
	if err != nil {
		return nil, err
	}
	return apigen.GetWeeklyActivity200JSONResponse{Data: d}, nil
}

func (h *Handler) GetRecentActivity(ctx context.Context, _ apigen.GetRecentActivityRequestObject) (apigen.GetRecentActivityResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	d, err := h.svc.Recent(ctx, id)
	if err != nil {
		return nil, err
	}
	return apigen.GetRecentActivity200JSONResponse{Data: d}, nil
}

func (h *Handler) GetNextLessons(ctx context.Context, _ apigen.GetNextLessonsRequestObject) (apigen.GetNextLessonsResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	d, err := h.svc.Next(ctx, id)
	if err != nil {
		return nil, err
	}
	return apigen.GetNextLessons200JSONResponse{Data: d}, nil
}

func (h *Handler) GetCourseCompletion(ctx context.Context, _ apigen.GetCourseCompletionRequestObject) (apigen.GetCourseCompletionResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	d, err := h.svc.Courses(ctx, id)
	if err != nil {
		return nil, err
	}
	return apigen.GetCourseCompletion200JSONResponse{Data: d}, nil
}

// Mount adds the module's routes to r.
func Mount(r chi.Router, svc *Service) {
	strict := apigen.NewStrictHandlerWithOptions(&Handler{svc: svc}, nil, apigen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpx.WriteBadRequest,
		ResponseErrorHandlerFunc: httpx.WriteError,
	})
	apigen.HandlerWithOptions(strict, apigen.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.WriteBadRequest})
}
