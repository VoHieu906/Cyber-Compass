import fs from "node:fs";
import path from "node:path";
import type { Locator, TestInfo } from "@playwright/test";
import { account } from "./support/accounts";
import { publishPost } from "./support/blog";
import { expect, pageOverflow, signIn, test } from "./support/test";

/**
 * The cluster block (F12 Part B, D95) in the reader: an e2e post carries the block's own valid fixtures (the
 * sourced ATT&CK example with a technique under two tactics, assets by trust level as four cards, and one of each
 * kind of reference), read at a desktop and a phone width in both themes. Overlapping circles then cards, a group
 * selection that shows what its members share and dims the rest, an item's reference as a link to the official
 * page, no sideways scroll, and print. The post belongs to the e2e admin and goes with the purge.
 */
const FIXTURES = path.resolve(__dirname, "../../backend/contracts/blocks/fixtures");
const read = (name: string) => JSON.parse(fs.readFileSync(path.join(FIXTURES, name), "utf8"));
const [attack, assets, refs] = read("cluster.valid.json") as Record<string, unknown>[];
const sources = read("cluster.example-sources.json");
const invented = [{ label: "An invented example for the layout test", url: "https://example.com/", kind: "other" }];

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

test.describe("cluster block", () => {
  test.setTimeout(120_000);
  let slug = "";

  test.beforeAll(async ({ browser }) => {
    slug = `e2e-cluster-${Date.now().toString(36)}`;
    const admin = await browser.newPage();
    await signIn(admin, account("zoomAdmin"));
    const section = (heading: string, payload: unknown, src: unknown) =>
      ({ type: "cluster", heading, payload, sources: src }) as never;
    await publishPost(admin, {
      slug,
      title: "E2E clusters",
      summary: "Clusters, for the end-to-end suite.",
      tags: ["e2e-cluster"],
      sections: [
        section("Techniques by tactic", attack, sources),
        section("Assets by trust level", assets, invented),
        section("References", refs, invented),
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
      test(`groups and links at ${size} px, ${theme} theme`, async ({ page }, testInfo) => {
        await page.setViewportSize({ width, height });
        await page.emulateMedia({ colorScheme: theme });
        await page.goto(`/blog/${slug}`);
        await expect(page.locator("html")).toHaveClass(theme === "dark" ? /dark/ : /^(?!.*dark)/);

        const blocks = page.getByTestId("cluster");
        const first = blocks.nth(0);
        await expect(first).toBeVisible({ timeout: 30_000 });
        await expect(async () => first.scrollIntoViewIfNeeded({ timeout: 2_000 })).toPass({ timeout: 15_000 });
        await expect(first).toHaveAttribute("data-layout", size === "1280" ? "venn" : "cards");
        await shot(first, testInfo, `attack-${name}`);

        // A group: its members' shared line, the rest dimmed.
        await first.getByRole("button", { name: "Discovery", exact: true }).click();
        await expect(first.getByTestId("cluster-common")).toContainText(
          "The adversary is trying to figure out your environment.",
        );
        await expect(first.locator('[data-item="brute-force"]').first()).toHaveClass(/opacity-35/);
        await expect(first.locator('[data-item="sniffing"]').first()).not.toHaveClass(/opacity-35/);
        await shot(first, testInfo, `attack-group-${name}`);

        // An item: its detail, its groups and the reference as a link to attack.mitre.org.
        await first.locator('[data-item="aitm"]').first().click();
        const panel = first.getByTestId("cluster-panel");
        await expect(panel).toContainText("In: Credential Access, Collection");
        await expect(panel.getByRole("link", { name: /T1557/ })).toHaveAttribute(
          "href",
          "https://attack.mitre.org/techniques/T1557/",
        );
        await shot(first, testInfo, `attack-item-${name}`);

        const second = blocks.nth(1);
        await second.scrollIntoViewIfNeeded();
        await expect(second).toHaveAttribute("data-layout", "cards");
        await shot(second, testInfo, `assets-${name}`);

        const third = blocks.nth(2);
        await third.scrollIntoViewIfNeeded();
        await shot(third, testInfo, `refs-${name}`);
        expect(await pageOverflow(page)).toBe(0);

        // Print: every group with what its members share, the interactive panel gone.
        await page.emulateMedia({ media: "print", colorScheme: theme });
        await expect(first.getByTestId("cluster-print")).toBeVisible();
        await expect(first.getByTestId("cluster-print")).toContainText("Adversary-in-the-Middle (T1557)");
        await expect(panel).toBeHidden();
        await page.emulateMedia({ media: "screen", colorScheme: theme });
      });
    }
  }
});
