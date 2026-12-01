/** Blog API shapes (F2; the contract is backend/internal/blog/openapi.yaml). */

import type { Paginated } from "@/features/catalog/types";
import type { LessonSection } from "@/features/learning/types";
import type { components } from "@/lib/api/schema";

type Schemas = components["schemas"];

export type Cover = Schemas["Cover"];

export type PostSummary = Schemas["PostSummary"];

/** A post for the reader: its sections are the lesson blocks, serialized the same way. */
export type Post = Omit<Schemas["Post"], "sections"> & { sections: LessonSection[] };

/** GET /posts: a page of cards plus every tag in use, for the filter. */
export type PostPage = Paginated<PostSummary> & { tags: string[] };
