import AxeBuilder from "@axe-core/playwright";
import type { Locator, Page } from "@playwright/test";
import { account } from "./support/accounts";
import { publishPost } from "./support/blog";
import { reviewShot } from "./support/review-shot";
import { expect, pageOverflow, signIn, test } from "./support/test";

/**
 * Heading levels and folding by heading (F26, D113) in the reader: an e2e post with headings at
 * levels 1, 2 and 3. Levels draw as h2, h3 and h4, each in its own colour; a heading folds with the
 * keyboard; Collapse all and Expand all; "On this page" is a tree that folds with the content and
 * keeps the reader's place, or on its own once a learner turns the setting off, and opens the
 * content above an item it follows; a #link to a folded part opens it; folded parts stay
 * reachable by find-in-page (hidden="until-found" and beforematch); printing shows everything;
 * the folds are remembered after a reload; nothing animates with reduced motion. Review
 * screenshots are dark only (reviewShot, CLAUDE.md §6). The post belongs to the e2e admin.
 */
const long = (topic: string) =>
  Array.from(
    { length: 3 },
    (_, i) => `${topic}, paragraph ${i + 1}. ` + "Some words to read about it. ".repeat(18),
  ).join("\n\n");
const section = (heading: string | null, level: number | undefined, text: string) =>
  ({ type: "prose", heading, ...(level ? { heading_level: level } : {}), payload: { text } }) as never;

const OUTLINE = [
  ["Network basics", 1],
  ["Layers", 2],
  ["Physical", 3],
  [null, undefined],
  ["Data link", 3],
  ["Routing", 1],
  ["Tables", 2],
] as const;

const heading = (page: Page, name: string) => page.getByRole("heading", { name, exact: true });
// By text, not role: a folded section is out of the accessibility tree but still in the page.
const sectionOf = (page: Page, name: string) =>
  page.locator("article section").filter({ has: page.locator("h2, h3, h4").getByText(name, { exact: true }) });
const fold = (page: Page, name: string) => page.getByRole("button", { name: `Contents of “${name}”` });
const isHidden = (l: Locator) => l.evaluate((el) => el.hasAttribute("hidden"));

