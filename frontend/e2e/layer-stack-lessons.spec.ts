import { account } from "./support/accounts";
import { reviewShot } from "./support/review-shot";
import { expect, signIn, test } from "./support/test";

/**
 * Review screenshots of real lessons with layer stacks (F20, D105): the five lessons whose zoom blocks the
 * converter turned into layer stacks, and the OSI lesson's stack as stored before F20. Those five lessons
 * live only in a development database (they are admin-owned, not content files), so this spec runs only
 * when E2E_REVIEW_SHOTS names a folder, and skips a lesson the database does not have.
 */
const CONVERTED = [
  "what-a-computer-really-is",
  "everything-is-bits",
  "how-cpus-go-fast",
  "memory-hierarchy",
  "inside-a-file-system",
];

test.describe("layer stacks in lessons (review screenshots)", () => {
  test.skip(!process.env.E2E_REVIEW_SHOTS, "review screenshots only (E2E_REVIEW_SHOTS)");
  test.setTimeout(180_000);

  for (const slug of [...CONVERTED, "osi-model"]) {
    test(slug, async ({ page }) => {
      await page.setViewportSize({ width: 1280, height: 900 });
      await signIn(page, account("lesson"));
      const api = process.env.E2E_API_URL ?? "http://localhost:8000";
      const found = await page.request.get(`${api}/api/v1/lessons/${slug}`, {
        headers: { Accept: "application/json" },
      });
      test.skip(found.status() === 404, `${slug} is not in this database`);
      await page.goto(`/learn/${slug}`);
      await page.addStyleTag({ content: "header { visibility: hidden !important; }" });
      const stage = page.getByTestId("layer-stack-stage").first();
      const plain = page.getByRole("tablist").first();
      const block = slug === "osi-model" ? plain : stage;
      await expect(async () => block.scrollIntoViewIfNeeded({ timeout: 2_000 })).toPass({ timeout: 30_000 });
      await page.waitForTimeout(500);
      // A whole section: the heading and the block.
      const section = page.locator("section").filter({ has: block });
      if (block === stage) {
        // The geometry sizes every chip and header from its text: nothing is cut off.
        const cut = await stage
          .locator("[data-layer] .truncate")
          .evaluateAll((els) =>
            els
              .filter((e) => e.scrollWidth > e.clientWidth + 0.5)
              .map((e) => `${e.textContent} ${e.scrollWidth}>${e.clientWidth}`),
          );
        expect(cut).toEqual([]);
      }
      await reviewShot(section.first(), `lesson-${slug}`);
    });
  }
});
