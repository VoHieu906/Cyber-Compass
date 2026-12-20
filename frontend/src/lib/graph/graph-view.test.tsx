import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { GraphView, type GraphViewNode } from "./graph-view";

/**
 * axe's label-content-name-mismatch (WCAG 2.5.3): the text a node shows, read the way axe reads it
 * (every text node in order, joined with nothing between them), must appear word for word, in
 * order, inside the node's accessible name.
 */
const words = (s: string) =>
  s
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s]/gu, " ")
    .split(/\s+/)
    .filter(Boolean);

function visibleText(el: Element): string {
  const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
  let text = "";
  for (let n = walker.nextNode(); n; n = walker.nextNode()) text += n.nodeValue;
  return text;
}

function contained(shown: string[], name: string[]) {
  return name.some((_, i) => shown.every((w, j) => name[i + j] === w));
}

const nodes: GraphViewNode[] = [
  { id: "a", label: "You click Save", icon: "mouse", selectable: true },
  // Long enough to wrap onto three lines.
  { id: "b", label: "The editor prepares the bytes for the disk driver to write", selectable: true },
  { id: "c", label: "A library function asks to write", note: "about 1 µs", selectable: true },
  { id: "d", label: "Cells on the disk keep the charge", note: "10 ms" },
];

describe("GraphView node names", () => {
  it("contain every word a node shows, in order, wrapped lines and notes included", () => {
    const { container } = render(
      <GraphView nodes={nodes} edges={[{ from: "a", to: "b" }]} label="Saving a file" onSelect={() => {}} />,
    );
    const named = container.querySelectorAll("g[aria-label]");
    expect(named).toHaveLength(nodes.length);
    for (const node of named) {
      const shown = words(visibleText(node));
      const name = words(node.getAttribute("aria-label")!);
      expect(shown.length).toBeGreaterThan(0);
      expect(contained(shown, name), `"${visibleText(node)}" in "${node.getAttribute("aria-label")}"`).toBe(true);
    }
  });

  it("names a node with a note by its label, then the note", () => {
    const { container } = render(<GraphView nodes={nodes} edges={[]} label="Saving a file" onSelect={() => {}} />);
    expect(container.querySelector('g[aria-label^="A library"]')).toHaveAttribute(
      "aria-label",
      "A library function asks to write, about 1 µs",
    );
  });
});
