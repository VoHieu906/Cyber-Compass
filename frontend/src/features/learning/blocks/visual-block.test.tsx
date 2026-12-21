import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderWithProviders } from "@/test/render";
import { Diagram } from "../diagrams/registry";
import { Comparison, Timeline } from "./simple-blocks";
import { VISUAL_BLOCK_TYPES, VisualBlock } from "./visual-block";

const FIXTURES = resolve(__dirname, "../../../../../backend/contracts/blocks/fixtures");
const load = (name: string): Record<string, unknown>[] => JSON.parse(readFileSync(`${FIXTURES}/${name}`, "utf8"));

describe.each(VISUAL_BLOCK_TYPES)("%s renderer", (type) => {
  it.each(load(`${type}.valid.json`).map((p, i) => [i, p]))("draws valid fixture #%i", async (_i, payload) => {
    const { container } = renderWithProviders(<VisualBlock type={type} payload={payload} />);
    // The graph blocks load on demand; wait for the placeholder to be replaced.
    await waitFor(() => expect(container.querySelector("[class*=animate-pulse]")).toBeNull(), { timeout: 5000 });
    expect(screen.queryByTestId("broken-block")).toBeNull();
  });

  it("shows the broken-block placeholder instead of breaking on an invalid payload", () => {
    renderWithProviders(<VisualBlock type={type} payload={load(`${type}.invalid.json`)[0]} />);
    expect(screen.getByTestId("broken-block")).toBeInTheDocument();
  });
});

describe("interactions", () => {
  it("shows each actor's state for the current message", () => {
    renderWithProviders(<VisualBlock type="sequence" payload={load("sequence.valid.json")[0]} />);
    expect(screen.getByText("Client state")).toBeInTheDocument();
    expect(screen.getByText("SYN-SENT")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /start over/i })).toBeInTheDocument();
  });

  it("selects a layer with the keyboard", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<VisualBlock type="layer-stack" payload={load("layer-stack.valid.json")[1]} />);
    await user.click(screen.getByRole("tab", { name: /Application/ }));
    await user.keyboard("{ArrowDown}");
    expect(screen.getByRole("tab", { name: /Physical/ })).toHaveAttribute("aria-selected", "true");
    expect(screen.getByRole("heading", { name: "Physical" })).toBeInTheDocument();
  });

  it("marks changed values in a step-through", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<VisualBlock type="step-through" payload={load("step-through.valid.json")[1]} />);
    await user.click(screen.getByRole("button", { name: /next step/i }));
    expect(screen.getByRole("heading", { name: "Segment" })).toBeInTheDocument();
    expect(screen.getByText("(changed)").parentElement).toHaveTextContent("Segment");
  });

  it("checks a choose-all answer only when every correct option is chosen", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<VisualBlock type="knowledge-check" payload={load("knowledge-check.valid.json")[1]} />);
    expect(screen.getByText("Choose all that apply.")).toBeInTheDocument();
    await user.click(screen.getByRole("checkbox", { name: /^10\.0\.0\.0\/8/ }));
    await user.click(screen.getByRole("button", { name: "Check answer" }));
    expect(screen.getByText("Not quite.")).toBeInTheDocument();
    // Only the chosen option is marked, so a wrong try does not give the answer away.
    expect(screen.queryByLabelText("Correct answer")).not.toBeNull();
    expect(screen.getByRole("checkbox", { name: /^192\.168\.0\.0\/16$/ })).toBeInTheDocument();
    await user.click(screen.getByRole("checkbox", { name: /^192\.168\.0\.0\/16/ }));
    await user.click(screen.getByRole("button", { name: "Check answer" }));
    expect(screen.getByText("Correct.")).toBeInTheDocument();
  });

  it("shows a flow node's detail when it is selected", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<VisualBlock type="flow" payload={load("flow.valid.json")[1]} />);
    const node = await screen.findByRole("button", { name: "Real?" });
    await user.click(node);
    expect(node).toHaveAttribute("aria-pressed", "true");
    // Beside the node (D111), not in a panel under the drawing.
    expect(await screen.findByRole("dialog", { name: "Real?" })).toHaveTextContent("Check the logs.");
  });

  it("prints every node's detail, since the popover is screen-only (D111)", async () => {
    for (const [type, file] of [
      ["flow", "flow.valid.json"],
      ["tree", "tree.valid.json"],
    ] as const) {
      const payload = load(file)[0] as { nodes: { detail?: string }[] };
      const { unmount } = renderWithProviders(<VisualBlock type={type} payload={payload} />);
      const printed = await screen.findByTestId("text-version-print");
      expect(printed.className).toContain("print:block");
      for (const n of payload.nodes) if (n.detail) expect(printed.textContent).toContain(n.detail);
      unmount();
    }
  });

  it("updates chmod both ways", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<VisualBlock type="calculator" payload={{ tool: "chmod", initial: "754" }} />);
    expect(screen.getByText("rwxr-xr--")).toBeInTheDocument();
    await user.click(screen.getByRole("checkbox", { name: "Others: Write" }));
    expect(screen.getByText("rwxr-xrw-")).toBeInTheDocument();
    expect(screen.getByText(/Anyone on the system can change this file/)).toBeInTheDocument();
  });

  it("never sends the practice password anywhere and hides it by default", () => {
    renderWithProviders(<VisualBlock type="calculator" payload={{ tool: "password-entropy" }} />);
    const input = screen.getByLabelText("Example password");
    expect(input).toHaveAttribute("type", "password");
    expect(input).toHaveAttribute("autocomplete", "new-password");
    expect(input.closest("form")).toBeNull();
  });
});

