import type { Page } from "@playwright/test";
import { account } from "./support/accounts";
import { expect, signIn, test } from "./support/test";

/**
 * F18 Part A (D103): bulk select and actions on the admin Lessons list, as its own admin.
 * Creates five e2e-* lessons through the admin API (the purge removes them), selects a range,
 * makes one stale from "another tab", publishes, and checks the per-lesson summary, the failed
 * row staying selected, a keyboard-only delete and the destructive dialogs.
 */
const API_URL = process.env.E2E_API_URL ?? "http://localhost:8000";
type Json = { data: Record<string, unknown> } | null;

const call = (page: Page, method: string, path: string, body?: unknown) =>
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

async function makeLesson(page: Page, chapter: number, title: string, slug: string, text = "Hello") {
  const created = await call(page, "POST", "/admin/content/lessons", { chapter_id: chapter, title, slug });
  expect(created.status, "create").toBe(201);
  const doc = created.json!.data as { id: number; lock_version: number; working_copy: Record<string, unknown> };
  const saved = await call(page, "PUT", `/admin/content/lessons/${doc.id}/draft`, {
    ...doc.working_copy,
    summary: "A summary.",
    objectives: ["Learn it"],
    sections: [{ type: "prose", heading: "Intro", payload: { text } }],
    lock_version: doc.lock_version,
  });
  expect(saved.status, "save").toBe(200);
  return { id: doc.id, lock: (saved.json!.data as { lock_version: number }).lock_version, working: doc.working_copy };
}

