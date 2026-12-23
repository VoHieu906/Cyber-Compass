package content

//go:generate go tool oapi-codegen -config oapi-codegen.yaml openapi.yaml

import (
	"context"
	"encoding/json"

	"github.com/go-chi/chi/v5"

	"cybercompass/internal/content/apigen"
	"cybercompass/internal/content/authoring"
	"cybercompass/internal/content/packages"
	"cybercompass/internal/content/transfers"
	pauth "cybercompass/internal/platform/auth"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/httpx/apicommon"
)

// Handler implements the generated contract (openapi.yaml): the admin authoring routes.
type Handler struct {
	svc       *authoring.Service
	pkgs      *packages.Service
	transfers *transfers.Service
}

var _ apigen.StrictServerInterface = (*Handler)(nil)

func me(ctx context.Context) (uint64, error) {
	p, ok := pauth.From(ctx)
	if !ok {
		return 0, httpx.ErrUnauthorized
	}
	return p.UserID, nil
}

// conv turns a service view into its generated response type (the spec is the contract: a view
// that does not fit it fails here, in tests, rather than reaching the frontend).
func conv[T any](v any) (T, error) {
	var out T
	raw, err := json.Marshal(v)
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(raw, &out)
}

func ids(in []int) []uint64 {
	out := make([]uint64, len(in))
	for i, v := range in {
		out[i] = uint64(v) //nolint:gosec // at least 1 by the spec
	}
	return out
}

func (h *Handler) lesson(ctx context.Context, id apigen.ContentId) (apigen.ContentLessonEnvelope, error) {
	view, err := h.svc.Lesson(ctx, uint64(id)) //nolint:gosec // at least 1 by the spec
	if err != nil {
		return apigen.ContentLessonEnvelope{}, err
	}
	data, err := conv[apigen.ContentLesson](view)
	return apigen.ContentLessonEnvelope{Data: data}, err
}

func (h *Handler) course(ctx context.Context, id uint64) (apigen.ContentCourseEnvelope, error) {
	view, err := h.svc.Course(ctx, id)
	if err != nil {
		return apigen.ContentCourseEnvelope{}, err
	}
	data, err := conv[apigen.ContentCourse](view)
	return apigen.ContentCourseEnvelope{Data: data}, err
}

func (h *Handler) ListContentBlockTypes(context.Context, apigen.ListContentBlockTypesRequestObject) (apigen.ListContentBlockTypesResponseObject, error) {
	infos, err := h.svc.BlockTypes()
	if err != nil {
		return nil, err
	}
	out := make([]apigen.ContentBlockType, len(infos))
	for i, in := range infos {
		bt := apigen.ContentBlockType{Key: in.Key, Label: in.Label, Description: in.Description, Editor: apigen.ContentBlockTypeEditor(in.Editor), Visual: in.Visual}
		if err := json.Unmarshal(in.Schema, &bt.Schema); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(in.Example, &bt.Example); err != nil {
			return nil, err
		}
		if in.DiagramKeys != nil {
			bt.DiagramKeys = &in.DiagramKeys
		}
		out[i] = bt
	}
	return apigen.ListContentBlockTypes200JSONResponse{Data: out}, nil
}

func (h *Handler) ListContentCourses(ctx context.Context, _ apigen.ListContentCoursesRequestObject) (apigen.ListContentCoursesResponseObject, error) {
	view, err := h.svc.Courses(ctx)
	if err != nil {
		return nil, err
	}
	data, err := conv[[]apigen.ContentCourse](view)
	if err != nil {
		return nil, err
	}
	return apigen.ListContentCourses200JSONResponse{Data: data}, nil
}

func (h *Handler) CreateContentChapter(ctx context.Context, req apigen.CreateContentChapterRequestObject) (apigen.CreateContentChapterResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	course := uint64(req.Id) //nolint:gosec // at least 1 by the spec
	if err := h.svc.CreateChapter(ctx, actor, course, req.Body.Title); err != nil {
		return nil, err
	}
	out, err := h.course(ctx, course)
	return apigen.CreateContentChapter200JSONResponse(out), err
}

