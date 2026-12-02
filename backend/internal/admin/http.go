package admin

//go:generate go tool oapi-codegen -config oapi-codegen.yaml openapi.yaml

import (
	"context"

	"github.com/go-chi/chi/v5"

	"cybercompass/internal/admin/apigen"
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

func (h *Handler) GetAdminOverview(ctx context.Context, _ apigen.GetAdminOverviewRequestObject) (apigen.GetAdminOverviewResponseObject, error) {
	d, err := h.svc.Overview(ctx)
	if err != nil {
		return nil, err
	}
	return apigen.GetAdminOverview200JSONResponse{Data: d}, nil
}

func (h *Handler) ListAdminUsers(ctx context.Context, req apigen.ListAdminUsersRequestObject) (apigen.ListAdminUsersResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	data, meta, err := h.svc.ListUsers(ctx, actor, req.Params)
	if err != nil {
		return nil, err
	}
	return apigen.ListAdminUsers200JSONResponse{Data: data, Meta: meta}, nil
}

func (h *Handler) GetAdminUser(ctx context.Context, req apigen.GetAdminUserRequestObject) (apigen.GetAdminUserResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	d, err := h.svc.User(ctx, actor, uint64(req.Id)) //nolint:gosec // at least 1 by the spec
	if err != nil {
		return nil, err
	}
	return apigen.GetAdminUser200JSONResponse{Data: d}, nil
}

// changed runs one change on a user and answers with the user as it is afterwards.
func (h *Handler) changed(ctx context.Context, id int, change func(actor, id uint64) error) (apigen.AdminUserDetail, error) {
	actor, err := me(ctx)
	if err != nil {
		return apigen.AdminUserDetail{}, err
	}
	if err := change(actor, uint64(id)); err != nil { //nolint:gosec // at least 1 by the spec
		return apigen.AdminUserDetail{}, err
	}
	return h.svc.User(ctx, actor, uint64(id)) //nolint:gosec // at least 1 by the spec
}

func (h *Handler) ChangeAdminUserRole(ctx context.Context, req apigen.ChangeAdminUserRoleRequestObject) (apigen.ChangeAdminUserRoleResponseObject, error) {
	d, err := h.changed(ctx, req.Id, func(actor, id uint64) error { return h.svc.ChangeRole(ctx, actor, id, string(req.Body.Role)) })
	if err != nil {
		return nil, err
	}
	return apigen.ChangeAdminUserRole200JSONResponse{Data: d}, nil
}

func (h *Handler) SuspendAdminUser(ctx context.Context, req apigen.SuspendAdminUserRequestObject) (apigen.SuspendAdminUserResponseObject, error) {
	d, err := h.changed(ctx, req.Id, func(actor, id uint64) error { return h.svc.Suspend(ctx, actor, id, req.Body.Reason) })
	if err != nil {
		return nil, err
	}
	return apigen.SuspendAdminUser200JSONResponse{Data: d}, nil
}

func (h *Handler) ReactivateAdminUser(ctx context.Context, req apigen.ReactivateAdminUserRequestObject) (apigen.ReactivateAdminUserResponseObject, error) {
	d, err := h.changed(ctx, req.Id, func(actor, id uint64) error { return h.svc.Reactivate(ctx, actor, id) })
	if err != nil {
		return nil, err
	}
	return apigen.ReactivateAdminUser200JSONResponse{Data: d}, nil
}

func (h *Handler) SendAdminPasswordReset(ctx context.Context, req apigen.SendAdminPasswordResetRequestObject) (apigen.SendAdminPasswordResetResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.SendPasswordReset(ctx, actor, uint64(req.Id)); err != nil { //nolint:gosec // at least 1 by the spec
		return nil, err
	}
	var out apigen.SendAdminPasswordReset202JSONResponse
	out.Data.Message = "A password reset link has been sent to this user."
	return out, nil
}

func (h *Handler) ListAuditLogs(ctx context.Context, req apigen.ListAuditLogsRequestObject) (apigen.ListAuditLogsResponseObject, error) {
	data, meta, err := h.svc.AuditLog(ctx, req.Params)
	if err != nil {
		return nil, err
	}
	return apigen.ListAuditLogs200JSONResponse{Data: data, Meta: meta}, nil
}

// Mount adds the module's routes to r.
func Mount(r chi.Router, svc *Service) {
	strict := apigen.NewStrictHandlerWithOptions(&Handler{svc: svc}, nil, apigen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpx.WriteBadRequest,
		ResponseErrorHandlerFunc: httpx.WriteError,
	})
	apigen.HandlerWithOptions(strict, apigen.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.WriteBadRequest})
}
