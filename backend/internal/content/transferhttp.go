package content

import (
	"context"
	"strings"

	"cybercompass/internal/content/apigen"
	"cybercompass/internal/content/packages"
	"cybercompass/internal/content/transfers"
	"cybercompass/resources"
)

// Content transfers and lab packages (ARCHITECTURE §6.10): the handlers of the routes in openapi.yaml.

// LabGuideFile is the lab authoring guide, as shipped.
const LabGuideFile = "content-format/LAB_AUTHORING_GUIDE.md"

func envelope(v any) map[string]any { return map[string]any{"data": v} }

func (h *Handler) StartContentTransfer(ctx context.Context, req apigen.StartContentTransferRequestObject) (apigen.StartContentTransferResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.transfers.Start(ctx, actor, req.Body.FileName, int64(req.Body.Size))
	if err != nil {
		return nil, err
	}
	data, err := conv[apigen.ContentTransferStarted](envelope(out))
	return apigen.StartContentTransfer201JSONResponse(data), err
}

func (h *Handler) PutContentTransferPart(ctx context.Context, req apigen.PutContentTransferPartRequestObject) (apigen.PutContentTransferPartResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	body := req.Body
	if body == nil {
		body = strings.NewReader("")
	}
	if err := h.transfers.PutPart(ctx, actor, uint64(req.Id), req.Part, body); err != nil { //nolint:gosec // at least 1 by the spec
		return nil, err
	}
	data, err := conv[apigen.ContentTransferPartSent](envelope(map[string]any{"part": req.Part}))
	return apigen.PutContentTransferPart200JSONResponse(data), err
}

func (h *Handler) CompleteContentTransfer(ctx context.Context, req apigen.CompleteContentTransferRequestObject) (apigen.CompleteContentTransferResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	var etags []transfers.ETag
	if req.Body != nil && req.Body.Parts != nil {
		for _, p := range *req.Body.Parts {
			etags = append(etags, transfers.ETag{Number: p.Number, ETag: p.Etag})
		}
	}
	v, err := h.transfers.Complete(ctx, actor, uint64(req.Id), etags) //nolint:gosec // at least 1 by the spec
	if err != nil {
		return nil, err
	}
	data, err := conv[apigen.ContentTransferEnvelope](envelope(v))
	return apigen.CompleteContentTransfer200JSONResponse(data), err
}

func (h *Handler) GetContentTransfer(ctx context.Context, req apigen.GetContentTransferRequestObject) (apigen.GetContentTransferResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	v, err := h.transfers.Get(ctx, actor, uint64(req.Id)) //nolint:gosec // at least 1 by the spec
	if err != nil {
		return nil, err
	}
	data, err := conv[apigen.ContentTransferEnvelope](envelope(v))
	return apigen.GetContentTransfer200JSONResponse(data), err
}

func (h *Handler) ValidateContentTransfer(ctx context.Context, req apigen.ValidateContentTransferRequestObject) (apigen.ValidateContentTransferResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	var opts *packages.Options
	if req.Body != nil && req.Body.ReplaceMap != nil {
		opts = &packages.Options{ReplaceMap: *req.Body.ReplaceMap}
	}
	v, err := h.transfers.Validate(ctx, actor, uint64(req.Id), opts) //nolint:gosec // at least 1 by the spec
	if err != nil {
		return nil, err
	}
	data, err := conv[apigen.ContentTransferEnvelope](envelope(v))
	return apigen.ValidateContentTransfer200JSONResponse(data), err
}

func (h *Handler) ApplyContentTransfer(ctx context.Context, req apigen.ApplyContentTransferRequestObject) (apigen.ApplyContentTransferResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	v, err := h.transfers.Apply(ctx, actor, uint64(req.Id)) //nolint:gosec // at least 1 by the spec
	if err != nil {
		return nil, err
	}
	data, err := conv[apigen.ContentTransferEnvelope](envelope(v))
	return apigen.ApplyContentTransfer202JSONResponse(data), err
}

func (h *Handler) DeleteContentTransfer(ctx context.Context, req apigen.DeleteContentTransferRequestObject) (apigen.DeleteContentTransferResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.transfers.Delete(ctx, actor, uint64(req.Id)); err != nil { //nolint:gosec // at least 1 by the spec
		return nil, err
	}
	return apigen.DeleteContentTransfer204Response{}, nil
}

func (h *Handler) StartContentExport(ctx context.Context, req apigen.StartContentExportRequestObject) (apigen.StartContentExportResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	var names []string
	if req.Body.Sections != nil {
		names = []string{}
		for _, n := range *req.Body.Sections {
			if n = strings.TrimSpace(n); n != "" {
				names = append(names, n)
			}
		}
	}
	v, err := h.transfers.StartExport(ctx, actor, string(req.Body.Type), uint64(req.Body.Id), names) //nolint:gosec // at least 1 by the spec
	if err != nil {
		return nil, err
	}
	data, err := conv[apigen.ContentTransferEnvelope](envelope(v))
	return apigen.StartContentExport202JSONResponse(data), err
}

func (h *Handler) DownloadContentTransfer(ctx context.Context, req apigen.DownloadContentTransferRequestObject) (apigen.DownloadContentTransferResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	url, err := h.transfers.DownloadURL(ctx, actor, uint64(req.Id)) //nolint:gosec // at least 1 by the spec
	if err != nil {
		return nil, err
	}
	data, err := conv[apigen.ContentTransferLinkEnvelope](envelope(map[string]any{"url": url}))
	return apigen.DownloadContentTransfer200JSONResponse(data), err
}

func (h *Handler) GetContentTransferFile(ctx context.Context, req apigen.GetContentTransferFileRequestObject) (apigen.GetContentTransferFileResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	f, name, size, err := h.transfers.File(ctx, actor, uint64(req.Id)) //nolint:gosec // at least 1 by the spec
	if err != nil {
		return nil, err
	}
	return apigen.GetContentTransferFile200ApplicationoctetStreamResponse{Body: f, ContentLength: size,
		Headers: apigen.GetContentTransferFile200ResponseHeaders{ContentDisposition: attachment(name)}}, nil
}

func (h *Handler) ExportContentLabPackage(ctx context.Context, req apigen.ExportContentLabPackageRequestObject) (apigen.ExportContentLabPackageResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.pkgs.ExportLab(ctx, actor, uint64(req.Id)) //nolint:gosec // at least 1 by the spec
	if err != nil {
		return nil, err
	}
	return apigen.ExportContentLabPackage200ApplicationoctetStreamResponse{Body: strings.NewReader(string(out.JSON)), ContentLength: int64(len(out.JSON)),
		Headers: apigen.ExportContentLabPackage200ResponseHeaders{ContentDisposition: attachment(out.Filename)}}, nil
}

func (h *Handler) GetContentLabGuide(context.Context, apigen.GetContentLabGuideRequestObject) (apigen.GetContentLabGuideResponseObject, error) {
	raw, err := resources.FS.ReadFile(LabGuideFile)
	if err != nil {
		return nil, err
	}
	return apigen.GetContentLabGuide200TextmarkdownResponse{Body: strings.NewReader(string(raw)), ContentLength: int64(len(raw)),
		Headers: apigen.GetContentLabGuide200ResponseHeaders{ContentDisposition: attachment("LAB_AUTHORING_GUIDE.md")}}, nil
}