func (h *Handler) RenameContentChapter(ctx context.Context, req apigen.RenameContentChapterRequestObject) (apigen.RenameContentChapterResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	course, err := h.svc.RenameChapter(ctx, actor, uint64(req.Id), req.Body.Title) //nolint:gosec // at least 1 by the spec
	if err != nil {
		return nil, err
	}
	out, err := h.course(ctx, course)
	return apigen.RenameContentChapter200JSONResponse(out), err
}

func (h *Handler) ReorderContentChapters(ctx context.Context, req apigen.ReorderContentChaptersRequestObject) (apigen.ReorderContentChaptersResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	course := uint64(req.Id) //nolint:gosec // at least 1 by the spec
	if err := h.svc.ReorderChapters(ctx, actor, course, ids(req.Body.ChapterIds)); err != nil {
		return nil, err
	}
	out, err := h.course(ctx, course)
	return apigen.ReorderContentChapters200JSONResponse(out), err
}

func (h *Handler) ReorderContentLessons(ctx context.Context, req apigen.ReorderContentLessonsRequestObject) (apigen.ReorderContentLessonsResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	course, err := h.svc.ReorderLessons(ctx, actor, uint64(req.Id), ids(req.Body.LessonIds)) //nolint:gosec // at least 1 by the spec
	if err != nil {
		return nil, err
	}
	out, err := h.course(ctx, course)
	return apigen.ReorderContentLessons200JSONResponse(out), err
}

func (h *Handler) ListContentLessons(ctx context.Context, req apigen.ListContentLessonsRequestObject) (apigen.ListContentLessonsResponseObject, error) {
	p := authoring.ListParams{}
	if v := req.Params.Q; v != nil {
		p.Q = *v
	}
	if f := req.Params.Filter; f != nil {
		if f.Course != nil {
			p.Course = uint64(*f.Course) //nolint:gosec // at least 1 by the spec
		}
		if f.Chapter != nil {
			p.Chapter = uint64(*f.Chapter) //nolint:gosec // at least 1 by the spec
		}
		if f.Status != nil {
			p.Status = string(*f.Status)
		}
		p.HasDraft = f.HasDraft
		p.Broken = f.Broken != nil && *f.Broken
	}
	if req.Params.Sort != nil {
		p.Sort = string(*req.Params.Sort)
	}
	if req.Params.Page != nil {
		p.Page = *req.Params.Page
	}
	if req.Params.PerPage != nil {
		p.PerPage = *req.Params.PerPage
	}
	view, page, err := h.svc.ListLessons(ctx, p)
	if err != nil {
		return nil, err
	}
	data, err := conv[[]apigen.ContentLessonListItem](view)
	if err != nil {
		return nil, err
	}
	return apigen.ListContentLessons200JSONResponse{
		Data: data, Meta: apicommon.PageMeta{Page: page.Page, PerPage: page.PerPage, Total: page.Total, LastPage: page.LastPage},
	}, nil
}

func (h *Handler) CreateContentLesson(ctx context.Context, req apigen.CreateContentLessonRequestObject) (apigen.CreateContentLessonResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b.ChapterId < 1 {
		return nil, httpx.Validation(httpx.Issue{Path: "chapter_id", Code: "unknown_chapter", Message: "This chapter does not exist."})
	}
	id, err := h.svc.CreateLesson(ctx, actor, uint64(b.ChapterId), b.Title, b.Slug)
	if err != nil {
		return nil, err
	}
	out, err := h.lesson(ctx, apigen.ContentId(id)) //nolint:gosec // an auto-increment id
	return apigen.CreateContentLesson201JSONResponse(out), err
}

func (h *Handler) GetContentLesson(ctx context.Context, req apigen.GetContentLessonRequestObject) (apigen.GetContentLessonResponseObject, error) {
	out, err := h.lesson(ctx, req.Id)
	return apigen.GetContentLesson200JSONResponse(out), err
}

