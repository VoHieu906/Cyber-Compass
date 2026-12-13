import { reviewShot } from "./support/review-shot";
import { account } from "./support/accounts";
import { firstChapter, makeLesson } from "./support/admin-api";
import { expect, signIn, test } from "./support/test";

/**
 * F18 Part B (D102), read-only on the list: the Lessons list counts the working copy, so a lesson
 * that exists only as a draft (never published) shows its blocks, not "0 blocks". The spec makes
 * its own e2e-* draft (a prose block and a visual layer stack), so it needs no local content.
 */
test("a draft-only lesson shows its draft block counts in the list", async ({ page }) => {
  await signIn(page, account("admin"));
  const slug = `e2e-counts-${Date.now()}`;
  await makeLesson(page, await firstChapter(page), `E2E counts ${slug}`, slug, [
    { type: "prose", heading: "Intro", payload: { text: "Hello" } },
    {
      type: "layer-stack",
      heading: "Layers",
      payload: { layers: [{ name: "Top", description: "First." }, { name: "Bottom", description: "Second." }] },
    },
  ]);

  await page.goto(`/admin/lessons?q=${slug}`);
  const row = page.getByRole("row", { name: new RegExp(`E2E counts ${slug}`) }).first();
  await expect(row).toBeVisible();
  // The draft's own counts, not the "0 blocks" of a lesson with no live version.
  await expect(row.getByRole("cell", { name: "2 blocks · 1 visual", exact: true })).toBeVisible();
  await reviewShot(page, "f18-counts-light");
});
