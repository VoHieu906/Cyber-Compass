import type { LessonStatus } from "@/features/catalog/types";

export type CalloutTone = "info" | "tip" | "warning" | "recap" | "fun-fact";

export type SourceKind = "paper" | "rfc" | "docs" | "article" | "book" | "community" | "other";
/** One source behind a section's facts (D68). */
export type SectionSource = { label: string; url: string; kind: SourceKind; note?: string };

/** Every section may list its sources; null (or absent, in older snapshots) when it has none. */
/**
 * `broken` (D105): the platform kept this section as it was because it no longer validates; its payload
 * follows no schema, so readers show a placeholder instead (the issues are admin detail, never sent here).
 */
/** `heading_level` (D113): 1, 2 or 3 for a section with a heading (absent in older data reads as 1). */
export type LessonSection = SectionBody & {
  sources?: SectionSource[] | null;
  broken?: boolean;
  heading_level?: number;
};

type SectionBody =
  | { id: string; type: "prose"; heading: string | null; payload: { text: string } }
  | { id: string; type: "callout"; heading: string | null; payload: { text: string; tone: CalloutTone; icon?: string } }
  | {
      id: string;
      type: "steps";
      heading: string | null;
      payload: { items: (string | { text: string; icon?: string })[] };
    }
  | { id: string; type: "code"; heading: string | null; payload: { code: string; language: string } }
  | {
      id: string;
      type: "diagram";
      heading: string | null;
      payload: { key: string; caption: string | null; data: unknown };
    }
  | {
      id: string;
      type: "media";
      heading: string | null;
      /** url, alt and size are resolved by the API from the uploaded image; url is null if it was removed. */
      payload: {
        media: string;
        caption?: string | null;
        url: string | null;
        alt: string;
        width: number | null;
        height: number | null;
      };
    }
  | {
      id: string;
      /** Interactive 3D, drawn in the sandbox (docs/SANDBOXED_3D.md). script-3d payloads may arrive with disabled: true. */
      type: "scene-3d" | "script-3d";
      heading: string | null;
      payload: Record<string, unknown>;
    }
  | {
      id: string;
      /** The generic 2D blocks; each payload is checked against its zod contract when rendered (blocks/schemas.ts). */
      type: VisualBlockType;
      heading: string | null;
      payload: Record<string, unknown>;
    };

export type VisualBlockType =
  | "layer-stack"
  | "sequence"
  | "flow"
  | "tree"
  | "topology"
  | "comparison"
  | "timeline"
  | "bitfield"
  | "calculator"
  | "step-through"
  | "spectrum"
  | "tension"
  | "cluster"
  | "knowledge-check";

export type LessonLink = { slug: string; title: string };

export type Lesson = {
  slug: string;
  title: string;
  summary: string;
  estimated_minutes: number;
  objectives: string[];
  key_takeaways: string[];
  resources: { label: string; url: string }[];
  course: { slug: string; title: string; domain: string };
  chapter: { title: string; position: number };
  prerequisites: LessonLink[];
  sections: LessonSection[];
  navigation: { position: number; total: number; previous: LessonLink | null; next: LessonLink | null };
  progress: { status: LessonStatus; completed_at: string | null };
  /** The lesson's exercise (ARCHITECTURE D29, D31); passing it completes the lesson. */
  exercise: { question_count: number; pass_percent: number; passed: boolean } | null;
  /** Labs that practise this lesson (ARCHITECTURE §7). */
  labs: LessonLink[];
};

export type CompleteLessonResult = {
  status: LessonStatus;
  completed_at: string | null;
};