func (h *Handler) DeleteContentLesson(ctx context.Context, req apigen.DeleteContentLessonRequestObject) (apigen.DeleteContentLessonResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.Delete(ctx, actor, uint64(req.Id)); err != nil { //nolint:gosec // at least 1 by the spec
		return nil, err
	}
	return apigen.DeleteContentLesson204Response{}, nil
}

func (h *Handler) BulkContentLessons(ctx context.Context, req apigen.BulkContentLessonsRequestObject) (apigen.BulkContentLessonsResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]authoring.BulkItem, len(req.Body.Items))
	for i, it := range req.Body.Items {
		items[i] = authoring.BulkItem{ID: uint64(it.Id)} //nolint:gosec // at least 1 by the spec
		if it.LockVersion != nil {
			lock := uint32(*it.LockVersion) //nolint:gosec // 0 to 4294967295 by the spec
			items[i].Lock = &lock
		}
	}
	view, err := h.svc.BulkLessons(ctx, actor, string(req.Body.Action), items)
	if err != nil {
		return nil, err
	}
	results, err := conv[[]apigen.ContentBulkResult](view)
	if err != nil {
		return nil, err
	}
	out := apigen.ContentBulkEnvelope{}
	out.Data.Results = results
	for _, r := range results {
		if r.Ok {
			out.Data.Succeeded++
		} else {
			out.Data.Failed++
		}
	}
	return apigen.BulkContentLessons200JSONResponse(out), nil
}

func (h *Handler) SaveContentLessonDraft(ctx context.Context, req apigen.SaveContentLessonDraftRequestObject) (apigen.SaveContentLessonDraftResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.SaveDraft(ctx, actor, uint64(req.Id), uint32(req.Body.LockVersion), req.Body.AdditionalProperties); err != nil { //nolint:gosec // at least 1 and 0 by the spec
		return nil, err
	}
	out, err := h.lesson(ctx, req.Id)
	return apigen.SaveContentLessonDraft200JSONResponse(out), err
}

func (h *Handler) DiscardContentLessonDraft(ctx context.Context, req apigen.DiscardContentLessonDraftRequestObject) (apigen.DiscardContentLessonDraftResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DiscardDraft(ctx, actor, uint64(req.Id)); err != nil { //nolint:gosec // at least 1 by the spec
		return nil, err
	}
	out, err := h.lesson(ctx, req.Id)
	return apigen.DiscardContentLessonDraft200JSONResponse(out), err
}

func (h *Handler) PublishContentLesson(ctx context.Context, req apigen.PublishContentLessonRequestObject) (apigen.PublishContentLessonResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	note, _ := req.Body.Note.Get()
	if err := h.svc.Publish(ctx, actor, uint64(req.Id), uint32(req.Body.LockVersion), note); err != nil { //nolint:gosec // at least 1 and 0 by the spec
		return nil, err
	}
	out, err := h.lesson(ctx, req.Id)
	return apigen.PublishContentLesson200JSONResponse(out), err
}

func (h *Handler) ArchiveContentLesson(ctx context.Context, req apigen.ArchiveContentLessonRequestObject) (apigen.ArchiveContentLessonResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.Archive(ctx, actor, uint64(req.Id)); err != nil { //nolint:gosec // at least 1 by the spec
		return nil, err
	}
	out, err := h.lesson(ctx, req.Id)
	return apigen.ArchiveContentLesson200JSONResponse(out), err
}

func (h *Handler) ListContentLessonRevisions(ctx context.Context, req apigen.ListContentLessonRevisionsRequestObject) (apigen.ListContentLessonRevisionsResponseObject, error) {
	view, err := h.svc.Revisions(ctx, uint64(req.Id)) //nolint:gosec // at least 1 by the spec
	if err != nil {
		return nil, err
	}
	data, err := conv[[]apigen.ContentRevision](view)
	if err != nil {
		return nil, err
	}
	return apigen.ListContentLessonRevisions200JSONResponse{Data: data}, nil
}

