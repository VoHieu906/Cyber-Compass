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
 * keyboard selection that fills the panel, peeling, the plain stack keeping its tabs, and no sideways scroll
 * of the page. With E2E_REVIEW_SHOTS set it also keeps screenshots, including the RINA stage under simulated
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

async function settle(block: Locator) {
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
        await expect(stage.getByRole("group", { name: /6 layers in 3 depths/ })).toBeVisible({ timeout: 30_000 });
        await settle(stage);
        const order = await stage
          .locator("[data-layer]")
          .evaluateAll((els) => els.map((e) => e.getAttribute("data-layer")));
        expect(order).toEqual(["f", "d", "c", "e", "a", "b"]);
        expect(await pageOverflow(page)).toBeLessThanOrEqual(0);
        await reviewShot(stage, `rina-${name}`);

        // Keyboard only: Tab to the first band, move down to D and right to its relay D1, select it.
        const f = stage.locator('[data-layer="f"]').getByRole("button", { name: /Layer F/ });
        await f.focus();
        await page.keyboard.press("ArrowDown");
        await expect(stage.locator('[data-layer="d"]').getByRole("button", { name: /Layer D/ })).toBeFocused();
        await page.keyboard.press("ArrowRight");
        await page.keyboard.press("ArrowRight");
        await page.keyboard.press("Enter");
        const panel = stage.getByTestId("layer-panel");
        await expect(panel).toContainText("Sits on");
        await expect(panel).toContainText("A2, B1");
        await reviewShot(stage, `rina-${name}-d1-selected`);
        await page.keyboard.press("Escape");
        await expect(panel).toContainText("Layer F");

        await stage.getByRole("button", { name: "Peel the layers" }).click();
        await expect(stage.getByText("Depth 1 of 3")).toBeVisible();
        await stage.getByRole("button", { name: "Peel off one layer" }).click();
        await expect(panel).toContainText("Layer D");
        await reviewShot(stage, `rina-${name}-peeled`);
      });
    }
  }

  test("the RINA picture under simulated colour blindness keeps its legend and kinds apart", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto(`/blog/${slug}`);
    const stage = page.getByTestId("layer-stack-stage").first();
    await expect(stage.getByRole("group", { name: /6 layers in 3 depths/ })).toBeVisible({ timeout: 30_000 });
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
    await expect(memoryStage.getByRole("group", { name: /4 layers in 4 depths/ })).toBeVisible({ timeout: 30_000 });
    await settle(memoryStage);
    await memoryStage
      .locator('[data-layer="level-2"]')
      .getByRole("button", { name: /L1 data cache/ })
      .click();
    await expect(memoryStage.getByTestId("layer-panel")).toContainText("↻ Repeats");
    await reviewShot(memoryStage, "converted-memory-hierarchy-post");

    const plainSection = page.locator("section").filter({ has: page.getByRole("heading", { name: "A plain stack" }) });
    await expect(plainSection.getByRole("tab")).toHaveCount(2);
    await expect(plainSection.getByTestId("layer-stack-stage")).toHaveCount(0);
  });
});
