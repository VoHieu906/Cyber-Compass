package search

//go:generate go tool oapi-codegen -config oapi-codegen.yaml openapi.yaml

import (
	"context"

	"github.com/go-chi/chi/v5"

	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/search/apigen"
)

// Handler implements the generated contract (openapi.yaml).
type Handler struct{ svc *Service }

var _ apigen.StrictServerInterface = (*Handler)(nil)

func (h *Handler) Search(ctx context.Context, req apigen.SearchRequestObject) (apigen.SearchResponseObject, error) {
	r, err := h.svc.Search(ctx, req.Params.Q)
	if err != nil {
		return nil, err
	}
	return apigen.Search200JSONResponse{Data: r}, nil
}

// Mount adds the module's routes to r.
func Mount(r chi.Router, svc *Service) {
	strict := apigen.NewStrictHandlerWithOptions(&Handler{svc: svc}, nil, apigen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpx.WriteBadRequest,
		ResponseErrorHandlerFunc: httpx.WriteError,
	})
	apigen.HandlerWithOptions(strict, apigen.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.WriteBadRequest})
}
