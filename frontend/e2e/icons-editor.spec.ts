import fs from "node:fs";
import path from "node:path";
import { account } from "./support/accounts";
import { expect, pageOverflow, signIn, test } from "./support/test";

/**
 * Icons in the editor and the gallery (F13 Part C, D96): an admin gives a step an icon through the picker, the draft
 * keeps it after a reload (and keeps it while the text is edited), the preview draws it; the Icons page lists the
 * whole registry and finds an icon by a keyword, without sideways scroll at a phone width. Posts made here belong to
 * the e2e admin and go with the purge.
 */
test.describe("icons in the editor", () => {
  test.setTimeout(120_000);

  test("an admin picks an icon for a step and it survives a reload", async ({ page }) => {
    await signIn(page, account("admin"));
    await page.goto("/admin/posts");
    await page.getByRole("button", { name: "New post" }).click();
    const dialog = page.getByRole("dialog");
    await dialog.getByLabel("Title").fill(`E2E icons ${Date.now()}`);
    await dialog.getByRole("button", { name: "Create and edit" }).click();
    await expect(page.getByRole("heading", { level: 2, name: "Post details" })).toBeVisible();
    await page.getByLabel("Summary").fill("Icons, written by the end-to-end suite.");

    await page
      .getByRole("button", { name: /^Steps/ })
      .first()
      .click();
    await page.getByRole("textbox", { name: "Steps 1" }).fill("Open a terminal.");
    await page.getByRole("button", { name: "Steps 1: icon, now none. Choose an icon" }).click();
    const picker = page.getByRole("dialog");
    await picker.getByRole("searchbox", { name: "Search icons" }).fill("shell"); // a keyword of `terminal`
    await expect(picker.getByRole("button")).toHaveCount(2); // the close button and the one icon
    await picker.getByRole("button", { name: "Terminal (terminal)" }).click();
    await expect(page.getByRole("button", { name: /^Steps 1: icon, now Terminal/ })).toBeVisible();

    // Editing the text keeps the icon.
    await page.getByRole("textbox", { name: "Steps 1" }).fill("Open a terminal window.");
    await page.getByRole("button", { name: "Save draft" }).click();
    await expect(page.getByText("Draft saved.")).toBeVisible();

    await page.reload();
    await expect(page.getByRole("textbox", { name: "Steps 1" })).toHaveValue("Open a terminal window.");
    await expect(page.getByRole("button", { name: /^Steps 1: icon, now Terminal/ })).toBeVisible();

    await page.getByRole("tab", { name: "Preview" }).click();
    await expect(page.locator('[data-icon="terminal"]').first()).toBeAttached({ timeout: 15_000 });
  });

  for (const [size, width, height] of [
    ["1280", 1280, 900],
    ["360", 360, 740],
  ] as const) {
    for (const theme of ["light", "dark"] as const) {
      test(`the Icons page lists the registry at ${size} px, ${theme} theme`, async ({ page }, testInfo) => {
        await page.setViewportSize({ width, height });
        await page.emulateMedia({ colorScheme: theme });
        await signIn(page, account("admin"));
        await page.goto("/admin/icons");
        await expect(page.getByRole("heading", { level: 1, name: "Icons" })).toBeVisible();
        const cells = page.locator("main section[aria-labelledby] li");
        await expect(cells).toHaveCount(117);
        await expect(page.locator("[data-icon]")).toHaveCount(117, { timeout: 30_000 });
        await expect(page.getByText("circuit-board", { exact: true })).toBeVisible(); // kernel's Lucide icon
        expect(await pageOverflow(page)).toBe(0);

        const body = await page.screenshot({ fullPage: true });
        await testInfo.attach(`icons-page-${size}-${theme}`, { body, contentType: "image/png" });
        const dir = process.env.SHOTS_DIR;
        if (dir) {
          fs.mkdirSync(dir, { recursive: true });
          fs.writeFileSync(path.join(dir, `icons-page-${size}-${theme}.png`), body);
        }

        await page.getByRole("searchbox", { name: "Search icons" }).fill("password");
        await expect(page.getByRole("status")).toHaveText("1 icon");
      });
    }
  }
});
