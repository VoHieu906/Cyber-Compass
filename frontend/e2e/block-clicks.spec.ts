import fs from "node:fs";
import path from "node:path";
import type { Locator, Page } from "@playwright/test";
import { account } from "./support/accounts";
import { publishPost } from "./support/blog";
import { expect, signIn, test } from "./support/test";

/**
 * Clickable things in the learning blocks (F14, D97). Two checks over an e2e post that carries a zoom block
 * (the memory-hierarchy fixture and a five-level one with up to eight items), a cluster, a spectrum, a tension
 * and a flow loop:
 *  1. Nothing covers a control: at the centre and just inside both edges of every button, chip, breadcrumb,
 *     arrow and node, `document.elementFromPoint` returns the control itself or one of its children.
 *  2. The cursor says what a click does: pointer on a zoom detail button, a cluster item, a tension setting and
 *     a step arrow; the default on a plain zoom item.
 * The post belongs to the e2e admin (the zoom spec's account) and goes with the purge.
 */
const FIXTURES = path.resolve(__dirname, "../../backend/contracts/blocks/fixtures");
const read = (name: string) =>
  JSON.parse(fs.readFileSync(path.join(FIXTURES, name), "utf8")) as Record<string, unknown>[];
const invented = [{ label: "An invented example for the click test", url: "https://example.com/", kind: "other" }];

/** Five levels; each level's `focus` is the next level's frame. Items 8, 6, 5, 3 and 2, most with a detail. */
function deepZoom() {
  const counts = [8, 6, 5, 3, 2];
  return {
    levels: counts.map((n, l) => ({
      title: `Level ${l + 1}`,
      ...(l > 0 ? { same_as_above: "The same pattern, smaller." } : {}),
      items: Array.from({ length: n }, (_, i) => ({
        id: `i${i + 1}`,
        label: `Part ${l + 1}.${i + 1}`,
        ...(i % 2 === 1 ? { detail: `What part ${l + 1}.${i + 1} does.` } : {}),
        ...(i === 0 ? { note: "the next level zooms in here" } : {}),
      })),
      ...(l < counts.length - 1 ? { focus: "i1" } : {}),
    })),
  };
}

type Row = { block: string; width: number; control: string; point: string; hit: string };

/** The control at the centre and just inside the left and right edges: is it what the pointer would reach? */
async function covered(page: Page, control: Locator): Promise<string[]> {
  await control.scrollIntoViewIfNeeded();
  return control.evaluate((el) => {
    const r = el.getBoundingClientRect();
    const y = r.top + r.height / 2;
    const out: string[] = [];
    for (const [name, x] of [
      ["centre", r.left + r.width / 2],
      ["left", r.left + Math.min(4, r.width / 4)],
      ["right", r.right - Math.min(4, r.width / 4)],
    ] as const) {
      if (x < 0 || x > innerWidth || y < 0 || y > innerHeight) {
        out.push(`${name}: outside the viewport`);
        continue;
      }
      const hit = document.elementFromPoint(x, y);
      // A stop under the slider's thumb is reached through the slider, which takes the same click.
      const thumb = el.getAttribute("data-testid")?.startsWith("tension-stop-") && hit?.closest("[role=slider]");
      if (hit !== el && !el.contains(hit) && !thumb)
        out.push(
          `${name}: ${hit ? `${hit.tagName.toLowerCase()}.${String(hit.getAttribute("class")).slice(0, 40)}` : "nothing"}`,
        );
    }
    return out;
  });
}

const CONTROLS = 'button, [role="button"], [data-testid^="tension-stop-"]:not([data-testid^="tension-stop-label"])';

/** Checks every visible control of the block; records a row each and returns the failures. */
async function sweep(page: Page, block: Locator, name: string, rows: Row[]): Promise<string[]> {
  const bad: string[] = [];
  const width = page.viewportSize()!.width;
  const all = block.locator(CONTROLS);
  // A lazy block (the cluster) may still be mounting: wait for its first control before counting.
  await expect(all.first()).toBeVisible({ timeout: 15_000 });
  const n = await all.count();
  for (let i = 0; i < n; i++) {
    const c = all.nth(i);
    if (!(await c.isVisible())) continue;
    const label = ((await c.getAttribute("aria-label")) ?? (await c.innerText()).split("\n")[0] ?? "").slice(0, 32);
    const misses = await covered(page, c);
    rows.push({
      block: name,
      width,
      control: label || `#${i}`,
      point: "c/l/r",
      hit: misses.length ? misses.join("; ") : "itself",
    });
    for (const m of misses) bad.push(`${name} @${width} "${label}" ${m}`);
  }
  return bad;
}

