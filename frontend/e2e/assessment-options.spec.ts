import { account } from "./support/accounts";
import { expect, signIn, test } from "./support/test";

/**
 * Option explanations (F16, D99) are off while an assessment attempt is open, so a question such as
 * "what does find -perm -4000 look for?" cannot be answered by hovering; they work on the result page.
 */
test("an open attempt shows no option popover or list and loads no dictionary; the result page does", async ({
  page,
}) => {
  test.setTimeout(180_000);
  const chunks: string[] = [];
  page.on("response", (r) => {
    if (/\/_next\/static\/.*\.js(\?|$)/.test(r.url())) chunks.push(r.url());
  });
  await signIn(page, account("assessmentOptions"), "/assessment");
  await page.getByRole("button", { name: "Start the assessment" }).click();
  await page.waitForURL(/\/assessment\/attempts\/\d+$/);

  const code = page.locator("pre", { hasText: "find / -perm -4000" });
  for (let i = 0; i < 40 && !(await code.isVisible()); i++) await page.getByRole("button", { name: "Next" }).click();
  await expect(code).toBeVisible();
  await expect(code.locator('[data-tok="option"]').first()).toHaveText("-perm"); // colours stay

  await page.waitForLoadState("networkidle");
  const before = chunks.length;
  await code.locator('[data-tok="option"]').first().hover();
  await page.waitForTimeout(500);
  await expect(page.getByTestId("option-popover")).toHaveCount(0);
  await expect(code.locator("[data-tok][tabindex]")).toHaveCount(0); // no option is a tab stop during an attempt
  await page.waitForLoadState("networkidle");
  expect(chunks.length).toBe(before); // nothing loaded on hover

  await page.getByRole("complementary").getByRole("button", { name: "Review and submit" }).click();
  await page.getByRole("button", { name: "Submit with unanswered questions" }).click();
  await page.waitForURL(/\/result$/);
  await expect(page.getByText("Overall score", { exact: true })).toBeVisible();

  const shown = page.locator("pre", { hasText: "find / -perm -4000" }).first();
  await shown.scrollIntoViewIfNeeded();
  await shown.locator('[data-tok="option"]', { hasText: "-perm" }).first().hover();
  await expect(page.getByTestId("option-popover")).toContainText("permission bits");
});
