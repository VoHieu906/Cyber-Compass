import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { act } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/render";
import type { Spectrum as SpectrumData } from "./schemas";
import { Spectrum } from "./spectrum";

const FIXTURES = resolve(__dirname, "../../../../../backend/contracts/blocks/fixtures");
const fixtures = JSON.parse(readFileSync(`${FIXTURES}/spectrum.valid.json`, "utf8")) as SpectrumData[];
const [memory, bytes, rings, dense] = fixtures;
const longText = fixtures[5];

/** jsdom has no layout: give every element the width the block should think it has. */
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

const marker = (name: RegExp | string) => screen.getByRole("button", { name });
const panel = () => within(screen.getByTestId("spectrum-panel"));

describe("spectrum block", () => {
  it("sets a marker's note in the body font and a formatted value in the measured face", () => {
    widthOf(800);
    renderWithProviders(<Spectrum data={bytes} />);
    const axis = screen.getByTestId("spectrum-axis");
    const note = within(axis).getByText("the usual MTU");
    expect(note).toHaveClass("tabular-nums");
    expect(note).not.toHaveClass("measured");
    const seconds = [...axis.querySelectorAll("span.text-xs")].filter((e) => e !== note);
    expect(seconds.length).toBeGreaterThan(0);
    for (const value of seconds) expect(value).toHaveClass("measured");
  });

  it("draws the axis with its ends, bands and a button per marker, horizontal when there is room", () => {
    widthOf(800);
    renderWithProviders(<Spectrum data={memory} />);
    expect(screen.getByTestId("spectrum")).toHaveAttribute("data-orientation", "horizontal");
    const live = within(screen.getByTestId("spectrum-axis"));
    const block = within(screen.getByTestId("spectrum"));
    expect(block.getAllByText("Faster").length).toBeGreaterThan(0);
    expect(block.getAllByText("Slower").length).toBeGreaterThan(0);
    expect(block.getAllByText("Cache and main memory").length).toBeGreaterThan(0);
    expect(live.getAllByRole("button")).toHaveLength(4);
    // Ticks are the powers of ten, with readable units.
    for (const tick of ["1 ns", "10 ns", "100 ns", "1 µs", "1 ms", "10 ms"])
      expect(live.getAllByText(tick).length).toBeGreaterThan(0);
  });

  it("turns the axis vertical below the container breakpoint", () => {
    widthOf(340);
    renderWithProviders(<Spectrum data={memory} />);
    expect(screen.getByTestId("spectrum")).toHaveAttribute("data-orientation", "vertical");
    expect(within(screen.getByTestId("spectrum-axis")).getAllByRole("button")).toHaveLength(4);
  });

  it("leaves room for long tick labels left of the vertical axis, and keeps the narrow axis for short ones", () => {
    widthOf(340);
    const axisX = () => Number(screen.getByTestId("spectrum-axis").querySelector("svg line")!.getAttribute("x1"));
    const long: SpectrumData = {
      scale: "log",
      ends: { low: "Few", high: "Many" },
      markers: [
        { id: "small", label: "Small", value: 254 },
        { id: "large", label: "Large", value: 16_777_214 },
      ],
    };
    const { unmount } = renderWithProviders(<Spectrum data={long} />);
    const longest = within(screen.getByTestId("spectrum-axis")).getByText("100,000,000");
    // An 11 px digit is about 6.5 px wide; the label ends at x and must start inside the drawing.
    expect(Number(longest.getAttribute("x")) - "100,000,000".length * 6.5).toBeGreaterThanOrEqual(0);
    expect(parseFloat(screen.getAllByRole("button", { name: /Small|Large/ })[0].style.left)).toBe(axisX() + 24);
    unmount();
    renderWithProviders(<Spectrum data={memory} />);
    expect(axisX()).toBe(64);
  });

  it("selecting a marker shows its detail and a second click clears it", async () => {
    widthOf(800);
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Spectrum data={memory} />);
    expect(panel().getByText(/Select a marker/)).toBeInTheDocument();
    const dram = marker(/Main memory/);
    await user.click(dram);
    expect(dram).toHaveAttribute("aria-pressed", "true");
    expect(panel().getByText(/200 times the L1 figure/)).toBeInTheDocument();
    await user.click(dram);
    expect(dram).toHaveAttribute("aria-pressed", "false");
    expect(panel().queryByText(/200 times the L1 figure/)).toBeNull();
  });

  it("on a log scale, two markers show the ratio and the orders of magnitude between them", async () => {
    widthOf(800);
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Spectrum data={memory} />);
    await user.click(marker(/L1 cache/));
    await user.click(marker(/Main memory/));
    expect(panel().getByText(/Main memory is about 200× L1 cache/)).toHaveTextContent(
      "(about 2.3 orders of magnitude)",
    );
  });

  it("on a linear scale, two markers show the difference and the ratio, never orders of magnitude", async () => {
    widthOf(800);
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Spectrum data={bytes} />);
    await user.click(marker(/IPv4 header/));
    await user.click(marker(/Ethernet payload/));
    const line = panel().getByText(/Ethernet payload, usual limit is/);
    expect(line).toHaveTextContent("1.48 kB more than IPv4 header, minimum (about 75×)");
    expect(line.textContent).not.toMatch(/order/);
  });

  it("an ordinal scale has no comparison and shows no numbers", async () => {
    widthOf(800);
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Spectrum data={rings} />);
    await user.click(marker(/Ring 0/));
    await user.click(marker(/Ring 3/));
    expect(panel().queryByText(/is about|more than|same value/)).toBeNull();
    expect(within(screen.getByTestId("spectrum-axis")).queryByText(/ns|kB/)).toBeNull();
  });

  it("keeps at most two selected (the oldest drops) and Clear empties the selection", async () => {
    widthOf(800);
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Spectrum data={memory} />);
    await user.click(marker(/L1 cache/));
    await user.click(marker(/Main memory/));
    await user.click(marker(/Disk seek/));
    expect(marker(/L1 cache/)).toHaveAttribute("aria-pressed", "false");
    expect(panel().getByText(/Disk seek is about/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Clear selection" }));
    expect(panel().getByText(/Select a marker/)).toBeInTheDocument();
  });

  it("moves between markers with the arrow keys in value order, one tab stop, Enter selects", async () => {
    widthOf(800);
    const user = userEvent.setup({ delay: null });
    const shuffled = { ...memory, markers: [...memory.markers].reverse() };
    renderWithProviders(<Spectrum data={shuffled} />);
    const buttons = within(screen.getByTestId("spectrum-axis")).getAllByRole("button");
    expect(buttons.map((b) => b.getAttribute("tabindex"))).toEqual(["0", "-1", "-1", "-1"]);
    expect(buttons[0]).toHaveTextContent("L1 cache"); // sorted by value, whatever the array order
    await user.tab();
    expect(buttons[0]).toHaveFocus();
    await user.keyboard("{ArrowRight}");
    expect(buttons[1]).toHaveFocus();
    await user.keyboard("{End}");
    expect(buttons[3]).toHaveFocus();
    await user.keyboard("{ArrowLeft}{ArrowLeft}{ArrowUp}");
    expect(buttons[0]).toHaveFocus();
    await user.keyboard("{ArrowDown}{Enter}");
    expect(buttons[1]).toHaveAttribute("aria-pressed", "true");
  });

  it("lists every marker with its value in the text version, in order, with the bands", () => {
    widthOf(800);
    renderWithProviders(<Spectrum data={{ ...memory, markers: [...memory.markers].reverse() }} />);
    const text = within(screen.getByTestId("spectrum-text"));
    const items = text.getAllByRole("listitem");
    expect(items[0]).toHaveTextContent("L1 cache: 0.5 ns");
    expect(items[3]).toHaveTextContent("Disk seek: 8 ms");
    expect(text.getByText(/Cache and main memory: 0.5 ns to 100 ns/)).toBeInTheDocument();
    expect(text.getByText(/Log scale/)).toBeInTheDocument();
  });

  it("prints every marker with its value and detail, and hides the interactive panel", () => {
    widthOf(800);
    renderWithProviders(<Spectrum data={memory} />);
    const print = screen.getByTestId("spectrum-print");
    expect(print).toHaveClass("hidden", "print:block");
    expect(within(print).getByText(/200 times the L1 figure/)).toBeInTheDocument();
    expect(screen.getByTestId("spectrum-panel")).toHaveClass("print:hidden");
  });

  it("draws twelve crowded markers as twelve reachable buttons", () => {
    widthOf(640);
    renderWithProviders(<Spectrum data={dense} />);
    expect(within(screen.getByTestId("spectrum-axis")).getAllByRole("button")).toHaveLength(12);
  });
});

