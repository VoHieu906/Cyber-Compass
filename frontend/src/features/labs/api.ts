import { api, request } from "@/lib/api/client";
import type { Paginated } from "@/features/catalog/types";
import type { LabAction, LabActionResult, LabDetail, LabSummary } from "./types";

/** One page of the labs on offer (12 a page). */
export const fetchLabs = (page: number, signal?: AbortSignal) =>
  request<Paginated<LabSummary>>("GET", "/api/v1/labs", { query: { page }, signal });

export const fetchLab = (slug: string, signal?: AbortSignal) => api.get<LabDetail>(`/api/v1/labs/${encodeURIComponent(slug)}`, { signal });

/** Starts the lab, or returns my existing attempt. */
export const startLab = (slug: string) => api.post<LabDetail>(`/api/v1/labs/${encodeURIComponent(slug)}/attempts`);

/** One action, run by the server engine; `version` is the attempt version this page last saw (409 if stale). */
export const actInLab = (attemptId: number, version: number, action: LabAction) =>
  api.post<LabActionResult>(`/api/v1/lab-attempts/${attemptId}/actions`, { version, action });

/** The learner has read the notice that the lab started over (D75). */
export const dismissRestartNotice = (attemptId: number) => api.post<{ restarted: false }>(`/api/v1/lab-attempts/${attemptId}/notice-seen`);

export const resetLab = (attemptId: number, version: number) => api.post<LabDetail>(`/api/v1/lab-attempts/${attemptId}/reset`, { version });
