import type { Page } from "@playwright/test";
import { account } from "./support/accounts";
import { expect, signIn, test } from "./support/test";

/**
 * Shell code is coloured by role (F15, D98): in a lesson's code block, with a legend and a hover
 * highlight, and in the lab terminal's history (not its input). Colours never change what is
 * copied, and no token is a tab stop. The contrast of every colour is a unit test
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
  test("a lesson's bash block is coloured, has a legend, and copies exactly", async ({ page, context }) => {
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

    // The legend lists the roles in this block, is hidden from assistive technology, and offers no tab stop.
    const frame = block.locator("xpath=ancestor::div[@data-shell-frame][1]");
    const legend = frame.locator("[data-legend]");
    await expect(legend.first()).toBeVisible();
    const listed = await legend.evaluateAll((els) => els.map((e) => e.getAttribute("data-legend")));
    const used = await block
      .locator("[data-tok]")
      .evaluateAll((els) => [...new Set(els.map((e) => e.getAttribute("data-tok")))]);
    expect([...listed].sort()).toEqual(used.filter((r) => r !== "text").sort());
    expect(
      await frame
        .locator("[data-tok], [data-legend]")
        .evaluateAll((els) => els.some((e) => e.matches("a, button, [tabindex]"))),
    ).toBe(false);

    // Pointing at a token highlights its role; leaving clears it.
    await command.hover();
    await expect(frame).toHaveAttribute("data-active", "command");
    await page.mouse.move(0, 0);
    await expect(frame).not.toHaveAttribute("data-active");

    // Copy gives the original text (the Windows clipboard turns \n into \r\n on the way back).
    await frame.getByRole("button", { name: /copy/i }).click();
    expect((await page.evaluate(() => navigator.clipboard.readText())).replace(/\r\n/g, "\n")).toBe(
      await block.locator("code").evaluate((e) => e.textContent),
    );
  });

  test("the lab terminal colours the history, not the input", async ({ page }) => {
    await signIn(page, account("shell"));
    await page.goto(LAB);
    await page.getByRole("button", { name: "Start the lab" }).click();
    const input = page.locator("#lab-command");
    await expect(input).toBeVisible();

    const log = page.getByRole("log").locator("li");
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
