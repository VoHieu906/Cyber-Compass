import fs from "node:fs";
import path from "node:path";
import type { Page } from "@playwright/test";
import { account } from "./support/accounts";
import { publishPost } from "./support/blog";
import { reviewShot } from "./support/review-shot";
import { expect, pageOverflow, signIn, test } from "./support/test";

/**
 * The reading column (F29, D115): the article fills the space up to 64rem, boxes, diagrams, code and tables end at
 * its right edge, and no line of text is longer than the reading measure. The post has every block type an admin
 * can write without an upload, from the shared fixtures, and belongs to the e2e admin.
 */
const FIXTURES = path.resolve(__dirname, "../../backend/contracts/blocks/fixtures");
const WITHOUT_UPLOAD = fs
  .readdirSync(FIXTURES)
  .filter((file) => file.endsWith(".valid.json") && !file.startsWith("media."))
  .map((file) => file.replace(".valid.json", ""));
const fixtures = (type: string) =>
  JSON.parse(fs.readFileSync(path.join(FIXTURES, `${type}.valid.json`), "utf8")) as Record<string, unknown>[];
const sources = [{ label: "An invented example for the width test", url: "https://example.com/", kind: "other" }];
const LONG =
  "Thirty readers followed the same long line of text to its end and lost their place on the way back. ".repeat(6);

const MEASURE = 784; // 49rem
const WIDEST = 1024; // 64rem
/** Blocks whose outer box spans the column. */
const BOXES = ["callout", "code", "comparison", "topology", "scene-3d", "knowledge-check"];

/** Blocks of text whose lines are wider than 68ch at their own font size (or than the measure, if that is less). */
const longLines = (page: Page) =>
  page.evaluate((measure) => {
    const article = document.querySelector("article")!;
    const lines = new Map<Element, { left: number; right: number }>();
    const walker = document.createTreeWalker(article, NodeFilter.SHOW_TEXT);
    const range = document.createRange();
    while (walker.nextNode()) {
      let owner = walker.currentNode.parentElement!;
      if (owner.closest("pre, svg, h1, h2, h3, h4, nav")) continue;
      while (getComputedStyle(owner).display === "inline") owner = owner.parentElement!;
      range.selectNodeContents(walker.currentNode);
      for (const { left, right, width } of range.getClientRects()) {
        if (!width) continue;
        const line = lines.get(owner);
        lines.set(owner, { left: Math.min(left, line?.left ?? left), right: Math.max(right, line?.right ?? right) });
      }
    }
    return [...lines].flatMap(([owner, { left, right }]) => {
      const ruler = document.createElement("span");
      ruler.style.cssText = "position:absolute;width:68ch";
      owner.append(ruler);
      const longest = Math.min(measure, ruler.getBoundingClientRect().width);
      ruler.remove();
      const tooWide = right - left > longest + 1;
      const block = owner.closest<HTMLElement>("[data-block]")?.dataset.block;
      return tooWide ? [`${block} ${Math.round(right - left)}px: ${owner.textContent?.slice(0, 60)}`] : [];
    });
  }, MEASURE);