describe("spectrum long text (F17 Part B)", () => {
  const boxes = () =>
    within(screen.getByTestId("spectrum-axis"))
      .getAllByRole("button")
      .map((b) => {
        const s = (b as HTMLElement).style;
        return { l: parseFloat(s.left), t: parseFloat(s.top), w: parseFloat(s.width), h: parseFloat(s.height) };
      });
  const touch = (a: ReturnType<typeof boxes>[number], b: ReturnType<typeof boxes>[number]) =>
    a.l < b.l + b.w && b.l < a.l + a.w && a.t < b.t + b.h && b.t < a.t + a.h;

  it.each([800, 600, 375])("shows every label and note in full, without cards touching, at %i px", (px) => {
    widthOf(px);
    renderWithProviders(<Spectrum data={longText} />);
    const axis = within(screen.getByTestId("spectrum-axis"));
    for (const m of longText.markers) {
      expect(axis.getByText(m.label)).toBeVisible();
      if (m.note) expect(axis.getByText(m.note)).toBeVisible();
    }
    expect(screen.getByTestId("spectrum").querySelector(".line-clamp-2, .truncate")).toBeNull();
    const b = boxes();
    for (let i = 0; i < b.length; i++)
      for (let j = i + 1; j < b.length; j++) expect(touch(b[i], b[j]), `${i}/${j}`).toBe(false);
  });

  it("has no native title tooltip, and the text version carries the same words", () => {
    widthOf(800);
    renderWithProviders(<Spectrum data={longText} />);
    expect(screen.getByTestId("spectrum").querySelector("[title]")).toBeNull();
    const text = screen.getByTestId("spectrum-text");
    for (const m of longText.markers) expect(text).toHaveTextContent(m.label);
  });
});