test.describe("heading levels", () => {
  test.setTimeout(120_000);
  let slug = "";

  test.beforeAll(async ({ browser }) => {
    slug = `e2e-heading-levels-${Date.now().toString(36)}`;
    const admin = await browser.newPage();
    await signIn(admin, account("zoomAdmin"));
    await publishPost(admin, {
      slug,
      title: "E2E heading levels",
      summary: "Headings at three levels, for the end-to-end suite.",
      tags: ["e2e-heading-levels"],
      sections: OUTLINE.map(([h, level], i) => section(h, level, long(h ?? `Untitled ${i}`))),
    });
    await admin.close();
  });

  test.beforeEach(async ({ page }) => {
    // Every test starts unfolded: the folds of a page are remembered per browser.
    await page.addInitScript(() => {
      if (!sessionStorage.getItem("e2e-kept")) localStorage.clear();
    });
  });

  test("draws three levels, each its own tag, size and colour, none the body colour", async ({ page }) => {
    await page.emulateMedia({ colorScheme: "dark" });
    await page.goto(`/blog/${slug}`);
    const style = (l: Locator) =>
      l.evaluate((el) => {
        const s = getComputedStyle(el);
        return { tag: el.tagName, color: s.color, size: parseFloat(s.fontSize), weight: Number(s.fontWeight) };
      });
    const [h1, h2, h3] = await Promise.all(
      ["Network basics", "Layers", "Physical"].map((n) => style(heading(page, n))),
    );
    const body = await style(sectionOf(page, "Layers").locator("p").first());
    expect([h1.tag, h2.tag, h3.tag]).toEqual(["H2", "H3", "H4"]);
    expect(new Set([h1.color, h2.color, h3.color, body.color]).size).toBe(4);
    expect(h1.size).toBeGreaterThan(h2.size);
    expect(h2.size).toBeGreaterThan(h3.size);
    expect(h3.size).toBeGreaterThan(body.size);
    expect(h3.weight).toBeGreaterThan(body.weight);
    await reviewShot(page, "levels-1280", { fullPage: true });
  });

  for (const [size, width, height] of [
    ["1280", 1280, 900],
    ["360", 360, 740],
  ] as const) {
    test(`folds by heading with the keyboard and with Collapse all at ${size} px`, async ({ page }) => {
      await page.setViewportSize({ width, height });
      await page.emulateMedia({ colorScheme: "dark" });
      await page.goto(`/blog/${slug}`);

      const layers = fold(page, "Layers");
      // A key pressed before the post hydrates does nothing: press again until the page answers.
      await expect(async () => {
        await layers.focus();
        await page.keyboard.press("Enter");
        await expect(layers).toHaveAttribute("aria-expanded", "false", { timeout: 1_000 });
      }).toPass({ timeout: 20_000 });
      for (const name of ["Physical", "Data link"]) await expect(heading(page, name)).toBeHidden();
      await expect(heading(page, "Layers")).toBeVisible();
      await expect(heading(page, "Routing")).toBeVisible();
      await reviewShot(page, `folded-${size}`, { fullPage: true });
      await page.keyboard.press("Space");
      await expect(layers).toHaveAttribute("aria-expanded", "true");
      await expect(heading(page, "Data link")).toBeVisible();

      const all = page.getByTestId("fold-all");
      await all.click();
      await expect(all).toHaveText("Expand all");
      for (const name of ["Layers", "Physical", "Tables"]) await expect(heading(page, name)).toBeHidden();
      for (const name of ["Network basics", "Routing"]) await expect(heading(page, name)).toBeVisible();
      expect(await pageOverflow(page)).toBe(0);
      await reviewShot(page, `collapsed-all-${size}`, { fullPage: true });

      const axe = await new AxeBuilder({ page })
        .include("main")
        .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
        .analyze();
      const serious = axe.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
      expect(serious.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`)).toEqual([]);

      await all.click();
      await expect(all).toHaveText("Collapse all");
      await expect(heading(page, "Tables")).toBeVisible();
    });
  }

  test("folds On this page with the content by default, keeps the reader's place and opens what it follows", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.emulateMedia({ colorScheme: "dark" });
    await page.goto(`/blog/${slug}`);
    const nav = page.getByTestId("on-this-page");
    const link = (name: string) => nav.getByRole("link", { name });
    const branch = (name: string) => nav.getByRole("button", { name: `Sub-headings of “${name}”` });
    const indent = (name: string) => link(name).evaluate((el) => parseFloat(getComputedStyle(el).paddingLeft));
    expect(await indent("Network basics")).toBeLessThan(await indent("Layers"));
    expect(await indent("Layers")).toBeLessThan(await indent("Physical"));
    await reviewShot(nav, "outline-1280");

    // Reading "Routing" while "Layers", above it, is folded and opened from the list with the keyboard.
    const place = async () => Math.round((await heading(page, "Routing").boundingBox())!.y);
    await expect(async () => {
      await link("Routing").click();
      await expect(heading(page, "Routing")).toBeInViewport({ timeout: 1_000 });
    }).toPass({ timeout: 20_000 });
    await expect(link("Routing")).toHaveAttribute("aria-current", "location");
    const before = await place();
    for (const expanded of ["false", "true"]) {
      await branch("Layers").press("Enter");
      await expect(branch("Layers")).toHaveAttribute("aria-expanded", expanded);
      await expect(fold(page, "Layers")).toHaveAttribute("aria-expanded", expanded);
      await expect(link("Physical")).toBeVisible({ visible: expanded === "true" });
      await page.waitForTimeout(150); // the browser's own scroll anchoring must not add to ours
      expect(Math.abs((await place()) - before)).toBeLessThanOrEqual(1);
      await expect(branch("Layers")).toBeFocused();
    }

    // The part being read is folded away: its nearest visible heading comes to the top and is marked.
    await link("Data link").click();
    await expect(link("Data link")).toHaveAttribute("aria-current", "location");
    await page.mouse.move(800, 500); // over the text: the list keeps its own wheel
    await page.mouse.wheel(0, 250);
    await expect(heading(page, "Data link")).not.toBeInViewport();
    await branch("Layers").click();
    await expect(heading(page, "Layers")).toBeInViewport();
    await expect(link("Layers")).toHaveAttribute("aria-current", "location");
    await reviewShot(page, "synced-folded-1280");
    await fold(page, "Layers").click();
    await expect(link("Physical")).toBeVisible();

    // A heading without sub-headings: the list says its text is folded.
    await fold(page, "Physical").click();
    await expect(link("Physical (text folded)")).toBeVisible();
    await reviewShot(nav, "synced-leaf-1280");

    await page.getByTestId("fold-all").click(); // Expand all
    await page.getByTestId("fold-all").click(); // Collapse all
    await expect(link("Tables")).toBeHidden();
    await branch("Routing").click();
    await link("Tables").click();
    await expect(heading(page, "Tables")).toBeInViewport();
    await expect(link("Physical")).toBeHidden();

    // Remembered in both places.
    await page.evaluate(() => sessionStorage.setItem("e2e-kept", "1"));
    await page.reload();
    await expect(branch("Network basics")).toHaveAttribute("aria-expanded", "false");
    await expect(branch("Routing")).toHaveAttribute("aria-expanded", "true");
  });

  test("folds the two apart once a learner turns the setting off, without a reload and losing no fold", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.emulateMedia({ colorScheme: "dark" });
    await signIn(page, account("zoomAdmin"));
    const setTogether = async (on: boolean) => {
      await page.goto("/settings/preferences");
      const toggle = page.getByRole("switch", { name: "Fold the list and the text together" });
      await expect(toggle).toBeChecked({ checked: !on });
      const saved = page.waitForResponse((r) => r.url().includes("/me/preferences") && r.ok());
      await toggle.click();
      await saved;
      await expect(toggle).toBeChecked({ checked: on });
      await reviewShot(page, `setting-${on ? "on" : "off"}-1280`);
    };
    await setTogether(false);
    try {
      await page.goto(`/blog/${slug}`);
      const nav = page.getByTestId("on-this-page");
      const branch = nav.getByRole("button", { name: "Sub-headings of “Layers”" });
      await expect(async () => {
        await branch.click();
        await expect(branch).toHaveAttribute("aria-expanded", "false", { timeout: 1_000 });
      }).toPass({ timeout: 20_000 });
      await expect(nav.getByRole("link", { name: "Physical" })).toBeHidden();
      await expect(heading(page, "Physical")).toBeVisible(); // the list folds on its own

      await page.getByTestId("fold-all").click();
      await nav.getByRole("link", { name: "Tables" }).click();
      await expect(heading(page, "Tables")).toBeInViewport();
      await expect(fold(page, "Routing")).toHaveAttribute("aria-expanded", "true");
      await expect(nav.getByRole("link", { name: "Physical" })).toBeHidden(); // the list keeps its fold
    } finally {
      await setTogether(true);
    }
  });

  test("shows no list at 390 px, and folding the text is the same", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto(`/blog/${slug}`);
    await expect(page.getByTestId("on-this-page")).toBeHidden();
    await expect(async () => {
      await fold(page, "Layers").click();
      await expect(fold(page, "Layers")).toHaveAttribute("aria-expanded", "false", { timeout: 1_000 });
    }).toPass({ timeout: 20_000 });
    await expect(heading(page, "Physical")).toBeHidden();
    expect(await pageOverflow(page)).toBe(0);
  });

  test("opens folded parts for a #link and for find-in-page, and remembers folds after a reload", async ({ page }) => {
    await page.goto(`/blog/${slug}`);
    const target = await sectionOf(page, "Data link").getAttribute("id");
    await page.getByTestId("fold-all").click();
    await page.evaluate(() => sessionStorage.setItem("e2e-kept", "1"));

    await page.reload();
    await expect(fold(page, "Network basics")).toHaveAttribute("aria-expanded", "false");

    await page.goto(`/blog/${slug}#${target}`);
    await expect(heading(page, "Data link")).toBeInViewport();
    await expect(fold(page, "Network basics")).toHaveAttribute("aria-expanded", "true");
    await expect(fold(page, "Layers")).toHaveAttribute("aria-expanded", "true");
    await expect(heading(page, "Tables")).toBeHidden(); // the rest stays folded

    // Find-in-page reaches folded text: Chromium keeps it as hidden="until-found" and fires beforematch on a match.
    const tables = sectionOf(page, "Tables");
    expect(await tables.getAttribute("hidden")).toBe("until-found");
    await tables.evaluate((el) => {
      el.removeAttribute("hidden");
      el.dispatchEvent(new Event("beforematch"));
    });
    await expect(fold(page, "Routing")).toHaveAttribute("aria-expanded", "true");
    await expect(heading(page, "Tables")).toBeVisible();
  });

  test("prints everything, without the fold buttons, and does not animate with reduced motion", async ({ page }) => {
    await page.emulateMedia({ reducedMotion: "reduce" });
    await page.goto(`/blog/${slug}`);
    const chevron = fold(page, "Layers").locator("svg");
    // The global reduced-motion rule shortens every transition to 0.01 ms.
    expect(parseFloat(await chevron.evaluate((el) => getComputedStyle(el).transitionDuration))).toBeLessThan(0.001);
    await page.getByTestId("fold-all").click();
    await expect(heading(page, "Physical")).toBeHidden();

    await page.emulateMedia({ media: "print" });
    for (const name of ["Layers", "Physical", "Data link", "Tables"]) await expect(heading(page, name)).toBeVisible();
    await expect(sectionOf(page, "Physical").locator("p").first()).toBeVisible();
    await expect(fold(page, "Layers")).toBeHidden();
    await expect(page.getByTestId("fold-all")).toBeHidden();
    expect(await isHidden(sectionOf(page, "Physical"))).toBe(true); // still folded on screen after printing
  });
});
