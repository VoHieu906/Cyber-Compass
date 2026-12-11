import { act, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/render";
import type { Zoom as ZoomData } from "./schemas";
import { Zoom } from "./zoom";

const FIXTURES = resolve(__dirname, "../../../../../backend/contracts/blocks/fixtures");
const data = (JSON.parse(readFileSync(`${FIXTURES}/zoom.valid.json`, "utf8")) as ZoomData[])[0];

function reduceMotion(reduce: boolean) {
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: reduce && query.includes("prefers-reduced-motion"),
    addEventListener: () => {},
    removeEventListener: () => {},
  }));
}
afterEach(() => vi.unstubAllGlobals());

const live = () => within(screen.getByTestId("zoom-live"));
const zoomIn = (label: string) => screen.getByRole("button", { name: `Zoom into ${label}` });

describe("zoom block", () => {
  it("starts on level 1 with exactly one zoom target, and shows nothing of the levels inside", () => {
    renderWithProviders(<Zoom data={data} />);
    expect(live().getByRole("heading", { name: "From the CPU core to the disk" })).toBeInTheDocument();
    expect(live().getAllByRole("listitem")).toHaveLength(4);
    expect(live().getAllByRole("button", { name: /^Zoom into / })).toHaveLength(1);
    expect(zoomIn("L1 to L3 caches")).toBeInTheDocument();
    expect(live().queryByText("Inside the caches")).toBeNull();
    expect(screen.getByText("Level 1 of 3")).toBeInTheDocument();
  });

  it("zooms into the target: the next level and its 'same as above' line appear, the siblings become a strip", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Zoom data={data} />);
    await user.click(zoomIn("L1 to L3 caches"));

    expect(live().getByRole("heading", { name: "Inside the caches" })).toBeInTheDocument();
    expect(live().getByText("Same pattern")).toBeInTheDocument();
    expect(live().getByText(/a small, fast store in front of a bigger, slower one/i)).toBeInTheDocument();
    // The siblings of the zoomed item stay as chips that zoom back out.
    const strip = live().getByRole("group", { name: "Outer level" });
    expect(within(strip).getByRole("button", { name: /^CPU core:/ })).toBeInTheDocument();
    expect(within(strip).getByRole("button", { name: /^RAM:/ })).toBeInTheDocument();
    expect(screen.getByText("Level 2 of 3")).toBeInTheDocument();
    // Focus moves to the new level's heading so a keyboard or screen reader user lands inside.
    expect(live().getByRole("heading", { name: "Inside the caches" })).toHaveFocus();
  });

  it("zooms with Enter and Space from the keyboard alone", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Zoom data={data} />);
    zoomIn("L1 to L3 caches").focus();
    await user.keyboard("{Enter}");
    expect(screen.getByText("Level 2 of 3")).toBeInTheDocument();
    zoomIn("L3").focus();
    await user.keyboard(" ");
    expect(screen.getByText("Level 3 of 3")).toBeInTheDocument();
    // The last level has nothing to zoom into.
    expect(screen.queryByRole("button", { name: /^Zoom into / })).toBeNull();
  });

  it("zooms out through the breadcrumb to any level, and through a chip to the level before", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Zoom data={data} />);
    await user.click(zoomIn("L1 to L3 caches"));
    await user.click(zoomIn("L3"));

    const crumbs = screen.getByRole("navigation", { name: "Zoom level" });
    expect(within(crumbs).getAllByRole("listitem")).toHaveLength(3);
    expect(within(crumbs).getByText("Inside one cache")).toHaveAttribute("aria-current", "step");

    await user.click(within(crumbs).getByRole("button", { name: "Inside the caches" }));
    expect(screen.getByText("Level 2 of 3")).toBeInTheDocument();
    await user.click(
      within(live().getByRole("group", { name: "Outer level" })).getByRole("button", { name: /^CPU core:/ }),
    );
    expect(screen.getByText("Level 1 of 3")).toBeInTheDocument();
  });

  it("steps with the Previous and Next level arrows and the arrow keys, like the other step-by-step blocks", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Zoom data={data} />);
    const prev = screen.getByRole("button", { name: "Zoom out one level" });
    const next = screen.getByRole("button", { name: "Zoom in one level" });
    expect(prev).toBeDisabled();
    await user.click(next);
    expect(screen.getByText("Level 2 of 3")).toBeInTheDocument();
    await user.click(prev);
    expect(screen.getByText("Level 1 of 3")).toBeInTheDocument();
    next.focus();
    await user.keyboard("{ArrowRight}{ArrowRight}");
    expect(screen.getByText("Level 3 of 3")).toBeInTheDocument();
    expect(next).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "Back to level 1" }));
    expect(screen.getByText("Level 1 of 3")).toBeInTheDocument();
  });

  it("shows an item's detail when it is selected, and only that item's", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Zoom data={data} />);
    expect(live().queryByText(/Registers sit inside the core/)).toBeNull();
    const core = live().getByRole("button", { name: /CPU core/ });
    await user.click(core);
    expect(core).toHaveAttribute("aria-expanded", "true");
    expect(live().getByText(/Registers sit inside the core/)).toBeInTheDocument();
    // An item with no detail is not a button.
    expect(live().queryByRole("button", { name: /^RAM/ })).toBeNull();
    // Zooming clears the selection.
    await user.click(zoomIn("L1 to L3 caches"));
    expect(live().queryByText(/Registers sit inside the core/)).toBeNull();
  });

  it("tells the three kinds of item apart: a zoom button, a detail button with its own marker, a static box", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Zoom data={data} />);
    const focus = zoomIn("L1 to L3 caches");
    const core = live().getByRole("button", { name: /CPU core/ });
    // The zoom target and the detail item each carry a marker; they are different pictures.
    expect(focus.querySelector("svg.lucide-zoom-in")).not.toBeNull();
    expect(core.querySelector("svg.lucide-zoom-in")).toBeNull();
    expect(within(core).getByTestId("detail-marker")).not.toHaveClass("rotate-180");
    expect(core).toHaveClass("hover:border-accent");
    // An open detail item is tinted and its chevron turns; the zoom target keeps its ring alone.
    await user.click(core);
    expect(within(core).getByTestId("detail-marker")).toHaveClass("rotate-180");
    expect(core).toHaveClass("bg-accent-soft");
    expect(core).not.toHaveClass("ring-2");
    expect(focus).toHaveClass("ring-1", "hover:ring-2");
    // A plain item is not a button and has no marker or hover state.
    const ram = live().getByText("RAM").closest("li")!;
    expect(within(ram).queryByRole("button")).toBeNull();
    expect(ram.querySelector("svg")).toBeNull();
    expect(ram.innerHTML).not.toContain("hover:");
  });

  it("sets a note in the body font with tabular figures, never the monospace face", () => {
    renderWithProviders(<Zoom data={data} />);
    const note = live().getByText(/^under 1 ns$/i);
    expect(note).toHaveClass("tabular-nums");
    expect(note).not.toHaveClass("measured");
  });

  it("draws 'same pattern' as a hairline, a repeat icon and the sentence: no fill, no side bar", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Zoom data={data} />);
    await user.click(zoomIn("L1 to L3 caches"));
    const box = live().getByTestId("same-as-above");
    expect(box).toHaveClass("border-t");
    expect(box.className).not.toMatch(/bg-|border-l/);
    expect(box.querySelector('[data-slot="icon"] svg, [data-slot="icon"] span')).not.toBeNull();
    const header = box.firstElementChild as HTMLElement;
    expect(header).toHaveTextContent("Same pattern");
    expect(header).toHaveClass("font-medium", "text-ink-2");
    expect(header.className).not.toMatch(/uppercase|tracking/);
  });

  it("shows the hint about marked boxes only on a level that has a detail item", () => {
    renderWithProviders(<Zoom data={data} />);
    expect(live().getByText(/Pick a box marked/)).toBeInTheDocument();
    // The marker in the hint is the same picture as on the boxes.
    expect(
      live()
        .getByText(/Pick a box marked/)
        .querySelector("svg.lucide-chevron-down"),
    ).not.toBeNull();
    const without = {
      ...data,
      levels: data.levels.map((l) => ({ ...l, items: l.items.map((i) => ({ ...i, detail: undefined })) })),
    };
    renderWithProviders(<Zoom data={without} />);
    expect(screen.getAllByText(/Pick a box marked/)).toHaveLength(1);
  });

  it("shows the zoomed item's own detail on the level it opens", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Zoom data={data} />);
    await user.click(zoomIn("L1 to L3 caches"));
    expect(live().getByText(/Small memories on the processor chip/)).toBeInTheDocument();
  });

  it("has a text version listing every level and item as a nested list", () => {
    renderWithProviders(<Zoom data={data} />);
    const text = within(screen.getByTestId("zoom-text"));
    expect(screen.getByText("Text version")).toBeInTheDocument();
    const levels = text.getAllByRole("listitem").filter((li) => li.querySelector("ul"));
    expect(levels).toHaveLength(3);
    expect(within(levels[1]).getByText("Inside the caches")).toBeInTheDocument();
    expect(within(levels[1]).getAllByRole("listitem")).toHaveLength(4);
    expect(within(levels[1]).getByText(/zoom into: L3/i)).toBeInTheDocument();
    expect(within(levels[2]).getByText(/Same pattern/)).toBeInTheDocument();
  });

  it("prints every level, one after another", () => {
    renderWithProviders(<Zoom data={data} />);
    const print = within(screen.getByTestId("zoom-print"));
    for (const title of ["From the CPU core to the disk", "Inside the caches", "Inside one cache"]) {
      expect(print.getByRole("heading", { name: title })).toBeInTheDocument();
    }
    expect(screen.getByTestId("zoom-print")).toHaveClass("hidden", "print:flex");
    expect(screen.getByTestId("zoom-live")).toHaveClass("print:hidden");
  });

  it("animates the zoom from the item's own box, unless the learner prefers reduced motion", async () => {
    const user = userEvent.setup({ delay: null });
    reduceMotion(false);
    const { unmount } = renderWithProviders(<Zoom data={data} />);
    expect(screen.getByTestId("zoom")).toHaveAttribute("data-motion", "on");
    unmount();

    reduceMotion(true);
    renderWithProviders(<Zoom data={data} />);
    expect(screen.getByTestId("zoom")).toHaveAttribute("data-motion", "off");
    await user.click(zoomIn("L1 to L3 caches"));
    // The same end state, with no motion styles left on the page.
    expect(screen.getByText("Level 2 of 3")).toBeInTheDocument();
    expect(live().getByRole("heading", { name: "Inside the caches" })).toBeInTheDocument();
    expect(screen.getByTestId("zoom").querySelectorAll("[style*='transform'], [style*='opacity']")).toHaveLength(0);
    await act(async () => {});
  });
});
