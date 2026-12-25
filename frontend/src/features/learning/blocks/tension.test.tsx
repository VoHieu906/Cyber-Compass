import { fireEvent, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/render";
import type { Tension as TensionData } from "./schemas";
import { Tension, TENSION_GRADIENT } from "./tension";

const FIXTURES = resolve(__dirname, "../../../../../backend/contracts/blocks/fixtures");
const fixtures = JSON.parse(readFileSync(`${FIXTURES}/tension.valid.json`, "utf8")) as TensionData[];
const [slice, isolation, seven] = fixtures;

function reduceMotion(reduce: boolean) {
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: reduce && query.includes("prefers-reduced-motion"),
    addEventListener: () => {},
    removeEventListener: () => {},
  }));
}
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
afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

const slider = () => screen.getByRole("slider");
const panel = () => within(screen.getByTestId("tension-panel"));
const tilt = () => Number(screen.getByTestId("tension-beam").getAttribute("data-tilt"));

describe("tension block", () => {
  it("shows both sides, a slider named by its setting, and the first setting's explanation and effects", () => {
    renderWithProviders(<Tension data={slice} />);
    const block = within(screen.getByTestId("tension"));
    expect(block.getAllByText("Response time").length).toBeGreaterThan(0);
    expect(block.getAllByText("Less switching waste").length).toBeGreaterThan(0);
    expect(slider()).toHaveAttribute("aria-valuemin", "0");
    expect(slider()).toHaveAttribute("aria-valuemax", "1");
    expect(slider()).toHaveAttribute("aria-valuenow", "0");
    expect(slider()).toHaveAttribute("aria-valuetext", "10 ms");
    expect(panel().getByText(/roughly 10% of the time is spent context switching/)).toBeInTheDocument();
    expect(
      panel().getByText(/shorter the time slice, the better round robin does on response time/),
    ).toBeInTheDocument();
    expect(panel().getByText(/Roughly 10% of the time is lost to context switching/)).toBeInTheDocument();
  });

  it("the panel is a polite live region and the slider is the one tab stop", () => {
    renderWithProviders(<Tension data={isolation} />);
    expect(screen.getByTestId("tension-panel")).toHaveAttribute("aria-live", "polite");
    expect(screen.getAllByRole("slider")).toHaveLength(1);
    expect(slider()).toHaveAttribute("tabindex", "0");
  });

  it("tilts toward the favoured side: left down below 50, right down above it, level at 50", async () => {
    reduceMotion(true);
    widthOf(600);
    const level = {
      ...slice,
      settings: [
        { ...slice.settings[0], position: 0 },
        { ...slice.settings[1], position: 50 },
        { ...slice.settings[1], id: "z", position: 100 },
      ],
    };
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Tension data={level} />);
    expect(tilt()).toBe(-10);
    slider().focus();
    await user.keyboard("{ArrowRight}");
    expect(tilt()).toBe(0);
    await user.keyboard("{ArrowRight}");
    expect(tilt()).toBe(10);
  });

  it("moves with the arrow keys, Home, End and Page keys, stays inside the range, and updates the panel", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Tension data={seven} />);
    slider().focus();
    expect(slider()).toHaveAttribute("aria-valuenow", "0");
    await user.keyboard("{ArrowLeft}");
    expect(slider()).toHaveAttribute("aria-valuenow", "0");
    await user.keyboard("{ArrowRight}{ArrowUp}");
    expect(slider()).toHaveAttribute("aria-valuenow", "2");
    expect(slider()).toHaveAttribute("aria-valuetext", "Step 2");
    expect(panel().getByText("Text for Step 2.")).toBeInTheDocument();
    await user.keyboard("{End}");
    expect(slider()).toHaveAttribute("aria-valuenow", "6");
    await user.keyboard("{ArrowRight}");
    expect(slider()).toHaveAttribute("aria-valuenow", "6");
    await user.keyboard("{ArrowDown}{ArrowLeft}");
    expect(slider()).toHaveAttribute("aria-valuenow", "4");
    await user.keyboard("{Home}");
    expect(slider()).toHaveAttribute("aria-valuenow", "0");
    await user.keyboard("{PageUp}");
    expect(slider()).toHaveAttribute("aria-valuenow", "1");
    await user.keyboard("{PageDown}");
    expect(slider()).toHaveAttribute("aria-valuenow", "0");
  });

  it("starts at `initial` and marks the recommended setting, with its note when that setting is chosen", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Tension data={isolation} />);
    expect(slider()).toHaveAttribute("aria-valuetext", "Thread"); // initial: "c"
    expect(screen.getByTestId("tension-recommended-legend")).toHaveTextContent("Container");
    expect(screen.getByTestId("tension-recommended-mark")).toBeInTheDocument();
    expect(panel().queryByText("Often the best balance.")).toBeNull();
    slider().focus();
    await user.keyboard("{ArrowLeft}");
    expect(slider()).toHaveAttribute("aria-valuetext", "Container");
    expect(panel().getByText("Often the best balance.")).toBeInTheDocument();
  });

  it("clicking a setting's label or the track selects the nearest setting", () => {
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue({
      width: 300,
      height: 0,
      top: 0,
      left: 0,
      right: 300,
      bottom: 0,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    });
    renderWithProviders(<Tension data={seven} />);
    fireEvent.click(screen.getByTestId("tension-stop-s4"));
    expect(slider()).toHaveAttribute("aria-valuenow", "4");
    fireEvent.pointerDown(screen.getByTestId("tension-track"), { clientX: 299, pointerId: 1 });
    expect(slider()).toHaveAttribute("aria-valuenow", "6");
    fireEvent.pointerMove(screen.getByTestId("tension-track"), { clientX: 1, pointerId: 1, buttons: 1 });
    expect(slider()).toHaveAttribute("aria-valuenow", "0");
  });

  it("reduced motion sets the same end state without animating", () => {
    reduceMotion(true);
    widthOf(600);
    const { unmount } = renderWithProviders(<Tension data={slice} />);
    expect(screen.getByTestId("tension")).toHaveAttribute("data-motion", "off");
    const off = tilt();
    unmount();
    reduceMotion(false);
    renderWithProviders(<Tension data={slice} />);
    expect(screen.getByTestId("tension")).toHaveAttribute("data-motion", "on");
    expect(tilt()).toBe(off);
  });

  it("lists every setting with both effects in the text version and in print", () => {
    renderWithProviders(<Tension data={isolation} />);
    const text = within(screen.getByTestId("tension-text"));
    const items = text.getAllByRole("listitem");
    expect(items).toHaveLength(4);
    expect(items[0]).toHaveTextContent("Process");
    expect(items[0]).toHaveTextContent("Isolation: Strongest");
    expect(items[0]).toHaveTextContent("Speed: Slowest");
    expect(within(screen.getByTestId("tension-print")).getAllByRole("listitem")).toHaveLength(4);
  });

  it("draws inline markup in the text version and in print", () => {
    const settings = isolation.settings.map((setting) => ({ ...setting, text: "a *marked* word" }));
    renderWithProviders(<Tension data={{ ...isolation, settings }} />);
    for (const id of ["tension-text", "tension-print"]) {
      expect(screen.getByTestId(id)).not.toHaveTextContent("*");
      expect(screen.getByTestId(id).querySelectorAll("em")).toHaveLength(4);
    }
  });

  it("keeps room under the track for the tallest stop label, so nothing below is covered", () => {
    widthOf(600);
    const long = "A label with as many words as it may have";
    renderWithProviders(
      <Tension data={{ ...isolation, settings: isolation.settings.map((s, i) => (i ? s : { ...s, label: long })) }} />,
    );
    const label = screen.getByTestId(`tension-stop-label-${isolation.settings[0].id}`);
    const room = screen.getByTestId("tension-label-room");
    expect([...room.children].map((el) => el.getAttribute("data-label"))).toContain(long);
    expect(room.children).toHaveLength(isolation.settings.length);
    expect((room.children[0] as HTMLElement).style.width).toBe(label.style.width);
  });

  it("with many settings on a narrow block, the stop labels give way to the slider's own value", () => {
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue({
      width: 340,
      height: 0,
      top: 0,
      left: 0,
      right: 340,
      bottom: 0,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    });
    renderWithProviders(<Tension data={seven} />);
    expect(screen.getByTestId("tension")).toHaveAttribute("data-compact", "true");
    expect(screen.queryByTestId("tension-stop-label-s2")).toBeNull();
    expect(screen.getByTestId("tension-stop-s2")).toBeInTheDocument(); // the dot stays
  });
});

