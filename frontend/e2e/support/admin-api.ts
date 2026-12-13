import type { Page } from "@playwright/test";
import { expect } from "./test";

/**
 * The admin content API called from the signed-in page (its session cookie), for specs that need
 * their own draft lessons. Lessons made here use `e2e-*` slugs, which the e2e purge removes.
 */
const API_URL = process.env.E2E_API_URL ?? "http://localhost:8000";
type Json = { data: Record<string, unknown> } | null;

export const call = (page: Page, method: string, path: string, body?: unknown) =>
  page.evaluate(
    async ({ method, url, body }) => {
      const response = await fetch(url, {
        method,
        credentials: "include",
        headers: { Accept: "application/json", "Content-Type": "application/json" },
        body: body === undefined ? undefined : JSON.stringify(body),
      });
      return { status: response.status, json: (await response.json().catch(() => null)) as Json };
    },
    { method, url: `${API_URL}/api/v1${path}`, body },
  );

/** The first chapter of the first course, a home for a spec's lessons. */
export async function firstChapter(page: Page): Promise<number> {
  const courses = await call(page, "GET", "/admin/content/courses");
  return (courses.json!.data as unknown as { chapters: { id: number }[] }[])[0].chapters[0].id;
}

/** Creates a lesson and saves a draft with these sections; it is never published. */
export async function makeLesson(
  page: Page,
  chapter: number,
  title: string,
  slug: string,
  sections: unknown[] = [{ type: "prose", heading: "Intro", payload: { text: "Hello" } }],
) {
  const created = await call(page, "POST", "/admin/content/lessons", { chapter_id: chapter, title, slug });
  expect(created.status, "create").toBe(201);
  const doc = created.json!.data as { id: number; lock_version: number; working_copy: Record<string, unknown> };
  const saved = await call(page, "PUT", `/admin/content/lessons/${doc.id}/draft`, {
    ...doc.working_copy,
    summary: "A summary.",
    objectives: ["Learn it"],
    sections,
    lock_version: doc.lock_version,
  });
  expect(saved.status, "save").toBe(200);
  return { id: doc.id, lock: (saved.json!.data as { lock_version: number }).lock_version, working: doc.working_copy };
}