describe("spectrum card measuring (F17 Part B)", () => {
  it("one read-back of the content is exact, and a later one changes nothing", () => {
    widthOf(800);
    const callbacks: ((entries: unknown[]) => void)[] = [];
    vi.stubGlobal(
      "ResizeObserver",
      class {
        constructor(cb: (entries: unknown[]) => void) {
          callbacks.push(cb);
        }
        observe() {}
        unobserve() {}
        disconnect() {}
      },
    );
    // The first card's text wraps to far more lines than the estimate: 260 px; the others need 180 px.
    vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockImplementation(function (this: HTMLElement) {
      if (!("cardContent" in this.dataset)) return 0;
      return this.dataset.id === longText.markers[0].id ? 260 : 180;
    });
    renderWithProviders(<Spectrum data={longText} />);
    const heights = () =>
      within(screen.getByTestId("spectrum-axis"))
        .getAllByRole("button")
        .map((b) => parseFloat((b as HTMLElement).style.height));
    expect(callbacks.length).toBeGreaterThan(0);
    act(() => callbacks.forEach((cb) => cb([{ contentRect: { width: 800 } }])));
    expect(heights()).toEqual([260, 180, 180, 180, 180]);
    act(() => callbacks.forEach((cb) => cb([{ contentRect: { width: 800 } }])));
    expect(heights()).toEqual([260, 180, 180, 180, 180]);
    vi.unstubAllGlobals();
  });
});
