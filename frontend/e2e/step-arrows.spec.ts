import type { Locator, Page } from "@playwright/test";
import { account } from "./support/accounts";
import { publishPost } from "./support/blog";
import { expect, signIn, test } from "./support/test";

/**
 * The step arrows do not move (F14 Part H, D97). Every block that uses `StepFrame` (zoom, step-through,
 * sequence) is clicked through with deliberately uneven steps; after each change has settled, both arrows
 * must be within 1 px of where they were at the start, at 375, 768 and 1440 px, and the page must not have
 * scrolled (so "the same place on the screen" is what is measured). Zoom is also driven from an item (the
 * level 1 to 2 step, where the breadcrumb appears above the content) and back to level 1 by the breadcrumb.
 */
const sources = [{ label: "An invented example for the arrow test", url: "https://example.com/", kind: "other" }];

/** Five levels of uneven height: 8, 2, 6, 3 and 2 items, a long caption on two of them. */
function unevenZoom() {
  const counts = [8, 2, 6, 3, 2];
  const long =
    "A long caption that takes two or three lines on a phone, to make this level much taller than the next. ";
  return {
    levels: counts.map((n, l) => ({
      title: `Level ${l + 1}`,
      ...(l === 0 || l === 2 ? { caption: long.repeat(2) } : {}),
      ...(l > 0 ? { same_as_above: "The same pattern, smaller." } : {}),
      items: Array.from({ length: n }, (_, i) => ({
        id: `i${i + 1}`,
        label: `Part ${l + 1}.${i + 1}`,
        ...(i % 2 === 1 ? { detail: `What part ${l + 1}.${i + 1} does.` } : {}),
        ...(i === 0 ? { note: "zoom in here" } : {}),
      })),
      ...(l < counts.length - 1 ? { focus: "i1" } : {}),
    })),
  };
}

/** One step with one short line, one with a long paragraph, six parts and eight state rows, then a short one. */
function unevenSteps() {
  const para = "This step has a long paragraph so that it is far taller than the others on a phone. ".repeat(6);
  return {
    steps: [
      { title: "Short", text: "One line." },
      {
        title: "Tall",
        text: para,
        parts: Array.from({ length: 6 }, (_, i) => ({ label: `part ${i + 1}` })),
        state: Array.from({ length: 8 }, (_, i) => ({ label: `register ${i + 1}`, value: `0x0${i}` })),
      },
      { title: "Short again", text: "Another line." },
    ],
  };
}

function unevenSequence() {
  return {
    actors: [
      { id: "a", name: "Client" },
      { id: "b", name: "Server" },
    ],
    messages: [
      { from: "a", to: "b", label: "SYN", explanation: "Short." },
      {
        from: "b",
        to: "a",
        label: "SYN-ACK",
        explanation:
          "A much longer explanation that runs over many lines on a phone, with every detail spelled out. ".repeat(4),
        states: { a: "SYN-SENT", b: "SYN-RECEIVED" },
      },
      { from: "a", to: "b", label: "ACK", explanation: "Short again." },
    ],
  };
}

type Box = { x: number; y: number; width: number; height: number };

/** Waits until nothing in the block animates and its controls have the same boxes on two frames in a row. */
async function settle(block: Locator) {
  await block.evaluate(async (root) => {
    const snap = () =>
      JSON.stringify(
        [root, ...root.querySelectorAll("button")].map((e) => {
          const r = e.getBoundingClientRect();
          return [Math.round(r.x * 10), Math.round(r.y * 10), Math.round(r.width * 10), Math.round(r.height * 10)];
        }),
      );
    const frame = () => new Promise<void>((done) => requestAnimationFrame(() => done()));
    const until = performance.now() + 5000;
    let last = "";
    let same = 0;
    while (performance.now() < until && same < 3) {
      await frame();
      const now = snap();
      const running = root.getAnimations({ subtree: true }).some((a) => a.playState === "running");
      same = now === last && !running ? same + 1 : 0;
      last = now;
    }
  });
}

async function boxOf(l: Locator): Promise<Box> {
  const b = await l.boundingBox();
  if (!b) throw new Error("no box");
  return b;
}

