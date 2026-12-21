import { act, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { beforeAll, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/render";
import { DiagramColoursEditor } from "./colour-editors";
import { ClusterEditor } from "./visual-editors";

// The preview loads the block on demand: transform it once, up front.
beforeAll(() => import("../../learning/blocks/cluster"), 60_000);

const flow = {
  nodes: [
    { id: "alert", label: "Alert" },
    { id: "close", label: "Close" },
  ],
  edges: [{ from: "alert", to: "close", label: "benign" }],
};
const cluster = {
  groups: [
    { id: "g", label: "Credential theft", common: "They take a password." },
    { id: "h", label: "Code execution", common: "They run code." },
  ],
  items: [
    { id: "x", label: "Fake login page", groups: ["g"] },
    { id: "y", label: "Document macro", groups: ["h"] },
  ],
};

function Harness({ type, start }: { type: string; start: Record<string, unknown> }) {
  const [payload, setPayload] = useState(start);
  const Editor = type === "cluster" ? ClusterEditor : DiagramColoursEditor;
  return (
    <>
      <Editor type={type} at="sections.0" payload={payload} errors={{}} replacePayload={setPayload} />
      <output data-testid="payload">{JSON.stringify(payload)}</output>
    </>
  );
}
const current = () => JSON.parse(screen.getByTestId("payload").textContent ?? "{}");

describe("diagram colour editors (D112)", () => {
  it("offers default and the six palette colours for each node and connector, and writes only a chosen slot", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness type="flow" start={flow} />);
    await user.click(screen.getByText("Colours"));
    const alert = screen.getByRole("group", { name: "Alert" });
    expect(
      within(alert)
        .getAllByRole("radio")
        .map((r) => r.parentElement!.textContent),
    ).toEqual(["Default", "Blue", "Amber", "Violet", "Teal", "Magenta", "Olive"]);
    expect(within(alert).getByRole("radio", { name: "Default" })).toBeChecked();
    await user.click(within(alert).getByRole("radio", { name: "Amber" }));
    expect(current().nodes[0].color).toBe("k2");
    await user.click(
      within(screen.getByRole("group", { name: "Alert → Close (benign)" })).getByRole("radio", { name: "Teal" }),
    );
    expect(current().edges[0].color).toBe("k4");
    await user.click(within(alert).getByRole("radio", { name: "Default" }));
    expect("color" in current().nodes[0]).toBe(false);
  });

  it("adds a legend entry for a colour in use, and drops the legend when its last entry goes", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(
      <Harness type="flow" start={{ ...flow, edges: [{ from: "alert", to: "close", color: "k4" }] }} />,
    );
    await user.click(screen.getByText("Colours"));
    await user.click(screen.getByRole("button", { name: "Add a legend entry" }));
    expect(current().legend).toEqual([{ color: "k4", label: "" }]);
    await user.type(screen.getByLabelText("Meaning"), "Encrypted");
    expect(current().legend[0].label).toBe("Encrypted");
    await user.click(screen.getByRole("button", { name: /Remove Legend entry 1/ }));
    expect("legend" in current()).toBe(false);
  });

  it("colours a cluster item and shows it in the live preview", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ delay: null, advanceTimers: vi.advanceTimersByTime });
    renderWithProviders(<Harness type="cluster" start={cluster} />);
    await user.click(
      within(screen.getByRole("group", { name: "Colour of Fake login page" })).getByRole("radio", { name: "Magenta" }),
    );
    expect(current().items[0].color).toBe("k5");
    await act(async () => vi.advanceTimersByTime(300));
    const chip = await screen.findByRole("button", { name: /Fake login page/ });
    expect(chip.getAttribute("style")).toContain("var(--kind-k5-fill)");
    vi.useRealTimers();
  });

  it("offers a tree child's line from its parent, never the root's", async () => {
    const user = userEvent.setup({ delay: null });
    const tree = {
      nodes: [
        { id: "root", label: "Root" },
        { id: "com", label: "com", parent: "root" },
      ],
    };
    renderWithProviders(<Harness type="tree" start={tree} />);
    await user.click(screen.getByText("Colours"));
    expect(
      screen.getAllByRole("group", { name: /→/ }).map((g) => g.getAttribute("aria-label") ?? g.textContent),
    ).toHaveLength(1);
    await user.click(within(screen.getByRole("group", { name: "Root → com" })).getByRole("radio", { name: "Violet" }));
    expect(current().nodes[1].edge_color).toBe("k3");
    expect("edge_color" in current().nodes[0]).toBe(false);
  });
});
