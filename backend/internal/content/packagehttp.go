package content

import (
	"context"
	"fmt"
	"strings"

	"cybercompass/internal/content/apigen"
	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/packages"
	"cybercompass/internal/platform/httpx"
	"cybercompass/resources"
)

// Content packages (ARCHITECTURE §6.9): the handlers of the routes in openapi.yaml.

// GuideFile is the lesson and post authoring guide, as shipped.
const GuideFile = "content-format/AI_AUTHORING_GUIDE.md"

func attachment(name string) string { return fmt.Sprintf("attachment; filename=%q", name) }

func (h *Handler) CheckContentPackage(ctx context.Context, req apigen.CheckContentPackageRequestObject) (apigen.CheckContentPackageResponseObject, error) {
	text := req.Body.Json
	if len(text) > packages.MaxPasteBytes {
		return nil, httpx.Validation(documents.Mismatch("json", "max_size", "This package is too large to paste. Upload it as a file instead.",
			fmt.Sprintf("at most %d MB of pasted JSON", packages.MaxPasteBytes>>20), fmt.Sprintf("%.1f MB", float64(len(text))/(1<<20)), nil))
	}
	rep, err := h.pkgs.Check(ctx, []byte(text))
	if err != nil {
		return nil, err
	}
	data, err := conv[apigen.ContentPackageReport](rep)
	return apigen.CheckContentPackage200JSONResponse{Data: data}, err
}

func (h *Handler) GetContentPackageGuide(context.Context, apigen.GetContentPackageGuideRequestObject) (apigen.GetContentPackageGuideResponseObject, error) {
	raw, err := resources.FS.ReadFile(GuideFile)
	if err != nil {
		return nil, err
	}
	return apigen.GetContentPackageGuide200TextmarkdownResponse{Body: strings.NewReader(string(raw)), ContentLength: int64(len(raw)),
		Headers: apigen.GetContentPackageGuide200ResponseHeaders{ContentDisposition: attachment("AI_AUTHORING_GUIDE.md")}}, nil
}

func splitNames(p *apigen.ContentPackageSections) []string {
	if p == nil {
		return nil
	}
	names := []string{}
	for _, n := range strings.Split(*p, ",") {
		if n = strings.TrimSpace(n); n != "" {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return nil
	}
	return names
}

func (h *Handler) ExportContentLessonPackage(ctx context.Context, req apigen.ExportContentLessonPackageRequestObject) (apigen.ExportContentLessonPackageResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.pkgs.Export(ctx, actor, "lesson", uint64(req.Id), splitNames(req.Params.Sections)) //nolint:gosec // at least 1 by the spec
	if err != nil {
		return nil, err
	}
	return apigen.ExportContentLessonPackage200ApplicationoctetStreamResponse{Body: strings.NewReader(string(out.JSON)), ContentLength: int64(len(out.JSON)),
		Headers: apigen.ExportContentLessonPackage200ResponseHeaders{ContentDisposition: attachment(out.Filename)}}, nil
}

func (h *Handler) ExportContentPostPackage(ctx context.Context, req apigen.ExportContentPostPackageRequestObject) (apigen.ExportContentPostPackageResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.pkgs.Export(ctx, actor, "post", uint64(req.Id), splitNames(req.Params.Sections)) //nolint:gosec // at least 1 by the spec
	if err != nil {
		return nil, err
	}
	return apigen.ExportContentPostPackage200ApplicationoctetStreamResponse{Body: strings.NewReader(string(out.JSON)), ContentLength: int64(len(out.JSON)),
		Headers: apigen.ExportContentPostPackage200ResponseHeaders{ContentDisposition: attachment(out.Filename)}}, nil
}

func (h *Handler) GetContentCourseOverview(ctx context.Context, req apigen.GetContentCourseOverviewRequestObject) (apigen.GetContentCourseOverviewResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	chapter := 0
	if req.Params.Chapter != nil {
		chapter = *req.Params.Chapter
	}
	o, err := h.pkgs.Overview(ctx, actor, uint64(req.Id), chapter) //nolint:gosec // at least 1 by the spec
	if err != nil {
		return nil, err
	}
	name := o.Course.Slug + ".overview"
	if chapter != 0 {
		name = fmt.Sprintf("%s.chapter-%d.overview", o.Course.Slug, chapter)
	}
	if req.Params.Format != nil && *req.Params.Format == "json" {
		data, err := conv[map[string]any](o)
		if err != nil {
			return nil, err
		}
		cd := attachment(name + ".json")
		resp := apigen.GetContentCourseOverview200JSONResponse{Headers: apigen.GetContentCourseOverview200ResponseHeaders{ContentDisposition: &cd}}
		resp.Body.Data = data
		return resp, nil
	}
	md := o.Markdown()
	cd := attachment(name + ".md")
	return apigen.GetContentCourseOverview200TextmarkdownResponse{Body: strings.NewReader(md), ContentLength: int64(len(md)),
		Headers: apigen.GetContentCourseOverview200ResponseHeaders{ContentDisposition: &cd}}, nil
}
