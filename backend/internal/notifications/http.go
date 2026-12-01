package notifications

//go:generate go tool oapi-codegen -config oapi-codegen.yaml openapi.yaml

import (
	"context"

	"github.com/go-chi/chi/v5"

	"cybercompass/internal/notifications/apigen"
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

func (h *Handler) ListNotifications(ctx context.Context, req apigen.ListNotificationsRequestObject) (apigen.ListNotificationsResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	page, perPage, unread := 1, 20, false
	if req.Params.Page != nil {
		page = *req.Params.Page
	}
	if req.Params.PerPage != nil {
		perPage = *req.Params.PerPage
	}
	if f := req.Params.Filter; f != nil && f.Unread != nil {
		unread = *f.Unread
	}
	data, meta, err := h.svc.List(ctx, id, unread, page, perPage)
	if err != nil {
		return nil, err
	}
	return apigen.ListNotifications200JSONResponse{Data: data, Meta: meta}, nil
}

func (h *Handler) GetUnreadCount(ctx context.Context, _ apigen.GetUnreadCountRequestObject) (apigen.GetUnreadCountResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	n, err := h.svc.UnreadCount(ctx, id)
	if err != nil {
		return nil, err
	}
	var out apigen.GetUnreadCount200JSONResponse
	out.Data.Count = n
	return out, nil
}

func (h *Handler) ReadAllNotifications(ctx context.Context, _ apigen.ReadAllNotificationsRequestObject) (apigen.ReadAllNotificationsResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	n, err := h.svc.ReadAll(ctx, id)
	if err != nil {
		return nil, err
	}
	var out apigen.ReadAllNotifications200JSONResponse
	out.Data.Count = n
	return out, nil
}

func (h *Handler) ReadNotification(ctx context.Context, req apigen.ReadNotificationRequestObject) (apigen.ReadNotificationResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	n, err := h.svc.Read(ctx, id, req.Id.String())
	if err != nil {
		return nil, err
	}
	return apigen.ReadNotification200JSONResponse{Data: n}, nil
}

func (h *Handler) DeleteNotification(ctx context.Context, req apigen.DeleteNotificationRequestObject) (apigen.DeleteNotificationResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.Delete(ctx, id, req.Id.String()); err != nil {
		return nil, err
	}
	return apigen.DeleteNotification204Response{}, nil
}

func (h *Handler) GetNotificationPreferences(ctx context.Context, _ apigen.GetNotificationPreferencesRequestObject) (apigen.GetNotificationPreferencesResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	p, err := h.svc.Preferences(ctx, id)
	if err != nil {
		return nil, err
	}
	return apigen.GetNotificationPreferences200JSONResponse{Data: p}, nil
}

func (h *Handler) UpdateNotificationPreferences(ctx context.Context, req apigen.UpdateNotificationPreferencesRequestObject) (apigen.UpdateNotificationPreferencesResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	p, err := h.svc.SetPreferences(ctx, id, req.Body.Preferences)
	if err != nil {
		return nil, err
	}
	return apigen.UpdateNotificationPreferences200JSONResponse{Data: p}, nil
}

// Mount adds the module's routes to r.
func Mount(r chi.Router, svc *Service) {
	strict := apigen.NewStrictHandlerWithOptions(&Handler{svc: svc}, nil, apigen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpx.WriteBadRequest,
		ResponseErrorHandlerFunc: httpx.WriteError,
	})
	apigen.HandlerWithOptions(strict, apigen.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.WriteBadRequest})
}
