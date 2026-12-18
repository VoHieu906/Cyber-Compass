package content

import (
	"context"
	"errors"
	"io"
	"net/http"

	"cybercompass/internal/content/apigen"
	"cybercompass/internal/content/authoring"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/httpx/apicommon"
)

// Blog posts and media: the handlers of the routes in openapi.yaml (ARCHITECTURE §6.7).

func (h *Handler) post(ctx context.Context, id apigen.ContentId) (apigen.ContentPostEnvelope, error) {
	view, err := h.svc.Post(ctx, uint64(id)) //nolint:gosec // at least 1 by the spec
	if err != nil {
		return apigen.ContentPostEnvelope{}, err
	}
	data, err := conv[apigen.ContentPost](view)
	return apigen.ContentPostEnvelope{Data: data}, err
}

func (h *Handler) ListContentPosts(ctx context.Context, req apigen.ListContentPostsRequestObject) (apigen.ListContentPostsResponseObject, error) {
	p := authoring.PostListParams{}
	if v := req.Params.Q; v != nil {
		p.Q = *v
	}
	if f := req.Params.Filter; f != nil {
		if f.Status != nil {
			p.Status = string(*f.Status)
		}
		p.HasDraft = f.HasDraft
		p.Broken = f.Broken != nil && *f.Broken
	}
	if req.Params.Page != nil {
		p.Page = *req.Params.Page
	}
	if req.Params.PerPage != nil {
		p.PerPage = *req.Params.PerPage
	}
	view, page, err := h.svc.ListPosts(ctx, p)
	if err != nil {
		return nil, err
	}
	data, err := conv[[]apigen.ContentPostListItem](view)
	if err != nil {
		return nil, err
	}
	return apigen.ListContentPosts200JSONResponse{
		Data: data, Meta: apicommon.PageMeta{Page: page.Page, PerPage: page.PerPage, Total: page.Total, LastPage: page.LastPage},
	}, nil
}

func (h *Handler) CreateContentPost(ctx context.Context, req apigen.CreateContentPostRequestObject) (apigen.CreateContentPostResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	id, err := h.svc.CreatePost(ctx, actor, req.Body.Title, req.Body.Slug)
	if err != nil {
		return nil, err
	}
	out, err := h.post(ctx, apigen.ContentId(id)) //nolint:gosec // an auto-increment id
	return apigen.CreateContentPost201JSONResponse(out), err
}

func (h *Handler) GetContentPost(ctx context.Context, req apigen.GetContentPostRequestObject) (apigen.GetContentPostResponseObject, error) {
	out, err := h.post(ctx, req.Id)
	return apigen.GetContentPost200JSONResponse(out), err
}

func (h *Handler) DeleteContentPost(ctx context.Context, req apigen.DeleteContentPostRequestObject) (apigen.DeleteContentPostResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeletePost(ctx, actor, uint64(req.Id)); err != nil { //nolint:gosec // at least 1 by the spec
		return nil, err
	}
	return apigen.DeleteContentPost204Response{}, nil
}

func (h *Handler) SaveContentPostDraft(ctx context.Context, req apigen.SaveContentPostDraftRequestObject) (apigen.SaveContentPostDraftResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.Posts().Save(ctx, actor, uint64(req.Id), uint32(req.Body.LockVersion), req.Body.AdditionalProperties); err != nil { //nolint:gosec // at least 1 and 0 by the spec
		return nil, err
	}
	out, err := h.post(ctx, req.Id)
	return apigen.SaveContentPostDraft200JSONResponse(out), err
}

func (h *Handler) DiscardContentPostDraft(ctx context.Context, req apigen.DiscardContentPostDraftRequestObject) (apigen.DiscardContentPostDraftResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.Posts().Discard(ctx, actor, uint64(req.Id)); err != nil { //nolint:gosec // at least 1 by the spec
		return nil, err
	}
	out, err := h.post(ctx, req.Id)
	return apigen.DiscardContentPostDraft200JSONResponse(out), err
}

