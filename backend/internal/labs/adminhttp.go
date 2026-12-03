package labs

import (
	"context"
	"strings"

	"cybercompass/internal/labs/apigen"
	"cybercompass/internal/labs/engine"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/httpx/apicommon"
)

// The admin handlers (ARCHITECTURE §7.2). Access (`adminSession`) and limits are the contract's.

func (h *Handler) envelope(ctx context.Context, id uint64) (apigen.LabAdminEnvelope, error) {
	d, err := h.admin.Detail(ctx, id)
	return apigen.LabAdminEnvelope{Data: d}, err
}

func uid(id int64) uint64 { return uint64(id) } //nolint:gosec // validated by the spec: at least 1

func (h *Handler) ListAdminLabs(ctx context.Context, _ apigen.ListAdminLabsRequestObject) (apigen.ListAdminLabsResponseObject, error) {
	out, err := h.admin.List(ctx)
	return apigen.ListAdminLabs200JSONResponse(out), err
}

func (h *Handler) CreateAdminLab(ctx context.Context, req apigen.CreateAdminLabRequestObject) (apigen.CreateAdminLabResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	id, err := h.admin.Create(ctx, actor, req.Body.Slug, string(req.Body.Engine), req.Body.Title, req.Body.Domain)
	if err != nil {
		return nil, err
	}
	out, err := h.envelope(ctx, id)
	return apigen.CreateAdminLab201JSONResponse(out), err
}

func (h *Handler) OrderAdminLabs(ctx context.Context, req apigen.OrderAdminLabsRequestObject) (apigen.OrderAdminLabsResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]uint64, len(req.Body.Ids))
	for i, id := range req.Body.Ids {
		ids[i] = uid(id)
	}
	if err := h.admin.Order(ctx, actor, ids); err != nil {
		return nil, err
	}
	var out apigen.OrderAdminLabs200JSONResponse
	out.Data.Ids = make([]int, len(ids))
	for i, id := range req.Body.Ids {
		out.Data.Ids[i] = int(id)
	}
	return out, nil
}

func (h *Handler) GetAdminLabsOverview(ctx context.Context, req apigen.GetAdminLabsOverviewRequestObject) (apigen.GetAdminLabsOverviewResponseObject, error) {
	o, err := h.admin.Overview(ctx)
	if err != nil {
		return nil, err
	}
	if req.Params.Format != nil && *req.Params.Format == "json" {
		cd := `attachment; filename="labs-overview.json"`
		return apigen.GetAdminLabsOverview200JSONResponse{Body: apigen.LabAdminOverviewEnvelope{Data: o}, Headers: apigen.GetAdminLabsOverview200ResponseHeaders{ContentDisposition: &cd}}, nil
	}
	md := OverviewMarkdown(o)
	cd := `attachment; filename="labs-overview.md"`
	return apigen.GetAdminLabsOverview200TextmarkdownResponse{Body: strings.NewReader(md), ContentLength: int64(len(md)), Headers: apigen.GetAdminLabsOverview200ResponseHeaders{ContentDisposition: &cd}}, nil
}

func (h *Handler) GetAdminLab(ctx context.Context, req apigen.GetAdminLabRequestObject) (apigen.GetAdminLabResponseObject, error) {
	out, err := h.envelope(ctx, uid(req.Id))
	return apigen.GetAdminLab200JSONResponse(out), err
}

func (h *Handler) SaveAdminLabDraft(ctx context.Context, req apigen.SaveAdminLabDraftRequestObject) (apigen.SaveAdminLabDraftResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.admin.SaveDraft(ctx, actor, uid(req.Id), uint32(req.Body.LockVersion), req.Body.AdditionalProperties); err != nil { //nolint:gosec // 0 to 4294967295 by the spec
		return nil, err
	}
	out, err := h.envelope(ctx, uid(req.Id))
	return apigen.SaveAdminLabDraft200JSONResponse(out), err
}

func (h *Handler) DiscardAdminLabDraft(ctx context.Context, req apigen.DiscardAdminLabDraftRequestObject) (apigen.DiscardAdminLabDraftResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.admin.Discard(ctx, actor, uid(req.Id)); err != nil {
		return nil, err
	}
	out, err := h.envelope(ctx, uid(req.Id))
	return apigen.DiscardAdminLabDraft200JSONResponse(out), err
}

func issuesOf(in []httpx.Issue) []apicommon.Issue {
	out := make([]apicommon.Issue, len(in))
	for i, is := range in {
		out[i] = apicommon.Issue{Path: is.Path, Code: is.Code, Message: is.Message}
		if is.Params != nil {
			p := is.Params
			out[i].Params = &p
		}
	}
	return out
}

