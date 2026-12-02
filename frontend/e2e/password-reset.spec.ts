import { account } from "./support/accounts";
import { clearMail, linkTo, waitForMail } from "./support/mailpit";
import { clearLimits } from "./support/cli";
import { expect, login, test } from "./support/test";

/**
 * Forgot and reset password end to end (F8 Phase 2b): the request queues the mail, the worker
 * sends it to Mailpit, the link opens the reset page, and using it ends every session (J5). The
 * dashboard behind a login belongs to a later phase, so its not-yet-ported reads may 404.
 */
test.use({ allowedConsole: /status of (404|422)/ });
test.beforeAll(() => clearLimits());

test("a forgotten password is reset through the emailed link and signs out every device", async ({ browser, page }) => {
  const learner = account("reset");
  const newPassword = "Forgotten2026run";
  await clearMail(learner.email);

  // A device that is signed in when the reset happens.
  const other = await browser.newPage();
  await login(other, learner);

  await page.goto("/forgot-password");
  await page.getByLabel("Email").fill(learner.email);
  await page.getByRole("button", { name: "Send reset link" }).click();
  await expect(page.getByText(/a reset link is on its way/)).toBeVisible();

  const mail = await waitForMail(learner.email);
  expect(mail.subject).toBe("Reset your password");
  await page.goto(linkTo(mail, "/reset-password"));

  await page.getByLabel("Password", { exact: true }).fill(newPassword);
  await page.getByLabel("Confirm password").fill(newPassword);
  await page.getByRole("button", { name: "Save new password" }).click();
  await expect(page.getByText("Your password has been reset")).toBeVisible();

  // Every session ended: the other device is sent to log in.
  await other.goto("/settings/security");
  await expect(other).toHaveURL(/\/login/);
  await other.close();

  // The old password is refused and the new one works.
  await page.goto("/login");
  await page.getByLabel("Email").fill(learner.email);
  await page.getByLabel("Password", { exact: true }).fill(learner.password);
  await page.getByRole("button", { name: "Log in", exact: true }).click();
  await expect(page.getByRole("alert").filter({ hasText: /credentials/i })).toBeVisible();
  await page.getByLabel("Password", { exact: true }).fill(newPassword);
  await page.getByRole("button", { name: "Log in", exact: true }).click();
  await page.waitForURL("/dashboard");

  // The link works once (a fresh browser: the reset page is for guests).
  const guest = await browser.newPage();
  await guest.goto(linkTo(mail, "/reset-password"));
  await guest.getByLabel("Password", { exact: true }).fill("Another2026run");
  await guest.getByLabel("Confirm password").fill("Another2026run");
  await guest.getByRole("button", { name: "Save new password" }).click();
  await expect(guest.getByRole("alert").filter({ hasText: /not valid or has expired/ })).toBeVisible();
  await expect(guest.getByRole("link", { name: "Request a new link" })).toBeVisible();
  await guest.close();
});

test("a link with a wrong token is refused with a way to ask again", async ({ page }) => {
  const learner = account("reset");
  await page.goto(`/reset-password?token=not-a-token&email=${encodeURIComponent(learner.email)}`);
  await page.getByLabel("Password", { exact: true }).fill("Whatever2026run");
  await page.getByLabel("Confirm password").fill("Whatever2026run");
  await page.getByRole("button", { name: "Save new password" }).click();
  await expect(page.getByRole("alert").filter({ hasText: /not valid or has expired/ })).toBeVisible();
});
