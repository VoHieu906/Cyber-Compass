import { account } from "./support/accounts";
import { expect, signIn, test } from "./support/test";

/**
 * The assessment and the roadmap (F8 Phase 5, ARCHITECTURE §6.1 to §6.3): take the assessment,
 * read the result, choose a career, build the roadmap and open the knowledge map. These are the
 * middle steps of the learner journey, signed in straight to the assessment until the dashboard
 * returns (Phase 6).
 */
// The header bell polls /notifications/unread-count, a 404 until Phase 6 ports notifications.
test.use({ allowedConsole: /status of 404/ });

test("a learner takes the assessment, builds a roadmap and finds it on the knowledge map", async ({ page }) => {
  test.setTimeout(180_000);
  await signIn(page, account("roadmap"), "/assessment");

  await page.getByRole("button", { name: "Start the assessment" }).click();
  await page.waitForURL(/\/assessment\/attempts\/\d+$/);
  await expect(page.getByText("Question 1 of 40")).toBeVisible();
  await page.locator("fieldset").getByRole("radio").first().check();
  await expect(page.getByText("Answers saved", { exact: true })).toBeVisible();
  await page.getByRole("complementary").getByRole("button", { name: "Review and submit" }).click();
  await page.getByRole("button", { name: "Submit with unanswered questions" }).click();
  await page.waitForURL(/\/result$/);
  await expect(page.getByText("Overall score", { exact: true })).toBeVisible();
  await expect(page.locator("tbody tr")).toHaveCount(8);

  await page.goto("/careers/soc-analyst");
  await page.getByRole("button", { name: "Set as my goal" }).click();
  await expect(page.getByText("SOC Analyst is your career goal.", { exact: true })).toBeVisible();

  await page.goto("/roadmap");
  await page.getByRole("button", { name: "Build my roadmap" }).click();
  await expect(page.getByText("Stage 1").first()).toBeVisible();
  await expect(page.getByText(/Based on an assessment score of \d+%/)).toBeVisible();

  await page.goto("/roadmap/map");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await expect(page.getByText("Networking").first()).toBeVisible();
});
