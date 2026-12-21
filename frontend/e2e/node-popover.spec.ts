import type { Locator, Page } from "@playwright/test";
import { account } from "./support/accounts";
import { reviewShot } from "./support/review-shot";
import { expect, pageOverflow, signIn, test } from "./support/test";

/**
 * Node details open in a popover beside the node (D111), the layer stack's anchored popover (D106): on real lessons,
 * a click on a node of a tree, a flow, a feedback loop, a topology or a cluster opens it next to the node with no page
 * scroll and nothing wider than the page; Escape closes it and focus returns to the node. Review screenshots only
 * with E2E_REVIEW_SHOTS set (CLAUDE.md §6).
 */
const CASES = [
  { name: "tree", lesson: "/learn/inside-a-file-system", node: (p: Page) => graphNode(p, "tree") },
  { name: "flow", lesson: "/learn/booting-a-computer", node: (p: Page) => graphNode(p, "flow") },
  {
    name: "loop",
    lesson: "/learn/processes",
    node: (p: Page) => p.locator('[data-testid="loop-block"] [data-node-id][data-selects]').first(),
  },
  {
    name: "topology",
    lesson: "/learn/vlans",
    node: (p: Page) => p.locator('[data-block="topology"] g[role="button"]').first(),
  },
  { name: "cluster", lesson: "/learn/booting-a-computer", node: (p: Page) => p.getByTestId("cluster-item").first() },
] as const;

/** The first node with a detail in the lesson's first block of that type. */
function graphNode(page: Page, type: "tree" | "flow") {
  return page.locator(`[data-block="${type}"]:not(:has([data-testid="loop-block"])) g[role="button"]`).first();
}

async function open(page: Page, lesson: string, width: number) {
  await page.setViewportSize({ width, height: 800 });
  await signIn(page, account("nodePopover"));
  await page.goto(lesson);
  await expect(page.locator("article h2").first()).toBeVisible();
}

/** Brings the node to the middle of the screen, as a reader would, and waits for it to settle. */
async function reach(node: Locator) {
  await expect(node).toBeAttached({ timeout: 30_000 });
  await node.evaluate((el) => el.scrollIntoView({ block: "center" }));
  await expect(node).toBeInViewport();
  await node.page().waitForTimeout(300);
}

for (const c of CASES) {
  for (const theme of ["light", "dark"] as const) {
    test(`screens: ${c.name} node detail, ${theme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: theme });
      await open(page, c.lesson, 1280);
      const node = c.node(page);
      await reach(node);
      await node.click();
      await page.waitForTimeout(300);
      await reviewShot(page, `${c.name}-${theme}`);
    });
  }
}

for (const c of CASES) {
  for (const width of [320, 768, 1280]) {
    test(`${c.name}: a click opens the detail beside the node, with no scroll and no overflow at ${width} px`, async ({
      page,
    }) => {
      await open(page, c.lesson, width);
      const node = c.node(page);
      await reach(node);
      const before = await page.evaluate(() => window.scrollY);
      await node.click();
      const popover = page.getByRole("dialog");
      await expect(popover).toBeVisible();
      await expect(popover).toBeInViewport({ ratio: 1 });
      expect(await page.evaluate(() => window.scrollY)).toBe(before);
      expect(await pageOverflow(page)).toBeLessThanOrEqual(0);
      const side = await popover.getAttribute("data-side");
      if (width < 640) expect(side).toBe("sheet");
      else {
        // Beside the node: never over it.
        expect(["right", "left", "top", "bottom"]).toContain(side);
        const [a, b] = await Promise.all([node.boundingBox(), popover.boundingBox()]);
        const overlap =
          Math.min(a!.x + a!.width, b!.x + b!.width) - Math.max(a!.x, b!.x) > 1 &&
          Math.min(a!.y + a!.height, b!.y + b!.height) - Math.max(a!.y, b!.y) > 1;
        expect(overlap).toBe(false);
      }
      // The detail is in the popover (more than the title), not in a panel under the diagram.
      const title = (await popover.getAttribute("aria-label")) ?? "";
      expect(((await popover.innerText()).replace(title, "").trim()).length).toBeGreaterThan(0);

      // Escape closes it and focus is back on the node.
      await page.keyboard.press("Escape");
      await expect(popover).toHaveCount(0);
      await expect(node).toBeFocused();
    });
  }
}

test("keyboard: Enter on a node opens it, Tab moves into it, Shift+Tab returns, Escape closes", async ({ page }) => {
  await open(page, "/learn/inside-a-file-system", 1280);
  const node = graphNode(page, "tree");
  await reach(node);
  await node.focus();
  await page.keyboard.press("Enter");
  const popover = page.getByRole("dialog");
  await expect(popover).toBeVisible();
  await page.keyboard.press("Tab");
  await expect(popover.getByRole("button", { name: "Close" })).toBeFocused();
  await page.keyboard.press("Shift+Tab");
  await expect(node).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(popover).toHaveCount(0);
  await expect(node).toBeFocused();
});

test("a click outside closes it; a click on another node moves it", async ({ page }) => {
  await open(page, "/learn/inside-a-file-system", 1280);
  const nodes = page.locator('[data-block="tree"] g[role="button"]');
  await reach(nodes.first());
  await nodes.first().click();
  const popover = page.getByRole("dialog");
  await expect(popover).toBeVisible();
  const first = await popover.textContent();
  await nodes.nth(1).click();
  await expect(popover).toBeVisible();
  expect(await popover.textContent()).not.toBe(first);
  await page.locator("article h2").first().click({ force: true });
  await expect(popover).toHaveCount(0);
});