test("an admin selects lessons, publishes them in one go, and a stale one is reported and stays selected", async ({ page }) => {
  test.setTimeout(120_000);
  const run = Date.now();
  await signIn(page, account("bulkAdmin"));
  const courses = await call(page, "GET", "/admin/content/courses");
  const chapter = (courses.json!.data as unknown as { chapters: { id: number }[] }[])[0].chapters[0].id;
  const titles = ["A", "B", "C", "D", "E"].map((x) => `E2E bulk ${run} ${x}`);
  const made = [];
  for (const [i, title] of titles.entries()) made.push(await makeLesson(page, chapter, title, `e2e-bulk-${run}-${i}`));

  await page.goto(`/admin/lessons?sort=title&q=${encodeURIComponent(`E2E bulk ${run}`)}`);
  const box = (i: number) => page.getByRole("checkbox", { name: `Select ${titles[i]}` });
  await expect(box(4)).toBeVisible();
  const bar = page.getByRole("region", { name: "Bulk actions" });
  await expect(bar).toHaveCount(0);

  // Shift-click selects the range A to C.
  await box(0).click();
  await box(2).click({ modifiers: ["Shift"] });
  await expect(box(1)).toBeChecked();
  await expect(bar.getByText("3 lessons selected")).toBeVisible();
  await expect(bar.getByRole("button", { name: "Archive", exact: true })).toBeDisabled(); // none of the three is published
  await page.screenshot({ path: "../docs/private/f18/bar-light.png" });

  // "Another tab" saves C after the list loaded: its lock moves on.
  const stale = await call(page, "PUT", `/admin/content/lessons/${made[2].id}/draft`, {
    ...made[2].working,
    summary: "A summary.",
    objectives: ["Learn it"],
    sections: [{ type: "prose", heading: "Intro", payload: { text: "Edited elsewhere" } }],
    lock_version: made[2].lock,
  });
  expect(stale.status).toBe(200);

  await bar.getByRole("button", { name: "Publish", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByText("Publish 3 lessons?")).toBeVisible();
  for (const i of [0, 1, 2]) await expect(dialog.getByText(titles[i], { exact: true })).toBeVisible();
  await page.screenshot({ path: "../docs/private/f18/publish-dialog-light.png" });
  await dialog.getByRole("button", { name: "Publish 3 lessons" }).click();

  const result = page.getByRole("status", { name: "Bulk action result" });
  await expect(result.getByText("2 published, 1 failed")).toBeVisible();
  await expect(result.getByText(`${titles[2]}: changed since the list loaded, reload and retry`)).toBeVisible();
  await expect(result).toBeFocused();
  await expect(box(2)).toBeChecked(); // the failed row stays selected for a retry
  await expect(box(0)).not.toBeChecked();
  await expect(bar.getByText("1 lesson selected")).toBeVisible();
  await expect(page.getByRole("row", { name: new RegExp(titles[0]) }).getByText("Published", { exact: true })).toBeVisible();
  await page.screenshot({ path: "../docs/private/f18/result-light.png" });

  // The retry works after the list reloaded: the failed row now carries the new lock.
  await bar.getByRole("button", { name: "Publish", exact: true }).click();
  await expect(result.getByText("1 published")).toBeVisible();

  // Edit A after publishing, then the discard and archive dialogs are destructive or plain, and nothing runs until confirmed.
  await call(page, "PUT", `/admin/content/lessons/${made[0].id}/draft`, {
    ...made[0].working,
    summary: "A summary.",
    objectives: ["Learn it"],
    sections: [{ type: "prose", heading: "Intro", payload: { text: "A second version" } }],
    lock_version: (await call(page, "GET", `/admin/content/lessons/${made[0].id}`)).json!.data.lock_version,
  });
  await page.reload();
  await box(0).check();
  await bar.getByRole("button", { name: "Discard unpublished changes" }).click();
  await expect(dialog.getByText("lost for good")).toBeVisible();
  await page.screenshot({ path: "../docs/private/f18/discard-dialog-light.png" });
  await dialog.getByRole("button", { name: "Cancel" }).click();
  await bar.getByRole("button", { name: "Archive", exact: true }).click();
  await expect(dialog.getByText("Archive 1 lesson?")).toBeVisible();
  await page.screenshot({ path: "../docs/private/f18/archive-dialog-light.png" });
  await dialog.getByRole("button", { name: "Cancel" }).click();

  // WCAG 2.4.11: with the bar showing, tabbing through every control of every row scrolls it clear of the bar.
  const size = page.viewportSize()!;
  await page.setViewportSize({ width: 1280, height: 480 });
  await page.locator("thead input[type=checkbox]").focus();
  let inRows = 0;
  for (let i = 0; i < 14; i++) {
    await page.keyboard.press("Tab");
    const seen = await page.evaluate(() => {
      const el = document.activeElement as HTMLElement;
      const bar = document.querySelector('section[aria-label="Bulk actions"]')!.getBoundingClientRect();
      const box = el.getBoundingClientRect();
      return { inRow: Boolean(el.closest("tbody")), clear: box.bottom <= bar.top + 0.5 && box.top >= 0 };
    });
    if (seen.inRow) {
      inRows++;
      expect(seen.clear, `focused control ${i} is hidden by the bar or off screen`).toBe(true);
    }
  }
  expect(inRows).toBeGreaterThanOrEqual(10); // a checkbox and the title link of five rows
  await page.setViewportSize(size);
  await box(0).uncheck();

  // Keyboard only: space selects D (never published), Enter opens the delete dialog, Escape returns focus to the button.
  await box(3).focus();
  await page.keyboard.press("Space");
  const del = bar.getByRole("button", { name: "Delete", exact: true });
  await del.focus();
  await page.keyboard.press("Enter");
  await expect(dialog.getByText("Delete 1 lesson?")).toBeVisible();
  await page.screenshot({ path: "../docs/private/f18/delete-dialog-light.png" });
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await expect(del).toBeFocused();
  await page.keyboard.press("Enter");
  await dialog.getByRole("button", { name: "Delete 1 lesson" }).click();
  await expect(result.getByText("1 deleted")).toBeVisible();
  await expect(box(3)).toHaveCount(0);

  // Dark theme screenshots: the bar, each dialog and the result.
  await page.emulateMedia({ colorScheme: "dark" });
  await box(4).check(); // E, never published
  await page.screenshot({ path: "../docs/private/f18/bar-dark.png" });
  await bar.getByRole("button", { name: "Delete", exact: true }).click();
  await page.screenshot({ path: "../docs/private/f18/delete-dialog-dark.png" });
  await dialog.getByRole("button", { name: "Cancel" }).click();
  await box(0).check(); // A, published with unpublished changes
  await bar.getByRole("button", { name: "Publish", exact: true }).click();
  await expect(dialog.getByText("Publish 2 lessons?")).toBeVisible();
  await page.screenshot({ path: "../docs/private/f18/publish-dialog-dark.png" });
  await dialog.getByRole("button", { name: "Cancel" }).click();
  await box(4).uncheck();
  await bar.getByRole("button", { name: "Discard unpublished changes" }).click();
  await expect(dialog.getByText("lost for good")).toBeVisible();
  await page.screenshot({ path: "../docs/private/f18/discard-dialog-dark.png" });
  await dialog.getByRole("button", { name: "Cancel" }).click();
  await bar.getByRole("button", { name: "Archive", exact: true }).click();
  await expect(dialog.getByText("Archive 1 lesson?")).toBeVisible();
  await page.screenshot({ path: "../docs/private/f18/archive-dialog-dark.png" });
  await dialog.getByRole("button", { name: "Cancel" }).click();
  await box(4).check();
  await bar.getByRole("button", { name: "Publish", exact: true }).click();
  await dialog.getByRole("button", { name: "Publish 2 lessons" }).click();
  await expect(result.getByText("2 published")).toBeVisible();
  await page.screenshot({ path: "../docs/private/f18/result-dark.png" });
});