func (h *Handler) RestoreContentLessonRevision(ctx context.Context, req apigen.RestoreContentLessonRevisionRequestObject) (apigen.RestoreContentLessonRevisionResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.Restore(ctx, actor, uint64(req.Id), uint32(req.Body.LockVersion), req.Version); err != nil { //nolint:gosec // at least 1 and 0 by the spec
		return nil, err
	}
	out, err := h.lesson(ctx, req.Id)
	return apigen.RestoreContentLessonRevision200JSONResponse(out), err
}

func (h *Handler) courseGraph(ctx context.Context, id uint64) (apigen.ContentCourseGraphEnvelope, error) {
	view, err := h.svc.CourseGraph(ctx, id)
	if err != nil {
		return apigen.ContentCourseGraphEnvelope{}, err
	}
	data, err := conv[apigen.ContentCourseGraph](view)
	return apigen.ContentCourseGraphEnvelope{Data: data}, err
}

func (h *Handler) GetContentCourseGraph(ctx context.Context, req apigen.GetContentCourseGraphRequestObject) (apigen.GetContentCourseGraphResponseObject, error) {
	out, err := h.courseGraph(ctx, uint64(req.Id)) //nolint:gosec // at least 1 by the spec
	return apigen.GetContentCourseGraph200JSONResponse(out), err
}

func (h *Handler) SaveContentCourseGraph(ctx context.Context, req apigen.SaveContentCourseGraphRequestObject) (apigen.SaveContentCourseGraphResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.SaveCourseGraph(ctx, actor, uint64(req.Id), req.Body.Graph, uint32(req.Body.LockVersion)); err != nil { //nolint:gosec // at least 1 and 0 by the spec
		return nil, err
	}
	out, err := h.courseGraph(ctx, uint64(req.Id)) //nolint:gosec // at least 1 by the spec
	return apigen.SaveContentCourseGraph200JSONResponse(out), err
}

func (h *Handler) RestoreContentCourseGraph(ctx context.Context, req apigen.RestoreContentCourseGraphRequestObject) (apigen.RestoreContentCourseGraphResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	side := "after"
	if req.Body.Side != nil {
		side = string(*req.Body.Side)
	}
	if err := h.svc.RestoreCourseGraph(ctx, actor, uint64(req.Id), uint64(req.AuditId), side, uint32(req.Body.LockVersion)); err != nil { //nolint:gosec // at least 1 and 0 by the spec
		return nil, err
	}
	out, err := h.courseGraph(ctx, uint64(req.Id)) //nolint:gosec // at least 1 by the spec
	return apigen.RestoreContentCourseGraph200JSONResponse(out), err
}

// Mount adds the module's admin routes to r.
func Mount(r chi.Router, svc *authoring.Service, pkgs *packages.Service, tr *transfers.Service) {
	strict := apigen.NewStrictHandlerWithOptions(&Handler{svc: svc, pkgs: pkgs, transfers: tr}, nil, apigen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpx.WriteBadRequest,
		ResponseErrorHandlerFunc: httpx.WriteError,
	})
	apigen.HandlerWithOptions(strict, apigen.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.WriteBadRequest})
}

// courseFields is the body as the map the service checks (its types are the schema's to judge).
func courseFields(b *apigen.ContentCourseBody) (map[string]any, error) {
	return conv[map[string]any](b)
}

func (h *Handler) courseMeta(ctx context.Context, id uint64) (apigen.ContentCourseMetaEnvelope, error) {
	view, err := h.svc.CourseView(ctx, id)
	if err != nil {
		return apigen.ContentCourseMetaEnvelope{}, err
	}
	data, err := conv[apigen.ContentCourseMeta](view)
	return apigen.ContentCourseMetaEnvelope{Data: data}, err
}

