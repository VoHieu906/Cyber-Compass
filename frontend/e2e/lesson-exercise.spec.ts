import { account } from "./support/accounts";
import { answer, solutions, type ExerciseResult } from "./support/exercise";
import { expect, signIn, test } from "./support/test";

/**
 * Lessons and exercises (F8 Phase 4, ARCHITECTURE §6.4): the exercise part of the learner journey,
 * signed in straight to the lesson until the dashboard returns (Phase 6). A lesson with an exercise
 * is completed by passing it; the key never reaches the page before an attempt.
 */
const LESSON = "osi-model";

// The header bell polls /notifications/unread-count, a 404 until Phase 6 ports notifications.
test.use({ allowedConsole: /status of 404/ });

test("a learner fails the exercise, reads the revealed answers, passes it and completes the lesson", async ({
  page,
}) => {
  await signIn(page, account("lesson"), `/learn/${LESSON}`);
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await page.getByRole("main").getByRole("link", { name: "Take the exercise" }).click();
  await page.waitForURL(`/learn/${LESSON}/exercise`);
  await expect(page.getByText(/^Question 1 of \d+$/)).toBeVisible();
  expect(await page.content(), "no answer key before submission").not.toContain('"correct_answer"');

  await page.getByRole("button", { name: "Review and submit" }).first().click();
  const failed = page.waitForResponse(
    (r) => r.url().endsWith(`/lessons/${LESSON}/exercise/attempts`) && r.request().method() === "POST",
  );
  await page.getByRole("button", { name: "Submit anyway" }).click();
  const result = ((await (await failed).json()) as { data: ExerciseResult }).data;
  expect(result.passed).toBe(false);
  await expect(page.getByText("Not passed yet: 0%")).toBeVisible();

  const answers = solutions(result);
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByText(`0 of ${answers.length} answered`)).toBeVisible();
  for (const [i, solution] of answers.entries()) {
    await expect(page.getByText(`Question ${i + 1} of ${answers.length}`, { exact: true })).toBeVisible();
    await answer(page, solution);
    const last = i === answers.length - 1;
    await page
      .getByRole("main")
      .getByRole("button", { name: last ? "Review and submit" : "Next", exact: true })
      .last()
      .click();
  }
  await expect(page.getByText("Every question has an answer")).toBeVisible();
  await page.getByRole("button", { name: "Submit answers" }).click();
  await expect(page.getByText("Passed with 100%")).toBeVisible();
  await expect(page.getByText("The lesson is complete.")).toBeVisible();

  await page.goto(`/learn/${LESSON}`);
  await expect(page.getByText("Lesson completed").first()).toBeVisible();
});
