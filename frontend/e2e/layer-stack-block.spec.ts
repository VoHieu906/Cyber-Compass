import fs from "node:fs";
import path from "node:path";
import type { Locator, Page } from "@playwright/test";
import { account } from "./support/accounts";
import { publishPost } from "./support/blog";
import { reviewShot } from "./support/review-shot";
import { expect, pageOverflow, signIn, test } from "./support/test";

/**
 * The recursive layer stack (F20, D105) in the reader. An e2e post carries the owner's RINA picture (the
 * block's own fixture), the memory hierarchy as the converter writes it from the old zoom block, and a plain
 * stack as stored before F20. Checked at a desktop and a phone width in both themes: the bands by depth, a
 * keyboard selection that opens the anchored popover (D106), peeling, the plain stack keeping its tabs, pan and
 * zoom, and no sideways scroll of the page with the popover open anywhere. With E2E_REVIEW_SHOTS set it also keeps screenshots, including the RINA stage under simulated
 * deuteranopia, protanopia and tritanopia (Machado et al. 2009, the matrices of kind-contrast.test.ts).
 * The post belongs to the block specs' admin and goes with the purge.
 */
const FIXTURES = path.resolve(__dirname, "../../backend/contracts/blocks/fixtures");
const UPGRADE = path.resolve(__dirname, "../../backend/internal/content/blocks/testdata/upgrade");
const valid = JSON.parse(fs.readFileSync(path.join(FIXTURES, "layer-stack.valid.json"), "utf8")) as Record<
  string,
  unknown
>[];
const rina = valid.find((p) => "scopes" in p)!;
const plain = valid[1];
const memory = JSON.parse(fs.readFileSync(path.join(UPGRADE, "memory-hierarchy.layer-stack.json"), "utf8")) as unknown;
const invented = [
  { label: "An invented example for the layer stack test", url: "https://example.com/", kind: "other" },
];

const VISION: Record<string, number[][]> = {
  deuteranopia: [
    [0.367322, 0.860646, -0.227968],
    [0.280085, 0.672501, 0.047413],
    [-0.01182, 0.04294, 0.968881],
  ],
  protanopia: [
    [0.152286, 1.052583, -0.204868],
    [0.114503, 0.786281, 0.099216],
    [-0.003882, -0.048116, 1.051998],
  ],
  tritanopia: [
    [1.255528, -0.076749, -0.178779],
    [-0.078411, 0.930809, 0.147602],
    [0.004733, 0.691367, 0.3039],
  ],
};

/** Filters the page through an SVG colour matrix (linear RGB, as the matrices are defined), or removes it. */
async function simulate(page: Page, vision: string | null) {
  await page.evaluate(
    ({ vision, matrix }) => {
      document.getElementById("e2e-vision")?.remove();
      document.documentElement.style.filter = "";
      if (!vision || !matrix) return;
      const values = matrix.map((r) => [...r, 0, 0].join(" ")).join(" ") + " 0 0 0 1 0";
      const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
      svg.id = "e2e-vision";
      svg.setAttribute("width", "0");
      svg.setAttribute("height", "0");
      svg.style.position = "absolute";
      svg.innerHTML = `<filter id="e2e-vision-filter" color-interpolation-filters="linearRGB"><feColorMatrix type="matrix" values="${values}"/></filter>`;
      document.body.append(svg);
      document.documentElement.style.filter = "url(#e2e-vision-filter)";
    },
    { vision, matrix: vision ? VISION[vision] : null },
  );
}

/**
 * Pairs of text (or icon buttons) inside `root` whose boxes overlap by more than a pixel each way. Text is measured
 * by its own line boxes (a Range), so a wide button around short text does not count.
 */
