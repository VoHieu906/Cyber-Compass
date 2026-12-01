package catalog

//go:generate go tool oapi-codegen -config oapi-codegen.yaml openapi.yaml

import (
	"context"

	"github.com/go-chi/chi/v5"

	"cybercompass/internal/catalog/apigen"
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

// viewer is the signed-in user's id, or 0 for a guest (the public routes work for both).
func viewer(ctx context.Context) uint64 {
	if p, ok := pauth.From(ctx); ok {
		return p.UserID
	}
	return 0
}

func (h *Handler) ListDomains(ctx context.Context, _ apigen.ListDomainsRequestObject) (apigen.ListDomainsResponseObject, error) {
	d, err := h.svc.Domains(ctx)
	return apigen.ListDomains200JSONResponse{Data: d}, err
}

func (h *Handler) ListCourses(ctx context.Context, req apigen.ListCoursesRequestObject) (apigen.ListCoursesResponseObject, error) {
	courses, meta, err := h.svc.Courses(ctx, req.Params, viewer(ctx))
	if err != nil {
		return nil, err
	}
	return apigen.ListCourses200JSONResponse{Data: courses, Meta: meta}, nil
}

func (h *Handler) GetCourse(ctx context.Context, req apigen.GetCourseRequestObject) (apigen.GetCourseResponseObject, error) {
	c, err := h.svc.Course(ctx, req.Slug)
	if err != nil {
		return nil, err
	}
	return apigen.GetCourse200JSONResponse{Data: c}, nil
}

func (h *Handler) GetCourseProgress(ctx context.Context, req apigen.GetCourseProgressRequestObject) (apigen.GetCourseProgressResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	p, err := h.svc.Progress(ctx, id, req.Slug)
	if err != nil {
		return nil, err
	}
	return apigen.GetCourseProgress200JSONResponse{Data: p}, nil
}

func (h *Handler) EnrollInCourse(ctx context.Context, req apigen.EnrollInCourseRequestObject) (apigen.EnrollInCourseResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	p, created, err := h.svc.Enroll(ctx, id, req.Slug)
	if err != nil {
		return nil, err
	}
	if created {
		return apigen.EnrollInCourse201JSONResponse{Data: p}, nil
	}
	return apigen.EnrollInCourse200JSONResponse{Data: p}, nil
}

func (h *Handler) favorite(ctx context.Context, slug string, on bool) error {
	id, err := me(ctx)
	if err != nil {
		return err
	}
	return h.svc.SetFavorite(ctx, id, slug, on)
}

func (h *Handler) FavoriteCourse(ctx context.Context, req apigen.FavoriteCourseRequestObject) (apigen.FavoriteCourseResponseObject, error) {
	if err := h.favorite(ctx, req.Slug, true); err != nil {
		return nil, err
	}
	return apigen.FavoriteCourse200JSONResponse{Data: struct {
		Favorited bool `json:"favorited"`
	}{true}}, nil
}

func (h *Handler) UnfavoriteCourse(ctx context.Context, req apigen.UnfavoriteCourseRequestObject) (apigen.UnfavoriteCourseResponseObject, error) {
	if err := h.favorite(ctx, req.Slug, false); err != nil {
		return nil, err
	}
	return apigen.UnfavoriteCourse200JSONResponse{Data: struct {
		Favorited bool `json:"favorited"`
	}{false}}, nil
}

// Mount adds the module's routes to r.
func Mount(r chi.Router, svc *Service) {
	strict := apigen.NewStrictHandlerWithOptions(&Handler{svc: svc}, nil, apigen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpx.WriteBadRequest,
		ResponseErrorHandlerFunc: httpx.WriteError,
	})
	apigen.HandlerWithOptions(strict, apigen.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.WriteBadRequest})
}
