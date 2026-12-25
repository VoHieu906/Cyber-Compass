import fs from "node:fs";
import path from "node:path";
import type { Locator, TestInfo } from "@playwright/test";
import { account } from "./support/accounts";
import { publishPost } from "./support/blog";
import { expect, pageOverflow, signIn, test } from "./support/test";

/**
 * The tension block (F11, D93) in the reader: an e2e post carries the block's own valid fixtures (the
 * sourced time-slice example, a four-setting one with a recommended setting and seven settings), read at a
 * desktop and a phone width in both themes. Keyboard and pointer move the slider, the beam really tilts
 * (its rendered angle, not only its data), the panel follows, nothing scrolls sideways, and print lists
 * every setting. The post belongs to the e2e admin and goes with the purge. Screenshots are attached.
 */
const FIXTURES = path.resolve(__dirname, "../../backend/contracts/blocks/fixtures");
const read = (name: string) =>
  JSON.parse(fs.readFileSync(path.join(FIXTURES, name), "utf8")) as Record<string, unknown>[];
const [slice, isolation, seven] = read("tension.valid.json");
const long = {
  ...isolation,
  settings: (isolation.settings as { label: string }[]).map((s, i) =>
    i === 0 ? { ...s, label: "Everything together in one single place" } : s,
  ),
};
const sources = read("tension.example-sources.json");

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

/** The beam's rendered rotation in degrees, read from its computed transform. */
const angleOf = (beam: Locator) =>
  beam.evaluate((el) => {
    const m = new DOMMatrixReadOnly(getComputedStyle(el).transform);
    return (Math.atan2(m.b, m.a) * 180) / Math.PI;
  });

test.describe("tension block", () => {
  test.setTimeout(120_000);
  let slug = "";

  test.beforeAll(async ({ browser }) => {
    slug = `e2e-tension-${Date.now().toString(36)}`;
    const admin = await browser.newPage();
    await signIn(admin, account("zoomAdmin")); // one admin for the new block specs: they only create a post
    const section = (heading: string, payload: unknown) => ({ type: "tension", heading, payload, sources }) as never;
    await publishPost(admin, {
      slug,
      title: "E2E tension blocks",
      summary: "Tension blocks, for the end-to-end suite.",
      tags: ["e2e-tension"],
      sections: [
        section("Time slice", slice),
        section("Isolation", isolation),
        section("Seven settings", seven),
        section("Long labels", long),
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
      test(`tilts and explains at ${size} px, ${theme} theme`, async ({ page }, testInfo) => {
        await page.setViewportSize({ width, height });
        await page.emulateMedia({ colorScheme: theme });
        await page.goto(`/blog/${slug}`);
        await expect(page.locator("html")).toHaveClass(theme === "dark" ? /dark/ : /^(?!.*dark)/);

        const blocks = page.getByTestId("tension");
        const first = blocks.nth(0);
        const slider = first.getByRole("slider");
        // On-demand blocks swap their placeholder once after load: retry until the node stays put.
        await expect(slider).toBeVisible({ timeout: 30_000 });
        await expect(async () => first.scrollIntoViewIfNeeded({ timeout: 2_000 })).toPass({ timeout: 15_000 });
        const panel = first.getByTestId("tension-panel");
        const beam = first.getByTestId("tension-beam");

        // Starts at the first setting: the beam leans to the left side.
        await expect(slider).toHaveAttribute("aria-valuetext", "10 ms");
        await expect(panel).toContainText("roughly 10% of the time is spent context switching");
        await expect.poll(() => angleOf(beam)).toBeLessThan(-3);
        await shot(first, testInfo, `slice-first-${name}`);

        // The keyboard moves it: the beam really turns to the other side and the panel follows.
        await slider.focus();
        await page.keyboard.press("ArrowRight");
        await expect(slider).toHaveAttribute("aria-valuetext", "100 ms");
        await expect(panel).toContainText("less than 1% of the time is spent context switching");
        await expect.poll(() => angleOf(beam)).toBeGreaterThan(3);
        await shot(first, testInfo, `slice-second-${name}`);

        // A pointer drag snaps to the nearest stop.
        const track = first.getByTestId("tension-track");
        const box = (await track.boundingBox())!;
        await page.mouse.move(box.x + box.width - 2, box.y + box.height / 2);
        await page.mouse.down();
        await page.mouse.move(box.x + 2, box.y + box.height / 2, { steps: 5 });
        await page.mouse.up();
        await expect(slider).toHaveAttribute("aria-valuetext", "10 ms");

        // Four settings: starts at `initial`, marks the recommended one and shows its note there.
        const second = blocks.nth(1);
        await second.scrollIntoViewIfNeeded();
        const s2 = second.getByRole("slider");
        await expect(s2).toHaveAttribute("aria-valuetext", "Thread");
        await expect(second.getByTestId("tension-recommended-legend")).toContainText("Container");
        await expect(second.getByTestId("tension-recommended-mark")).toBeVisible();
        await s2.focus();
        await page.keyboard.press("ArrowLeft");
        await expect(second.getByTestId("tension-panel")).toContainText("Often the best balance.");
        await shot(second, testInfo, `isolation-${name}`);

        // Seven settings fit and the slider reaches both ends.
        const third = blocks.nth(2);
        await third.scrollIntoViewIfNeeded();
        const s3 = third.getByRole("slider");
        await s3.focus();
        await page.keyboard.press("End");
        await expect(s3).toHaveAttribute("aria-valuetext", "Step 6");
        await shot(third, testInfo, `seven-${name}`);

        expect(await pageOverflow(page)).toBe(0);

        // Print: every setting listed with its effects, the interactive panel gone.
        await page.emulateMedia({ media: "print", colorScheme: theme });
        await expect(first.getByTestId("tension-print")).toBeVisible();
        await expect(first.getByTestId("tension-print").getByRole("listitem")).toHaveCount(2);
        await expect(panel).toBeHidden();
        await page.emulateMedia({ media: "screen", colorScheme: theme });
      });
    }
  }

  test("with reduced motion the beam reaches the same angle without animating", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.emulateMedia({ reducedMotion: "reduce" });
    await page.goto(`/blog/${slug}`);
    const first = page.getByTestId("tension").nth(0);
    const slider = first.getByRole("slider");
    await expect(slider).toBeVisible({ timeout: 30_000 });
    await expect(first).toHaveAttribute("data-motion", "off");
    const beam = first.getByTestId("tension-beam");
    await slider.focus();
    await page.keyboard.press("ArrowRight");
    // No transition: the rendered angle is the target at once. The global reduced-motion rule leaves a
    // 0.01 ms transition on every element, which a read in the very frame of the key press still sees
    // as the old value; two frames later it is done (a spring would still be on its way).
    await page.evaluate(
      () => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done()))),
    );
    const target = Number(await beam.getAttribute("data-tilt"));
    expect(await angleOf(beam)).toBeCloseTo(target, 1);
  });

  test("a three-line stop label does not cover the line below it", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto(`/blog/${slug}`);
    const block = page.getByTestId("tension").nth(3);
    await expect(block.getByRole("slider")).toBeVisible({ timeout: 30_000 });
    await expect(async () => {
      const legend = (await block.getByTestId("tension-recommended-legend").boundingBox())!;
      for (const label of await block.locator('[data-testid^="tension-stop-label-"]').all()) {
        const box = (await label.boundingBox())!;
        expect(box.y + box.height).toBeLessThanOrEqual(legend.y);
      }
    }).toPass({ timeout: 15_000 });
  });
});
