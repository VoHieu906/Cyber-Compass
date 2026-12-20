import type { Page } from "@playwright/test";
import { account } from "./support/accounts";
import { reviewShot } from "./support/review-shot";
import { expect, signIn, test } from "./support/test";

/**
 * Reader polish (D110) on a real lesson in both themes: the "On this page" panel fits the screen and keeps the
 * section being read in view inside its own scroll; an option in a shell block is a tab stop whose popover opens on
 * focus with the meaning itself and closes on Escape; comparison columns and the tension sides carry their colours.
 * Review screenshots only with E2E_REVIEW_SHOTS set (CLAUDE.md §6).
 */
const LESSON = "/learn/what-a-computer-really-is";

async function open(page: Page, theme: "light" | "dark") {
  await page.setViewportSize({ width: 1280, height: 720 });
  await page.emulateMedia({ colorScheme: theme });
  await signIn(page, account("uiPolish"));
  await page.goto(LESSON);
  await expect(page.locator("html")).toHaveClass(theme === "dark" ? /dark/ : /^(?!.*dark)/);
  await expect(page.locator("article h2").first()).toBeVisible();
}

const toc = (page: Page) => page.getByRole("navigation", { name: "On this page" });

for (const theme of ["light", "dark"] as const) {
  test(`screens: on this page, a command tooltip, a comparison and a tension block, ${theme} theme`, async ({
    page,
  }) => {
    await open(page, theme);
    await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight * 0.6));
    await page.waitForTimeout(400);
    await reviewShot(toc(page), `toc-${theme}`);

    const code = page.locator("pre", { hasText: "head -n" }).first();
    await code.evaluate((el) => el.scrollIntoView({ block: "center" }));
    await code.locator('[data-tok="option"]', { hasText: "-n" }).first().hover();
    await expect(page.getByTestId("option-popover")).toBeVisible();
    await reviewShot(page, `tooltip-${theme}`); // the viewport: the popover sits above the block
    await page.mouse.move(0, 0);

    const table = page.locator("table").first();
    await table.evaluate((el) => el.scrollIntoView({ block: "center" }));
    await reviewShot(table, `comparison-${theme}`);

    const tension = page.getByTestId("tension").first();
    await tension.evaluate((el) => el.scrollIntoView({ block: "center" }));
    await reviewShot(tension, `tension-${theme}`);
  });

  test(`the reader polish works in the ${theme} theme`, async ({ page }) => {
    await open(page, theme);

    // On this page: a bordered panel no taller than the screen under the header, its list scrolling on its own,
    // with the section being read kept in view inside it.
    const nav = toc(page);
    const box = (await nav.boundingBox())!;
    expect(box.y + box.height).toBeLessThanOrEqual(720);
    expect(await nav.evaluate((el) => getComputedStyle(el).borderTopWidth)).toBe("1px");
    expect(await nav.evaluate((el) => getComputedStyle(el).backgroundColor)).not.toBe(
      await page.locator("body").evaluate((el) => getComputedStyle(el).backgroundColor),
    );
    const list = nav.locator("ol");
    await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight - window.innerHeight * 1.5));
    const current = nav.locator('[aria-current="location"]');
    await expect(current).toBeVisible();
    const [item, inner] = await Promise.all([current.boundingBox(), list.boundingBox()]);
    expect(item!.y).toBeGreaterThanOrEqual(inner!.y - 1);
    expect(item!.y + item!.height).toBeLessThanOrEqual(inner!.y + inner!.height + 1);

    // A command tooltip by keyboard: the option is a tab stop, the popover is the meaning itself, Escape closes it.
    const code = page.locator("pre", { hasText: "head -n" }).first();
    const option = code.locator('[data-tok="option"]', { hasText: "-n" }).first();
    await option.focus();
    const popover = page.getByTestId("option-popover");
    await expect(popover).toBeVisible();
    await expect(popover).not.toContainText("-n option");
    await expect(popover).toContainText("from man head");
    await expect(page.locator(`[id="${await option.getAttribute("aria-describedby")}"]`)).toContainText(
      "from man head",
    );
    await page.keyboard.press("Escape");
    await expect(popover).toHaveCount(0);
    await expect(page.getByText("Options in this command")).toHaveCount(0);

    // Comparison: each compared thing has its own colour; tension: two hues on one gradient track.
    const heads = page.locator("table").first().locator("thead th");
    const colours = await heads.evaluateAll((ths) => ths.map((th) => getComputedStyle(th).backgroundColor));
    expect(new Set(colours).size).toBe(colours.length);
    const track = page.getByTestId("tension-gradient").first();
    await track.scrollIntoViewIfNeeded();
    expect(await track.evaluate((el) => getComputedStyle(el).backgroundImage)).toContain("linear-gradient");
  });
}
