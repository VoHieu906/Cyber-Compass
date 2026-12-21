import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { useState } from "react";
import { describe, expect, it } from "vitest";
import { renderWithProviders } from "@/test/render";
import { NodePopover } from "./node-popover";

function Diagram({ block = "diagram", ids = ["a", "b"] }: { block?: string; ids?: string[] }) {
  const [selected, setSelected] = useState<string | null>(null);
  const [shown, setShown] = useState(true);
  return (
    <div id={block}>
      {ids.map((id) =>
        shown || id !== selected ? (
          <button key={id} id={id} type="button" data-selects="" onClick={() => setSelected(id)}>
            Node {id}
          </button>
        ) : null,
      )}
      {/* Selects-like, so the click itself does not close the popover: only the missing node may. */}
      <button type="button" data-selects="" onClick={() => setShown(false)}>
        Relayout {block}
      </button>
      <NodePopover
        id={selected}
        title={`Node ${selected}`}
        anchor={() => (selected ? document.getElementById(selected) : null)}
        scope={() => document.getElementById(block)}
        onClose={() => setSelected(null)}
      >
        <p>Detail of {selected}</p>
      </NodePopover>
    </div>
  );
}

const node = (id: string) => document.getElementById(id)!;

describe("NodePopover", () => {
  it("shows nothing until a node is selected, then its title and detail in a dialog named by the title", () => {
    renderWithProviders(<Diagram />);
    expect(screen.queryByRole("dialog")).toBeNull();
    fireEvent.click(node("a"));
    const pop = screen.getByRole("dialog", { name: "Node a" });
    expect(pop).toHaveTextContent("Detail of a");
  });

  it("names the selection in a live region", () => {
    renderWithProviders(<Diagram />);
    const live = document.querySelector("[aria-live=polite]")!;
    expect(live.textContent).toBe("");
    fireEvent.click(node("b"));
    expect(live.textContent).toBe("Node b");
  });

  it("moves to another node on a click there, and closes on a click elsewhere", () => {
    renderWithProviders(<Diagram />);
    fireEvent.click(node("a"));
    fireEvent.click(node("b"));
    expect(screen.getByRole("dialog", { name: "Node b" })).toBeInTheDocument();
    fireEvent.click(document.body);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("Tab on the open node moves into the popover; Shift+Tab from its first stop returns to the node", () => {
    renderWithProviders(<Diagram />);
    act(() => node("a").focus());
    fireEvent.click(node("a"));
    fireEvent.keyDown(node("a"), { key: "Tab" });
    const close = screen.getByRole("button", { name: "Close" });
    expect(close).toHaveFocus();
    fireEvent.keyDown(close, { key: "Tab", shiftKey: true });
    expect(node("a")).toHaveFocus();
  });

  it("Escape closes it and focus stays on the node", () => {
    renderWithProviders(<Diagram />);
    act(() => node("a").focus());
    fireEvent.click(node("a"));
    fireEvent.keyDown(node("a"), { key: "Escape" });
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(node("a")).toHaveFocus();
  });

  it("a node in another block closes this block's popover: one popover at a time", () => {
    renderWithProviders(
      <>
        <Diagram />
        <Diagram block="other" ids={["c"]} />
      </>,
    );
    fireEvent.click(node("a"));
    fireEvent.click(node("c"));
    expect(screen.getAllByRole("dialog")).toHaveLength(1);
    expect(screen.getByRole("dialog", { name: "Node c" })).toBeInTheDocument();
  });

  it("closes when its node is gone after a change of layout", async () => {
    renderWithProviders(<Diagram />);
    fireEvent.click(node("a"));
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    // The layout changes on a resize (the cluster's venn becomes cards): the node is gone, and so is the popover.
    fireEvent.click(screen.getByRole("button", { name: "Relayout diagram" }));
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    fireEvent(window, new Event("resize"));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });
});
