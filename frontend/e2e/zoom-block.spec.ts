import fs from "node:fs";
import path from "node:path";
import type { Locator, TestInfo } from "@playwright/test";
import { account } from "./support/accounts";
import { publishPost } from "./support/blog";
import { expect, pageOverflow, signIn, test } from "./support/test";

/**
 * The zoom block (F10, D91) in the reader: an e2e post carries the memory-hierarchy example (the block's
 * own valid fixture), read at a desktop and a phone width. Zooming in and out by keyboard, the breadcrumb,
 * the strip of chips, the "same as above" line, no sideways scroll, and print showing every level.
 * The post belongs to the e2e admin and goes with the purge. Screenshots are attached to the report.
 */
const FIXTURE = path.resolve(__dirname, "../../backend/contracts/blocks/fixtures/zoom.valid.json");
const example = (JSON.parse(fs.readFileSync(FIXTURE, "utf8")) as Record<string, unknown>[])[0];

/** Attaches a screenshot of the block; with ZOOM_SHOTS_DIR set, also keeps it on disk (attachments are dropped when a test passes). */
async function shot(zoom: Locator, testInfo: TestInfo, name: string) {
  // The sticky site header would cover the top of a tall element; it is not part of the block.
  await zoom.page().addStyleTag({ content: "header { visibility: hidden !important; }" });
  await zoom.page().waitForTimeout(700); // let the zoom animation settle
  const body = await zoom.screenshot();
  await testInfo.attach(name, { body, contentType: "image/png" });
  const dir = process.env.ZOOM_SHOTS_DIR;
  if (dir) {
    fs.mkdirSync(dir, { recursive: true });
    fs.writeFileSync(path.join(dir, `${name}.png`), body);
  }
}

test.describe("zoom block", () => {
  test.setTimeout(120_000);
  let slug = "";

  test.beforeAll(async ({ browser }) => {
    slug = `e2e-zoom-${Date.now().toString(36)}`;
    const admin = await browser.newPage();
    await signIn(admin, account("zoomAdmin"));
    await publishPost(admin, {
      slug,
      title: "E2E memory hierarchy",
      summary: "A zoom block, for the end-to-end suite.",
      tags: ["e2e-zoom"],
      sections: [
        {
          type: "zoom",
          heading: "The memory hierarchy",
          payload: example,
          sources: [{ label: "Computer architecture notes", url: "https://example.com/memory", kind: "docs" }],
        } as never,
      ],
    });
    await admin.close();
  });

  for (const [size, width, height] of [
    ["1280", 1280, 900],
    ["360", 360, 740],
  ] as const) {
    for (const theme of ["light", "dark"] as const) {
      const name = `${size}-${theme}`;
      test(`zooms in and out at ${size} px, ${theme} theme`, async ({ page }, testInfo) => {
        await page.setViewportSize({ width, height });
        await page.emulateMedia({ colorScheme: theme }); // the theme follows the system by default
        await page.goto(`/blog/${slug}`);
        await expect(page.locator("html")).toHaveClass(theme === "dark" ? /dark/ : /^(?!.*dark)/);

        const zoom = page.getByTestId("zoom");
        const live = zoom.getByTestId("zoom-live");
        // The block loads on demand (and a dev server may reload once after a source change): wait for it, then scroll.
        await expect(live.getByRole("heading", { name: "From the CPU core to the disk" })).toBeVisible({
          timeout: 30_000,
        });
        // On-demand blocks swap their placeholder for the real node once, so retry until the node stays put.
        await expect(async () => zoom.scrollIntoViewIfNeeded({ timeout: 2_000 })).toPass({ timeout: 15_000 });
        await expect(zoom.getByText("Level 1 of 3")).toBeVisible();
        await shot(zoom, testInfo, `level-1-${name}`);

        // Keyboard only: focus the one zoom target and press Enter. The zoomed box grows out of the item:
        // on its first frame it is still a fraction of its final size.
        const item = live.getByRole("button", { name: "Zoom into L1 to L3 caches" });
        await page.evaluate(() => {
          const w = window as unknown as { __zoomStart?: { top: number; height: number } };
          w.__zoomStart = undefined;
          new MutationObserver(() => {
            const el = document.querySelector("[data-testid=zoom-frame]");
            if (!el || w.__zoomStart) return;
            w.__zoomStart = { top: -1, height: -1 }; // claimed; Motion applies the first transform a frame later
            requestAnimationFrame(() =>
              requestAnimationFrame(() => (w.__zoomStart = el.getBoundingClientRect().toJSON())),
            );
          }).observe(document.body, { childList: true, subtree: true });
        });
        await item.focus();
        await page.keyboard.press("Enter");
        await expect(zoom.getByText("Level 2 of 3")).toBeVisible();
        await expect(live.getByRole("heading", { name: "Inside the caches" })).toBeFocused();
        await expect(live.getByText("Same as above")).toBeVisible();
        await expect(live.getByRole("group", { name: "Outer level" })).toBeVisible();
        await page.waitForTimeout(700);
        const start = await page.evaluate(
          () => (window as unknown as { __zoomStart: { top: number; height: number } }).__zoomStart,
        );
        const end = (await zoom.getByTestId("zoom-frame").boundingBox())!;
        // On its first frame the box is still a fraction of its final size (it grows out of the item), not already full.
        expect(start.height, "the zoom grows from a smaller box").toBeLessThan(end.height * 0.6);
        expect(start.height).toBeGreaterThan(0);
        // The zoomed box has the block's width: it is not squeezed in beside the chips.
        const box = await live.getByRole("heading", { name: "Inside the caches" }).boundingBox();
        const frame = await live.boundingBox();
        expect(box!.width).toBeGreaterThan(frame!.width * 0.6);
        await shot(zoom, testInfo, `level-2-${name}`);

        await live.getByRole("button", { name: "Zoom into L3" }).press("Space");
        await expect(zoom.getByText("Level 3 of 3")).toBeVisible();
        await expect(live.getByRole("button", { name: /^Zoom into / })).toHaveCount(0);
        await shot(zoom, testInfo, `level-3-${name}`);

        // An item's detail on selection; the arrow keys and the breadcrumb zoom back out.
        await live.getByRole("button", { name: /^Miss/ }).click();
        await expect(live.getByText(/fetched from the level below/)).toBeVisible();
        await page.keyboard.press("ArrowLeft");
        await expect(zoom.getByText("Level 2 of 3")).toBeVisible();
        await zoom
          .getByRole("navigation", { name: "Zoom level" })
          .getByRole("button", { name: /From the CPU core/ })
          .click();
        await expect(zoom.getByText("Level 1 of 3")).toBeVisible();

        expect(await pageOverflow(page)).toBe(0);
        expect(await zoom.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0);

        // Print: every level one after another, the live view gone.
        await page.emulateMedia({ media: "print" });
        await expect(zoom.getByTestId("zoom-print").getByRole("heading")).toHaveCount(3);
        await expect(live).toBeHidden();
        await page.emulateMedia({ media: "screen" });
      });
    }
  }
});