test.describe("step arrows stay put", () => {
  test.setTimeout(300_000);
  let slug = "";

  test.beforeAll(async ({ browser }) => {
    slug = `e2e-arrows-${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;
    const admin = await browser.newPage();
    await signIn(admin, account("zoomAdmin"));
    const section = (type: string, heading: string, payload: unknown) => ({ type, heading, payload, sources }) as never;
    await publishPost(admin, {
      slug,
      title: "E2E step arrows",
      summary: "Step arrows, for the end-to-end suite.",
      tags: ["e2e-arrows"],
      sections: [
        section("zoom", "Zoom", unevenZoom()),
        section("step-through", "Step through", unevenSteps()),
        section("sequence", "Sequence", unevenSequence()),
      ],
    });
    await admin.close();
  });

  async function open(page: Page, width: number) {
    await page.setViewportSize({ width, height: 900 });
    await page.goto(`/blog/${slug}`);
    await page.addStyleTag({ content: "header { visibility: hidden !important; }" });
    await expect(page.getByRole("group", { name: "Zoom controls" })).toBeVisible({ timeout: 30_000 });
  }

  /** Puts the block's top 140 px below the top of the window, under the (hidden) sticky header's reach. */
  async function place(block: Locator) {
    // A scroll made while the page is still growing (fonts, images, hydration) is clamped or moved by
    // anchoring, so the first recorded scroll would not be the one the later steps are compared with.
    // Place again until the scroll position is the same on three frames in a row (a block near the end
    // of the page cannot reach 140 px from the top, and that clamp is fine as long as it is stable).
    const reads: number[] = [];
    await expect
      .poll(
        async () => {
          await block.evaluate((el) => window.scrollTo(0, el.getBoundingClientRect().top + window.scrollY - 140));
          await block.page().evaluate(() => new Promise<void>((done) => requestAnimationFrame(() => done())));
          reads.push(await block.page().evaluate(() => window.scrollY));
          return reads.length >= 3 && reads.slice(-3).every((y) => y === reads[reads.length - 1]);
        },
        { timeout: 15_000 },
      )
      .toBe(true);
  }

  /** Records both arrows now and checks each later call against the first. */
  function watcher(page: Page, block: Locator, prev: Locator, next: Locator) {
    let first: { prev: Box; next: Box; scroll: number } | null = null;
    const seen: string[] = [];
    return {
      async check(step: string) {
        await settle(block);
        const now = {
          prev: await boxOf(prev),
          next: await boxOf(next),
          scroll: await page.evaluate(() => window.scrollY),
        };
        first ??= now;
        seen.push(`${step}: prev y=${now.prev.y.toFixed(1)} next y=${now.next.y.toFixed(1)}`);
        expect(now.scroll, `${step}: the page did not scroll`).toBe(first.scroll);
        for (const side of ["prev", "next"] as const)
          for (const k of ["x", "y", "width", "height"] as const)
            expect(
              Math.abs(now[side][k] - first[side][k]),
              `${step}: ${side} arrow ${k}\n${seen.join("\n")}`,
            ).toBeLessThanOrEqual(1);
      },
      seen,
    };
  }

  for (const width of [375, 768, 1440]) {
    test(`zoom: the arrows stay put through every level, by arrow, by item and by breadcrumb at ${width} px`, async ({
      page,
    }) => {
      await open(page, width);
      const block = page.getByRole("group", { name: "Zoom controls" });
      await place(block);
      const prev = block.getByRole("button", { name: "Zoom out one level" });
      const next = block.getByRole("button", { name: "Zoom in one level" });
      const w = watcher(page, block, prev, next);
      await w.check("level 1");

      // Level 1 to 2 from the item: the breadcrumb appears above the content.
      await block.getByRole("button", { name: /^Zoom into / }).click();
      await w.check("level 2 (by item)");
      for (let level = 3; level <= 5; level++) {
        await block.getByRole("button", { name: /^Zoom into / }).click();
        await w.check(`level ${level} (by item)`);
      }
      // Back to level 1 from the deepest level by the breadcrumb.
      await block.getByRole("navigation", { name: "Zoom level" }).getByRole("button", { name: "Level 1" }).click();
      await w.check("level 1 (by breadcrumb)");
      // And through every level with the arrows, in and out.
      for (let level = 2; level <= 5; level++) {
        await next.click();
        await w.check(`level ${level} (by arrow)`);
      }
      for (let level = 4; level >= 1; level--) {
        await prev.click();
        await w.check(`level ${level} (by arrow back)`);
      }
      console.log(`zoom @${width}\n${w.seen.join("\n")}`);
    });

    for (const [name, index] of [
      ["step-through", 0],
      ["sequence", 1],
    ] as const) {
      test(`${name}: the arrows stay put through every step at ${width} px`, async ({ page }) => {
        await open(page, width);
        const block = page.getByRole("group", { name: "Step controls" }).nth(index);
        await place(block);
        const prev = block.getByRole("button", { name: "Previous step" });
        const next = block.getByRole("button", { name: "Next step" });
        const w = watcher(page, block, prev, next);
        await w.check("step 1");
        for (let step = 2; step <= 3; step++) {
          await next.click();
          await w.check(`step ${step}`);
        }
        for (let step = 2; step >= 1; step--) {
          await prev.click();
          await w.check(`step ${step} (back)`);
        }
        console.log(`${name} @${width}\n${w.seen.join("\n")}`);
      });
    }
  }
});
