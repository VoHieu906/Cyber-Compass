import AxeBuilder from "@axe-core/playwright";
import fs from "node:fs";
import path from "node:path";
import { account } from "./support/accounts";
import { publishPost } from "./support/blog";
import { reviewShot } from "./support/review-shot";
import { expect, pageOverflow, signIn, test } from "./support/test";

/**
 * Author colours on flow (and its loop), tree, topology and cluster (F25, D112) in the reader: an e2e post carries
 * the coloured fixture of each block. At a desktop and a phone width in both themes: coloured nodes and connectors
 * take the palette, the legend sits under each drawing, a selected coloured node keeps its colour while the rest
 * dims, its popover names the colour's meaning, nothing scrolls sideways, and axe finds no serious problem. Review
 * screenshots are dark only (reviewShot, CLAUDE.md §6). The post belongs to the e2e admin and goes with the purge.
 */
const FIXTURES = path.resolve(__dirname, "../../backend/contracts/blocks/fixtures");
const coloured = (type: string) => {
  const all = JSON.parse(fs.readFileSync(path.join(FIXTURES, `${type}.valid.json`), "utf8")) as unknown[];
  return all[all.length - 2] as Record<string, unknown>;
};
const loop = {
  layout: "loop",
  loop: ["probe", "gap", "exploit"],
  loop_label: "An attacker's loop",
  legend: [
    { color: "k3", label: "Attacker's step" },
    { color: "k1", label: "Defender's step" },
  ],
  nodes: [
    { id: "probe", label: "Probe the edge", color: "k3", detail: "Scan for exposed services." },
    { id: "gap", label: "Find a gap", color: "k3" },
    { id: "exploit", label: "Try an exploit", color: "k3" },
    { id: "patch", label: "Patch", kind: "lever", color: "k1" },
  ],
  edges: [
    { from: "probe", to: "gap", color: "k3" },
    { from: "gap", to: "exploit", color: "k3" },
    { from: "exploit", to: "probe" },
    { from: "patch", to: "gap", color: "k1" },
  ],
};
// The fixture plus a coloured attacker, whose red ring must survive its colour.
const withAttacker = (t: Record<string, unknown>) => ({
  ...t,
  devices: [
    ...(t.devices as unknown[]),
    {
      id: "intruder",
      label: "Intruder",
      kind: "attacker",
      x: 5,
      y: 95,
      color: "k3",
      detail: "Reaches the web server.",
    },
  ],
});
const invented = [{ label: "An example for the end-to-end suite", url: "https://example.com/", kind: "other" }];

test.describe("diagram colours", () => {
  test.setTimeout(120_000);
  let slug = "";

  test.beforeAll(async ({ browser }) => {
    slug = `e2e-diagram-colors-${Date.now().toString(36)}`;
    const admin = await browser.newPage();
    await signIn(admin, account("zoomAdmin"));
    const section = (type: string, heading: string, payload: unknown) =>
      ({ type, heading, payload, sources: invented }) as never;
    await publishPost(admin, {
      slug,
      title: "E2E diagram colours",
      summary: "Coloured diagrams, for the end-to-end suite.",
      tags: ["e2e-diagram-colors"],
      sections: [
        section("flow", "A coloured flow", coloured("flow")),
        section("flow", "A coloured loop", loop),
        section("tree", "A coloured tree", coloured("tree")),
        section("topology", "A coloured topology", withAttacker(coloured("topology"))),
        section("cluster", "A coloured cluster", coloured("cluster")),
      ],
    });
    await admin.close();
  });

  for (const [size, width, height] of [
    ["1280", 1280, 900],
    ["360", 360, 740],
  ] as const) {
    for (const theme of ["light", "dark"] as const) {
      test(`reads coloured diagrams at ${size} px, ${theme} theme`, async ({ page }) => {
        await page.setViewportSize({ width, height });
        await page.emulateMedia({ colorScheme: theme });
        await page.goto(`/blog/${slug}`);
        await expect(page.locator("html")).toHaveClass(theme === "dark" ? /dark/ : /^(?!.*dark)/);
        // reviewShot skips the light theme (CLAUDE.md §6).
        const shot = (name: string, target: Parameters<typeof reviewShot>[0]) => reviewShot(target, `${name}-${size}`);

        const blocks = ["flow", "flow", "tree", "topology", "cluster"].map((type, i) =>
          page.locator(`[data-block="${type}"]`).nth(type === "flow" ? i : 0),
        );
        for (const block of blocks) {
          await expect(async () => block.scrollIntoViewIfNeeded({ timeout: 2_000 })).toPass({ timeout: 30_000 });
          await expect(block.getByTestId("diagram-legend")).toBeVisible();
        }

        // The flow: a coloured node is drawn in its slot, an uncoloured one in the default.
        const flow = blocks[0];
        const fillOf = (id: string) =>
          flow.locator(`[data-node-id="${id}"] .node-shape`).evaluate((el) => getComputedStyle(el).fill);
        const paper = await page.evaluate(() => {
          const probe = document.createElement("div");
          probe.style.color = "var(--color-paper)";
          document.body.append(probe);
          const c = getComputedStyle(probe).color;
          probe.remove();
          return c;
        });
        expect(await fillOf("close")).toBe(paper);
        expect(await fillOf("alert")).not.toBe(paper);
        await expect(flow.getByTestId("diagram-legend")).toContainText("Needs an analyst");
        await shot("flow", flow);

        // Selecting a coloured node keeps its colour, dims the rest and names the meaning.
        const before = await fillOf("reset");
        await flow.locator('[data-node-id="reset"]').click();
        await expect(page.getByRole("dialog")).toContainText("Key: Needs an analyst");
        expect(await fillOf("reset")).toBe(before);
        // The rest fades, shapes only: a dimmed node's label keeps its full contrast.
        const alert = flow.locator('[data-node-id="alert"]');
        await expect(alert).toHaveAttribute("data-dimmed");
        expect(await alert.locator(".node-shape").evaluate((el) => getComputedStyle(el).opacity)).toBe("0.4");
        expect(
          await alert
            .locator("text")
            .first()
            .evaluate((el) => getComputedStyle(el).opacity),
        ).toBe("1");
        await shot("flow-selected", page);
        await page.keyboard.press("Escape");

        for (const [i, name] of [
          [1, "loop"],
          [2, "tree"],
          [3, "topology"],
          [4, "cluster"],
        ] as const) {
          await blocks[i].scrollIntoViewIfNeeded();
          await shot(name, blocks[i]);
        }
        // Role marks survive a colour: the coloured attacker's red ring, the coloured lever's accent edge.
        await expect(blocks[3].locator('[data-node-id="intruder"] [data-role="attacker"]')).toHaveCount(1);
        if (size === "1280")
          await expect(blocks[1].locator('[data-node-id="patch"] [data-role="lever"]')).toHaveCount(1);
        const chip = blocks[4].locator('[data-item="harvest"]').first();
        await chip.click();
        await expect(page.getByRole("dialog")).toContainText("Key: Seen in phishing");
        await page.keyboard.press("Escape");

        expect(await pageOverflow(page)).toBe(0);
        const axe = await new AxeBuilder({ page })
          .include("main")
          .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
          .analyze();
        const serious = axe.violations.filter((v) => v.impact === "serious" || v.impact === "critical");
        expect(serious.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`)).toEqual([]);
      });
    }
  }
});
