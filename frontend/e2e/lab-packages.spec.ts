import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { account } from "./support/accounts";
import { audit } from "./support/audit";
import { expect, signIn, test } from "./support/test";

/**
 * Lab packages (F7 Part F, D81): the AI lab guide is its own download, a lab package is checked
 * (with the replay of its solutions) and previewed before it is applied, it lands in a draft, and the
 * export of a lab can be edited and imported again. Own admin account (`labPackagesAdmin`).
 */
const SLUG = `e2e-pkg-${Date.now().toString(36)}`;
const EXAMPLE = path.resolve(__dirname, "../../backend/resources/content-format/examples/code-review-lab.ccpkg.json");

test.describe("lab packages", () => {
  test("the guide, a package imported into a draft, an error with its place, and the export", async ({ page }) => {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), "lab-package-"));
    const example = JSON.parse(fs.readFileSync(EXAMPLE, "utf8"));
    example.document.slug = SLUG;
    const file = path.join(dir, `${SLUG}.ccpkg.json`);
    fs.writeFileSync(file, JSON.stringify(example));

    await signIn(page, account("labPackagesAdmin"));
    await page.goto("/admin/labs");

    // The lab guide is its own file, apart from the lesson and post guide.
    const guideDownload = page.waitForEvent("download");
    await page.getByRole("link", { name: "Download AI lab guide" }).click();
    const guideFile = await (await guideDownload).path();
    const guide = fs.readFileSync(guideFile, "utf8");
    expect(guide).toContain("# CyberCompass AI lab authoring guide");
    expect(guide).toContain("### `incident-response`");
    expect(guide).not.toContain("## 10. Block reference");

    // The labs overview a chatbot starts from: it lists the seeded labs and holds no answers.
    for (const [name, check] of [
      ["Export labs overview (Markdown)", (text: string) => text.includes("`spot-the-phishing-email`") && text.includes("## Lessons a lab may link to")],
      ["Export labs overview (JSON)", (text: string) => JSON.parse(text).data.labs.some((l: { slug: string }) => l.slug === "contain-a-ransomware-incident")],
    ] as const) {
      const overviewDownload = page.waitForEvent("download");
      await page.getByRole("link", { name }).click();
      const text = fs.readFileSync(await (await overviewDownload).path(), "utf8");
      expect(check(text), name).toBe(true);
      expect(text).not.toContain("fix-credentials");
      expect(text).not.toContain("DMARC fails on alignment");
    }

    // Checking pasted JSON names the place of an error and offers the text for the chatbot.
    await page.getByRole("button", { name: "Import a lab package" }).click();
    const dialog = page.getByRole("dialog");
    const broken = structuredClone(example);
    broken.document.bogus = 1;
    await dialog.getByLabel(/paste/i).fill(JSON.stringify(broken));
    await dialog.getByRole("button", { name: "Check only" }).click();
    await expect(dialog.getByText("document.bogus")).toBeVisible();
    await expect(dialog.getByRole("button", { name: /Copy errors/ })).toBeVisible();
    await dialog.getByRole("button", { name: "Back" }).click();

    // Upload the good one: the preview names the fields and says it is a draft; nothing is live yet.
    await dialog.getByLabel("Package file").setInputFiles(file);
    await dialog.getByRole("button", { name: /Upload and check/ }).click();
    const preview = dialog.getByRole("region", { name: /Review a vulnerable profile page/ });
    await expect(preview).toBeVisible({ timeout: 60_000 });
    await expect(preview.getByText("New lab (draft)")).toBeVisible();
    await expect(preview.getByText("Scenario", { exact: true })).toBeVisible();
    await expect(preview.getByText(/nothing goes live until you publish/)).toBeVisible();
    await audit(page, "lab-package-preview");
    await dialog.getByRole("button", { name: "Apply to drafts" }).click();
    await expect(dialog.getByText(/Imported into drafts/).last()).toBeVisible({ timeout: 60_000 });
    await dialog.getByRole("button", { name: "Close" }).first().click();

    // The lab is in the list as a draft, and its editor holds what was imported.
    const row = page.getByRole("row").filter({ hasText: SLUG });
    await expect(row).toBeVisible();
    await expect(row.getByText(/Draft/)).toBeVisible();
    await row.getByRole("link").first().click();
    await expect(page.getByRole("heading", { level: 1, name: "Review a vulnerable profile page" })).toBeVisible();

    // The export says it holds answers, points to the guide, and downloads the package again.
    await page.getByRole("button", { name: "Export package" }).click();
    const exportDialog = page.getByRole("dialog", { name: "Export this lab as a package" });
    await expect(exportDialog.getByText(/which are the answers/)).toBeVisible();
    await expect(exportDialog.getByRole("link", { name: "Download AI lab guide" })).toBeVisible();
    await audit(page, "lab-package-export");
    const packageDownload = page.waitForEvent("download");
    await exportDialog.getByRole("link", { name: "Download the package" }).click();
    const exported = JSON.parse(fs.readFileSync(await (await packageDownload).path(), "utf8"));
    expect(exported).toMatchObject({
      format: "cybercompass.content",
      kind: "lab",
      document: { slug: SLUG, engine: "evidence-review" },
    });
    expect(exported.base.lab_fingerprint).toEqual(expect.any(String));

    fs.rmSync(dir, { recursive: true, force: true });
  });
});
