import type { Page } from "@playwright/test";
import { account } from "./support/accounts";
import { audit } from "./support/audit";
import { mapTask, openTask } from "./support/lab-tasks";
import { reviewShot } from "./support/review-shot";
import { expect, pageOverflow, signIn, test } from "./support/test";

/**
 * The three labs of Computer Networking 101 (F34), each played from the first command to the review,
 * with one tempting repair that has to be undone.
 */
type Conclusion = { task: string; choose: string; because: string[] };
type Step = string | Conclusion | { task: string; state: "done" | "open" };
type Play = { slug: string; learner: "officeLab" | "tunnelLab" | "failoverLab"; picture: string; secrets: string[]; steps: Step[] };

const PLAYS: Play[] = [
  {
    slug: "some-desks-see-each-other",
    learner: "officeLab",
    picture: "The office",
    secrets: ["the server has no router for anything far away", "is behind port swp7"],
    steps: [
      "ping -c 2 files",
      "ping -c 2 desk-12",
      { task: "See both problems yourself", state: "done" },
      "ip -br address",
      "ssh files ip -br address",
      "ssh desk-02 ip -br address",
      "ssh desk-02 ping -c 2 files",
      {
        task: "Say why the file server answers",
        choose: "The file server thinks its network is smaller than it is",
        because: ["The file server had 192.0.2.20 with the prefix /28", "desk-02 has the address 192.0.2.25/24."],
      },
      "ssh desk-12 ip address",
      "ssh desk-12 ip route",
      "ssh desk-12 ip neigh",
      "ssh switch bridge fdb show",
      "cat office/devices.txt office/ports.txt",
      {
        task: "Choose how to stop the wrong settings",
        choose: "Stop only its DHCP answers",
        because: ["The telephone of the meeting room is behind the same port", "The MAC address 00:00:5e:00:53:99 is behind port swp7"],
      },
      "ssh files nmcli connection modify lan ipv4.addresses 192.0.2.20/24",
      "ssh files nmcli connection up lan",
      { task: "Repair the file server", state: "done" },
      "ssh event-router systemctl disable --now dnsmasq",
      "ssh desk-12 nmcli connection up office",
      "ssh desk-14 nmcli connection up office",
      "ping -c 2 files",
      "ping -c 2 desk-12",
      "ping -c 2 room-phone",
    ],
  },
  {
    slug: "small-pages-load-large-ones-hang",
    learner: "tunnelLab",
    picture: "From the branch to the head office",
    secrets: ["threw away every ICMP message", "was not allowed to cut them"],
    steps: [
      "curl http://intranet/login",
      "curl -m 10 http://intranet/report",
      { task: "See for yourself what works", state: "done" },
      "ssh intranet curl http://localhost/report",
      "ping -M do -s 1472 intranet",
      "ssh intranet ping -M do -s 1472 desk",
      "ssh gw-hq tcpdump -n -i eth1",
      "ssh gw-hq tcpdump -n -i wg0",
      "ssh gw-hq iptables -S -v",
      {
        task: "Say why the large pages hang",
        choose: "Large packets do not fit into the tunnel",
        because: ["The tunnel is made for packets of at most 1,420 bytes.", "gw-hq had a firewall rule that threw away"],
      },
      {
        task: "Choose what to change",
        choose: "Make sure that senders learn what fits into the tunnel",
        because: ["The tunnel is made for packets of at most 1,420 bytes.", "gw-hq had a firewall rule that threw away"],
      },
      // A smaller MTU on one server helps the report, but not the file server.
      "ssh intranet ip link set eth0 mtu 1420",
      "curl -m 10 http://intranet/report",
      "curl -m 10 http://files/plan.pdf",
      { task: "Repair it for every server", state: "open" },
      "ssh intranet ip link set eth0 mtu 1500",
      "ssh gw-hq iptables -I OUTPUT -p icmp --icmp-type fragmentation-needed -j ACCEPT",
      { task: "Repair it for every server", state: "done" },
      "curl -m 10 http://intranet/report",
      "curl -s -o /dev/null http://files/plan.pdf",
      "ping -c 2 gw-hq",
      "ssh gw-hq netfilter-persistent save",
    ],
  },
  {
    slug: "it-fails-only-sometimes",
    learner: "failoverLab",
    picture: "From the office to the server",
    secrets: ["One firewall sees only the questions", "Both shared addresses move together"],
    steps: [
      "./try-orders.sh",
      { task: "Make the error happen", state: "done" },
      "ssh orders curl http://localhost/health",
      "ssh orders nstat -a",
      "ssh orders tcpdump -n -i eth0",
      "ssh fw1 tcpdump -n -i eth1",
      "ssh fw2 tcpdump -n -i eth1",
      "ip route",
      {
        task: "Say why some connections hang",
        choose: "The question goes through one firewall and the answer through the other",
        because: ["One firewall sees only the questions", "The other firewall gets answers to questions"],
      },
      {
        task: "Choose the repair",
        choose: "Send everything to the shared address",
        because: ["All answers of the server go to the one firewall", "office-gw shared its connections"],
      },
      // Letting everything out does not help, and has to be taken back.
      "ssh fw2 iptables -A FORWARD -i eth1 -o eth0 -j ACCEPT",
      "./try-orders.sh",
      "sudo ip route replace 198.51.100.0/24 via 203.0.113.10",
      { task: "Repair the running system", state: "open" },
      "ssh fw2 iptables -D FORWARD -i eth1 -o eth0 -j ACCEPT",
      { task: "Repair the running system", state: "done" },
      "./try-orders.sh",
      "ssh fw2 systemctl stop keepalived",
      "./try-orders.sh",
      "ssh fw2 systemctl start keepalived",
      "cat /etc/network/interfaces",
      "sudo sed -i 's/203.0.113.11/203.0.113.10/' /etc/network/interfaces",
    ],
  },
];

