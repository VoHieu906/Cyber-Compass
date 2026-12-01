package roadmap

//go:generate go tool oapi-codegen -config oapi-codegen.yaml openapi.yaml

import (
	"context"

	"github.com/go-chi/chi/v5"
	"github.com/oapi-codegen/nullable"

	pauth "cybercompass/internal/platform/auth"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/roadmap/apigen"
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

func (h *Handler) GetLearningPath(ctx context.Context, _ apigen.GetLearningPathRequestObject) (apigen.GetLearningPathResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	p, err := h.svc.Path(ctx, id)
	if err != nil {
		return nil, err
	}
	var data nullable.Nullable[apigen.Path]
	if p == nil {
		data.SetNull()
	} else {
		data = nullable.NewNullableWithValue(*p)
	}
	return apigen.GetLearningPath200JSONResponse{Data: data}, nil
}

func (h *Handler) GenerateLearningPath(ctx context.Context, _ apigen.GenerateLearningPathRequestObject) (apigen.GenerateLearningPathResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	p, err := h.svc.Generate(ctx, id)
	if err != nil {
		return nil, err
	}
	return apigen.GenerateLearningPath201JSONResponse{Data: p}, nil
}

func (h *Handler) ListLearningPaths(ctx context.Context, _ apigen.ListLearningPathsRequestObject) (apigen.ListLearningPathsResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	v, err := h.svc.Versions(ctx, id)
	if err != nil {
		return nil, err
	}
	return apigen.ListLearningPaths200JSONResponse{Data: v}, nil
}

func (h *Handler) GetKnowledgeMap(ctx context.Context, _ apigen.GetKnowledgeMapRequestObject) (apigen.GetKnowledgeMapResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	m, err := h.svc.KnowledgeMap(ctx, id)
	if err != nil {
		return nil, err
	}
	return apigen.GetKnowledgeMap200JSONResponse{Data: m}, nil
}

// Mount adds the module's routes to r.
func Mount(r chi.Router, svc *Service) {
	strict := apigen.NewStrictHandlerWithOptions(&Handler{svc: svc}, nil, apigen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpx.WriteBadRequest,
		ResponseErrorHandlerFunc: httpx.WriteError,
	})
	apigen.HandlerWithOptions(strict, apigen.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.WriteBadRequest})
}
