import type { Page, Response } from "@playwright/test";
import { account } from "./support/accounts";
import { expect, signIn, test } from "./support/test";

/**
 * Option dictionaries load lazily (F16, D99): a page loads no tool chunk until someone points at an
 * option or opens the list, and then only the tools (and, for git, docker and podman, the commands)
 * that block uses. Chunks have hashed names, so each is identified by a sentence only it holds.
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

test.describe("option dictionaries load on demand", () => {
  test("a block with ls -la loads nothing on page load, then only the ls chunk on hover", async ({ page }) => {
    const scripts = watchScripts(page);
    await signIn(page, account("shell"));
    await page.goto("/learn/linux-filesystem-navigation");
    const block = page.locator("pre", { hasText: "ls -la" }).first();
    await expect(block).toBeVisible();
    await page.waitForLoadState("networkidle");
    expect((await scripts.loadedSince(new Set())).tools).toEqual([]);

    const before = scripts.urls();
    await block.locator('[data-tok="option"]', { hasText: "-la" }).first().hover();
    await expect(page.getByTestId("option-popover")).toContainText("Do not ignore entries starting with .");
    await page.waitForLoadState("networkidle");
    const loaded = await scripts.loadedSince(before);
    expect(loaded.tools).toEqual(["ls"]);
    expect(loaded.chunks).toBe(1);
  });

  test("opening the list of a block with grep, sort, uniq and head loads those four and no other", async ({ page }) => {
    const scripts = watchScripts(page);
    await signIn(page, account("shell"));
    await page.goto("/learn/linux-logs");
    const block = page.locator("pre", { hasText: "grep -oE" }).first();
    await expect(block).toBeVisible();
    await page.waitForLoadState("networkidle");
    expect((await scripts.loadedSince(new Set())).tools).toEqual([]);

    const before = scripts.urls();
    await block.locator("xpath=ancestor::div[.//details[@data-shell-options]][1]").locator("summary").click();
    await expect(page.locator("details[data-shell-options][open]").first()).toContainText("Print only the matched");
    await page.waitForLoadState("networkidle");
    const loaded = await scripts.loadedSince(before);
    expect(loaded.tools.sort()).toEqual(["grep", "head", "sort", "uniq"]);
    expect(loaded.chunks).toBe(4);
  });

  test("a docker run block loads docker's run piece and no other docker command", async ({ page }) => {
    const scripts = watchScripts(page);
    await signIn(page, account("shell"));
    await page.goto("/blog/docker-containers-101");
    const block = page.locator("pre", { hasText: "--memory 256m" }).first();
    await expect(block).toBeVisible();
    await page.waitForLoadState("networkidle");
    expect((await scripts.loadedSince(new Set())).tools).toEqual([]);

    const before = scripts.urls();
    await block.locator('[data-tok="option"]', { hasText: "--memory" }).first().hover();
    await expect(page.getByTestId("option-popover")).toBeVisible();
    await page.waitForLoadState("networkidle");
    const loaded = await scripts.loadedSince(before);
    expect(loaded.tools).toEqual(["docker run"]);
  });

  test("the closed option list prints: it loads as printing starts and shows in print media", async ({ page }) => {
    await signIn(page, account("shell"));
    await page.goto("/learn/linux-filesystem-navigation");
    const block = page.locator("pre", { hasText: "ls -la" }).first();
    const list = block.locator("xpath=ancestor::div[.//details[@data-shell-options]][1]").locator("details");
    await expect(list).not.toHaveAttribute("open", "");
    await page.emulateMedia({ media: "print" });
    await page.evaluate(() => window.dispatchEvent(new Event("beforeprint")));
    await expect(list.getByText("Use a long listing format.")).toBeVisible();
    await expect(page.getByTestId("option-popover")).toHaveCount(0);
  });
});
