import AxeBuilder from "@axe-core/playwright";
import type { Page } from "@playwright/test";
import { account } from "./support/accounts";
import { publishPost } from "./support/blog";
import { reviewShot } from "./support/review-shot";
import { expect, pageOverflow, signIn, test } from "./support/test";

/**
 * Thread rails (F26, D113): each open heading draws one stroke, a rail under its chevron that turns
 * through a rounded corner into a short foot at the end of what the heading owns. The geometry is
 * measured, not read from the CSS: the chevron's drawn tip against the rail, the feet of headings
 * that end together, the rails across every section boundary.
 */
const words = (topic: string, n = 10) => `${topic}. ${"Some words to read about it. ".repeat(n)}`;
const prose = (heading: string | null, level?: number) =>
  ({
    type: "prose",
    heading,
    ...(level ? { heading_level: level } : {}),
    payload: { text: words(heading ?? "More") },
  }) as never;
// The owner may ask for light review shots too: E2E_REVIEW_LIGHT=1 takes them all in light.
const LIGHT = !!process.env.E2E_REVIEW_LIGHT;
const LONG = "Layers, and why a network needs more than one of them to work";
const SECTIONS = [
  prose("Network basics", 1),
  prose(LONG, 2),
  prose("Physical", 3),
  { type: "callout", heading: null, payload: { text: "Mind the cable.", tone: "tip" } } as never,
  { type: "code", heading: null, payload: { language: "bash", code: "ip link show\nip addr" } } as never,
  prose("Data link", 3),
  prose(null),
  prose("Routing", 1), // back up from 3 to 1: three feet end together just above
  prose("Tables", 2),
  prose("Next hop", 3),
  {
    type: "steps",
    heading: null,
    payload: { items: ["Read the address.", "Find the longest match.", "Send it on."] },
  } as never,
];
const CHAIN = ["Network basics", LONG, "Data link"];

type Shape = Record<"chevronX" | "tip" | "railX" | "top" | "bottom" | "footRight" | "opacity", number> & {
  radius: number;
  edges: string;
};

/** What is drawn for a heading, in page pixels; null when it has no rail. */
const shapeOf = (page: Page, name: string): Promise<Shape | null> =>
  page.evaluate((name) => {
    const heading = [...document.querySelectorAll("article :is(h2, h3, h4)")].find((h) => h.textContent === name)!;
    const row = heading.closest<HTMLElement>("[data-thread]")!;
    const rail = document.querySelector<HTMLElement>(
      `[data-testid="thread-rail"][data-thread="${row.dataset.thread}"]`,
    );
    if (!rail) return null;
    const path = row.querySelector<SVGPathElement>('[data-testid="fold-section"] svg path')!;
    const box = path.getBBox();
    const m = path.getScreenCTM()!;
    const css = getComputedStyle(rail);
    const r = rail.getBoundingClientRect();
    const stroke = parseFloat(css.borderLeftWidth);
    return {
      chevronX: m.e + m.a * (box.x + box.width / 2),
      tip: m.f + m.d * (box.y + box.height + parseFloat(getComputedStyle(path).strokeWidth) / 2) + scrollY,
      railX: r.left + stroke / 2,
      top: r.top + scrollY,
      bottom: r.bottom + scrollY,
      footRight: r.right,
      opacity: parseFloat(css.opacity),
      radius: parseFloat(css.borderBottomLeftRadius),
      edges: [css.borderTopWidth, css.borderRightWidth, css.borderBottomWidth, css.borderLeftWidth].join(" "),
    };
  }, name);
const shape = async (page: Page, name: string) => (await shapeOf(page, name))!;
const fold = (page: Page, name: string) => page.getByRole("button", { name: `Contents of “${name}”` });
const scrollToHeading = (page: Page, name: string) =>
  page
    .getByRole("heading", { name, exact: true })
    .evaluate((el) => window.scrollTo(0, el.getBoundingClientRect().top + scrollY - 200));

