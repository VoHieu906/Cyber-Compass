import { account } from "./support/accounts";
import { reviewShot } from "./support/review-shot";
import { expect, signIn, test } from "./support/test";

/**
 * Broken blocks (F20, D105) end to end, as an admin and a reader. A post package carries one valid block,
 * one block of a type the platform does not know and an old zoom block that does not convert. The import
 * dialog says both will come in as broken and still applies the package; the editor flags each card with its
 * issues; the post list marks the post and filters on it; publishing warns and links to each block but is
 * allowed; a reader sees the valid block and one placeholder per broken block, never the broken content.
 * The post belongs to the block specs' admin and goes with the purge.
 */
test.describe("broken blocks", () => {
  test.setTimeout(180_000);

  test("are imported, flagged in the editor and the list, published with a warning and read as a placeholder", async ({
    page,
    browser,
  }) => {
    const slug = `e2e-broken-${Date.now().toString(36)}`;
    const title = "E2E broken blocks";
    const pkg = {
      format: "cybercompass.content",
      format_version: 1,
      kind: "post",
      generator: "the e2e suite",
      document: {
        slug,
        title,
        summary: "Blocks kept as written, for the end-to-end suite.",
        tags: ["e2e-broken"],
        sections: [
          { key: "intro", type: "prose", heading: "What still works", payload: { text: "This block is valid." } },
          { key: "old", type: "paragraph", heading: "An unknown block", payload: { text: "SECRET-UNKNOWN-TEXT" } },
          {
            key: "old-zoom",
            type: "zoom",
            heading: "An old zoom block",
            payload: { levels: [{ title: "Only one level", caption: "SECRET-ZOOM-TEXT" }] },
          },
        ],
      },
    };

    await signIn(page, account("zoomAdmin"));
    await page.goto("/admin/posts");
    await page.getByRole("button", { name: "Import package" }).click();
    const dialog = page.getByRole("dialog", { name: "Import a content package" });
    await dialog.getByLabel("Package file").setInputFiles({
      name: "broken.ccpkg.json",
      mimeType: "application/json",
      buffer: Buffer.from(JSON.stringify(pkg)),
    });
    await dialog.getByRole("button", { name: "Upload and check" }).click();
    const report = dialog.getByRole("region", { name: "2 blocks will be imported as broken" });
    await expect(report).toBeVisible({ timeout: 60_000 });
    await expect(report).toContainText(`post:${slug}, block 2 (paragraph)`);
    await expect(report).toContainText(`post:${slug}, block 3 (zoom)`);
    await expect(report.getByRole("button", { name: "Download the list (JSON)" })).toBeVisible();
    await reviewShot(dialog, "broken-import-report");
    await dialog.getByRole("button", { name: "Apply to drafts" }).click();
    await expect(dialog.locator('p.sr-only[role="status"]')).toHaveText(/Imported into drafts/, { timeout: 60_000 });
    await dialog.getByRole("link", { name: title }).click();

    // The editor: each broken card says so and names its issues; the valid one does not.
    await expect(page.getByRole("heading", { level: 1, name: title })).toBeVisible();
    const notes = page.getByRole("note").filter({ hasText: "Learners see a placeholder here" });
    await expect(notes).toHaveCount(2);
    await expect(page.locator('[data-broken="true"]')).toHaveCount(2);
    await reviewShot(page, "broken-editor", { fullPage: true });

    // Publishing warns, links to each broken block, and is allowed.
    await page.getByRole("button", { name: "Publish" }).click();
    const publish = page.getByRole("dialog");
    await expect(publish).toContainText("2 blocks cannot be shown to learners");
    await expect(publish.getByRole("link", { name: "Block 2 (paragraph)" })).toBeVisible();
    await expect(publish.getByRole("link", { name: "Block 3 (zoom)" })).toBeVisible();
    await reviewShot(publish, "broken-publish-warning");
    await publish.getByRole("button", { name: "Publish" }).click();
    await expect(page.getByText("Published. Readers now see this version.")).toBeVisible();

    // The post list marks the post and filters on it.
    await page.goto("/admin/posts");
    await page.getByRole("checkbox", { name: "Only posts with broken blocks" }).check();
    const row = page.getByRole("row").filter({ hasText: title });
    await expect(row).toBeVisible();
    await expect(row).toContainText("2 broken blocks");

    // A reader: the valid block, two placeholders, and none of the broken content.
    const reader = await browser.newPage();
    await reader.goto(`/blog/${slug}`);
    await expect(reader.getByText("This block is valid.")).toBeVisible();
    await expect(reader.getByTestId("broken-block")).toHaveCount(2);
    await expect(reader.getByRole("heading", { name: "An old zoom block" })).toBeVisible();
    const html = await reader.content();
    expect(html).not.toContain("SECRET-UNKNOWN-TEXT");
    expect(html).not.toContain("SECRET-ZOOM-TEXT");
    await reviewShot(reader, "broken-learner", { fullPage: true });
    await reader.close();
  });
});