test.describe("reading column", () => {
  test.setTimeout(180_000);
  const slug = `e2e-reading-width-${Date.now().toString(36)}`;

  test.beforeAll(async ({ browser }) => {
    const admin = await browser.newPage();
    await signIn(admin, account("zoomAdmin"));
    const blocks = WITHOUT_UPLOAD.map((type) => ({
      type,
      heading: `Block ${type}`,
      payload: fixtures(type)[0],
      sources,
    }));
    const lengthen = (entries: unknown, field: string, length: number) =>
      (entries as object[]).map((entry) => ({ ...entry, [field]: LONG.slice(0, length) }));
    const [topology] = fixtures("topology");
    const longTopology = { ...topology, devices: lengthen(topology.devices, "detail", 400) };
    const recursive = fixtures("layer-stack").find((payload) => "pattern" in payload)!;
    const longStack = {
      ...recursive,
      pattern: LONG.slice(0, 190),
      layers: lengthen(recursive.layers, "description", 600),
    };
    await publishPost(admin, {
      slug,
      title: "E2E reading width",
      summary: LONG.slice(0, 280),
      tags: ["e2e-reading-width"],
      sections: [
        { type: "prose", heading: "Text", payload: { text: `${LONG}\n\n- ${LONG}\n- short` } },
        { type: "callout", heading: "A long callout", payload: { tone: "info", text: LONG } },
        { type: "steps", heading: "Long steps", payload: { items: [LONG.slice(0, 280), "short"] } },
        {
          type: "timeline",
          heading: "A long event",
          payload: {
            events: [
              { when: "2026", title: "One", detail: LONG.slice(0, 280) },
              { when: "2027", title: "Two" },
            ],
          },
        },
        {
          type: "knowledge-check",
          heading: "A long question",
          payload: {
            questions: [
              {
                prompt: LONG.slice(0, 280),
                options: [
                  { text: LONG.slice(0, 190), correct: true },
                  { text: "short", correct: false },
                ],
                explanation: "Because.",
              },
            ],
          },
        },
        { type: "topology", heading: "Long topology details", payload: longTopology },
        { type: "layer-stack", heading: "A long recursive stack", payload: longStack },
        ...blocks,
      ],
    });
    await admin.close();
  });

  for (const width of [390, 768, 1280, 1408, 1920]) {
    test(`text keeps its measure and boxes share one right edge at ${width} px`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: "dark" });
      await page.setViewportSize({ width, height: 900 });
      await page.goto(`/blog/${slug}`);
      const article = page.locator("article");
      await expect(article.getByRole("heading", { name: "Block prose" })).toBeVisible();
      // Heavy blocks mount near the viewport.
      await page.evaluate(async () => {
        for (let top = 0; top < document.body.scrollHeight; top += 600) {
          window.scrollTo(0, top);
          await new Promise((resolve) => setTimeout(resolve, 60));
        }
        window.scrollTo(0, 0);
      });
      for (const type of ["topology", "flow", "tree"])
        await expect(article.locator(`section[data-block=${type}] svg`).last()).toBeAttached();
      await page.evaluate(() => {
        for (const details of document.querySelectorAll("article details")) details.setAttribute("open", "");
      });

      const column = (await article.boundingBox())!;
      expect(column.width).toBeLessThanOrEqual(WIDEST);
      if (width >= 1280) expect(column.width).toBeGreaterThan(850);
      expect(await longLines(page)).toEqual([]);
      expect(await pageOverflow(page)).toBeLessThanOrEqual(0);

      for (const type of BOXES) {
        const right = await article
          .locator(`section[data-block=${type}]`)
          .last()
          .evaluate((section) =>
            Math.max(
              ...[...section.querySelectorAll("*")]
                .filter((element) => parseFloat(getComputedStyle(element).borderRightWidth) > 0)
                .map((element) => element.getBoundingClientRect().right),
            ),
          );
        expect(Math.abs(right - (column.x + column.width)), type).toBeLessThanOrEqual(1);
      }
      await reviewShot(page, `every-block-${width}`, { fullPage: true });
    });
  }

  test("the editor preview uses the same column", async ({ page }) => {
    await page.emulateMedia({ colorScheme: "dark" });
    await page.setViewportSize({ width: 1408, height: 900 });
    await signIn(page, account("zoomAdmin"));
    await page.goto(`/admin/posts?search=${slug}`);
    await page.getByRole("link", { name: "E2E reading width" }).first().click();
    await page.getByRole("tab", { name: "Preview" }).click();
    const article = page.locator("article.reading-column");
    await expect(article.getByRole("heading", { name: "Block prose" })).toBeVisible();
    expect((await article.boundingBox())!.width).toBeGreaterThan(850);
    expect(await longLines(page)).toEqual([]);
    expect(await pageOverflow(page)).toBeLessThanOrEqual(0);
    await reviewShot(page, "editor-preview-1408");
  });
});
