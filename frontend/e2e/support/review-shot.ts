import fs from "node:fs";
import path from "node:path";
import type { Locator, Page } from "@playwright/test";

/**
 * Review screenshots for the owner, taken only when E2E_REVIEW_SHOTS names a folder (off by
 * default, so a run never writes outside Playwright's own output folder). CLAUDE.md §6: review
 * screenshots are dark theme only, so a light page is skipped unless the owner asked for light
 * ones (E2E_REVIEW_LIGHT=1).
 */
export async function reviewShot(target: Page | Locator, name: string, options: { fullPage?: boolean } = {}) {
  const dir = process.env.E2E_REVIEW_SHOTS;
  if (!dir) return;
  const page = "goto" in target ? target : target.page();
  const dark = await page.evaluate(() => document.documentElement.classList.contains("dark"));
  if (!dark && !process.env.E2E_REVIEW_LIGHT) return;
  fs.mkdirSync(dir, { recursive: true });
  const file = path.join(dir, `${name}.png`);
  if ("goto" in target) await target.screenshot({ path: file, ...options });
  else await target.screenshot({ path: file });
}
