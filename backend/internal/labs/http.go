package labs

//go:generate go tool oapi-codegen -config oapi-codegen.yaml openapi.yaml

import (
	"context"

	"github.com/go-chi/chi/v5"

	"cybercompass/internal/labs/apigen"
	pauth "cybercompass/internal/platform/auth"
	"cybercompass/internal/platform/httpx"
)

// Handler implements the generated contract (openapi.yaml).
type Handler struct {
	svc   *Service
	admin *Admin
}

var _ apigen.StrictServerInterface = (*Handler)(nil)

func me(ctx context.Context) (uint64, error) {
	p, ok := pauth.From(ctx)
	if !ok {
		return 0, httpx.ErrUnauthorized
	}
	return p.UserID, nil
}

func (h *Handler) ListLabs(ctx context.Context, req apigen.ListLabsRequestObject) (apigen.ListLabsResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	d, meta, err := h.svc.List(ctx, id, req.Params)
	if err != nil {
		return nil, err
	}
	return apigen.ListLabs200JSONResponse{Data: orEmpty(d), Meta: meta}, nil
}

func (h *Handler) GetLab(ctx context.Context, req apigen.GetLabRequestObject) (apigen.GetLabResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	d, err := h.svc.Detail(ctx, id, req.Slug)
	if err != nil {
		return nil, err
	}
	return apigen.GetLab200JSONResponse{Data: d}, nil
}

func (h *Handler) StartLab(ctx context.Context, req apigen.StartLabRequestObject) (apigen.StartLabResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	d, created, err := h.svc.Start(ctx, id, req.Slug)
	if err != nil {
		return nil, err
	}
	if created {
		return apigen.StartLab201JSONResponse{Data: d}, nil
	}
	return apigen.StartLab200JSONResponse{Data: d}, nil
}

func (h *Handler) ActInLab(ctx context.Context, req apigen.ActInLabRequestObject) (apigen.ActInLabResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	r, err := h.svc.Act(ctx, id, uint64(req.Id), uint32(req.Body.Version), req.Body.Action) //nolint:gosec // validated by the spec: 0 to 4294967295
	if err != nil {
		return nil, err
	}
	return apigen.ActInLab200JSONResponse{Data: r}, nil
}

func (h *Handler) LabNoticeSeen(ctx context.Context, req apigen.LabNoticeSeenRequestObject) (apigen.LabNoticeSeenResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.NoticeSeen(ctx, id, uint64(req.Id)); err != nil { //nolint:gosec // validated by the spec
		return nil, err
	}
	var out apigen.LabNoticeSeen200JSONResponse
	out.Data.Restarted = false
	return out, nil
}

func (h *Handler) ResetLab(ctx context.Context, req apigen.ResetLabRequestObject) (apigen.ResetLabResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	d, err := h.svc.Reset(ctx, id, uint64(req.Id), uint32(req.Body.Version)) //nolint:gosec // validated by the spec
	if err != nil {
		return nil, err
	}
	return apigen.ResetLab200JSONResponse{Data: d}, nil
}

// Mount adds the module's routes to r.
func Mount(r chi.Router, svc *Service, admin *Admin) {
	strict := apigen.NewStrictHandlerWithOptions(&Handler{svc: svc, admin: admin}, nil, apigen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpx.WriteBadRequest,
		ResponseErrorHandlerFunc: httpx.WriteError,
	})
	apigen.HandlerWithOptions(strict, apigen.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.WriteBadRequest})
}
