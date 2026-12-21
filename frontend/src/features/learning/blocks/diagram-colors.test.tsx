import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderWithProviders } from "@/test/render";
import { Cluster } from "./cluster";
import { FlowLoop } from "./flow-loop";
import { Flow, Tree } from "./graph-blocks";
import { clusterSchema, flowSchema, topologySchema, treeSchema } from "./schemas";
import { Topology } from "./topology";

/*
 * Author colours on graph-style blocks (D112). The coloured fixtures are the second-to-last valid fixture of each
 * type (the last one adds an icon, block-icons.test.tsx). Without colours the drawing is unchanged
 * (diagram-default.test.tsx).
 */
const FIXTURES = resolve(__dirname, "../../../../../backend/contracts/blocks/fixtures");
const coloured = (type: string) => {
  const all = JSON.parse(readFileSync(`${FIXTURES}/${type}.valid.json`, "utf8")) as unknown[];
  return all[all.length - 2];
};
const flow = flowSchema.parse(coloured("flow"));
const tree = treeSchema.parse(coloured("tree"));
const topology = topologySchema.parse(coloured("topology"));
const cluster = clusterSchema.parse(coloured("cluster"));

const shape = (id: string) =>
  document.querySelector(`[data-node-id="${id}"] .node-shape, [data-node-id="${id}"] .device-bg`)!;
const node = (id: string) => document.querySelector(`[data-node-id="${id}"]`)!;