func (h *Handler) PublishContentPost(ctx context.Context, req apigen.PublishContentPostRequestObject) (apigen.PublishContentPostResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	note, _ := req.Body.Note.Get()
	if err := h.svc.PublishPost(ctx, actor, uint64(req.Id), uint32(req.Body.LockVersion), note); err != nil { //nolint:gosec // at least 1 and 0 by the spec
		return nil, err
	}
	out, err := h.post(ctx, req.Id)
	return apigen.PublishContentPost200JSONResponse(out), err
}

func (h *Handler) ArchiveContentPost(ctx context.Context, req apigen.ArchiveContentPostRequestObject) (apigen.ArchiveContentPostResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.ArchivePost(ctx, actor, uint64(req.Id)); err != nil { //nolint:gosec // at least 1 by the spec
		return nil, err
	}
	out, err := h.post(ctx, req.Id)
	return apigen.ArchiveContentPost200JSONResponse(out), err
}

func (h *Handler) UnarchiveContentPost(ctx context.Context, req apigen.UnarchiveContentPostRequestObject) (apigen.UnarchiveContentPostResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.UnarchivePost(ctx, actor, uint64(req.Id)); err != nil { //nolint:gosec // at least 1 by the spec
		return nil, err
	}
	out, err := h.post(ctx, req.Id)
	return apigen.UnarchiveContentPost200JSONResponse(out), err
}

func (h *Handler) ListContentPostRevisions(ctx context.Context, req apigen.ListContentPostRevisionsRequestObject) (apigen.ListContentPostRevisionsResponseObject, error) {
	view, err := h.svc.PostRevisions(ctx, uint64(req.Id)) //nolint:gosec // at least 1 by the spec
	if err != nil {
		return nil, err
	}
	data, err := conv[[]apigen.ContentRevision](view)
	if err != nil {
		return nil, err
	}
	return apigen.ListContentPostRevisions200JSONResponse{Data: data}, nil
}

func (h *Handler) RestoreContentPostRevision(ctx context.Context, req apigen.RestoreContentPostRevisionRequestObject) (apigen.RestoreContentPostRevisionResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.Posts().Restore(ctx, actor, uint64(req.Id), uint32(req.Body.LockVersion), req.Version); err != nil { //nolint:gosec // at least 1 and 0 by the spec
		return nil, err
	}
	out, err := h.post(ctx, req.Id)
	return apigen.RestoreContentPostRevision200JSONResponse(out), err
}

func (h *Handler) ListContentMedia(ctx context.Context, req apigen.ListContentMediaRequestObject) (apigen.ListContentMediaResponseObject, error) {
	page := 1
	if req.Params.Page != nil {
		page = *req.Params.Page
	}
	view, info, err := h.svc.ListMedia(ctx, page)
	if err != nil {
		return nil, err
	}
	data, err := conv[[]apigen.ContentMedia](view)
	if err != nil {
		return nil, err
	}
	return apigen.ListContentMedia200JSONResponse{
		Data: data, Meta: apicommon.PageMeta{Page: info.Page, PerPage: info.PerPage, Total: info.Total, LastPage: info.LastPage},
	}, nil
}

func (h *Handler) UploadContentMedia(ctx context.Context, req apigen.UploadContentMediaRequestObject) (apigen.UploadContentMediaResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	var image []byte
	var alt string
	for {
		part, err := req.Body.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, httpx.NewProblem(http.StatusBadRequest)
		}
		switch part.FormName() {
		case "image":
			// One byte past the limit is enough to know the file is too big.
			if image, err = io.ReadAll(io.LimitReader(part, authoring.MediaMaxBytes+1)); err != nil {
				return nil, httpx.NewProblem(http.StatusBadRequest)
			}
			if image == nil {
				image = []byte{}
			}
		case "alt":
			// Far past the 250-character limit is enough to refuse it.
			raw, err := io.ReadAll(io.LimitReader(part, 4096))
			if err != nil {
				return nil, httpx.NewProblem(http.StatusBadRequest)
			}
			alt = string(raw)
		}
	}
	view, err := h.svc.UploadMedia(ctx, actor, image, alt)
	if err != nil {
		return nil, err
	}
	data, err := conv[apigen.ContentMedia](view)
	return apigen.UploadContentMedia201JSONResponse{Data: data}, err
}