func (h *Handler) CreateContentCourse(ctx context.Context, req apigen.CreateContentCourseRequestObject) (apigen.CreateContentCourseResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	fields, err := courseFields(req.Body)
	if err != nil {
		return nil, err
	}
	id, err := h.svc.CreateCourse(ctx, actor, fields)
	if err != nil {
		return nil, err
	}
	out, err := h.courseMeta(ctx, id)
	return apigen.CreateContentCourse201JSONResponse(out), err
}

func (h *Handler) GetContentCourse(ctx context.Context, req apigen.GetContentCourseRequestObject) (apigen.GetContentCourseResponseObject, error) {
	out, err := h.courseMeta(ctx, uint64(req.Id)) //nolint:gosec // at least 1 by the spec
	return apigen.GetContentCourse200JSONResponse(out), err
}

func (h *Handler) UpdateContentCourse(ctx context.Context, req apigen.UpdateContentCourseRequestObject) (apigen.UpdateContentCourseResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	id := uint64(req.Id) //nolint:gosec // at least 1 by the spec
	fields, err := courseFields(req.Body)
	if err != nil {
		return nil, err
	}
	if err := h.svc.UpdateCourse(ctx, actor, id, fields); err != nil {
		return nil, err
	}
	out, err := h.courseMeta(ctx, id)
	return apigen.UpdateContentCourse200JSONResponse(out), err
}

func (h *Handler) SetContentCoursePublished(ctx context.Context, req apigen.SetContentCoursePublishedRequestObject) (apigen.SetContentCoursePublishedResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	id := uint64(req.Id) //nolint:gosec // at least 1 by the spec
	if err := h.svc.SetCoursePublished(ctx, actor, id, req.Body.Published); err != nil {
		return nil, err
	}
	out, err := h.courseMeta(ctx, id)
	return apigen.SetContentCoursePublished200JSONResponse(out), err
}

func (h *Handler) PreviewContentCoursePublication(ctx context.Context, req apigen.PreviewContentCoursePublicationRequestObject) (apigen.PreviewContentCoursePublicationResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	view, err := h.svc.PreviewPublication(ctx, actor, uint64(req.Id)) //nolint:gosec // at least 1 by the spec
	if err != nil {
		return nil, err
	}
	data, err := conv[apigen.ContentPublication](view)
	return apigen.PreviewContentCoursePublication200JSONResponse{Data: data}, err
}

func (h *Handler) PublishContentCourseWithLessons(ctx context.Context, req apigen.PublishContentCourseWithLessonsRequestObject) (apigen.PublishContentCourseWithLessonsResponseObject, error) {
	actor, err := me(ctx)
	if err != nil {
		return nil, err
	}
	confirmed := make(map[uint64]authoring.ConfirmedLesson, len(req.Body.Lessons))
	for _, lesson := range req.Body.Lessons {
		confirmed[uint64(lesson.Id)] = authoring.ConfirmedLesson{Lock: uint32(lesson.LockVersion), Hash: lesson.ContentHash} //nolint:gosec // at least 1 and 0 by the spec
	}
	onlyReady := req.Body.OnlyReady != nil && *req.Body.OnlyReady
	view, err := h.svc.PublishWithLessons(ctx, actor, uint64(req.Id), confirmed, onlyReady) //nolint:gosec // at least 1 by the spec
	if err != nil {
		return nil, err
	}
	data, err := conv[apigen.ContentPublicationRun](view)
	return apigen.PublishContentCourseWithLessons200JSONResponse{Data: data}, err
}

func (h *Handler) GetContentCourseOptions(ctx context.Context, _ apigen.GetContentCourseOptionsRequestObject) (apigen.GetContentCourseOptionsResponseObject, error) {
	view, err := h.svc.CourseOptions(ctx)
	if err != nil {
		return nil, err
	}
	data, err := conv[apigen.ContentCourseOptions](view)
	return apigen.GetContentCourseOptions200JSONResponse{Data: data}, err
}