test.describe("thread rails", () => {
  test.setTimeout(120_000);
  let slug = "";

  test.beforeAll(async ({ browser }) => {
    slug = `e2e-thread-rails-${Date.now().toString(36)}`;
    const admin = await browser.newPage();
    await signIn(admin, account("zoomAdmin"));
    await publishPost(admin, {
      slug,
      title: "E2E thread rails",
      summary: "Rails beside nested headings, for the end-to-end suite.",
      tags: ["e2e-thread-rails"],
      sections: SECTIONS,
    });
    await admin.close();
  });

  const open = async (page: Page, width = 1280, height = 900) => {
    await page.setViewportSize({ width, height });
    await page.emulateMedia({ colorScheme: LIGHT ? "light" : "dark" });
    await page.goto(`/blog/${slug}`);
    // The reading position is set in the browser only: once a rail stands out, the page is hydrated.
    await expect(page.locator('[data-testid="thread-rail"][data-active]').first()).toBeAttached();
  };

  for (const [label, width, scale] of [
    ["1280 px", 1280, 1],
    ["1280 px at 125% scale", 1280, 1.25],
    ["811 px", 811, 1],
    ["360 px", 360, 3],
  ] as const) {
    test(`puts each rail on its chevron's centre line, just under it, at ${label}`, async ({ browser, baseURL }) => {
      const context = await browser.newContext({ baseURL, deviceScaleFactor: scale });
      const page = await context.newPage();
      await open(page, width);
      const step = width < 768 ? 8 : 12;
      const x: number[] = [];
      for (const name of [...CHAIN, "Physical", "Routing", "Tables", "Next hop"]) {
        const s = await shape(page, name);
        expect(Math.abs(s.railX - s.chevronX), `${name}: rail against chevron`).toBeLessThanOrEqual(1);
        expect(s.top - s.tip, `${name}: gap under the chevron`).toBeGreaterThanOrEqual(2);
        expect(s.top - s.tip, `${name}: gap under the chevron`).toBeLessThanOrEqual(4);
        x.push(s.railX);
      }
      expect(x[1] - x[0]).toBeCloseTo(step, 1);
      expect(x[2] - x[1]).toBeCloseTo(step, 1);
      // The number circles of a steps block reach out to the left: never onto the rail.
      const circle = await page.locator('article section[data-block="steps"] li > span').first().boundingBox();
      expect(circle!.x - (x.at(-1)! + 1), "steps circle against rail").toBeGreaterThanOrEqual(3);
      expect(await pageOverflow(page)).toBe(0);
      if (width === 360) {
        const text = await page.locator("article section p", { hasText: "Data link." }).boundingBox();
        const title = await page.locator("article h1").boundingBox();
        expect(text!.x - title!.x).toBeLessThanOrEqual(24);
      }
      await context.close();
    });
  }

  for (const [size, width, height] of [
    ["1280", 1280, 900],
    ["360", 360, 740],
  ] as const) {
    test(`runs unbroken to the end of the range and closes with staggered round corners at ${size} px`, async ({
      page,
    }) => {
      await open(page, width, height);
      const [h1, h2, h3] = await Promise.all(CHAIN.map((n) => shape(page, n)));
      const physical = await shape(page, "Physical");
      const rows = await page.evaluate(() =>
        [...document.querySelectorAll("article section[id]")].map((s) => {
          const r = s.getBoundingClientRect();
          return { top: r.top + scrollY, bottom: r.bottom + scrollY };
        }),
      );
      // Beside an H3's text all three rails run, each a step further right.
      for (const s of [h1, h2, h3]) {
        expect(s.top).toBeLessThan(rows[5].bottom);
        expect(s.bottom).toBeGreaterThan(rows[6].bottom);
      }
      expect(h1.railX).toBeLessThan(h2.railX);
      expect(h2.railX).toBeLessThan(h3.railX);
      // Back up from 3 to 1: each ends after its last section, before the next heading; the inner one first.
      expect(h3.bottom - rows[6].bottom).toBeCloseTo(8, 0);
      for (const [inner, outer] of [
        [h3, h2],
        [h2, h1],
      ]) {
        expect(outer.bottom - inner.bottom).toBeGreaterThanOrEqual(6);
        expect(outer.bottom - inner.bottom).toBeLessThanOrEqual(8);
      }
      expect(rows[7].top - h1.bottom).toBeGreaterThanOrEqual(8);
      // An H3 followed by an H3 ends at the callout and code that are its own.
      expect(physical.bottom).toBeGreaterThan(rows[4].bottom);
      expect(physical.bottom).toBeLessThan(rows[5].top);
      // One element draws the rail, the round corner and the foot.
      for (const s of [h1, h2, h3, physical]) {
        expect(s.edges).toBe("0px 0px 2px 2px");
        expect(s.radius).toBeGreaterThanOrEqual(8);
        expect(s.radius).toBeLessThanOrEqual(10);
        expect(s.footRight - s.railX).toBeGreaterThanOrEqual(15);
        expect(s.footRight - s.railX).toBeLessThanOrEqual(24);
      }

      // Nothing covers a rail anywhere it crosses from one section to the next.
      const crossed = await page.evaluate(() =>
        [...document.querySelectorAll<HTMLElement>('[data-testid="thread-rail"]')].flatMap((rail) =>
          [...document.querySelectorAll("article section[id]")].flatMap((s) => {
            const edge = () => s.getBoundingClientRect().bottom + 2;
            window.scrollTo(0, edge() + scrollY - innerHeight / 2);
            const box = rail.getBoundingClientRect();
            if (edge() < box.top + 2 || edge() > box.bottom - 12) return [];
            const hit = document.elementFromPoint(box.left + 1, edge())?.closest<HTMLElement>("[data-thread]");
            return [hit?.dataset.thread === rail.dataset.thread];
          }),
        ),
      );
      expect(crossed.length).toBeGreaterThan(8);
      expect(crossed).not.toContain(false);

      const strong = page.locator('[data-testid="thread-rail"][data-active]');
      await scrollToHeading(page, "Data link");
      await expect(strong).toHaveCount(3);
      await expect.poll(async () => (await shape(page, "Data link")).opacity).toBe(1);
      await reviewShot(page, `rails-ending-${size}${LIGHT ? "-light" : ""}`);
      await scrollToHeading(page, LONG);
      await expect(strong).toHaveCount(2);
      await expect.poll(async () => (await shape(page, "Data link")).opacity).toBeLessThan(0.76);
      await reviewShot(page, `rails-nested-${size}${LIGHT ? "-light" : ""}`);
      const axe = await new AxeBuilder({ page })
        .include("main")
        .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
        .analyze();
      expect(axe.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`)).toEqual([]);
    });
  }

  test("highlights a rail with its heading, and a click folds the heading and keeps the reader there", async ({
    page,
  }) => {
    await open(page);
    // Read "Routing", so the pointed rail of the part above it is not already standing out.
    await scrollToHeading(page, "Routing");
    await expect.poll(async () => (await shape(page, "Data link")).opacity).toBeLessThan(0.76);
    const s = await shape(page, "Data link");
    const y = await page.evaluate(() => scrollY);
    await page.mouse.move(s.railX, s.bottom - 40 - y);
    await expect.poll(async () => (await shape(page, "Data link")).opacity).toBe(1);
    const lit = page.locator(".thread-heading[data-lit]");
    await expect(lit).toHaveText("Data link");
    await reviewShot(page, `rails-hover-1280${LIGHT ? "-light" : ""}`);
    await page.mouse.move(s.footRight - 3, s.bottom - 1 - y); // the foot is part of the same stroke
    await expect(lit).toHaveText("Data link");
    await page.mouse.move(900, 300);
    await expect(lit).toHaveCount(0);
    await page.getByRole("heading", { name: "Tables" }).hover();
    await expect.poll(async () => (await shape(page, "Tables")).opacity).toBe(1);

    // The outer rail, from the end of its part: the heading is above the screen and comes back into view.
    await page.setViewportSize({ width: 1280, height: 420 });
    await scrollToHeading(page, "Routing");
    const outer = await shape(page, "Network basics");
    const top = await page.evaluate(() => scrollY);
    await page.mouse.click(outer.railX, outer.bottom - 40 - top);
    await expect(fold(page, "Network basics")).toHaveAttribute("aria-expanded", "false");
    await expect(page.getByRole("heading", { name: "Network basics" })).toBeInViewport();
    expect(await shapeOf(page, "Network basics")).toBeNull(); // no rail, corner or foot while folded
    expect(await shapeOf(page, "Data link")).toBeNull();
    await fold(page, "Network basics").click();
    expect(await shapeOf(page, "Network basics")).not.toBeNull();
  });

  test("the rails of the part being read stand out, and nothing is printed", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 500 });
    await open(page, 1280, 500);
    const strong = async () => {
      const out: string[] = [];
      for (const n of [...CHAIN, "Physical", "Routing", "Tables", "Next hop"])
        if ((await shape(page, n)).opacity === 1) out.push(n);
      return out;
    };
    await page
      .getByRole("heading", { name: "Data link" })
      .evaluate((el) => window.scrollTo(0, el.getBoundingClientRect().top + scrollY - 100));
    await expect.poll(strong).toEqual(CHAIN);
    await page
      .getByRole("heading", { name: "Tables" })
      .evaluate((el) => window.scrollTo(0, el.getBoundingClientRect().top + scrollY - 100));
    await expect.poll(strong).toEqual(["Routing", "Tables"]);

    await page.emulateMedia({ media: "print" });
    await expect(page.getByTestId("thread-rail").first()).toBeHidden();
  });
});