describe("diagram colours", () => {
  it("gives a coloured flow node the slot's tint, edge and ink, and leaves an uncoloured one as it was", () => {
    renderWithProviders(<Flow data={flow} />);
    expect(shape("alert")).toHaveStyle({ fill: "var(--kind-k1-fill)", stroke: "var(--kind-k1)" });
    expect(node("alert").querySelector("text")).toHaveStyle({ fill: "var(--kind-k1-ink)" });
    expect(shape("close")).toHaveStyle({ fill: "var(--color-paper)", stroke: "var(--color-ink-2)" });
  });

  it("draws a coloured connector and its arrowhead in the slot's colour", () => {
    const { container } = renderWithProviders(<Flow data={flow} />);
    const lines = [...container.querySelectorAll("svg path[marker-end]")];
    const k2 = lines.filter((p) => (p as SVGElement).style.stroke === "var(--kind-k2)");
    expect(k2).toHaveLength(1);
    const marker = k2[0].getAttribute("marker-end")!.match(/#([^)]+)/)![1];
    expect(container.querySelector(`marker[id="${marker}"] path`)).toHaveStyle({ fill: "var(--kind-k2)" });
    expect(lines.filter((p) => (p as SVGElement).style.stroke === "var(--color-rule-2)")).toHaveLength(1);
  });

  it("shows the legend under the drawing and in the text version, naming each colour in words", () => {
    renderWithProviders(<Flow data={flow} />);
    const legend = screen.getByTestId("diagram-legend");
    expect(within(legend).getByText("Automatic")).toBeInTheDocument();
    expect(within(legend).getByText("Needs an analyst")).toBeInTheDocument();
    const text = screen.getByTestId("text-version-print");
    expect(text).toHaveTextContent("Blue: Automatic");
    expect(text).toHaveTextContent("Amber: Needs an analyst");
    // Every coloured node and connector says what its colour means.
    expect(text).toHaveTextContent("Reset password and revoke sessions (Needs an analyst)");
    expect(text).toHaveTextContent(/No: goes to Reset password and revoke sessions\s*\(Needs an analyst\)/);
  });

  it("keeps the selected node's colour, dims the rest and names the colour's meaning in the popover", async () => {
    renderWithProviders(<Flow data={flow} />);
    await userEvent.click(node("reset"));
    expect(shape("reset")).toHaveStyle({ fill: "var(--kind-k2-fill)" });
    expect(node("reset")).not.toHaveAttribute("data-dimmed");
    expect(node("alert")).toHaveAttribute("data-dimmed");
    expect(within(screen.getByRole("dialog")).getByText("Key: Needs an analyst")).toBeInTheDocument();
  });

  it("colours the loop layout the same way", () => {
    const loop = flowSchema.parse({
      layout: "loop",
      loop: ["a", "b", "c"],
      legend: [{ color: "k3", label: "Attacker" }],
      nodes: [
        { id: "a", label: "Probe", color: "k3" },
        { id: "b", label: "Find a gap" },
        { id: "c", label: "Probe again" },
      ],
      edges: [
        { from: "a", to: "b", color: "k3" },
        { from: "b", to: "c" },
        { from: "c", to: "a" },
      ],
    });
    renderWithProviders(<FlowLoop data={loop} />);
    expect(shape("a")).toHaveStyle({ fill: "var(--kind-k3-fill)", stroke: "var(--kind-k3)" });
    expect(screen.getByTestId("diagram-legend")).toHaveTextContent("Attacker");
    expect(screen.getByTestId("text-version-print")).toHaveTextContent("Probe (Attacker)");
  });

  it("colours tree nodes and topology devices and links", () => {
    renderWithProviders(<Tree data={tree} />);
    expect(shape("example")).toHaveStyle({ fill: "var(--kind-k2-fill)", stroke: "var(--kind-k2)" });
    expect(screen.getAllByTestId("text-version-print")[0]).toHaveTextContent("example.com (Second-level domain)");

    const { container } = renderWithProviders(<Topology data={topology} />);
    expect(shape("web")).toHaveStyle({ fill: "var(--kind-k3-fill)", stroke: "var(--kind-k3)" });
    expect(container.querySelectorAll('line[style*="--kind-k3"]')).toHaveLength(2);
    expect(screen.getAllByTestId("text-version-print")[1]).toHaveTextContent("Firewall (Reached from the internet)");
  });

  it("colours cluster chips and names the colour in the item's popover", async () => {
    renderWithProviders(<Cluster data={cluster} />);
    const chip = document.querySelector<HTMLElement>('[data-item="harvest"]')!;
    expect(chip.getAttribute("style")).toContain("var(--kind-k5-fill)");
    expect(chip.getAttribute("style")).toContain("border-color: var(--kind-k5)");
    await userEvent.click(chip);
    expect(within(screen.getByRole("dialog")).getByText("Key: Seen in phishing")).toBeInTheDocument();
    expect(screen.getByTestId("cluster-print")).toHaveTextContent("Magenta: Seen in phishing");
  });

  it("keeps a role's mark under a colour: a coloured attacker's red ring, a coloured lever's accent edge", () => {
    const attacker = topologySchema.parse({
      devices: [
        { id: "evil", label: "Attacker", kind: "attacker", x: 10, y: 50, color: "k2" },
        { id: "plain", label: "Attacker", kind: "attacker", x: 60, y: 50 },
        { id: "web", label: "Web server", kind: "server", x: 90, y: 50, color: "k2" },
      ],
      links: [],
    });
    renderWithProviders(<Topology data={attacker} />);
    expect(node("evil").querySelector('[data-role="attacker"]')).toHaveStyle({ stroke: "var(--color-bad)" });
    // Without a colour the ring itself is red, as before; a coloured server has no role mark.
    expect(node("plain").querySelector(".role-mark")).toBeNull();
    expect(shape("plain")).toHaveStyle({ stroke: "var(--color-bad)" });
    expect(node("web").querySelector(".role-mark")).toBeNull();

    const lever = flowSchema.parse({
      layout: "loop",
      loop: ["a", "b", "c"],
      nodes: [
        { id: "a", label: "A" },
        { id: "b", label: "B" },
        { id: "c", label: "C" },
        { id: "knob", label: "Knob", kind: "lever", color: "k4" },
      ],
      edges: [
        { from: "a", to: "b" },
        { from: "b", to: "c" },
        { from: "c", to: "a" },
        { from: "knob", to: "b" },
      ],
    });
    renderWithProviders(<FlowLoop data={lever} />);
    expect(node("knob").querySelector('[data-role="lever"]')).toHaveStyle({ stroke: "var(--color-accent)" });
    expect(shape("knob")).toHaveStyle({ fill: "var(--kind-k4-fill)" });
  });

  it("colours a tree child's line from its parent and says so in the text version", () => {
    const { container } = renderWithProviders(<Tree data={tree} />);
    const lines = [...container.querySelectorAll("svg path")].filter(
      (p) => (p as SVGElement).style.stroke === "var(--kind-k2)",
    );
    expect(lines).toHaveLength(1);
    expect(screen.getByTestId("text-version-print")).toHaveTextContent(
      "example.com (Second-level domain) (line from its parent: Second-level domain)",
    );
  });
});
