import type { Page, Response } from "@playwright/test";
import { account } from "./support/accounts";
import { expect, signIn, test } from "./support/test";

/**
 * Option dictionaries load lazily (F16, D99, D110): a block loads its tools' chunks as it nears the screen
 * (so a keyboard user's description is there on focus), and then only the tools (and, for git, docker and
 * podman, the commands) that block uses; a block far below the screen loads nothing. Chunks have hashed
 * names, so each is identified by a sentence only it holds.
 */
const MARKERS: Record<string, string> = {
  ls: "Do not ignore entries starting with .",
  grep: "Invert the sense of matching",
  sort: "ignore leading blanks",
  uniq: "prefix lines by the number of occurrences",
  head: "never print headers giving file names",
  tar: "Create a new archive.",
  git: "Prints the Git suite version",
  "git commit": "Automatically stage files that have been modified and deleted",
  "git log": "Show only commits in the specified revision range",
  "docker run": "Add a custom host-to-IP mapping",
  "docker logs": "Show extra details provided to logs",
  "docker compose up": "Build images before starting containers",
  journalctl: "Show messages from system services and the kernel",
};

/** Script responses seen from now on, with their text, so a test reads what a pointer or click loaded. */
function watchScripts(page: Page) {
  const seen = new Map<string, Promise<string>>();
  page.on("response", (r: Response) => {
    const url = r.url();
    if (/\/_next\/static\/.*\.js(\?|$)/.test(url))
      seen.set(
        url,
        r.text().catch(() => ""),
      );
  });
  return {
    urls: () => new Set(seen.keys()),
    /** Which markers appear in the scripts that arrived after `before`. */
    async loadedSince(before: Set<string>) {
      const fresh = [...seen].filter(([u]) => !before.has(u));
      const bodies = await Promise.all(fresh.map(([, b]) => b));
      return {
        chunks: fresh.length,
        tools: Object.keys(MARKERS).filter((k) => bodies.some((b) => b.includes(MARKERS[k]))),
      };
    },
  };
}

/** Scrolls the block to the middle of the screen and waits for what that loads. */
async function bringNear(page: Page, text: string) {
  const block = page.locator("pre", { hasText: text }).first();
  await block.evaluate((el) => el.scrollIntoView({ block: "center" }));
  await expect(block).toBeInViewport();
  await page.waitForTimeout(300);
  await page.waitForLoadState("networkidle");
  return block;
}

/** Whether the block is still more than the preload margin (400 px) below the screen. */
const farBelow = (page: Page, text: string) =>
  page
    .locator("pre", { hasText: text })
    .first()
    .evaluate((el) => el.getBoundingClientRect().top > window.innerHeight + 450);

test.describe("option dictionaries load on demand", () => {
  test.use({ viewport: { width: 1280, height: 720 } });

  test("a block with ls -la loads only the ls chunk as it nears the screen, and hovering loads nothing more", async ({
    page,
  }) => {
    const scripts = watchScripts(page);
    await signIn(page, account("shell"));
    await page.goto("/learn/linux-filesystem-navigation");
    await expect(page.locator("pre", { hasText: "ls -la" }).first()).toBeAttached();
    await page.waitForLoadState("networkidle");
    const far = await farBelow(page, "ls -la");
    if (far) expect((await scripts.loadedSince(new Set())).tools).not.toContain("ls");

    const before = scripts.urls();
    const block = await bringNear(page, "ls -la");
    if (far) {
      const loaded = await scripts.loadedSince(before);
      expect(loaded.tools).toContain("ls");
    }
    const after = scripts.urls();
    await block.locator('[data-tok="option"]', { hasText: "-la" }).first().hover();
    await expect(page.getByTestId("option-popover")).toContainText("Do not ignore entries starting with .");
    await page.waitForLoadState("networkidle");
    expect((await scripts.loadedSince(after)).chunks).toBe(0);
  });

  test("a block with grep, sort, uniq and head loads those four and nothing from tools not on the page", async ({
    page,
  }) => {
    const scripts = watchScripts(page);
    await signIn(page, account("shell"));
    await page.goto("/learn/linux-logs");
    await bringNear(page, "grep -oE");
    const loaded = await scripts.loadedSince(new Set());
    expect(loaded.tools).toEqual(expect.arrayContaining(["grep", "head", "sort", "uniq"]));
    for (const absent of ["git", "git commit", "git log", "docker run", "docker logs", "docker compose up", "tar"])
      expect(loaded.tools).not.toContain(absent);
  });

  test("a docker run block loads docker's run piece and no other docker command", async ({ page }) => {
    const scripts = watchScripts(page);
    await signIn(page, account("shell"));
    await page.goto("/blog/docker-containers-101");
    const block = await bringNear(page, "--memory 256m");
    await block.locator('[data-tok="option"]', { hasText: "--memory" }).first().hover();
    await expect(page.getByTestId("option-popover")).toBeVisible();
    await page.waitForLoadState("networkidle");
    const loaded = await scripts.loadedSince(new Set());
    expect(loaded.tools).toContain("docker run");
    expect(loaded.tools).not.toContain("docker logs");
    expect(loaded.tools).not.toContain("docker compose up");
  });
});
