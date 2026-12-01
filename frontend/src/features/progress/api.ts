import { api } from "@/lib/api/client";
import type { KnowledgeMap } from "@/features/roadmap/types";
import type { AttemptSummary } from "@/features/assessment/types";
import type { Activity, CourseCompletion, NextLessons, ProgressSummary, Range, WeeklyActivity } from "./types";

const get = <T,>(path: string, signal?: AbortSignal, query?: Record<string, string>) => api.get<T>(`/api/v1/progress/${path}`, { signal, query });

export const fetchSummary = (signal?: AbortSignal) => get<ProgressSummary>("summary", signal);
export const fetchActivity = (range: Range, signal?: AbortSignal) => get<WeeklyActivity>("activity", signal, { range });
/** The skills chart reads the knowledge map's domain rows (plan E23: no separate /progress/skills). */
export const fetchSkills = (signal?: AbortSignal) => api.get<KnowledgeMap>("/api/v1/knowledge-map", { signal }).then((m) => m.domains);
export const fetchRecent = (signal?: AbortSignal) => get<Activity[]>("recent", signal);
export const fetchNext = (signal?: AbortSignal) => get<NextLessons>("next", signal);
export const fetchCourses = (signal?: AbortSignal) => get<CourseCompletion[]>("courses", signal);
/** The last 20 submitted attempts, oldest first (plan E23: no separate /progress/assessments). */
export const fetchAssessments = (signal?: AbortSignal) =>
  api.get<AttemptSummary[]>("/api/v1/assessment-attempts", { signal, query: { per_page: "20" } }).then((items) => [...items].reverse());
