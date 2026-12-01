import type { AttemptSummary } from "@/features/assessment/types";
import type { KnowledgeMapDomain } from "@/features/roadmap/types";
import type { components } from "@/lib/api/schema";

/** The progress API, from the generated contract (docs/API_SPECIFICATION.md#progress). */
type Schemas = components["schemas"];

/** GET /progress/summary. Weeks start on Monday in the learner's timezone (D33). */
export type ProgressSummary = Schemas["ProgressSummary"];

/** GET /progress/activity?range=Nw, oldest week first. */
export type WeeklyActivity = Schemas["WeeklyActivity"];

export type ActivityType = Schemas["Activity"]["type"];

/** The contract has one object with optional parts; each kind of subject has the parts it needs. */
export type ActivitySubject =
  | { kind: "lesson"; slug: string; title: string }
  | { kind: "lab"; slug: string; title: string }
  | { kind: "exercise"; lesson: { slug: string; title: string }; score: number; passed: boolean }
  | { kind: "assessment"; id: number; title: string; score: number | null };

/** GET /progress/recent, newest first. */
export type Activity = Omit<Schemas["Activity"], "subject"> & { subject: ActivitySubject | null };

export type NextLesson = Schemas["UpNextLesson"];

/** GET /progress/next. */
export type NextLessons = Schemas["NextLessons"];

/** The skills chart: the knowledge map's domain rows. */
export type SkillDomain = KnowledgeMapDomain;

/** GET /progress/courses. */
export type CourseCompletion = Schemas["CourseCompletion"];

/** The assessment chart: submitted attempts, oldest first. */
export type AssessmentHistoryItem = AttemptSummary;

export const RANGES = ["4w", "12w", "26w", "52w"] as const;
export type Range = (typeof RANGES)[number];
