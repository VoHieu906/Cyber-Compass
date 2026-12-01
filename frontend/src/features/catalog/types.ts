import type { CourseMapData } from "@/features/course-map/types";
import type { components } from "@/lib/api/schema";

type Schemas = components["schemas"];

export type Difficulty = Schemas["Difficulty"];

export type DomainRef = Schemas["DomainRef"];

export type Domain = Schemas["Domain"];

/** A course as shown on a catalog card. `is_favorited` is present only for a signed-in viewer. */
export type CourseSummary = Schemas["CourseSummary"];

/** The course page; its `graph` is the course map (F3), or null when the course has none. */
export type CourseDetail = Omit<Schemas["CourseDetail"], "graph"> & { graph: CourseMapData | null };

export type LessonStatus = Schemas["LessonStatus"];

/** The signed-in learner's state in one course (GET /courses/{slug}/progress). */
export type CourseProgress = Schemas["CourseProgress"];

/** Pagination meta is `{page, per_page, total, last_page}` (E4). */
export type PageMeta = Schemas["PageMeta"];

export type Paginated<T> = { data: T[]; meta: PageMeta };

export const SORTS = ["newest", "title", "-title", "difficulty", "-difficulty", "duration", "-duration"] as const;
export type Sort = (typeof SORTS)[number];

export type CatalogQuery = {
  q: string;
  domain: string;
  difficulty: Difficulty | "";
  favorited: boolean;
  sort: Sort;
  page: number;
};
