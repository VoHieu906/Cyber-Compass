import { reviewShot } from "./support/review-shot";
import { account } from "./support/accounts";
import { expect, signIn, test } from "./support/test";

/**
 * F18 Part B (D102), read-only: the Lessons list counts the working copy, so the Computer
 * Architecture 101 lessons (imported as drafts, never published) show their blocks, not "0 blocks".
 */
test("a draft-only lesson shows its draft block counts in the list", async ({ page }) => {
  await signIn(page, account("admin"));
  await page.goto("/admin/lessons?q=the-instruction-cycle");
  const row = page.getByRole("row", { name: /instruction cycle/i }).first();
  await expect(row).toBeVisible();
  await expect(row).toContainText(/[1-9]\d* blocks/);
  await expect(row).not.toContainText(/\b0 blocks/);
  await expect(row).toContainText(/[1-9]\d* visual/);
  await reviewShot(page, "f18-counts-light");
});
