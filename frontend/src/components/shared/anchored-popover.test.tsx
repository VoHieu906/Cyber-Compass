import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AnchoredPopover } from "./anchored-popover";

/** jsdom has no layout: the anchor sits where the test says, the popover is 200 × 120. */
function layout(anchor: { x: number; y: number; w: number; h: number }, viewport = 1280) {
  vi.stubGlobal("innerWidth", viewport);
  vi.stubGlobal("innerHeight", 800);
  vi.spyOn(document.documentElement, "clientWidth", "get").mockReturnValue(viewport);
  vi.spyOn(HTMLElement.prototype, "offsetWidth", "get").mockReturnValue(200);
  vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockReturnValue(120);
  vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(function (this: Element) {
    const r = this.id === "anchor" ? anchor : { x: 0, y: 0, w: 0, h: 0 };
    return {
      x: r.x,
      y: r.y,
      left: r.x,
      top: r.y,
      width: r.w,
      height: r.h,
      right: r.x + r.w,
      bottom: r.y + r.h,
      toJSON: () => ({}),
    };
  });
}
afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

function Harness() {
  const [open, setOpen] = useState(true);
  return (
    <div>
      <button id="anchor" type="button" onClick={() => setOpen(true)}>
        Node
      </button>
      <button type="button" data-selects="">
        Other node
      </button>
      <p>Outside</p>
      {open ? (
        <AnchoredPopover
          anchor={() => document.getElementById("anchor")}
          label="Node details"
          closeLabel="Close"
          onClose={() => setOpen(false)}
          testId="pop"
        >
          <a href="#more">More</a>
        </AnchoredPopover>
      ) : null}
    </div>
  );
}

const side = () => screen.getByTestId("pop").getAttribute("data-side");

describe("AnchoredPopover", () => {
  it("is a non-modal dialog named by its label, fixed to the viewport", () => {
    layout({ x: 100, y: 300, w: 80, h: 40 });
    render(<Harness />);
    const pop = screen.getByRole("dialog", { name: "Node details" });
    expect(pop).not.toHaveAttribute("aria-modal");
    expect(pop.className).toContain("fixed");
  });

  it("goes right of the anchor when there is room, else left, never over it", async () => {
    layout({ x: 100, y: 300, w: 80, h: 40 });
    const { unmount } = render(<Harness />);
    await waitFor(() => expect(side()).toBe("right"));
    const left = Number.parseFloat(screen.getByTestId("pop").style.left);
    expect(left).toBeGreaterThanOrEqual(180);
    unmount();

    layout({ x: 1150, y: 300, w: 80, h: 40 });
    render(<Harness />);
    await waitFor(() => expect(side()).toBe("left"));
    expect(Number.parseFloat(screen.getByTestId("pop").style.left) + 200).toBeLessThanOrEqual(1150);
  });

  it("is a bottom sheet below 640 px", async () => {
    layout({ x: 100, y: 300, w: 80, h: 40 }, 400);
    render(<Harness />);
    await waitFor(() => expect(side()).toBe("sheet"));
  });

  it("closes on Escape and gives focus back to what opened it", async () => {
    layout({ x: 100, y: 300, w: 80, h: 40 });
    const anchor = () => document.getElementById("anchor")!;
    function Opened() {
      const [open, setOpen] = useState(false);
      return (
        <>
          <button id="anchor" type="button" onClick={() => setOpen(true)}>
            Node
          </button>
          {open ? (
            <AnchoredPopover anchor={anchor} label="Node details" closeLabel="Close" onClose={() => setOpen(false)}>
              <a href="#more">More</a>
            </AnchoredPopover>
          ) : null}
        </>
      );
    }
    render(<Opened />);
    act(() => anchor().focus());
    fireEvent.click(anchor());
    const more = await screen.findByRole("link", { name: "More" });
    act(() => more.focus());
    fireEvent.keyDown(more, { key: "Escape" });
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(anchor()).toHaveFocus();
  });

  it("closes on a click outside, but not on something that selects", () => {
    layout({ x: 100, y: 300, w: 80, h: 40 });
    render(<Harness />);
    fireEvent.click(screen.getByRole("button", { name: "Other node" }));
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    fireEvent.click(screen.getByText("Outside"));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("closes with its close button", () => {
    layout({ x: 100, y: 300, w: 80, h: 40 });
    render(<Harness />);
    fireEvent.click(screen.getByRole("button", { name: "Close" }));
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});
