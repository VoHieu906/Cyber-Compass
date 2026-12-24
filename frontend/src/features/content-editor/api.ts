import type { Paginated } from "@/features/catalog/types";
import { api, request } from "@/lib/api/client";
import type { ItemResult } from "./bulk";
import { lessonQueryToApi } from "./query-state";
import type { CourseGraph } from "@/lib/graph/shapes/schemas";
import type {
  AdminCourse,
  AdminCourseGraph,
  AdminLesson,
  AdminLessonListItem,
  AdminPost,
  AdminPostListItem,
  BlockTypeInfo,
  CourseInput,
  CourseMeta,
  CourseOptions,
  EditorDoc,
  LessonQuery,
  Media,
  PostQuery,
  Publication,
  PublicationRun,
  Revision,
} from "./types";

const base = "/api/v1/admin/content";

export const fetchLessons = (query: LessonQuery, signal?: AbortSignal) =>
  request<Paginated<AdminLessonListItem>>("GET", `${base}/lessons`, { query: lessonQueryToApi(query), signal });

/** One bulk action on up to 50 lessons (D103): a result per lesson, in request order. */
export const bulkLessons = (action: string, items: { id: number; lock_version?: number }[]) =>
  api.post<{ results: ItemResult[]; succeeded: number; failed: number }>(`${base}/lessons/bulk`, { action, items });

/**
 * The editing calls of one block-document type (D55): lessons and posts share them, at
 * `/admin/content/lessons` and `/admin/content/posts`.
 */
export function documentApi<D extends EditorDoc>(collection: "lessons" | "posts") {
  const at = (id: number, rest = "") => `${base}/${collection}/${id}${rest}`;
  return {
    fetch: (id: number, signal?: AbortSignal) => api.get<D>(at(id), { signal }),
    saveDraft: (id: number, copy: D["working_copy"], lockVersion: number) =>
      api.put<D>(at(id, "/draft"), { ...copy, lock_version: lockVersion }),
    discardDraft: (id: number) => api.delete<D>(at(id, "/draft")),
    publish: (id: number, lockVersion: number, note: string) =>
      api.post<D>(at(id, "/publish"), { lock_version: lockVersion, note: note.trim() || undefined }),
    archive: (id: number) => api.post<D>(at(id, "/archive")),
    unarchive: (id: number) => api.post<D>(at(id, "/unarchive")),
    remove: (id: number) => api.delete<void>(at(id)),
    fetchRevisions: (id: number, signal?: AbortSignal) => api.get<Revision[]>(at(id, "/revisions"), { signal }),
    restoreRevision: (id: number, version: number, lockVersion: number) =>
      api.post<D>(at(id, `/revisions/${version}/restore`), { lock_version: lockVersion }),
  };
}

export type DocumentApi<D extends EditorDoc> = ReturnType<typeof documentApi<D>>;

export const lessonApi = documentApi<AdminLesson>("lessons");
export const postApi = documentApi<AdminPost>("posts");

export const fetchCourseMeta = (id: number, signal?: AbortSignal) => api.get<CourseMeta>(`${base}/courses/${id}`, { signal });
export const fetchCourseOptions = (signal?: AbortSignal) => api.get<CourseOptions>(`${base}/course-options`, { signal });
export const createCourse = (input: CourseInput) => api.post<CourseMeta>(`${base}/courses`, input);
export const updateCourse = (id: number, input: CourseInput) => api.patch<CourseMeta>(`${base}/courses/${id}`, input);
export const setCoursePublished = (id: number, published: boolean) =>
  api.put<CourseMeta>(`${base}/courses/${id}/published`, { published });

/** What publishing a course with its lessons would do now (F30, D116). */
export const fetchPublication = (id: number, signal?: AbortSignal) => api.get<Publication>(`${base}/courses/${id}/publication`, { signal });

/** Publishes exactly the lessons shown; sending the same ones again continues an unfinished run. */
export const publishWithLessons = (id: number, shown: Publication["lessons"], onlyReady: boolean) =>
  api.post<PublicationRun>(`${base}/courses/${id}/publication`, {
    lessons: shown.map((lesson) => ({ id: lesson.id, lock_version: lesson.lock_version, content_hash: lesson.content_hash })),
    only_ready: onlyReady,
  });

export const createLesson = (input: { chapter_id: number; title: string; slug: string }) =>
  api.post<AdminLesson>(`${base}/lessons`, input);

export const fetchPosts = (query: PostQuery, signal?: AbortSignal) =>
  request<Paginated<AdminPostListItem>>("GET", `${base}/posts`, {
    query: {
      q: query.q || undefined,
      "filter[status]": query.status || undefined,
      "filter[broken]": query.broken ? 1 : undefined,
      page: query.page > 1 ? query.page : undefined,
    },
    signal,
  });

export const createPost = (input: { title: string; slug: string }) => api.post<AdminPost>(`${base}/posts`, input);

export const fetchBlockTypes = (signal?: AbortSignal) => api.get<BlockTypeInfo[]>(`${base}/block-types`, { signal });

export const fetchCourses = (signal?: AbortSignal) => api.get<AdminCourse[]>(`${base}/courses`, { signal });

export const createChapter = (courseId: number, title: string) =>
  api.post<AdminCourse>(`${base}/courses/${courseId}/chapters`, { title });

export const renameChapter = (chapterId: number, title: string) =>
  api.patch<AdminCourse>(`${base}/chapters/${chapterId}`, { title });

export const reorderChapters = (courseId: number, chapterIds: number[]) =>
  api.put<AdminCourse>(`${base}/courses/${courseId}/chapters/order`, { chapter_ids: chapterIds });

export const reorderLessons = (chapterId: number, lessonIds: number[]) =>
  api.put<AdminCourse>(`${base}/chapters/${chapterId}/lessons/order`, { lesson_ids: lessonIds });

export const fetchCourseGraph = (courseId: number, signal?: AbortSignal) =>
  api.get<AdminCourseGraph>(`${base}/courses/${courseId}/graph`, { signal });

export const saveCourseGraph = (courseId: number, graph: CourseGraph, lockVersion: number) =>
  api.put<AdminCourseGraph>(`${base}/courses/${courseId}/graph`, { graph, lock_version: lockVersion });

export const restoreCourseGraph = (courseId: number, entryId: number, side: "before" | "after", lockVersion: number) =>
  api.post<AdminCourseGraph>(`${base}/courses/${courseId}/graph/restore/${entryId}`, { side, lock_version: lockVersion });

export const fetchMedia = (signal?: AbortSignal) => request<Paginated<Media>>("GET", `${base}/media`, { signal });

export function uploadMedia(file: File, alt: string) {
  const body = new FormData();
  body.append("image", file);
  body.append("alt", alt);
  return api.post<Media>(`${base}/media`, body);
}
