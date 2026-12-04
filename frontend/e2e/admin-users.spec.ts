import { account } from "./support/accounts";
import { clearLimits } from "./support/cli";
import { expect, signIn, test } from "./support/test";

/**
 * User administration against the Go API (F8 Phase 9, ARCHITECTURE §6.6): an admin finds a new
 * account, suspends it (its owner is signed out at once), reactivates it, and the audit log tells
 * who did what. The account is registered here as e2e-*@example.test, so the run's teardown removes it.
 */
// The learner's own sign-out shows as a 401 once; the admin API answers a learner with 403.
test.use({ allowedConsole: /status of (401|403)/ });
test.beforeAll(() => clearLimits());

test("an admin suspends and reactivates an account and the audit log says so", async ({ browser, page }) => {
  test.setTimeout(180_000);
  const email = `e2e-admin-users-${Date.now()}@example.test`;

  // The learner registers in a browser of their own.
  const learnerContext = await browser.newContext();
  const learner = await learnerContext.newPage();
  await learner.goto("/register");
  await learner.getByLabel("Full name").fill("Suspend Me");
  await learner.getByLabel("Email").fill(email);
  await learner.getByLabel("Password", { exact: true }).fill("Suspended2026run");
  await learner.getByLabel("Confirm password").fill("Suspended2026run");
  await learner.getByRole("button", { name: "Create account" }).click();
  await learner.waitForURL("/dashboard");

  // The admin finds them and opens their page.
  await signIn(page, account("admin"));
  await page.goto("/admin/users");
  await page.getByRole("main").getByRole("searchbox").fill(email);
  // The search writes its query to the address after a pause; a click before that is overtaken by it.
  await expect(page).toHaveURL(/[?&]q=/);
  await page.getByRole("main").getByRole("link", { name: "Suspend Me" }).click();
  await expect(page.getByRole("heading", { name: "Suspend Me", level: 1 })).toBeVisible();

  // A reason is required; suspending signs the learner out at once.
  await page.getByRole("button", { name: "Suspend", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Reason").fill("no");
  await dialog.getByRole("button", { name: "Suspend", exact: true }).click();
  await expect(dialog.getByText("Write at least")).toBeVisible();
  await dialog.getByLabel("Reason").fill("Repeated spam in the comments");
  await dialog.getByRole("button", { name: "Suspend", exact: true }).click();
  await expect(page.getByText("Suspend Me is suspended.")).toBeVisible();
  await expect(page.getByText("Reason: Repeated spam in the comments", { exact: true })).toBeVisible();

  await learner.reload();
  await expect(learner).toHaveURL(/\/login/);
  await learnerContext.close();

  // Reactivating lifts it, and the log names both actions.
  await page.getByRole("button", { name: "Reactivate", exact: true }).click();
  await expect(page.getByText("The account is active again.")).toBeVisible();
  await page.goto("/admin/audit");
  await expect(page.getByRole("main").getByText(/suspended/).first()).toBeVisible();
  await expect(page.getByRole("main").getByText(/reactivated/).first()).toBeVisible();
});

test("a learner is told the console is for admins", async ({ page }) => {
  await signIn(page, account("search"));
  await page.goto("/admin/users");
  await expect(page.getByRole("heading", { name: "Admins only" })).toBeVisible();
});
