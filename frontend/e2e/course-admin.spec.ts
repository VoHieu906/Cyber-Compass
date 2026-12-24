import { account } from "./support/accounts";
import type { Page } from "@playwright/test";
import { apiGet, expect, signIn, test } from "./support/test";
import { zip } from "./support/zip";

/**
 * Course admin (F9, D90): an admin creates a course, imports a course package that adds chapters,
 * lessons and a map, reads the preview, applies it, checks the structure and the map, then
 * publishes a lesson and the course. Everything is named e2e-*, so the purge removes it (courses
 * included), and it uses its own admin because the admin rate limit is per user.
 */
test.describe("course admin", () => {
  test.setTimeout(180_000);
  // The 422 is step 2's refusal to publish a course with no published lesson; the 404 is the course page's
  // progress call for a learner who has not enrolled.
  test.use({ allowedConsole: /status of (404|422)/ });

  test("an admin creates a course, imports its chapters, lessons and map, and publishes it", async ({ page }) => {
    const run = Date.now().toString(36);
    const slug = `e2e-course-${run}`;
    const title = `E2E course ${run}`;
    const gates = `e2e-gates-${run}`;
    const caches = `e2e-caches-${run}`;
    const problem = "How does a computer turn electricity into computation?";

    await signIn(page, account("courseAdmin"), "/admin/courses");

    // 1. Create the course in the form: it starts unpublished and empty.
    await page.getByRole("button", { name: "New course" }).click();
    let dialog = page.getByRole("dialog", { name: "New course" });
    await dialog.getByRole("button", { name: "Create course" }).click();
    await expect(dialog.getByText("This field is required.").first()).toBeVisible();
    await dialog.getByLabel("Title").fill(title);
    await dialog.getByLabel("Slug").fill(slug);
    await dialog.getByLabel("Summary").fill("How a computer is built.");
    await dialog.getByLabel("Description").fill("From gates to caches.");
    await dialog.getByLabel("Domain").selectOption({ index: 1 });
    await dialog.getByLabel("Objectives").fill("Name the parts of a CPU");
    await dialog.getByRole("button", { name: "Create course" }).click();
    await expect(page).toHaveURL(/\?course=\d+/);
    await expect(page.getByText("This course is not published")).toBeVisible();
    await expect(page.getByRole("button", { name: "Publish course", exact: true })).toBeVisible();

    // 2. Publishing it now is refused: it has no published lesson.
    await page.getByRole("button", { name: "Publish course", exact: true }).click();
    await page
      .getByRole("dialog", { name: "Publish this course?" })
      .getByRole("button", { name: "Publish course" })
      .click();
    await expect(page.getByText(/Publish at least one lesson/)).toBeVisible();
    await page.getByRole("dialog", { name: "Publish this course?" }).getByRole("button", { name: "Cancel" }).click();

    // 3. A course package for it: two chapters, two lessons and a map, as a zip.
    const lesson = (lessonSlug: string, name: string) => ({
      slug: lessonSlug,
      title: name,
      minutes: 5,
      summary: `${name}, in one sentence.`,
      objectives: [`Explain ${name.toLowerCase()}`],
      takeaways: [],
      resources: [],
      sections: [
        {
          key: "overview",
          heading: "Overview",
          type: "prose",
          payload: { text: `${name} explained in a few plain sentences.` },
          sources: [{ label: "RFC 2119", url: "https://www.rfc-editor.org/rfc/rfc2119", kind: "rfc" }],
        },
      ],
    });
    const manifest = {
      format: "cybercompass.content",
      format_version: 1,
      kind: "course",
      generator: "Playwright",
      target: { course: slug },
      chapters: [{ title: "Gates" }, { title: "Memory" }],
      documents: [
        { chapter: "Gates", document: lesson(gates, "Logic gates") },
        { chapter: 2, document: lesson(caches, "Caches") },
      ],
      graph: { version: 1, problem, layout: "auto", edges: [{ from: gates, to: caches, type: "builds-on" }] },
    };
    await page.getByRole("button", { name: "Import package" }).click();
    dialog = page.getByRole("dialog", { name: "Import a content package" });
    await dialog.getByLabel("Package file").setInputFiles({
      name: `${slug}.ccpkg.zip`,
      mimeType: "application/zip",
      buffer: zip({ "manifest.json": JSON.stringify(manifest) }),
    });
    await dialog.getByRole("button", { name: "Upload and check" }).click();

    // The preview says what the package does to the course, before anything is written.
    const course = dialog.getByRole("region", { name: "Course" });
    await expect(course.getByText(slug)).toBeVisible({ timeout: 60_000 });
    await expect(course.getByText("Course details unchanged")).toBeVisible();
    await expect(course.getByText("2 new chapters:")).toBeVisible();
    await expect(course.getByText("The course map will be created.")).toBeVisible();
    await expect(dialog.getByText("Logic gates")).toBeVisible();
    await expect(dialog.getByText("New lesson (draft)").first()).toBeVisible();
    await dialog.getByRole("button", { name: "Apply to drafts" }).click();
    await expect(dialog.locator('p.sr-only[role="status"]')).toHaveText(/Imported into drafts/, { timeout: 60_000 });
    await dialog.getByRole("button", { name: "Close" }).click();

    // 4. The structure and the map are there; the lessons are drafts and the course is still hidden.
    await expect(page.getByRole("heading", { level: 2, name: /Gates/ })).toBeVisible();
    await expect(page.getByRole("heading", { level: 2, name: /Memory/ })).toBeVisible();
    await expect(page.getByRole("link", { name: "Logic gates" })).toBeVisible();
    await expect(page.getByRole("link", { name: "Caches" })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Course map", level: 2 })).toBeVisible();
    await expect(page.getByRole("textbox", { name: "The big problem" })).toHaveValue(problem);
    await expect(page.getByText("This course is not published")).toBeVisible();

    // 5. Publish one lesson in the editor, then the course.
    await page.getByRole("link", { name: "Logic gates" }).click();
    await expect(page.getByRole("heading", { level: 1, name: "Logic gates" })).toBeVisible();
    await page.getByRole("button", { name: "Publish" }).click();
    await page.getByRole("dialog").getByRole("button", { name: "Publish" }).click();
    await expect(page.getByText("Published. Learners now see this version.")).toBeVisible();

    await page.goto(`/admin/courses?course=${await courseId(page, slug)}`);
    await page.getByRole("button", { name: "Publish course", exact: true }).click();
    await page
      .getByRole("dialog", { name: "Publish this course?" })
      .getByRole("button", { name: "Publish course" })
      .click();
    await expect(page.getByRole("button", { name: "Unpublish course" })).toBeVisible();
    await expect(page.getByText("This course is not published")).toHaveCount(0);

    // Learners now find it.
    await page.goto(`/courses/${slug}`);
    await expect(page.getByRole("heading", { level: 1, name: title })).toBeVisible();
  });
});

/** The course's admin id, from the admin list the page itself uses. */
async function courseId(page: Page, slug: string): Promise<number> {
  const courses = await apiGet<{ id: number; slug: string }[]>(page, "/api/v1/admin/content/courses");
  return courses.find((c) => c.slug === slug)!.id;
}