test.describe("clickable things in blocks", () => {
  test.setTimeout(240_000);
  let slug = "";

  test.beforeAll(async ({ browser }) => {
    slug = `e2e-clicks-${Date.now().toString(36)}`;
    const admin = await browser.newPage();
    await signIn(admin, account("zoomAdmin"));
    const section = (type: string, heading: string, payload: unknown) =>
      ({ type, heading, payload, sources: invented }) as never;
    await publishPost(admin, {
      slug,
      title: "E2E click targets",
      summary: "Click targets, for the end-to-end suite.",
      tags: ["e2e-clicks"],
      sections: [
        section("zoom", "Memory", read("zoom.valid.json")[0]),
        section("zoom", "Five levels", deepZoom()),
        section("cluster", "Clusters", read("cluster.valid.json")[0]),
        section("spectrum", "Spectrum", read("spectrum.valid.json")[0]),
        section("spectrum", "Spectrum with long text", read("spectrum.valid.json")[5]),
        section("tension", "Tension", read("tension.valid.json")[0]),
        section("flow", "Loop", (read("flow.example-3.json") as unknown as { payload: unknown }).payload),
      ],
    });
    await admin.close();
  });

  async function open(page: Page, width: number) {
    await page.setViewportSize({ width, height: 900 });
    await page.goto(`/blog/${slug}`);
    await page.addStyleTag({ content: "header { visibility: hidden !important; }" });
    await expect(page.getByTestId("zoom").first()).toBeVisible({ timeout: 30_000 });
  }

  /** Zoom to the deepest level, checking every control on every level, then zoom back out through the breadcrumb. */
  async function zoomLevels(page: Page, zoom: Locator, name: string, rows: Row[]) {
    const bad: string[] = [];
    for (let level = 1; ; level++) {
      await page.waitForTimeout(700); // the grow animation settles
      bad.push(...(await sweep(page, zoom, `${name} level ${level}`, rows)));
      const into = zoom.getByRole("button", { name: /^Zoom into / });
      if (!(await into.count())) break;
      await into.first().click();
    }
    return bad;
  }

  for (const width of [375, 768, 1024, 1440]) {
    test(`zoom: every item, chip, breadcrumb and arrow is reachable at ${width} px`, async ({ page }, testInfo) => {
      await open(page, width);
      const rows: Row[] = [];
      const bad: string[] = [];
      const zooms = page.getByTestId("zoom");
      bad.push(...(await zoomLevels(page, zooms.nth(0), "memory", rows)));
      bad.push(...(await zoomLevels(page, zooms.nth(1), "five levels", rows)));
      console.log(`zoom @${width}\n` + rows.map((r) => `${r.block} | ${r.control} | ${r.hit}`).join("\n"));
      await testInfo.attach(`zoom-${width}.json`, {
        body: JSON.stringify(rows, null, 1),
        contentType: "application/json",
      });
      expect(rows.length).toBeGreaterThan(20);
      expect(bad).toEqual([]);
    });
  }

  for (const width of [375, 1440]) {
    test(`cluster, spectrum, tension and flow loop: every control is reachable at ${width} px`, async ({
      page,
    }, testInfo) => {
      await open(page, width);
      const rows: Row[] = [];
      const bad: string[] = [];
      for (const [id, name, nth] of [
        ["cluster", "cluster", 0],
        ["spectrum", "spectrum", 0],
        ["spectrum", "spectrum, long text", 1],
        ["tension", "tension", 0],
        ["loop-block", "flow loop", 0],
      ] as const) {
        const block = page.getByTestId(id).nth(nth);
        // A block may re-mount once while it hydrates and measures itself (the cluster does), so retry.
        await expect(async () => block.scrollIntoViewIfNeeded({ timeout: 2_000 })).toPass({ timeout: 15_000 });
        await expect(block).toBeVisible();
        const before = rows.length;
        bad.push(...(await sweep(page, block, name, rows)));
        expect(rows.length, `${name} has controls to check`).toBeGreaterThan(before);
      }
      console.log(`blocks @${width}\n` + rows.map((r) => `${r.block} | ${r.control} | ${r.hit}`).join("\n"));
      await testInfo.attach(`blocks-${width}.json`, {
        body: JSON.stringify(rows, null, 1),
        contentType: "application/json",
      });
      expect(bad).toEqual([]);
    });
  }

  test("the cursor says what a click does", async ({ page }) => {
    await open(page, 1280);
    // Polled: a block may re-render once it has measured its width, which detaches the element first found.
    const cursorOf = (l: Locator) =>
      expect.poll(() => l.evaluate((el) => getComputedStyle(el).cursor).catch(() => ""), { timeout: 10_000 });
    const zoom = page.getByTestId("zoom").first();
    await expect(zoom.getByRole("button", { name: /CPU core/ })).toBeVisible();
    await cursorOf(zoom.getByRole("button", { name: /CPU core/ })).toBe("pointer"); // a detail button
    await cursorOf(zoom.getByRole("button", { name: /^Zoom into / }).first()).toBe("pointer");
    await cursorOf(zoom.getByText("RAM").first().locator("xpath=ancestor::li[1]")).toBe("auto"); // a plain item
    const cluster = page.getByTestId("cluster").first();
    await cluster.scrollIntoViewIfNeeded();
    await cursorOf(cluster.getByTestId("cluster-item").first()).toBe("pointer");
    const tension = page.getByTestId("tension").first();
    await tension.scrollIntoViewIfNeeded();
    await cursorOf(
      tension.locator('[data-testid^="tension-stop-"]:not([data-testid^="tension-stop-label"])').first(),
    ).toBe("pointer");
    // At the start of the range the "out" arrow is disabled and says so; the "in" arrow is a pointer.
    await cursorOf(zoom.getByRole("button", { name: "Zoom in one level" })).toBe("pointer");
    await cursorOf(zoom.getByRole("button", { name: "Zoom out one level" })).toBe("not-allowed");
  });
});