const transcript = (page: Page) => page.getByRole("log").locator("> ol > li");

async function run(page: Page, command: string) {
  const before = await transcript(page).count();
  await page.locator("#lab-command").fill(command);
  await page.locator("#lab-command").press("Enter");
  await expect(transcript(page)).toHaveCount(before + 1);
}

async function conclude(page: Page, { task, choose, because }: Conclusion) {
  const panel = await openTask(page, task);
  await panel.getByRole("radio", { name: choose }).check();
  for (const found of because) await panel.getByRole("checkbox", { name: found }).check();
  await panel.getByRole("button", { name: "Check my conclusion" }).click();
  await expect(mapTask(page, task)).toHaveAttribute("data-state", "done");
}

async function shots(page: Page, name: string) {
  await page.evaluate(() => document.documentElement.classList.add("dark"));
  for (const [width, height] of [
    [390, 844],
    [1408, 900],
  ]) {
    await page.setViewportSize({ width, height });
    await page.waitForTimeout(250);
    expect(await pageOverflow(page), `${name} at ${width}`).toBeLessThanOrEqual(0);
    await reviewShot(page, `${name}-${width}`, { fullPage: true });
  }
}

for (const play of PLAYS)
  test(`the lab ${play.slug} can be played to the end, and tells nothing early`, async ({ page }) => {
    test.slow();
    const answers: string[] = [];
    page.on("response", async (response) => {
      if (response.url().includes("/lab")) answers.push(await response.text().catch(() => ""));
    });
    await signIn(page, account(play.learner));
    await page.setViewportSize({ width: 1408, height: 900 });
    await page.goto(`/labs/${play.slug}`);
    await page.getByRole("button", { name: "Start the lab" }).click();
    await expect(page.getByRole("group", { name: play.picture })).toBeVisible();
    const consoleBox = await page.getByRole("log").locator("..").boundingBox();
    expect(consoleBox?.height, "the picture leaves the console room to work in").toBeGreaterThan(120);
    await audit(page, `${play.slug}-start`);
    await shots(page, `lab-${play.slug}-1-start`);
    for (const secret of play.secrets) expect(answers.join("\n")).not.toContain(secret);

    const half = Math.floor(play.steps.length / 2);
    for (const [index, step] of play.steps.entries()) {
      if (typeof step === "string") await run(page, step);
      else if ("choose" in step) await conclude(page, step);
      else if (step.state === "open") await expect(mapTask(page, step.task)).not.toHaveAttribute("data-state", "done");
      else await expect(mapTask(page, step.task)).toHaveAttribute("data-state", step.state);
      if (index === half) await shots(page, `lab-${play.slug}-2-halfway`);
    }

    await expect(page.getByRole("heading", { name: "Review" })).toBeVisible();
    await audit(page, `${play.slug}-complete`);
    await shots(page, `lab-${play.slug}-3-review`);
  });