async function textOverlaps(root: Locator): Promise<string[]> {
  return root.evaluate((el) => {
    const boxes: { r: DOMRect; label: string; node: Node }[] = [];
    const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      const text = n.textContent?.trim();
      const host = n.parentElement;
      // The popover may cover the drawing (D106); text clipped out of the pan-and-zoom viewport is not seen.
      if (!text || !host || host.closest(".sr-only, [hidden], details:not([open]) > :not(summary), [role=dialog]"))
        continue;
      const clip = host.closest("[data-testid=layer-viewport]")?.getBoundingClientRect();
      const range = document.createRange();
      range.selectNodeContents(n);
      for (const r of range.getClientRects()) {
        if (r.width <= 1 || r.height <= 1) continue;
        const cx = r.left + r.width / 2;
        const cy = r.top + r.height / 2;
        if (clip && (cx < clip.left || cx > clip.right || cy < clip.top || cy > clip.bottom)) continue;
        boxes.push({ r, label: text, node: n });
      }
    }
    for (const b of el.querySelectorAll<HTMLElement>("button[aria-label]")) {
      if (b.closest("[role=dialog]")) continue;
      const r = b.getBoundingClientRect();
      if (r.width > 1) boxes.push({ r, label: `[${b.getAttribute("aria-label")}]`, node: b });
    }
    const out: string[] = [];
    for (let i = 0; i < boxes.length; i++)
      for (let j = i + 1; j < boxes.length; j++) {
        const a = boxes[i];
        const b = boxes[j];
        if (a.node === b.node || a.node.contains(b.node) || b.node.contains(a.node)) continue;
        const x = Math.min(a.r.right, b.r.right) - Math.max(a.r.left, b.r.left);
        const y = Math.min(a.r.bottom, b.r.bottom) - Math.max(a.r.top, b.r.top);
        if (x > 1 && y > 1) out.push(`${a.label} × ${b.label}`);
      }
    return out;
  });
}

/** Every band's box and every wire's path, to compare before and after an interaction. */
async function geometry(stage: Locator) {
  // Relative to the viewport, so a page scroll from hover() is not a move.
  return stage.evaluate((el) => {
    const o = el.querySelector("[data-testid=layer-viewport]")!.getBoundingClientRect();
    return {
      bands: [...el.querySelectorAll<HTMLElement>("[data-layer]")].map((b) => {
        const r = b.getBoundingClientRect();
        return [
          b.dataset.layer,
          Math.round(r.x - o.x),
          Math.round(r.y - o.y),
          Math.round(r.width),
          Math.round(r.height),
        ].join(" ");
      }),
      wires: [...el.querySelectorAll("[data-wire] path")].map((p) => p.getAttribute("d")),
    };
  });
}

// The bands are placed absolutely in a transformed world (D106), so the group that holds them has no box of its own:
// tests wait for it to be attached and for the viewport to be visible.
/** Waits until the page has stopped scrolling (smooth scrolling, a touch fling). */
async function still(page: Page) {
  let last = -1;
  await expect
    .poll(
      async () => {
        const y = await page.evaluate(() => window.scrollY);
        const same = y === last;
        last = y;
        return same;
      },
      { intervals: [150], timeout: 10_000 },
    )
    .toBe(true);
}

async function settle(block: Locator) {
  await expect(block.getByTestId("layer-viewport").first()).toBeVisible();
  await block.page().addStyleTag({ content: "header { visibility: hidden !important; }" });
  await expect(async () => block.scrollIntoViewIfNeeded({ timeout: 2_000 })).toPass({ timeout: 15_000 });
  await block.page().waitForTimeout(400);
}

