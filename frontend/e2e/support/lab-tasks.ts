import type { Locator, Page } from "@playwright/test";

/** A task on the lab's map (D118); `data-state` says done, open, later, broken or holding. */
export const mapTask = (page: Page, title: string): Locator =>
  page.getByRole("navigation", { name: "Task map" }).locator("li").filter({ hasText: title });

/** Selects a task on the map and returns the panel that shows it. */
export async function openTask(page: Page, title: string): Promise<Locator> {
  await mapTask(page, title).getByRole("button").click();
  return page.getByRole("region", { name: "Selected task" });
}
