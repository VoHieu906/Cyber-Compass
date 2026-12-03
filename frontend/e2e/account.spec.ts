import { account } from "./support/accounts";
import { clearLimits } from "./support/cli";
import { expect, login, test } from "./support/test";

/**
 * Accounts against the Go API (F8 Phase 2a): registering signs in, the settings forms save, and
 * changing the password ends every session (J5, E21). The dashboard behind a login belongs to a
 * later phase, so these tests allow its not-yet-ported reads to fail with 404.
 */
test.use({ allowedConsole: /status of (404|422|429)/ });
test.beforeAll(() => clearLimits());

test("registering signs the new learner in", async ({ page }) => {
  await page.goto("/register");
  await page.getByLabel("Full name").fill("Account Learner");
  await page.getByLabel("Email").fill(`e2e-register-${Date.now()}@example.test`);
  await page.getByLabel("Password", { exact: true }).fill("Register2026run");
  await page.getByLabel("Confirm password").fill("Register2026run");
  await page.getByRole("button", { name: "Create account" }).click();
  await page.waitForURL("/dashboard");
  await expect(page.getByRole("button", { name: /^Account: Account Learner/ })).toBeVisible();

  // The session survives a reload: the cookie is HttpOnly and sent by the browser.
  await page.reload();
  await expect(page.getByRole("button", { name: /^Account: Account Learner/ })).toBeVisible();
});

test("a taken email is refused on its field", async ({ page }) => {
  await page.goto("/register");
  await page.getByLabel("Full name").fill("Someone Else");
  await page.getByLabel("Email").fill(account("account").email);
  await page.getByLabel("Password", { exact: true }).fill("Register2026run");
  await page.getByLabel("Confirm password").fill("Register2026run");
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page.getByText("This email is already registered.")).toBeVisible();
  await expect(page).toHaveURL(/\/register/);
});

test("profile and preferences save and survive a reload", async ({ page }) => {
  const learner = account("account");
  await login(page, learner);

  await page.goto("/settings/profile");
  await page.getByLabel("Full name").fill("Renamed Learner");
  await page.getByLabel("Phone number").fill("+84 90 123 4567");
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("Changes saved.")).toBeVisible();
  await page.reload();
  await expect(page.getByLabel("Full name")).toHaveValue("Renamed Learner");
  await expect(page.getByLabel("Phone number")).toHaveValue("+84 90 123 4567");

  // A phone number the API refuses is worded on its field, in the language of the app.
  await page.getByLabel("Phone number").fill("call me");
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByLabel("Phone number")).toHaveAttribute("aria-invalid", "true");

  await page.goto("/settings/preferences");
  // The header has a theme switch too; this is the one in the settings panel.
  const dark = page.locator("#main").getByRole("radio", { name: "Dark" });
  await dark.check();
  await expect(page.getByText("Saved to your account.")).toBeVisible();
  await page.reload();
  await expect(dark).toBeChecked();
});

test("changing the password signs out every device and the new password works", async ({ browser, page }) => {
  const learner = account("account");
  const oldPassword = learner.password;
  const newPassword = "Changed2026run";

  // A second device, signed in with the same account.
  const other = await browser.newPage();
  await login(other, learner);

  await login(page, learner);
  await page.goto("/settings/security");
  await page.getByLabel("Current password").fill(oldPassword);
  await page.getByLabel("New password", { exact: true }).fill(newPassword);
  await page.getByLabel("Confirm new password").fill(newPassword);
  await page.getByRole("button", { name: "Update password" }).click();

  await page.waitForURL(/\/login\?notice=password-changed/);
  await expect(page.getByText(/every device was signed out/)).toBeVisible();

  // The other device lost its session too.
  await other.goto("/settings/security");
  await expect(other).toHaveURL(/\/login/);
  await other.close();

  // The old password is refused; the new one signs in.
  await page.getByLabel("Email").fill(learner.email);
  await page.getByLabel("Password", { exact: true }).fill(oldPassword);
  await page.getByRole("button", { name: "Log in", exact: true }).click();
  await expect(page.getByRole("alert").filter({ hasText: /credentials/i })).toBeVisible();
  await page.getByLabel("Password", { exact: true }).fill(newPassword);
  await page.getByRole("button", { name: "Log in", exact: true }).click();
  await page.waitForURL("/dashboard");
});

test("five wrong passwords lock that email for a minute with a countdown", async ({ page }) => {
  const learner = account("account");
  // Another worker's beforeAll clears every stored window (clearLimits), which can land between the
  // five failures and the sixth try; the whole sequence then runs again on a fresh email.
  await expect(async () => {
    const email = `lockout-${Date.now()}@example.test`;
    await page.goto("/login");
    for (let i = 0; i < 5; i += 1) {
      await page.getByLabel("Email").fill(email);
      await page.getByLabel("Password", { exact: true }).fill("not-the-password-1");
      await page.getByRole("button", { name: "Log in", exact: true }).click();
      await expect(page.getByRole("alert").filter({ hasText: /credentials/i })).toBeVisible();
    }
    // The sixth attempt is locked whatever the password, and says for how long.
    await page.getByLabel("Email").fill(email);
    await page.getByLabel("Password", { exact: true }).fill(learner.password);
    await page.getByRole("button", { name: "Log in", exact: true }).click();
    await expect(page.getByRole("alert").filter({ hasText: /Try again in \d+ seconds?/ })).toBeVisible({ timeout: 3000 });
  }).toPass({ timeout: 60_000 });
});
