package blog

//go:generate go tool oapi-codegen -config oapi-codegen.yaml openapi.yaml

import (
	"context"

	"github.com/go-chi/chi/v5"

	"cybercompass/internal/blog/apigen"
	"cybercompass/internal/platform/httpx"
)

// Handler implements the generated contract (openapi.yaml).
type Handler struct{ svc *Service }

var _ apigen.StrictServerInterface = (*Handler)(nil)

func (h *Handler) ListPosts(ctx context.Context, req apigen.ListPostsRequestObject) (apigen.ListPostsResponseObject, error) {
	posts, meta, tags, err := h.svc.List(ctx, req.Params)
	if err != nil {
		return nil, err
	}
	return apigen.ListPosts200JSONResponse{Data: posts, Meta: meta, Tags: tags}, nil
}

func (h *Handler) GetPost(ctx context.Context, req apigen.GetPostRequestObject) (apigen.GetPostResponseObject, error) {
	p, err := h.svc.Get(ctx, req.Slug)
	if err != nil {
		return nil, err
	}
	return apigen.GetPost200JSONResponse{Data: p}, nil
}

// Mount adds the module's routes to r.
func Mount(r chi.Router, svc *Service) {
	strict := apigen.NewStrictHandlerWithOptions(&Handler{svc: svc}, nil, apigen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpx.WriteBadRequest,
		ResponseErrorHandlerFunc: httpx.WriteError,
	})
	apigen.HandlerWithOptions(strict, apigen.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.WriteBadRequest})
}