test.describe("layer-stack block", () => {
  test.setTimeout(120_000);
  let slug = "";

  test.beforeAll(async ({ browser }) => {
    slug = `e2e-layers-${Date.now().toString(36)}`;
    const admin = await browser.newPage();
    await signIn(admin, account("zoomAdmin"));
    const section = (heading: string, payload: unknown) =>
      ({ type: "layer-stack", heading, payload, sources: invented }) as never;
    await publishPost(admin, {
      slug,
      title: "E2E recursive layers",
      summary: "Layer stacks, for the end-to-end suite.",
      tags: ["e2e-layers"],
      sections: [
        section("Recursive layers across three routers", rina),
        section("The memory hierarchy", memory),
        section("A plain stack", plain),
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
      test(`draws the RINA picture, selects and peels at ${size} px, ${theme} theme`, async ({ page }) => {
        await page.setViewportSize({ width, height });
        await page.emulateMedia({ colorScheme: theme });
        await page.goto(`/blog/${slug}`);
        await expect(page.locator("html")).toHaveClass(theme === "dark" ? /dark/ : /^(?!.*dark)/);

        const stage = page.getByTestId("layer-stack-stage").first();
        await expect(stage.getByRole("group", { name: /6 layers in 3 depths/ })).toBeAttached({ timeout: 30_000 });
        await settle(stage);
        const order = await stage
          .locator("[data-layer]")
          .evaluateAll((els) => els.map((e) => e.getAttribute("data-layer")));
        expect(order).toEqual(["f", "d", "c", "e", "a", "b"]);
        expect(await pageOverflow(page)).toBeLessThanOrEqual(0);
        // The geometry sizes every chip and header from its text: nothing is cut off.
        const cut = await stage
          .locator("[data-layer] .truncate")
          .evaluateAll((els) =>
            els
              .filter((e) => e.scrollWidth > e.clientWidth + 0.5)
              .map((e) => `${e.textContent} ${e.scrollWidth}>${e.clientWidth}`),
          );
        expect(cut).toEqual([]);
        // Review 6: C and E are open; their fill reaches the drawing's edge, with the chevron and label inside the band.
        const open = await stage.evaluate((root) => {
          const world = root.querySelector('[data-testid="layer-wires"]')!.getBoundingClientRect();
          const box = (sel: string) => root.querySelector(sel)!.getBoundingClientRect();
          const inside = (k: string, side: string) => {
            const b = box(`[data-layer="${k}"]`);
            return [`[data-open="${side}"]`, `[data-open-label="${side}"]`].every((sel) => {
              const m = box(`[data-layer="${k}"] ${sel}`);
              return m.left >= b.left - 0.5 && m.right <= b.right + 0.5 && m.bottom <= b.bottom + 0.5 && m.width > 0;
            });
          };
          return {
            start: Math.round(box('[data-layer="c"]').left - world.left),
            end: Math.round(world.right - box('[data-layer="e"]').right),
            inside: inside("c", "start") && inside("e", "end"),
          };
        });
        expect(open).toEqual({ start: 0, end: 0, inside: true });
        await reviewShot(stage, `rina-${name}`);

        // Keyboard only: Tab to the first band, move down to D and right to its relay D1, select it.
        const f = stage.locator('[data-layer="f"]').getByRole("button", { name: /Layer F/ });
        await f.focus();
        await page.keyboard.press("ArrowDown");
        await expect(stage.locator('[data-layer="d"]').getByRole("button", { name: /Layer D/ })).toBeFocused();
        await page.keyboard.press("ArrowRight");
        await page.keyboard.press("ArrowRight");
        await page.keyboard.press("Enter");
        const popover = stage.getByTestId("layer-popover");
        await expect(popover).toContainText("Sits on");
        await expect(popover).toContainText("A2 (relay), B1 (relay)");
        await reviewShot(stage, `rina-${name}-d1-selected`);
        await page.keyboard.press("Escape");
        await expect(popover).toHaveCount(0);
        await expect(stage.locator('[data-layer="d"]').getByRole("button", { name: /D1/ })).toBeFocused();

        await stage.getByRole("button", { name: "Peel the layers" }).click();
        await expect(stage.getByText("Step 1 of 3: Layer F")).toBeVisible();
        await stage.getByRole("button", { name: "Peel off one layer" }).click();
        await expect(stage.getByText("Step 2 of 3: Layer D")).toBeVisible();
        expect(await textOverlaps(stage)).toEqual([]);
        await reviewShot(stage, `rina-${name}-peeled`);
      });
    }
  }

  test("the RINA picture under simulated colour blindness keeps its legend and kinds apart", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto(`/blog/${slug}`);
    const stage = page.getByTestId("layer-stack-stage").first();
    await expect(stage.getByRole("group", { name: /6 layers in 3 depths/ })).toBeAttached({ timeout: 30_000 });
    await settle(stage);
    for (const vision of Object.keys(VISION)) {
      await simulate(page, vision);
      await expect(stage.getByRole("button", { name: /^Link layer/ })).toBeVisible();
      await reviewShot(stage, `rina-1280-light-${vision}`);
    }
    await simulate(page, null);
  });

  test("a converted zoom block reads as layers with ↻ repeats, and a plain stack keeps its tabs", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto(`/blog/${slug}`);
    const memoryStage = page.getByTestId("layer-stack-stage").nth(1);
    await expect(memoryStage.getByRole("group", { name: /4 layers in 4 depths/ })).toBeAttached({ timeout: 30_000 });
    await settle(memoryStage);
    await memoryStage
      .locator('[data-layer="level-2"]')
      .getByRole("button", { name: /L1 data cache/ })
      .click();
    await expect(memoryStage.getByTestId("layer-popover")).toContainText("↻ Repeats");
    await reviewShot(memoryStage, "converted-memory-hierarchy-post");
    // The line from the focus item leaves its band's edge, never crossing a chip: the band is drawn over it.
    await expect(
      memoryStage.locator('[data-layer="level-1"]').getByRole("button", { name: /One core.*opens into/ }),
    ).toBeVisible();

    const plainSection = page.locator("section").filter({ has: page.getByRole("heading", { name: "A plain stack" }) });
    await expect(plainSection.getByRole("tab")).toHaveCount(2);
    await expect(plainSection.getByTestId("layer-stack-stage")).toHaveCount(0);
  });

  test("hovering across chips, bands and lines never moves a band or a line (dark, 1280 px)", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.emulateMedia({ colorScheme: "dark" });
    await page.goto(`/blog/${slug}`);
    for (const [n, name] of [
      [0, /6 layers in 3 depths/],
      [1, /4 layers in 4 depths/],
    ] as const) {
      const stage = page.getByTestId("layer-stack-stage").nth(n);
      await expect(stage.getByRole("group", { name })).toBeAttached({ timeout: 30_000 });
      await settle(stage);
      // The lines are one layer under the bands and never take the pointer.
      const wires = stage.getByTestId("layer-wires");
      expect(await wires.evaluate((el) => getComputedStyle(el).pointerEvents)).toBe("none");
      expect(await stage.getByTestId("layer-outlines").evaluate((el) => getComputedStyle(el).pointerEvents)).toBe(
        "none",
      );
      const before = await geometry(stage);
      expect(before.wires.length).toBeGreaterThan(0);
      // Sweep the pointer over every chip and band header, then along every line.
      for (const target of await stage.locator("[data-layer] button").all()) {
        await target.hover();
        expect(await geometry(stage)).toEqual(before);
      }
      const points = await stage.locator("[data-wire] path").evaluateAll((paths) =>
        paths.flatMap((p) => {
          const path = p as SVGPathElement;
          const len = path.getTotalLength();
          const m = path.getScreenCTM()!;
          return [0.25, 0.5, 0.75].map((f) => {
            const pt = path.getPointAtLength(len * f);
            return { x: m.a * pt.x + m.e, y: m.d * pt.y + m.f };
          });
        }),
      );
      for (const pt of points) {
        await page.mouse.move(pt.x, pt.y, { steps: 3 });
        expect(await geometry(stage)).toEqual(before);
      }
    }
  });

  // The popover on an item at the left edge (F1), the middle (D1) and the right edge (F2): never a sideways
  // scrollbar, never over its own anchor, and Escape gives focus back (D106).
  for (const width of [320, 768, 1280]) {
    test(`the popover opens anywhere without a sideways scroll at ${width} px`, async ({ page }) => {
      await page.setViewportSize({ width, height: 900 });
      await page.goto(`/blog/${slug}`);
      const stage = page.getByTestId("layer-stack-stage").first();
      await expect(stage.getByRole("group", { name: /6 layers in 3 depths/ })).toBeAttached({ timeout: 30_000 });
      await settle(stage);
      const popover = stage.getByTestId("layer-popover");
      for (const [band, item] of [
        ["f", /F1/],
        ["d", /D1/],
        ["f", /F2/],
      ] as const) {
        const anchor = stage.locator(`[data-layer="${band}"]`).getByRole("button", { name: item });
        await anchor.scrollIntoViewIfNeeded();
        // On a phone the item may sit outside the panned view: the keyboard brings it in.
        await anchor.focus();
        await page.keyboard.press("Enter");
        await expect(popover).toBeVisible();
        await expect(popover).toHaveAttribute("role", "dialog");
        await expect(popover).toHaveAttribute("data-side", width < 640 ? "sheet" : /^(right|left|top|bottom)$/);
        expect(await pageOverflow(page)).toBeLessThanOrEqual(0);
        if (width >= 640) {
          const a = (await anchor.boundingBox())!;
          const b = (await popover.boundingBox())!;
          const cover =
            Math.min(a.x + a.width, b.x + b.width) - Math.max(a.x, b.x) > 0 &&
            Math.min(a.y + a.height, b.y + b.height) - Math.max(a.y, b.y) > 0;
          expect(cover, `popover covers ${item}`).toBe(false);
        }
        await page.keyboard.press("Escape");
        await expect(popover).toHaveCount(0);
        await expect(anchor).toBeFocused();
      }
    });
  }

  test("a plain wheel scrolls the page; Ctrl + wheel and the keys zoom (D106)", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto(`/blog/${slug}`);
    const stage = page.getByTestId("layer-stack-stage").first();
    await expect(stage.getByRole("group", { name: /6 layers in 3 depths/ })).toBeAttached({ timeout: 30_000 });
    await settle(stage);
    const viewport = stage.getByTestId("layer-viewport");
    const level = stage.getByLabel(/^Zoom \d+%$/);
    const start = await level.textContent();
    const box = (await viewport.boundingBox())!;
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 3);
    const y0 = await page.evaluate(() => window.scrollY);
    await page.mouse.wheel(0, 300);
    await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(y0);
    await expect(level).toHaveText(start!);

    await page.keyboard.down("Control");
    await page.mouse.wheel(0, -200);
    await page.keyboard.up("Control");
    await expect(level).not.toHaveText(start!);

    await stage
      .locator('[data-layer="f"]')
      .getByRole("button", { name: /Layer F/ })
      .focus();
    await page.keyboard.press("0");
    await expect(level).toHaveText(start!);
    await page.keyboard.press("+");
    await expect(level).not.toHaveText(start!);
    await page.keyboard.press("0");
    await expect(level).toHaveText(start!);
    await reviewShot(stage, "rina-1280-light-zoomed");
  });

  test("drags at Fit, 50 % and 200 %, and a quarter of the drawing always stays in view (review 4)", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto(`/blog/${slug}`);
    const stage = page.getByTestId("layer-stack-stage").first();
    await expect(stage.getByRole("group", { name: /6 layers in 3 depths/ })).toBeAttached({ timeout: 30_000 });
    await settle(stage);
    const viewport = stage.getByTestId("layer-viewport");
    const band = stage.locator('[data-layer="f"]');
    const level = stage.getByLabel(/^Zoom \d+%$/);
    const dragBy = async (dx: number, dy: number) => {
      await viewport.evaluate((el) => el.scrollIntoView({ block: "center", behavior: "instant" }));
      await still(page);
      const v = (await viewport.boundingBox())!;
      // The empty canvas in the left padding, at the middle of the window: the stage may be taller than the window.
      const [x, y] = [v.x + 6, page.viewportSize()!.height / 2];
      await page.mouse.move(x, y);
      await page.mouse.down();
      await page.mouse.move(x + dx, y + dy, { steps: 6 });
      await page.mouse.up();
    };
    expect(await viewport.evaluate((el) => getComputedStyle(el).cursor)).toBe("grab");
    for (const zoom of ["Fit", "50%", "200%"]) {
      if (zoom === "50%") for (let i = 0; i < 6; i++) await stage.getByRole("button", { name: "Zoom out" }).click();
      if (zoom === "200%") {
        await stage.getByRole("button", { name: "Show at 100%" }).click();
        for (let i = 0; i < 3; i++) await stage.getByRole("button", { name: "Zoom in" }).click();
      }
      await page.waitForTimeout(250);
      // Measured against the viewport: dragBy may scroll the page first.
      const rel = async () => {
        const [b, v] = [(await band.boundingBox())!, (await viewport.boundingBox())!];
        return { x: b.x - v.x, y: b.y - v.y };
      };
      const before = await rel();
      await dragBy(40, 30);
      const after = await rel();
      expect(Math.round(after.x - before.x), `drag at ${zoom}`).toBe(40);
      expect(Math.round(after.y - before.y), `drag at ${zoom}`).toBe(30);
    }
    await expect(level).toHaveText("195%");
    // A drag that ends on a chip does not select it.
    const chip = stage.locator("button[data-item]").first();
    const c = (await chip.boundingBox())!;
    await page.mouse.move(c.x + c.width / 2 + 60, c.y + c.height / 2);
    await page.mouse.down();
    await page.mouse.move(c.x + c.width / 2, c.y + c.height / 2, { steps: 6 });
    await page.mouse.up();
    await expect(stage.getByTestId("layer-popover")).toHaveCount(0);
    // However far it is dragged, part of the drawing stays inside the viewport.
    await dragBy(-3000, -3000);
    const v = (await viewport.boundingBox())!;
    const w = (await viewport.locator("> div").first().boundingBox())!;
    expect(w.x + w.width - v.x).toBeGreaterThanOrEqual(Math.min(w.width, Math.max(w.width / 4, 120)) - 1);
    expect(w.y + w.height - v.y).toBeGreaterThanOrEqual(Math.min(w.height, Math.max(w.height / 4, 120)) - 1);
    await stage.getByRole("button", { name: "Fit the diagram to the width" }).click();
  });

  test("on touch, one finger scrolls the page over the inline stage until it is tapped (review 4)", async ({
    browser,
  }) => {
    const context = await browser.newContext({ hasTouch: true, viewport: { width: 390, height: 760 } });
    const page = await context.newPage();
    await page.goto(`/blog/${slug}`);
    const stage = page.getByTestId("layer-stack-stage").first();
    await expect(stage.getByRole("group", { name: /6 layers in 3 depths/ })).toBeAttached({ timeout: 30_000 });
    await settle(stage);
    const viewport = stage.getByTestId("layer-viewport");
    const band = stage.locator('[data-layer="f"]');
    const cdp = await context.newCDPSession(page);
    const swipe = async (dx: number, dy: number) => {
      const v = (await viewport.boundingBox())!;
      // The middle of the part of the stage on screen (it may be taller than the window).
      const top = Math.max(v.y, 0);
      const x = v.x + v.width / 2;
      const y = (top + Math.min(v.y + v.height, page.viewportSize()!.height)) / 2;
      await cdp.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [{ x, y }] });
      for (let i = 1; i <= 8; i++)
        await cdp.send("Input.dispatchTouchEvent", {
          type: "touchMove",
          touchPoints: [{ x: x + (dx * i) / 8, y: y + (dy * i) / 8 }],
        });
      await cdp.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
      // A swipe flings the page: wait until it stops before measuring or touching again.
      await still(page);
    };
    const y0 = await page.evaluate(() => window.scrollY);
    const b0 = (await band.boundingBox())!;
    await swipe(0, -200);
    expect(await page.evaluate(() => window.scrollY)).toBeGreaterThan(y0 + 50);
    const b1 = (await band.boundingBox())!;
    // The page moved, not the drawing inside the stage.
    expect(Math.round(b1.x)).toBe(Math.round(b0.x));

    // One tap arms the stage: now one finger pans the drawing, and a hint says how to scroll again.
    await viewport.tap({ position: { x: 4, y: 4 } });
    await still(page);
    await expect(stage.getByText("Drag to move · tap outside to scroll")).toBeVisible();
    const y1 = await page.evaluate(() => window.scrollY);
    const b2 = (await band.boundingBox())!;
    await swipe(-60, -60);
    const b3 = (await band.boundingBox())!;
    expect(Math.round(b3.x - b2.x)).toBe(-60);
    expect(await page.evaluate(() => window.scrollY)).toBe(y1);
    // A tap outside the stage (the next section's heading) gives one finger back to the page.
    await page.getByRole("heading", { name: "The memory hierarchy" }).tap();
    await expect(stage.getByText("Drag to move · tap outside to scroll")).toHaveCount(0);
    await context.close();
  });

  for (const width of [320, 768, 1280]) {
    for (const theme of ["light", "dark"] as const) {
      test(`no text overlaps in any layer stack at ${width} px, ${theme} theme`, async ({ page }) => {
        await page.setViewportSize({ width, height: 900 });
        await page.emulateMedia({ colorScheme: theme });
        await page.goto(`/blog/${slug}`);
        const stages = page.getByTestId("layer-stack-stage");
        await expect(stages).toHaveCount(2, { timeout: 30_000 });
        for (const stage of await stages.all()) {
          await settle(stage);
          expect(await textOverlaps(stage)).toEqual([]);
          // The geometry sizes every chip and header from its text ("Memory controller" too): nothing is cut off.
          const cut = await stage
            .locator("[data-layer] .truncate")
            .evaluateAll((els) =>
              els
                .filter((e) => e.scrollWidth > e.clientWidth + 0.5)
                .map((e) => `${e.textContent} ${e.scrollWidth}>${e.clientWidth}`),
            );
          expect(cut).toEqual([]);
          await stage.getByRole("button", { name: "Peel the layers" }).click();
          expect(await textOverlaps(stage)).toEqual([]);
          await stage.locator("[data-layer] button").first().click();
          expect(await textOverlaps(stage)).toEqual([]);
          await reviewShot(stage, `overlap-${width}-${theme}-${await stage.locator("[data-layer]").count()}`);
        }
      });
    }
  }
});
