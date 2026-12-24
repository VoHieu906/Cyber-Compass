import type { Page } from "@playwright/test";
import { account } from "./support/accounts";
import { audit } from "./support/audit";
import { mapTask, openTask } from "./support/lab-tasks";
import { reviewShot } from "./support/review-shot";
import { expect, pageOverflow, signIn, test } from "./support/test";

/**
 * A lab whose commands read and change a system (F33, ARCHITECTURE §7.3 and §7.4): the task map, the
 * picture that shows only what was found out, a fix that shows at once, an undone task, and the review.
 */
const LAB = "/labs/laptop-cannot-reach-the-internet";

const transcript = (page: Page) => page.getByRole("log").locator("> ol > li");

async function run(page: Page, command: string) {
  const before = await transcript(page).count();
  await page.locator("#lab-command").fill(command);
  await page.locator("#lab-command").press("Enter");
  await expect(transcript(page)).toHaveCount(before + 1);
  return transcript(page).last();
}

async function shots(page: Page, name: string) {
  await page.evaluate(() => document.documentElement.classList.add("dark"));
  for (const [width, height] of [
    [390, 844],
    [768, 1024],
    [1408, 900],
    [1920, 1080],
  ]) {
    await page.setViewportSize({ width, height });
    await page.waitForTimeout(250);
    expect(await pageOverflow(page), `${name} at ${width}`).toBeLessThanOrEqual(0);
    // Text for screen readers must not stretch the page past its footer.
    expect(await page.evaluate(() => document.documentElement.scrollHeight - document.querySelector("footer")!.getBoundingClientRect().bottom - window.scrollY), `${name} at ${width}`).toBeLessThan(2);
    await reviewShot(page, `${name}-${width}`, { fullPage: width < 1000 });
  }
  await page.setViewportSize({ width: 1408, height: 900 });
}

test.describe("a command line lab that changes a system", () => {
  test("find both causes, repair them, break one again, prove it and read the review", async ({ page }) => {
    const answers: string[] = [];
    page.on("response", async (response) => {
      if (response.url().includes("/lab")) answers.push(await response.text().catch(() => ""));
    });
    await signIn(page, account("cliLabs"));
    await page.setViewportSize({ width: 1408, height: 900 });
    await page.goto(LAB);
    await page.getByRole("button", { name: "Start the lab" }).click();

    // The map, the selected task and the console fit on one screen.
    const picture = page.getByRole("group", { name: "From your laptop to the internet" });
    await expect(picture).toBeVisible();
    await expect(page.locator("#lab-command")).toBeInViewport();
    await expect(page.getByRole("region", { name: "Selected task" })).toBeInViewport({ ratio: 1 });
    await expect(picture.locator("[data-status]").filter({ hasText: "Not found yet" })).toHaveCount(2);
    await shots(page, "network-1-start");
    await audit(page, "network-start");

    // A solved task leads to the next one and the terminal keeps the focus.
    await run(page, "ip -br address");
    await expect(page.getByRole("columnheader", { name: "Address" })).toBeVisible();
    await expect(mapTask(page, "Check that the laptop")).toHaveAttribute("data-state", "done");
    await expect(page.locator("#lab-command")).toBeFocused();
    await run(page, "ip route");
    await run(page, "ping -c 2 192.0.2.254");
    await expect(picture.getByText("192.0.2.254: no way out")).toBeVisible();
    await run(page, "resolvectl status | grep Current");
    await expect(transcript(page).last().getByText("What each of the 2 parts passed on")).toBeVisible();
    await run(page, "dig @192.0.2.5 www.example.com");

    // Nothing the learner has not reached is in any answer of the server.
    for (const secret of ["only repairing one", "Repairing only one", "would be back tomorrow", "old-equipment\",\"evidence"])
      expect(answers.join("\n")).not.toContain(secret);

    const verdict = await openTask(page, "Say what is wrong");
    await verdict.getByRole("radio", { name: /still uses the old router/ }).check();
    await verdict.getByLabel("Nothing answers at 192.0.2.254.").check();
    await verdict.getByLabel("Nothing answers at 192.0.2.5.").check();
    await verdict.getByRole("button", { name: "Check my conclusion" }).click();
    await expect(mapTask(page, "Say what is wrong")).toHaveAttribute("data-state", "done");
    await shots(page, "network-2-halfway");

    // The helper goes from an intention to a command; the learner still fills it in.
    await page.getByRole("button", { name: "What do you want to do?" }).click();
    const helper = page.getByRole("dialog", { name: "What do you want to do?" });
    await helper.getByRole("searchbox").fill("change the router");
    await helper.getByRole("button", { name: /Change the router my traffic/ }).click();
    await audit(page, "network-helper");
    await shots(page, "network-3-helper");
    await helper.getByRole("button", { name: "Put it in the terminal: ip route replace default via <gateway>", exact: true }).click();
    await expect(page.locator("#lab-command")).toHaveValue("ip route replace default via <gateway>");

    // A fix shows at once; a wrong one shows too, and can be undone.
    await run(page, "sudo ip route replace default via 192.0.2.1");
    await expect(picture.getByText("192.0.2.1", { exact: true })).toBeVisible();
    await run(page, "sudo resolvectl dns wlan0 192.0.2.53");
    await expect(mapTask(page, "Repair the connection")).toHaveAttribute("data-state", "done");
    await run(page, "sudo ip link set wlan0 down");
    await expect(page.getByText("This made something worse:")).toBeVisible();
    await expect(mapTask(page, "Repair the connection")).toHaveAttribute("data-state", "broken");
    await shots(page, "network-4-broken");
    await run(page, "nmcli con mod office ipv4.gateway 192.0.2.1");
    await run(page, "nmcli con mod office ipv4.dns 192.0.2.53");
    await run(page, "nmcli con up office");
    await run(page, "curl -I https://www.example.com");

    await expect(page.getByRole("heading", { name: "Review" })).toBeVisible();
    await expect(picture.getByText("reachable", { exact: true })).toBeVisible();
    const review = await openTask(page, "Find out which router");
    await expect(review.getByText("ping -c 2 192.0.2.254")).toBeVisible();
    await expect(review.getByText(/This one was switched off/)).toBeVisible();
    await shots(page, "network-5-complete");
    await audit(page, "network-complete");
  });

  test("works from the keyboard alone", async ({ page }) => {
    await signIn(page, account("cliLabs2"));
    await page.goto(LAB);
    await page.getByRole("button", { name: "Start the lab" }).press("Enter");
    const command = page.locator("#lab-command");
    await command.focus();
    await page.keyboard.type("res");
    await page.keyboard.press("Tab");
    await expect(command).toHaveValue("resolvectl ");
    await page.keyboard.press("Shift+Tab");
    await expect(command).not.toBeFocused();
    // The map is reached by Tab and a task is chosen with Enter.
    await mapTask(page, "Find out which name server").getByRole("button").focus();
    await page.keyboard.press("Enter");
    await expect(mapTask(page, "Find out which name server").getByRole("button")).toHaveAttribute("aria-current", "step");
    await expect(page.getByRole("region", { name: "Selected task" })).toContainText("Easier after");
  });
});
