import fs from "node:fs";
import path from "node:path";
import type { Locator, TestInfo } from "@playwright/test";
import { account } from "./support/accounts";
import { publishPost } from "./support/blog";
import { expect, pageOverflow, signIn, test } from "./support/test";

/**
 * The spectrum block (F11, D92) in the reader: an e2e post carries the block's own valid fixtures (the
 * sourced memory-latency example, twelve crowded markers on a log scale, and an ordinal scale), read at a
 * desktop and a phone width in both themes. Horizontal then vertical axis, the compare line, the arrow
 * keys, no two labels touching, no sideways scroll, and print listing everything. The post belongs to the
 * e2e admin and goes with the purge. Screenshots are attached to the report.
 */
const FIXTURES = path.resolve(__dirname, "../../backend/contracts/blocks/fixtures");
const read = (name: string) =>
  JSON.parse(fs.readFileSync(path.join(FIXTURES, name), "utf8")) as Record<string, unknown>[];
const [memory, , rings, dense] = read("spectrum.valid.json");
const sources = read("spectrum.example-sources.json");

/** Attaches a screenshot of the block; with SHOTS_DIR set, also keeps it on disk (attachments are dropped when a test passes). */
async function shot(block: Locator, testInfo: TestInfo, name: string) {
  await block.page().addStyleTag({ content: "header { visibility: hidden !important; }" });
  const body = await block.screenshot();
  await testInfo.attach(name, { body, contentType: "image/png" });
  const dir = process.env.SHOTS_DIR;
  if (dir) {
    fs.mkdirSync(dir, { recursive: true });
    fs.writeFileSync(path.join(dir, `${name}.png`), body);
  }
}

test.describe("spectrum block", () => {
  test.setTimeout(120_000);
  let slug = "";

  test.beforeAll(async ({ browser }) => {
    slug = `e2e-spectrum-${Date.now().toString(36)}`;
    const admin = await browser.newPage();
    await signIn(admin, account("zoomAdmin")); // one admin for the new block specs: they only create a post
    const section = (heading: string, payload: unknown) => ({ type: "spectrum", heading, payload, sources }) as never;
    await publishPost(admin, {
      slug,
      title: "E2E spectrum blocks",
      summary: "Spectrum blocks, for the end-to-end suite.",
      tags: ["e2e-spectrum"],
      sections: [
        section("Memory latency", memory),
        section("Crowded markers", dense),
        section("Privilege rings", rings),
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
      test(`reads and compares at ${size} px, ${theme} theme`, async ({ page }, testInfo) => {
        await page.setViewportSize({ width, height });
        await page.emulateMedia({ colorScheme: theme });
        await page.goto(`/blog/${slug}`);
        await expect(page.locator("html")).toHaveClass(theme === "dark" ? /dark/ : /^(?!.*dark)/);

        const blocks = page.getByTestId("spectrum");
        const memoryBlock = blocks.nth(0);
        const axis = memoryBlock.getByTestId("spectrum-axis");
        // On-demand blocks swap their placeholder once after load: retry until the node stays put.
        await expect(axis).toBeVisible({ timeout: 30_000 });
        await expect(async () => memoryBlock.scrollIntoViewIfNeeded({ timeout: 2_000 })).toPass({ timeout: 15_000 });
        await expect(memoryBlock).toHaveAttribute("data-orientation", size === "1280" ? "horizontal" : "vertical");
        for (const tick of ["1 ns", "1 µs", "1 ms"]) await expect(axis.locator("svg text").filter({ hasText: new RegExp(`^${tick}$`) })).toHaveCount(1);
        await shot(memoryBlock, testInfo, `memory-${name}`);

        // Compare two markers: the ratio, and the orders of magnitude on a log scale.
        await axis.getByRole("button", { name: /L1 cache/ }).click();
        await axis.getByRole("button", { name: /Main memory/ }).click();
        const panel = memoryBlock.getByTestId("spectrum-panel");
        await expect(panel).toContainText(
          "Main memory is about 200× L1 cache (about 2.3 orders of magnitude)",
        );
        await shot(memoryBlock, testInfo, `memory-compare-${name}`);

        // Arrow keys move between markers in value order.
        await axis.getByRole("button", { name: /L1 cache/ }).focus();
        await page.keyboard.press("ArrowRight");
        await expect(axis.getByRole("button", { name: /L2 cache/ })).toBeFocused();
        await page.keyboard.press("End");
        await expect(axis.getByRole("button", { name: /Disk seek/ })).toBeFocused();

        // Twelve crowded markers: no two labels touch, and every one is inside the block.
        const crowded = blocks.nth(1);
        await crowded.scrollIntoViewIfNeeded();
        const pills = crowded.getByTestId("spectrum-axis").getByRole("button");
        await expect(pills).toHaveCount(12);
        const boxes = await pills.evaluateAll((els) =>
          els.map((el) => {
            const r = el.getBoundingClientRect();
            return { l: r.left, t: r.top, r: r.right, b: r.bottom };
          }),
        );
        const frame = (await crowded.boundingBox())!;
        for (let i = 0; i < boxes.length; i++) {
          expect(boxes[i].l, `label ${i} inside on the left`).toBeGreaterThanOrEqual(frame.x - 1);
          expect(boxes[i].r, `label ${i} inside on the right`).toBeLessThanOrEqual(frame.x + frame.width + 1);
          for (let j = i + 1; j < boxes.length; j++) {
            const apart =
              boxes[i].r <= boxes[j].l ||
              boxes[j].r <= boxes[i].l ||
              boxes[i].b <= boxes[j].t ||
              boxes[j].b <= boxes[i].t;
            expect(apart, `labels ${i} and ${j} do not overlap`).toBe(true);
          }
        }
        await shot(crowded, testInfo, `crowded-${name}`);

        // An ordinal scale has no numbers and no comparison.
        const ordinal = blocks.nth(2);
        await ordinal.scrollIntoViewIfNeeded();
        await ordinal.getByRole("button", { name: /Ring 0/ }).click();
        await ordinal.getByRole("button", { name: /Ring 3/ }).click();
        await expect(ordinal.getByTestId("spectrum-panel")).not.toContainText(/is about|more than/);
        await shot(ordinal, testInfo, `ordinal-${name}`);

        expect(await pageOverflow(page)).toBe(0);

        // Print: every marker listed with its detail, the interactive panel gone.
        await page.emulateMedia({ media: "print", colorScheme: theme });
        await expect(memoryBlock.getByTestId("spectrum-print")).toBeVisible();
        await expect(memoryBlock.getByTestId("spectrum-print")).toContainText("200 times the L1 figure");
        await expect(panel).toBeHidden();
        await page.emulateMedia({ media: "screen", colorScheme: theme });
      });
    }
  }
});
