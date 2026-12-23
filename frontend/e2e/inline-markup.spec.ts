import type { Page } from "@playwright/test";
import { account } from "./support/accounts";
import { publishPost } from "./support/blog";
import { reviewShot } from "./support/review-shot";
import { expect, pageOverflow, signIn, test } from "./support/test";

/**
 * Bold, italic and underline in content (F28, D114): each looks different from the text around it, also where
 * that text is already ink; an underline does not look like a link; the italic font file is fetched only by a
 * page that shows italic text. The post belongs to the e2e admin.
 */
const MIXED =
  "A **bold term**, an *in nghiêng: Tiếng Việt* phrase, an ++underlined word++, a [link](https://example.com/), " +
  "`some code`, **bold with *italic*, ++underline++ and `code`**, and literal 2 * 3 * 4, int *p, C++ and i++.";

const text = (heading: string, value: string) => ({ type: "prose", heading, payload: { text: value } });

const loadedItalics = (page: Page) =>
  page.evaluate(async () => {
    await document.fonts.ready;
    return [...document.fonts].filter((face) => face.style === "italic" && face.status === "loaded").length;
  });

test.describe("inline markup", () => {
  const stamp = Date.now().toString(36);
  const marked = `e2e-inline-markup-${stamp}`;
  const plain = `e2e-inline-plain-${stamp}`;

  test.beforeAll(async ({ browser }) => {
    const admin = await browser.newPage();
    await signIn(admin, account("zoomAdmin"));
    const post = { summary: "Text styles, for the end-to-end suite.", tags: ["e2e-inline-markup"] };
    await publishPost(admin, {
      ...post,
      slug: marked,
      title: "E2E inline markup",
      sections: [
        text("In the text", MIXED),
        { type: "callout", heading: null, payload: { tone: "info", text: MIXED } },
        { type: "callout", heading: null, payload: { tone: "recap", text: MIXED } },
        {
          type: "knowledge-check",
          heading: "In a question",
          payload: {
            questions: [
              {
                prompt: "Which one is **not** a *title*?",
                options: [
                  { text: "The **bold** option", correct: true },
                  { text: "The *italic* option", correct: false },
                  { text: "The ++underlined++ option", correct: false },
                ],
                explanation: "Because **bold** is for terms.",
              },
            ],
          },
        },
      ],
    });
    await publishPost(admin, {
      ...post,
      slug: plain,
      title: "E2E no italic",
      sections: [text("Only bold", "A **bold term** and nothing else.")],
    });
    await admin.close();
  });

  for (const scheme of ["dark", "light"] as const) {
    test(`tells the styles apart in the ${scheme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto(`/blog/${marked}`);
      const article = page.locator("article");
      const styleOf = (selector: string) =>
        article
          .locator(selector)
          .first()
          .evaluate((element) => {
            const { color, fontWeight, fontStyle, textDecorationLine } = getComputedStyle(element);
            const around = getComputedStyle(element.parentElement!);
            return { color, fontWeight, fontStyle, textDecorationLine, colorAround: around.color };
          });

      expect(await styleOf("section p strong")).toMatchObject({ fontWeight: "700", fontStyle: "normal" });
      expect(await styleOf("section p em")).toMatchObject({ fontWeight: "400", fontStyle: "italic" });
      expect(await styleOf("section p strong em")).toMatchObject({ fontWeight: "700", fontStyle: "italic" });
      expect(await styleOf("section p strong code")).toMatchObject({ fontWeight: "500", fontStyle: "normal" });

      const underline = await styleOf("section p > u");
      const link = await styleOf('section p a[href="https://example.com/"]');
      expect(underline.textDecorationLine).toBe("underline");
      expect(underline.color).toBe(underline.colorAround);
      expect(link.color).not.toBe(underline.color);

      await expect(article).toContainText("literal 2 * 3 * 4, int *p, C++ and i++.");
      expect(await loadedItalics(page)).toBeGreaterThan(0);
      await reviewShot(page, `styles-1280-${scheme}`, { fullPage: true });

      await page.setViewportSize({ width: 390, height: 844 });
      expect(await pageOverflow(page)).toBeLessThanOrEqual(0);
      await reviewShot(page, `styles-390-${scheme}`, { fullPage: true });
    });
  }

  test("a page without italic text does not fetch the italic font", async ({ page }) => {
    await page.goto(`/blog/${plain}`);
    await expect(page.locator("article strong").first()).toBeVisible();
    expect(await loadedItalics(page)).toBe(0);
  });

  test("the editor's buttons mark the selected words", async ({ page }) => {
    await page.emulateMedia({ colorScheme: "dark" });
    await signIn(page, account("zoomAdmin"));
    await page.goto(`/admin/posts?search=${plain}`);
    await page.getByRole("link", { name: "E2E no italic" }).first().click();
    const field = page.locator("textarea").filter({ hasText: "bold term" });
    await field.evaluate((area: HTMLTextAreaElement) => {
      const start = area.value.indexOf("nothing");
      area.focus();
      area.setSelectionRange(start, start + "nothing".length);
    });
    await page.getByRole("button", { name: "Italic", exact: true }).first().click();
    await expect(field).toHaveValue("A **bold term** and *nothing* else.");
    await page.keyboard.press("Control+z");
    await expect(field).toHaveValue("A **bold term** and nothing else.");
    await page.keyboard.press("Control+y");
    await expect(field).toHaveValue("A **bold term** and *nothing* else.");
    await reviewShot(page, "editor-buttons");
    await page.getByRole("button", { name: "Save draft" }).click();
    await expect(page.getByText("Draft saved.")).toBeVisible();
    await page.getByRole("tab", { name: "Preview" }).click();
    await expect(page.locator("em", { hasText: "nothing" })).toBeVisible();
  });
});
