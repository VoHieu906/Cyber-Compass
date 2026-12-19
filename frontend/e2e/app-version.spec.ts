import { readFileSync } from "node:fs";
import { expect, test } from "./support/test";

/** The footer shows the version from the repository's VERSION file (a local build adds -dev+<sha>). */
const version = readFileSync("../VERSION", "utf8").trim();

test("the footer shows the app version and its build on keyboard focus", async ({ page }) => {
  await page.goto("/");
  const stamp = page.getByTestId("app-version");
  await expect(stamp).toHaveText(new RegExp(`^v${version.replaceAll(".", "\\.")}(-dev\\+\\w+(\\.dirty)?)?$`));
  await stamp.focus();
  await expect(page.getByRole("tooltip")).toHaveText(/^Build (\w+), \d{4}-\d{2}-\d{2}$/);
  await page.keyboard.press("Escape");
  await expect(page.getByRole("tooltip")).toBeHidden();
});
