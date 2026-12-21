import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/render";
import { Cluster } from "./cluster";
import type { Cluster as ClusterData } from "./schemas";

const FIXTURES = resolve(__dirname, "../../../../../backend/contracts/blocks/fixtures");
const [attack, assets, refs] = JSON.parse(readFileSync(`${FIXTURES}/cluster.valid.json`, "utf8")) as ClusterData[];

function widthOf(px: number) {
  vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue({
    width: px,
    height: 0,
    top: 0,
    left: 0,
    right: px,
    bottom: 0,
    x: 0,
    y: 0,
    toJSON: () => ({}),
  });
}
afterEach(() => vi.restoreAllMocks());


describe("cluster block", () => {
  it("draws two or three groups as circles with a chip per item, and a shared item once", () => {
    widthOf(900);
    renderWithProviders(<Cluster data={attack} />);
    expect(screen.getByTestId("cluster")).toHaveAttribute("data-layout", "venn");
    expect(screen.getAllByTestId("cluster-group")).toHaveLength(3);
    expect(screen.getAllByTestId("cluster-item")).toHaveLength(3);
  });

  it("draws four or more groups as cards that repeat a shared item with where else it is", () => {
    widthOf(900);
    renderWithProviders(<Cluster data={assets} />);
    expect(screen.getByTestId("cluster")).toHaveAttribute("data-layout", "cards");
    expect(screen.getAllByTestId("cluster-group")).toHaveLength(4);
    // The proxy is in two groups, so two chips; the others once.
    expect(within(screen.getByTestId("cluster-cards")).getAllByText("Reverse proxy")).toHaveLength(2);
    expect(screen.getAllByText(/also in DMZ|also in Trusted/).length).toBeGreaterThan(0);
  });

  it("falls back to cards when the drawing does not fit the column", () => {
    widthOf(360);
    renderWithProviders(<Cluster data={attack} />);
    expect(screen.getByTestId("cluster")).toHaveAttribute("data-layout", "cards");
  });

  it("selecting a group shows what its members share, dims the rest, and a second click clears it", async () => {
    widthOf(900);
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Cluster data={attack} />);
    expect(screen.queryByRole("dialog")).toBeNull();
    await user.click(screen.getByRole("button", { name: "Discovery" }));
    expect(screen.getByRole("dialog", { name: "Discovery" })).toBeInTheDocument();
    expect(screen.getByTestId("cluster-common")).toHaveTextContent(
      "The adversary is trying to figure out your environment.",
    );
    const dim = (id: string) => document.querySelector(`[data-item="${id}"]`)!.className.includes("opacity-35");
    expect(dim("sniffing")).toBe(false);
    expect(dim("brute-force")).toBe(true);
    expect(dim("aitm")).toBe(true);
    await user.click(screen.getByRole("button", { name: "Discovery" }));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("selecting an item shows its detail, its groups and its reference as a link to the official page", async () => {
    widthOf(900);
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Cluster data={attack} />);
    await user.click(document.querySelector('[data-item="aitm"]')!);
    const pop = within(screen.getByRole("dialog"));
    expect(pop.getByText(/two tactics/)).toBeInTheDocument();
    expect(pop.getByText(/In: Credential Access, Collection/)).toBeInTheDocument();
    const link = pop.getByRole("link", { name: /T1557/ });
    expect(link).toHaveAttribute("href", "https://attack.mitre.org/techniques/T1557/");
    expect(link).toHaveAttribute("rel", expect.stringContaining("noopener"));
  });

  it("links each kind of identifier to its own site", async () => {
    widthOf(900);
    renderWithProviders(<Cluster data={refs} />);
    const hrefs = screen.getAllByRole("link").map((a) => a.getAttribute("href"));
    expect(hrefs).toEqual(
      expect.arrayContaining([
        "https://cwe.mitre.org/data/definitions/79.html",
        "https://www.cve.org/CVERecord?id=CVE-2021-44228",
        "https://attack.mitre.org/techniques/T1557/002/",
        "https://capec.mitre.org/data/definitions/94.html",
      ]),
    );
  });

  it("keeps a text version and a print list with every group, its common line and its members", () => {
    widthOf(900);
    renderWithProviders(<Cluster data={attack} />);
    const print = within(screen.getByTestId("cluster-print"));
    expect(print.getAllByRole("listitem")).toHaveLength(3);
    expect(screen.getByTestId("cluster-print")).toHaveTextContent(
      "Adversary-in-the-Middle (T1557) [also in Collection]",
    );
  });
});