func (h *Handler) CheckAdminLab(ctx context.Context, req apigen.CheckAdminLabRequestObject) (apigen.CheckAdminLabResponseObject, error) {
	var input engine.Obj
	if req.Body != nil {
		input = engine.Obj(*req.Body)
	}
	rep, err := h.admin.Check(ctx, uid(req.Id), input)
	if err != nil {
		return nil, err
	}
	return apigen.CheckAdminLab200JSONResponse{Data: apigen.LabAdminCheck{Valid: rep.OK(), Errors: issuesOf(rep.Issues()), Warnings: issuesOf(rep.WarningIssues())}}, nil
}

func (h *Handler) PublishAdminLab(ctx context.Context, req apigen.PublishAdminLabRequestObject) (apigen.PublishAdminLabResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	var note *string
	if n, err := req.Body.Note.Get(); err == nil {
		note = &n
	}
	confirm := req.Body.ConfirmRestart != nil && *req.Body.ConfirmRestart
	if err := h.admin.Publish(ctx, actor, uid(req.Id), uint32(req.Body.LockVersion), note, confirm); err != nil { //nolint:gosec // 0 to 4294967295 by the spec
		return nil, err
	}
	out, err := h.envelope(ctx, uid(req.Id))
	return apigen.PublishAdminLab200JSONResponse(out), err
}

func (h *Handler) ArchiveAdminLab(ctx context.Context, req apigen.ArchiveAdminLabRequestObject) (apigen.ArchiveAdminLabResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.admin.Archive(ctx, actor, uid(req.Id), true); err != nil {
		return nil, err
	}
	out, err := h.envelope(ctx, uid(req.Id))
	return apigen.ArchiveAdminLab200JSONResponse(out), err
}

func (h *Handler) UnarchiveAdminLab(ctx context.Context, req apigen.UnarchiveAdminLabRequestObject) (apigen.UnarchiveAdminLabResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.admin.Archive(ctx, actor, uid(req.Id), false); err != nil {
		return nil, err
	}
	out, err := h.envelope(ctx, uid(req.Id))
	return apigen.UnarchiveAdminLab200JSONResponse(out), err
}

func (h *Handler) ListAdminLabRevisions(ctx context.Context, req apigen.ListAdminLabRevisionsRequestObject) (apigen.ListAdminLabRevisionsResponseObject, error) {
	list, err := h.admin.Revisions(ctx, uid(req.Id))
	return apigen.ListAdminLabRevisions200JSONResponse{Data: list}, err
}

func (h *Handler) RestoreAdminLabRevision(ctx context.Context, req apigen.RestoreAdminLabRevisionRequestObject) (apigen.RestoreAdminLabRevisionResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	var lock *uint32
	if req.Body != nil && req.Body.LockVersion != nil {
		l := uint32(*req.Body.LockVersion) //nolint:gosec // 0 to 4294967295 by the spec
		lock = &l
	}
	if err := h.admin.Restore(ctx, actor, uid(req.Id), req.Version, lock); err != nil {
		return nil, err
	}
	out, err := h.envelope(ctx, uid(req.Id))
	return apigen.RestoreAdminLabRevision200JSONResponse(out), err
}

func (h *Handler) OpenAdminLabPreview(ctx context.Context, req apigen.OpenAdminLabPreviewRequestObject) (apigen.OpenAdminLabPreviewResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	d, err := h.admin.PreviewOpen(ctx, actor, uid(req.Id), false)
	return apigen.OpenAdminLabPreview200JSONResponse{Data: d}, err
}

func (h *Handler) ActInAdminLabPreview(ctx context.Context, req apigen.ActInAdminLabPreviewRequestObject) (apigen.ActInAdminLabPreviewResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	r, err := h.admin.PreviewAct(ctx, actor, uid(req.Id), uint32(req.Body.Version), req.Body.Action) //nolint:gosec // 0 to 4294967295 by the spec
	return apigen.ActInAdminLabPreview200JSONResponse{Data: r}, err
}

func (h *Handler) ResetAdminLabPreview(ctx context.Context, req apigen.ResetAdminLabPreviewRequestObject) (apigen.ResetAdminLabPreviewResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	d, err := h.admin.PreviewOpen(ctx, actor, uid(req.Id), true)
	return apigen.ResetAdminLabPreview200JSONResponse{Data: d}, err
}
