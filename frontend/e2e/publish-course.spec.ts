import type { Page } from "@playwright/test";
import { account } from "./support/accounts";
import { call, makeLesson } from "./support/admin-api";
import { reviewShot } from "./support/review-shot";
import { expect, signIn, test } from "./support/test";

/**
 * "Publish course and lessons" (F30, D116), as its own admin: a draft course with a lesson that is
 * not ready, a confirmation that goes out of date, the publication, an interrupted run of the live
 * course that is continued, and a learner opening the result. Everything is named e2e-*.
 */
test.describe("publish a whole course", () => {
  test.setTimeout(150_000);
  // 409: the confirmation went out of date on purpose. 404: a learner's progress in a course they have not enrolled in.
  test.use({ allowedConsole: /status of (404|409)/, colorScheme: "dark" });

  const publicationUrl = /\/courses\/\d+\/publication$/;

  async function editLesson(page: Page, id: number, text: string) {
    const lesson = (await call(page, "GET", `/admin/content/lessons/${id}`)).json!.data;
    const saved = await call(page, "PUT", `/admin/content/lessons/${id}/draft`, {
      ...(lesson.working_copy as object),
      summary: "A summary.",
      objectives: ["Learn it"],
      sections: [{ type: "prose", heading: "Intro", payload: { text } }],
      lock_version: lesson.lock_version,
    });
    expect(saved.status).toBe(200);
  }

  test("an admin publishes a draft course with its lessons and a learner opens it", async ({ page, browser }) => {
    const run = Date.now().toString(36);
    const slug = `e2e-publish-${run}`;
    const title = `E2E publish ${run}`;
    await signIn(page, account("publishAdmin"), "/admin/courses");
    const options = (await call(page, "GET", "/admin/content/course-options")).json!.data as { domains: { slug: string }[] };
    const created = await call(page, "POST", "/admin/content/courses", {
      slug, title, summary: "How it works.", description: "From the start.", domain: options.domains[0].slug,
      difficulty: 1, objectives: ["Explain it"], skills: [], prerequisites: [],
    });
    expect(created.status).toBe(201);
    const course = created.json!.data.id as number;
    const structure = (await call(page, "POST", `/admin/content/courses/${course}/chapters`, { title: "Basics" })).json!.data;
    const chapter = (structure.chapters as { id: number }[])[0].id;
    const first = await makeLesson(page, chapter, "First steps", `e2e-first-${run}`);
    await makeLesson(page, chapter, "Going further", `e2e-further-${run}`);
    const unfinished = await call(page, "POST", "/admin/content/lessons", { chapter_id: chapter, title: "Still empty", slug: `e2e-empty-${run}` });
    const unfinishedId = unfinished.json!.data.id as number;

    // 1. One lesson is not ready: it is named with the reasons, and publishing everything is not offered.
    await page.goto(`/admin/courses?course=${course}`);
    await page.getByRole("button", { name: "Publish course and lessons" }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog.getByText("1 lesson cannot be published yet")).toBeVisible();
    await expect(dialog.getByRole("link", { name: "Still empty" })).toHaveAttribute("href", `/admin/lessons/${unfinishedId}`);
    await expect(dialog.getByText("Summary: This field is required.")).toBeVisible();
    await expect(dialog.getByRole("button", { name: "Publish only the 2 ready lessons" })).toBeVisible();
    await expect(dialog.getByRole("button", { name: /^Publish course/ })).toHaveCount(0);
    await reviewShot(page, "f30-confirm-problems-dark");

    // 2. Fixed in another tab: everything is ready.
    await editLesson(page, unfinishedId, "Now it says something.");
    await dialog.getByRole("button", { name: "Check again" }).click();
    const confirm = dialog.getByRole("button", { name: "Publish course and 3 lessons" });
    await expect(confirm).toBeVisible();
    await reviewShot(page, "f30-confirm-ready-dark");

    // 3. A lesson changes after the list was shown: nothing is published, the list is fresh.
    await editLesson(page, first.id, "Edited elsewhere.");
    await confirm.click();
    await expect(dialog.getByText(/A lesson changed after this list was made/)).toBeVisible();
    expect((await call(page, "GET", `/admin/content/lessons/${first.id}`)).json!.data.status).toBe("draft");

    // 4. Publish.
    await confirm.click();
    const result = dialog.getByRole("region", { name: "Publishing result" });
    await expect(result.getByText("3 lessons published, the course is live")).toBeVisible();
    await expect(result).toBeFocused();
    await dialog.getByRole("button", { name: "Close" }).last().click();
    await expect(page.getByRole("button", { name: "Unpublish course" })).toBeVisible();

    // 5. Two more lessons in the live course. The first answer is an interrupted run: the lesson really is published
    // (alone), only the answer is made up, because a real run of two lessons never reaches its time limit.
    const third = await makeLesson(page, chapter, "New topic one", `e2e-one-${run}`);
    const fourth = await makeLesson(page, chapter, "New topic two", `e2e-two-${run}`);
    let interrupted = false;
    let release = () => {};
    const escaped = new Promise<void>((resolve) => (release = resolve));
    await page.route(publicationUrl, async (route) => {
      if (route.request().method() !== "POST" || interrupted) return route.fallback();
      interrupted = true;
      await escaped;
      const alone = await call(page, "POST", `/admin/content/lessons/${third.id}/publish`, { lock_version: third.lock });
      expect(alone.status).toBe(200);
      const headers = { "access-control-allow-origin": new URL(page.url()).origin, "access-control-allow-credentials": "true" };
      await route.fulfill({
        headers,
        json: {
          data: {
            results: [
              { id: third.id, ok: true },
              { id: fourth.id, ok: false, error: { status: 503, code: "not_attempted", message: "" } },
            ],
            published: 1, failed: 0, not_attempted: 1, finished: false, is_published: true, announced: 0, waiting: 1,
          },
        },
      });
    });
    await page.getByRole("button", { name: "Publish course and lessons" }).click();
    await dialog.getByRole("button", { name: "Publish 2 lessons" }).click();
    // Escape while it runs, twice because a browser may ignore the first refusal, must not lose the result.
    await expect(dialog.getByText(/^Publishing\./)).toBeVisible();
    await page.keyboard.press("Escape");
    await page.keyboard.press("Escape");
    await expect(dialog).toBeVisible();
    release();
    await expect(result.getByText("Not finished: 1 of 2 lessons published")).toBeVisible();
    await expect(result.getByText("New topic two")).toBeVisible();
    await reviewShot(page, "f30-partial-dark");
    await dialog.getByRole("button", { name: "Continue" }).click();
    await expect(result.getByText("2 lessons published, the course is live")).toBeVisible();
    await reviewShot(page, "f30-finished-dark");

    // 6. A learner finds the course and opens a lesson.
    const context = await browser.newContext({ locale: "en-US" });
    const learner = await context.newPage();
    await signIn(learner, account("publishCourse"), `/courses/${slug}`);
    await expect(learner.getByRole("heading", { level: 1, name: title })).toBeVisible();
    await learner.goto(`/learn/e2e-two-${run}`);
    await expect(learner.getByRole("heading", { level: 1, name: "New topic two" })).toBeVisible();
    await context.close();
  });
});