/** A side's top edge colour: its own, or the whole border's when the side is favoured (tinted by the same hue). */
const edge = (block: HTMLElement, side: string) => {
  const el = block.querySelector<HTMLElement>(`[data-side="${side}"]`)!;
  return el.style.borderTopColor || el.style.borderColor;
};

describe("tension colours (D110)", () => {
  it("draws the track as one gradient from side A through a neutral centre to side B", () => {
    widthOf(600);
    renderWithProviders(<Tension data={slice} />);
    const track = screen.getByTestId("tension-gradient");
    expect(TENSION_GRADIENT).toBe(
      "linear-gradient(in oklab to right, var(--tension-a), var(--tension-mid), var(--tension-b))",
    );
    expect(track.getAttribute("style")).toContain("var(--tension-a), var(--tension-mid), var(--tension-b)");
  });

  it("gives each side its own hue and puts every marker on a halo", () => {
    widthOf(600);
    renderWithProviders(<Tension data={isolation} />);
    const block = screen.getByTestId("tension");
    expect(edge(block, "left")).toBe("var(--tension-a)");
    expect(edge(block, "right")).toBe("var(--tension-b)");
    expect(slider().className).toContain("ring-paper");
    for (const stop of block.querySelectorAll(
      '[data-testid^="tension-stop-"]:not([data-testid*="label"]) > span:first-child',
    ))
      expect(stop.className).toContain("ring-paper");
  });
});