describe("legacy diagrams", () => {
  it("draws the old OSI and TCP diagram data through the generic components", () => {
    renderWithProviders(
      <Diagram
        diagramKey="osi-model"
        data={{
          layers: [
            { number: 7, name: "Application", unit: "Data", role: "Apps.", protocols: ["HTTP"], attack: "XSS." },
          ],
        }}
      />,
    );
    expect(screen.getByRole("tab", { name: /Application/ })).toBeInTheDocument();
    expect(screen.getByText("Attack at this layer")).toBeInTheDocument();
  });

  it("draws a legacy handshake as a sequence", () => {
    renderWithProviders(
      <Diagram
        diagramKey="tcp-handshake"
        data={{
          participants: { client: "Client", server: "Server" },
          steps: [
            {
              from: "server",
              label: "SYN-ACK",
              fields: "ack=1",
              explanation: "Agrees.",
              states: { client: "A", server: "B" },
            },
          ],
        }}
      />,
    );
    expect(screen.getByRole("img", { name: "Server to Client: SYN-ACK ack=1" })).toBeInTheDocument();
  });
});

describe("Timeline columns", () => {
  it("puts every 'when' in the one grid on the list, so the rail cannot shift per row", () => {
    renderWithProviders(
      <Timeline
        data={{
          events: [
            { when: "1944", title: "Plan" },
            { when: "14 February 1946", title: "Unveiled" },
          ],
        }}
      />,
    );
    const list = screen.getByTestId("timeline");
    const whens = [screen.getByText("1944"), screen.getByText("14 February 1946")];
    for (const w of whens) expect(w.parentElement?.parentElement).toBe(list);
    expect(list.className).toContain("fit-content(9rem)");
  });
});

describe("Comparison colours (D110)", () => {
  const data = {
    columns: ["TCP", { label: "UDP" }, "QUIC"],
    rows: [
      { label: "Ordered", values: ["Yes", "No", "Per stream"] },
      { label: "Handshake", values: ["3-way", "None", "1-RTT"] },
    ],
  };

  it("gives each compared thing its own kind colour on its header, its values and its narrow card, and keeps every name", () => {
    const { container } = renderWithProviders(<Comparison data={data} />);
    const heads = [...container.querySelectorAll<HTMLElement>("thead th")];
    expect(heads.map((h) => h.textContent)).toEqual(["TCP", "UDP", "QUIC"]);
    expect(heads.map((h) => h.dataset.kind)).toEqual(["k1", "k2", "k3"]);
    heads.forEach((h, i) => {
      expect(h.style.background).toBe(`var(--kind-k${i + 1}-fill)`);
      expect(h.style.color).toBe(`var(--kind-k${i + 1}-ink)`);
      expect(h.style.borderTop).toContain(`var(--kind-k${i + 1})`);
    });
    const cells = [...container.querySelectorAll<HTMLElement>("tbody tr:first-child td")];
    expect(cells.map((c) => c.dataset.kind)).toEqual(["k1", "k2", "k3"]);
    expect(cells[1].getAttribute("style")).toContain("var(--kind-k2-fill)");
    const cards = [...container.querySelectorAll<HTMLElement>("ul > li > p[data-kind]")];
    expect(cards.map((c) => [c.dataset.kind, c.textContent])).toEqual([
      ["k1", "TCP"],
      ["k2", "UDP"],
      ["k3", "QUIC"],
    ]);
  });
});
