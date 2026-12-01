package careers

//go:generate go tool oapi-codegen -config oapi-codegen.yaml openapi.yaml

import (
	"context"

	"github.com/go-chi/chi/v5"

	"cybercompass/internal/careers/apigen"
	"cybercompass/internal/platform/httpx"
)

// Handler implements the generated contract (openapi.yaml).
type Handler struct{ svc *Service }

var _ apigen.StrictServerInterface = (*Handler)(nil)

func (h *Handler) ListCareers(ctx context.Context, _ apigen.ListCareersRequestObject) (apigen.ListCareersResponseObject, error) {
	c, err := h.svc.List(ctx)
	if err != nil {
		return nil, err
	}
	return apigen.ListCareers200JSONResponse{Data: c}, nil
}

func (h *Handler) GetCareer(ctx context.Context, req apigen.GetCareerRequestObject) (apigen.GetCareerResponseObject, error) {
	c, err := h.svc.Get(ctx, req.Slug)
	if err != nil {
		return nil, err
	}
	return apigen.GetCareer200JSONResponse{Data: c}, nil
}

// Mount adds the module's routes to r.
func Mount(r chi.Router, svc *Service) {
	strict := apigen.NewStrictHandlerWithOptions(&Handler{svc: svc}, nil, apigen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpx.WriteBadRequest,
		ResponseErrorHandlerFunc: httpx.WriteError,
	})
	apigen.HandlerWithOptions(strict, apigen.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.WriteBadRequest})
}
