import { expect, test } from "./support/test";

/**
 * The blog reader on the seeded post (F8 Phase 3). The authoring and long-post tests in
 * `blog.spec.ts` need the admin API and join in Phase 10.
 */
test.describe("blog reader", () => {
  test.use({ allowedConsole: /status of 404/ });

  test("a guest filters by tag, opens the seeded post and follows its table of contents", async ({ page }) => {
    await page.goto("/blog?tag=docker");
    await page.getByRole("link", { name: "Docker & Containers 101" }).click();
    await expect(page).toHaveURL("/blog/docker-containers-101");
    await expect(page.getByRole("heading", { level: 1, name: "Docker & Containers 101" })).toBeVisible();

    const toc = page.getByRole("navigation", { name: "On this page" });
    const first = toc.getByRole("link").first();
    const name = (await first.innerText()).trim();
    await first.click();
    await expect(page.getByRole("heading", { level: 2, name, exact: true })).toBeInViewport();
  });

  test("an unknown tag shows no posts and an unknown post is a 404", async ({ page }) => {
    await page.goto("/blog?tag=no-such-tag");
    await expect(page.getByRole("link", { name: "Docker & Containers 101" })).toHaveCount(0);
    const res = await page.goto("/blog/no-such-post");
    expect(res?.status()).toBe(404);
  });
});
