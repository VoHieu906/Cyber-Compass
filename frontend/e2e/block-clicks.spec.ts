import fs from "node:fs";
import path from "node:path";
import type { Locator, Page } from "@playwright/test";
import { account } from "./support/accounts";
import { publishPost } from "./support/blog";
import { expect, signIn, test } from "./support/test";

/**
 * Clickable things in the learning blocks (F14, D97). Two checks over an e2e post that carries a cluster, a
 * spectrum, a tension, a flow loop and a recursive layer stack (F20, D105):
 *  1. Nothing covers a control: at the centre and just inside both edges of every button, chip, breadcrumb,
 *     arrow and node, `document.elementFromPoint` returns the control itself or one of its children.
 *  2. The cursor says what a click does: pointer on a cluster item and a tension setting.
 * The post belongs to the e2e admin (the block specs' account) and goes with the purge.
 */
const FIXTURES = path.resolve(__dirname, "../../backend/contracts/blocks/fixtures");
const read = (name: string) =>
  JSON.parse(fs.readFileSync(path.join(FIXTURES, name), "utf8")) as Record<string, unknown>[];
const invented = [{ label: "An invented example for the click test", url: "https://example.com/", kind: "other" }];

type Row = { block: string; width: number; control: string; point: string; hit: string };

/** The control at the centre and just inside the left and right edges: is it what the pointer would reach? */
async function covered(page: Page, control: Locator): Promise<string[]> {
  // Inside the layer stack's pan-and-zoom view (D106) a control out of sight is reached by focusing it, which pans
  // the view to it. In the middle of the window, so a fixed control at the edge (the compass) never covers it.
  if (await control.evaluate((el) => !!el.closest("[data-testid=layer-viewport]"))) {
    await control.focus();
    await control.page().waitForTimeout(50);
  }
  await control.evaluate((el) => el.scrollIntoView({ block: "center", inline: "nearest" }));
  return control.evaluate((el) => {
    const r = el.getBoundingClientRect();
    // A control wider than a block that scrolls sideways (the layer stack's stage on a phone) is clipped by
    // that block, not covered: test the part of it the scroll container shows.
    let left = r.left;
    let right = r.right;
    for (let a = el.parentElement; a; a = a.parentElement) {
      if (getComputedStyle(a).overflowX === "visible") continue;
      const box = a.getBoundingClientRect();
      left = Math.max(left, box.left);
      right = Math.min(right, box.right);
    }
    const width = right - left;
    const y = r.top + r.height / 2;
    const out: string[] = [];
    for (const [name, x] of [
      ["centre", left + width / 2],
      ["left", left + Math.min(4, width / 4)],
      ["right", right - Math.min(4, width / 4)],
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
        section("cluster", "Clusters", read("cluster.valid.json")[0]),
        section("spectrum", "Spectrum", read("spectrum.valid.json")[0]),
        section("spectrum", "Spectrum with long text", read("spectrum.valid.json")[5]),
        section("tension", "Tension", read("tension.valid.json")[0]),
        section("flow", "Loop", (read("flow.example-3.json") as unknown as { payload: unknown }).payload),
        section(
          "layer-stack",
          "Recursive layers",
          read("layer-stack.valid.json").find((p) => "scopes" in p),
        ),
      ],
    });
    await admin.close();
  });

  async function open(page: Page, width: number) {
    await page.setViewportSize({ width, height: 900 });
    await page.goto(`/blog/${slug}`);
    await page.addStyleTag({ content: "header { visibility: hidden !important; }" });
    await expect(page.getByTestId("cluster").first()).toBeVisible({ timeout: 30_000 });
  }

  for (const width of [375, 1440]) {
    test(`cluster, spectrum, tension, flow loop and layer stack: every control is reachable at ${width} px`, async ({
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
        ["layer-stack-stage", "layer stack", 0],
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
    const reach = (l: Locator) =>
      expect(() => l.scrollIntoViewIfNeeded({ timeout: 2_000 })).toPass({ timeout: 10_000 });
    const cluster = page.getByTestId("cluster").first();
    await reach(cluster);
    await cursorOf(cluster.getByTestId("cluster-item").first()).toBe("pointer");
    const tension = page.getByTestId("tension").first();
    await reach(tension);
    await cursorOf(
      tension.locator('[data-testid^="tension-stop-"]:not([data-testid^="tension-stop-label"])').first(),
    ).toBe("pointer");
    // The layer stack: a band and an item are buttons (pointer); the shared-point outlines and the wires take no
    // pointer at all (the "Shared points" buttons select a point), so nothing over the stage steals a click.
    const layers = page.getByTestId("layer-stack-stage");
    await reach(layers);
    await cursorOf(layers.locator("[data-layer] button").first()).toBe("pointer");
    for (const id of ["layer-outlines", "layer-wires"])
      await expect
        .poll(() =>
          layers
            .getByTestId(id)
            .first()
            .evaluate((el) => getComputedStyle(el).pointerEvents),
        )
        .toBe("none");
  });
});
