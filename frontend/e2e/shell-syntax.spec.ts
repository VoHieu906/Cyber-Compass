import type { Page } from "@playwright/test";
import { account } from "./support/accounts";
import { expect, signIn, test } from "./support/test";

/**
 * Shell code is coloured by role (F15, D98): in a lesson's code block and in
 * the lab terminal's history (not its input). Colours never change what is copied. The contrast of every colour is a unit test
 * (src/styles/syntax-contrast.test.ts); this spec checks the real pages.
 */
const LESSON = "/learn/hashing-and-passwords"; // its first code block is bash with a comment
const LAB = "/labs/investigate-a-suspicious-login";

const roleColour = (page: Page, selector: string) =>
  page
    .locator(selector)
    .first()
    .evaluate((e) => getComputedStyle(e).color);

test.describe("shell syntax colouring", () => {
  test("a lesson's bash block is coloured and copies exactly", async ({ page, context }) => {
    await context.grantPermissions(["clipboard-read", "clipboard-write"]);
    await signIn(page, account("shell"));
    await page.goto(LESSON);
    const block = page.locator("pre", { has: page.locator('[data-tok="command"]') }).first();
    await expect(block).toBeVisible();

    // The roles are distinguished by more than text: colour, and weight or style.
    const command = block.locator('[data-tok="command"]').first();
    await expect(command).toHaveText("echo");
    const [commandColour, inkColour] = await Promise.all([
      roleColour(page, 'pre [data-tok="command"]'),
      block.evaluate((e) => getComputedStyle(e.querySelector("code")!).color),
    ]);
    expect(commandColour).not.toBe(inkColour);
    expect(await command.evaluate((e) => getComputedStyle(e).fontWeight)).toBe("500");
    expect(
      await block
        .locator('[data-tok="comment"]')
        .first()
        .evaluate((e) => getComputedStyle(e).fontStyle),
    ).toBe("italic");

    // Copy gives the original text (the Windows clipboard turns \n into \r\n on the way back).
    await block.locator("xpath=..").getByRole("button", { name: /copy/i }).click();
    expect((await page.evaluate(() => navigator.clipboard.readText())).replace(/\r\n/g, "\n")).toBe(
      await block.locator("code").evaluate((e) => e.textContent),
    );
  });

  test("an option shows its explanation on hover and on focus, with the same words for screen readers", async ({
    page,
  }) => {
    await signIn(page, account("shell"));
    await page.goto("/learn/linux-filesystem-navigation");
    const block = page.locator("pre", { hasText: "ls -la" }).first();
    await expect(block).toBeVisible();
    const option = block.locator('[data-tok="option"]', { hasText: "-la" }).first();

    // Hover opens one popover above the line, with a link to the source; Escape closes it.
    await option.hover();
    const popover = page.getByTestId("option-popover");
    await expect(popover).toContainText("Use a long listing format.");
    await expect(popover).toContainText("Do not ignore entries starting with .");
    await expect(popover.getByRole("link", { name: "from man ls", includeHidden: true })).toHaveAttribute(
      "href",
      /^https:\/\//,
    );
    const [pop, line] = await Promise.all([popover.boundingBox(), option.boundingBox()]);
    expect(pop!.y + pop!.height).toBeLessThanOrEqual(line!.y + 1); // above the line, not over it
    await page.keyboard.press("Escape");
    await expect(popover).toHaveCount(0);

    // Each option is a tab stop (D110) that opens its popover on focus, is described for screen readers by the
    // same words, and closes on Escape; nothing else in the code is a stop, and there is no list under the block.
    expect(await block.locator("[data-tok][tabindex]:not([data-tok=option])").count()).toBe(0);
    await option.focus();
    await expect(popover).toContainText("Use a long listing format.");
    const described = await option.getAttribute("aria-describedby");
    await expect(page.locator(`[id="${described}"]`)).toContainText("Use a long listing format.");
    await page.keyboard.press("Escape");
    await expect(popover).toHaveCount(0);
    await expect(page.getByText("Options in this command")).toHaveCount(0);
  });

  test("the lab terminal colours the history, not the input", async ({ page }) => {
    await signIn(page, account("shell"));
    await page.goto(LAB);
    await page.getByRole("button", { name: "Start the lab" }).click();
    const input = page.locator("#lab-command");
    await expect(input).toBeVisible();

    const log = page.getByRole("log").locator("> ol > li"); // a pipe lists its stages inside its entry
    await input.fill("cat notes.txt | grep -c SEC");
    await input.press("Enter");
    await expect(log).toHaveCount(1);

    const line = log.first();
    await expect(line.locator('[data-tok="command"]').first()).toHaveText("cat");
    await expect(line.locator('[data-tok="operator"]').first()).toHaveText("|");
    await expect(line.locator('[data-tok="option"]').first()).toHaveText("-c");
    // The output is as it was, the input is a plain field.
    await expect(line.locator("pre [data-tok]")).toHaveCount(0);
    await expect(input.locator("[data-tok]")).toHaveCount(0);
    // Words break only where they do not fit (no break-all).
    expect(
      await line
        .locator("span")
        .first()
        .evaluate((e) => getComputedStyle(e).overflowWrap),
    ).toBe("anywhere");
  });
});
