import type { Page } from "@playwright/test";
import { account } from "./support/accounts";
import { audit } from "./support/audit";
import { mapTask, openTask } from "./support/lab-tasks";
import { reviewShot } from "./support/review-shot";
import { expect, pageOverflow, signIn, test } from "./support/test";

/** The three longer command line labs (F33), each solved once as a learner would: an editor, a rollback, charts. */
const transcript = (page: Page) => page.getByRole("log").locator("> ol > li");

async function run(page: Page, command: string) {
  const before = await transcript(page).count();
  await page.locator("#lab-command").fill(command);
  await page.locator("#lab-command").press("Enter");
  await expect(transcript(page)).toHaveCount(before + 1);
  return transcript(page).last();
}

async function start(page: Page, slug: string) {
  await signIn(page, account("cliLabs2"));
  await page.setViewportSize({ width: 1408, height: 900 });
  await page.goto(`/labs/${slug}`);
  await page.getByRole("button", { name: "Start the lab" }).click();
  await page.evaluate(() => document.documentElement.classList.add("dark"));
}

async function conclude(page: Page, task: string, option: RegExp, cited: string[]) {
  const details = await openTask(page, task);
  await details.getByRole("radio", { name: option }).check();
  for (const label of cited) await details.getByLabel(label).check();
  await details.getByRole("button", { name: "Check my conclusion" }).click();
  await expect(mapTask(page, task)).toHaveAttribute("data-state", "done");
}

async function shot(page: Page, name: string) {
  for (const [width, height] of [
    [390, 844],
    [1408, 900],
  ]) {
    await page.setViewportSize({ width, height });
    await page.waitForTimeout(250);
    expect(await pageOverflow(page), `${name} at ${width}`).toBeLessThanOrEqual(0);
    await reviewShot(page, `${name}-${width}`, { fullPage: width < 1000 });
  }
}

test.describe("the longer command line labs", () => {
  test("a web shop is down: repair the settings in the editor and free the port", async ({ page }) => {
    await start(page, "a-web-shop-is-down");
    await run(page, "cat handover.txt");
    await run(page, "curl http://shop.example.com");
    await run(page, "systemctl status nginx");
    await run(page, "journalctl -u nginx");
    await run(page, "sudo ss -tlnp");
    await expect(page.getByRole("columnheader", { name: "Process" })).toBeVisible();
    await conclude(page, "Say what is wrong", /another web server has taken port 80/, [
      "nginx refuses its settings, because of the root directive in shop.conf.",
      "The program that held port 80 after the restart is apache2.",
    ]);
    await shot(page, "shop-2-halfway");
    await page.locator("#lab-command").fill("sudo nano /etc/nginx/conf.d/shop.conf");
    await page.locator("#lab-command").press("Enter"); // the editor takes the place of the transcript
    const editor = page.getByRole("textbox", { name: /shop\.conf/ });
    await expect(editor).toBeFocused();
    await audit(page, "shop-editor");
    await editor.fill((await editor.inputValue()).replace("root /var/www/shop\n", "root /var/www/shop;\n"));
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.locator("#lab-command")).toBeFocused();
    await run(page, "sudo systemctl disable --now apache2");
    await expect(mapTask(page, "Remove everything that stops")).toHaveAttribute("data-state", "done");
    await run(page, "sudo systemctl start nginx");
    await run(page, "curl http://shop.example.com");
    await expect(page.getByRole("heading", { name: "Review" })).toBeVisible();
    await shot(page, "shop-3-complete");
  });

  test("a release breaks a service: read its log, go back, and prove it", async ({ page }) => {
    await start(page, "a-release-breaks-the-orders-service");
    await run(page, "curl -I https://shop.example.com/api/orders");
    await run(page, "kubectl get pods");
    await expect(page.getByRole("cell", { name: "CrashLoopBackOff" }).first()).toBeVisible();
    await run(page, "kubectl logs deployment/orders --previous");
    await run(page, "kubectl rollout history deployment/orders");
    await conclude(page, "Say what is wrong", /needs a setting that the deployment does not give it/, [
      "orders 2.4.0 stops at its start because the setting DB_HOST is missing.",
      "orders runs version 2.4.0. Version 2.3.1 ran before it.",
    ]);
    await run(page, "kubectl scale deployment/orders --replicas=4");
    await expect(page.getByText("This made something worse:")).toBeVisible();
    await shot(page, "release-2-worse");
    await run(page, "kubectl scale deployment/orders --replicas=2");
    await run(page, "kubectl rollout undo deployment/orders");
    await run(page, "kubectl rollout status deployment/orders");
    await run(page, "curl https://shop.example.com/api/orders");
    await expect(page.getByRole("heading", { name: "Review" })).toBeVisible();
    await shot(page, "release-3-complete");
  });

  test("a sale or a flood: charts, a rule in preview, and customers who still buy", async ({ page }) => {
    const rule = "gcloud compute security-policies rules";
    await start(page, "a-sale-or-a-flood");
    await run(page, "shopstat rate");
    await expect(page.getByRole("figure").filter({ hasText: "Reaches-shop" })).toBeVisible();
    await run(page, "shopstat orders");
    await run(page, "grep -c search requests.log");
    await run(page, "shopstat clients");
    await audit(page, "flood-charts");
    await conclude(page, "Decide who is coming", /Both at once/, [
      "Orders tripled after 09:00, so real customers are here.",
      "About 340 addresses search 500 times a minute each. They load no pictures and buy nothing.",
    ]);
    await shot(page, "flood-2-halfway");
    await run(
      page,
      `${rule} create 1000 --security-policy=shop-policy --expression="request.path.startsWith('/search')" --action=throttle --rate-limit-threshold-count=60 --rate-limit-threshold-interval-sec=60 --conform-action=allow --exceed-action=deny-429 --enforce-on-key=IP --preview`,
    );
    await run(page, "shopstat rule");
    await run(page, `${rule} update 1000 --security-policy=shop-policy --no-preview`);
    await run(page, "gcloud run services update shop-web --region=europe-west1 --max-instances=40");
    await run(page, "shopstat rate");
    await run(page, "shopstat orders");
    await expect(page.getByRole("heading", { name: "Review" })).toBeVisible();
    await shot(page, "flood-3-complete");
  });
});
