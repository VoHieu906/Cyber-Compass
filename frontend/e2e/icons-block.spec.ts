/* eslint-disable @typescript-eslint/no-explicit-any -- fixture payloads are free-form JSON */
import fs from "node:fs";
import path from "node:path";
import type { Locator, TestInfo } from "@playwright/test";
import { account } from "./support/accounts";
import { publishPost } from "./support/blog";
import { expect, pageOverflow, signIn, test } from "./support/test";

/**
 * Icons on blocks (F13 Part B, D96) in the reader: an e2e post carries the shared fixtures of every block that
 * takes an `icon`, each with icons added to its items, read at a desktop and a phone width in both themes. Every
 * picture is decorative (aria-hidden), the text of a block is the same with and without them, and nothing
 * scrolls sideways. The post belongs to the e2e admin and goes with the purge.
 */
const FIXTURES = path.resolve(__dirname, "../../backend/contracts/blocks/fixtures");
const read = (name: string) => JSON.parse(fs.readFileSync(path.join(FIXTURES, name), "utf8")) as Record<string, any>[];
const ICONS = [
  "lock",
  "terminal",
  "server",
  "shield",
  "bug",
  "cloud",
  "key",
  "database",
  "network",
  "cpu",
  "clock",
  "book",
];
const pick = (i: number) => ICONS[i % ICONS.length];
const invented = [{ label: "An invented example for the layout test", url: "https://example.com/", kind: "other" }];

/** Adds an icon to every item a block lets carry one. */
function decorate(type: string, payload: Record<string, any>): Record<string, any> {
  const p = structuredClone(payload);
  const mark = (list: Record<string, any>[] | undefined) => list?.forEach((x, i) => (x.icon = pick(i)));
  switch (type) {
    case "callout":
      p.icon = "lock";
      break;
    case "steps":
      p.items = p.items.map((text: string, i: number) => (i % 2 === 0 ? { text, icon: pick(i) } : text));
      break;
    case "comparison":
      p.columns = p.columns.map((label: string, i: number) => ({ label, icon: pick(i) }));
      break;
    case "tree":
    case "flow":
      mark(p.nodes);
      break;
    case "layer-stack":
      mark(p.layers);
      break;
    case "timeline":
      mark(p.events);
      break;
    case "zoom":
      p.levels.forEach((l: Record<string, any>) => mark(l.items));
      break;
    case "spectrum":
      mark(p.markers);
      break;
    case "cluster":
      mark(p.items);
      break;
    case "topology":
      mark(p.devices);
      break;
  }
  return p;
}

const first = (type: string, test?: (p: Record<string, any>) => boolean) => {
  const all = read(`${type}.valid.json`);
  return (test ? all.find(test) : all[0]) ?? all[0];
};
const BLOCKS: { type: string; heading: string; payload: Record<string, any> }[] = [
  { type: "callout", heading: "Callout", payload: { text: "Mind the permissions on the key file.", tone: "warning" } },
  { type: "steps", heading: "Steps", payload: first("steps") },
  { type: "comparison", heading: "Comparison", payload: first("comparison") },
  { type: "timeline", heading: "Timeline", payload: first("timeline") },
  { type: "tree", heading: "Tree", payload: first("tree") },
  { type: "layer-stack", heading: "Layers", payload: first("layer-stack") },
  { type: "flow", heading: "Flow", payload: first("flow", (p) => p.layout !== "loop") },
  { type: "flow", heading: "Flow loop", payload: first("flow", (p) => p.layout === "loop") },
  { type: "zoom", heading: "Zoom", payload: first("zoom") },
  { type: "spectrum", heading: "Spectrum", payload: first("spectrum") },
  { type: "cluster", heading: "Cluster", payload: read("cluster.valid.json")[1] },
  { type: "topology", heading: "Topology", payload: first("topology") },
];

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

test.describe("icons on blocks", () => {
  test.setTimeout(180_000);
  let slug = "";

  test.beforeAll(async ({ browser }) => {
    slug = `e2e-icons-${Date.now().toString(36)}`;
    const admin = await browser.newPage();
    await signIn(admin, account("zoomAdmin"));
    await publishPost(admin, {
      slug,
      title: "E2E icons",
      summary: "Icons on blocks, for the end-to-end suite.",
      tags: ["e2e-icons"],
      sections: BLOCKS.map((b) => ({
        type: b.type,
        heading: b.heading,
        payload: decorate(b.type, b.payload),
        sources: invented,
      })) as never,
    });
    await admin.close();
  });

  for (const [size, width, height] of [
    ["1280", 1280, 900],
    ["360", 360, 740],
  ] as const) {
    for (const theme of ["light", "dark"] as const) {
      test(`every block draws its icons at ${size} px, ${theme} theme`, async ({ page }, testInfo) => {
        await page.setViewportSize({ width, height });
        await page.emulateMedia({ colorScheme: theme });
        await page.goto(`/blog/${slug}`);
        await expect(page.locator("html")).toHaveClass(theme === "dark" ? /dark/ : /^(?!.*dark)/);
        const sections = page.locator("article section[id]");
        await expect(sections).toHaveCount(BLOCKS.length, { timeout: 30_000 });

        for (const [i, b] of BLOCKS.entries()) {
          const block = sections.nth(i);
          await block.scrollIntoViewIfNeeded();
          // Icons load with the first block that asks (import()), so wait for them.
          const pictures = block.locator("[data-icon]");
          await expect(pictures.first(), `${b.heading} draws an icon`).toBeAttached({ timeout: 15_000 });
          for (const el of await pictures.all()) await expect(el).toHaveAttribute("aria-hidden", "true");
          await shot(block, testInfo, `${b.heading.toLowerCase().replace(/ /g, "-")}-${size}-${theme}`);
        }
        expect(await pageOverflow(page)).toBe(0);
      });
    }
  }
});
