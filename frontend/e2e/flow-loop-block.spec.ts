import fs from "node:fs";
import path from "node:path";
import type { Locator, TestInfo } from "@playwright/test";
import { account } from "./support/accounts";
import { publishPost } from "./support/blog";
import { expect, pageOverflow, signIn, test } from "./support/test";

/**
 * The flow block's feedback-loop layout (F12, D94) in the reader: an e2e post carries the two sourced guide
 * examples (TCP congestion control as a balancing loop, the superseded NIST SP 800-61 circle) and a crowded
 * ten-step ring with long labels, read at a desktop and a phone width in both themes. The ring at desktop, the
 * list that returns to its first step on a phone, the walk, the kind shown only when authored, no sideways
 * scroll, and print. The post belongs to the e2e admin and goes with the purge. Screenshots are attached.
 */
const FIXTURES = path.resolve(__dirname, "../../backend/contracts/blocks/fixtures");
const read = (name: string) => JSON.parse(fs.readFileSync(path.join(FIXTURES, name), "utf8"));
const tcp = read("flow.example-2.json");
const nist = read("flow.example-3.json");

const labels = [
  "Customer reports a slow checkout page",
  "Support opens a ticket and tags the team",
  "Engineers reproduce the problem",
  "A fix is written and reviewed",
  "The fix is released to production",
  "Customers notice the page is faster",
  "Fewer customers report slow pages",
  "Support has spare time to triage",
  "Triage finds the next weak spot",
  "The team plans the next improvement",
];
const crowded = {
  layout: "loop",
  loop_label: "Support improvement cycle",
  loop: labels.map((_, i) => `s${i}`),
  nodes: labels.map((label, i) => ({ id: `s${i}`, label })),
  edges: labels.map((_, i) => ({ from: `s${i}`, to: `s${(i + 1) % labels.length}` })),
};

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

test.describe("flow loop layout", () => {
  test.setTimeout(120_000);
  let slug = "";

  test.beforeAll(async ({ browser }) => {
    slug = `e2e-flow-loop-${Date.now().toString(36)}`;
    const admin = await browser.newPage();
    await signIn(admin, account("zoomAdmin"));
    const section = (heading: string, payload: unknown, sources?: unknown) =>
      ({ type: "flow", heading, payload, sources }) as never;
    await publishPost(admin, {
      slug,
      title: "E2E flow loops",
      summary: "Feedback loops, for the end-to-end suite.",
      tags: ["e2e-flow-loop"],
      sections: [
        section("TCP congestion control", tcp.payload, tcp.sources),
        section("A superseded model", nist.payload, nist.sources),
        section("A crowded ring", crowded, [
          { label: "An invented example for the layout test", url: "https://example.com/", kind: "other" },
        ]),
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
      test(`reads the loops at ${size} px, ${theme} theme`, async ({ page }, testInfo) => {
        await page.setViewportSize({ width, height });
        await page.emulateMedia({ colorScheme: theme });
        await page.goto(`/blog/${slug}`);
        await expect(page.locator("html")).toHaveClass(theme === "dark" ? /dark/ : /^(?!.*dark)/);

        const blocks = page.getByTestId("loop-block");
        const first = blocks.nth(0);
        await expect(first).toBeVisible({ timeout: 30_000 });
        await expect(async () => first.scrollIntoViewIfNeeded({ timeout: 2_000 })).toPass({ timeout: 15_000 });
        await expect(first.getByTestId("loop-kind")).toContainText("Balancing loop");
        await expect(first.getByTestId("loop-legend")).toBeVisible();
        await shot(first, testInfo, `tcp-${name}`);

        // Walk the loop: the walk line says what each step does to the next.
        await first.getByRole("button", { name: "Walk the loop" }).click();
        await first.getByRole("button", { name: "Next step" }).click();
        await expect(first.getByTestId("loop-walk")).toContainText("Data sent into the network → Congestion detected");
        await expect(first.getByTestId("loop-walk")).toContainText("with a delay");
        await shot(first, testInfo, `tcp-walk-${name}`);

        // The authored-kind rule: the NIST circle states none.
        const second = blocks.nth(1);
        await second.scrollIntoViewIfNeeded();
        await expect(second.getByTestId("loop-kind")).toHaveCount(0);
        await expect(second.getByTestId("loop-legend")).toHaveCount(0);
        await shot(second, testInfo, `nist-${name}`);

        // Ten long labels: a ring on a wide screen only when it fits, and no label wider than its block.
        const third = blocks.nth(2);
        await third.scrollIntoViewIfNeeded();
        const stacked = third.getByTestId("loop-stacked");
        if (size === "360") await expect(stacked).toBeVisible();
        await shot(third, testInfo, `crowded-${name}`);
        expect(await pageOverflow(page)).toBe(0);

        // Print: the drawing stays, the walk controls go.
        await page.emulateMedia({ media: "print", colorScheme: theme });
        await expect(first.getByRole("button", { name: /Walk the loop|Next step/ })).toBeHidden();
        await page.emulateMedia({ media: "screen", colorScheme: theme });
      });
    }
  }
});
