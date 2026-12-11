import { describe, expect, it } from "vitest";
import {
  compareValues,
  domainOf,
  formatRatio,
  formatValue,
  fraction,
  horizontalLanes,
  spreadVertical,
  cardSize,
  wrappedLines,
  levelOffsets,
  neededHeight,
  ticksOf,
} from "./spectrum-scale";

describe("spectrum domain, ticks and positions", () => {
  it("a log domain runs from the power of ten below the smallest value to the one above the largest", () => {
    expect(domainOf("log", [1, 60, 1e7], [])).toEqual({ min: 1, max: 1e7 });
    expect(domainOf("log", [3, 40], [])).toEqual({ min: 1, max: 100 });
    expect(domainOf("log", [5, 5], [])).toEqual({ min: 1, max: 10 });
    expect(domainOf("log", [20, 30], [{ from: 2, to: 400 }])).toEqual({ min: 1, max: 1000 });
  });

  it("log ticks are the powers of ten, and positions are spaced by the logarithm", () => {
    const d = domainOf("log", [1, 1e6], []);
    expect(ticksOf("log", d)).toEqual([1, 10, 100, 1e3, 1e4, 1e5, 1e6]);
    expect(fraction("log", d, 1)).toBe(0);
    expect(fraction("log", d, 1e3)).toBeCloseTo(0.5);
    expect(fraction("log", d, 1e6)).toBe(1);
  });

  it("a linear domain is rounded out to clean steps", () => {
    const d = domainOf("linear", [20, 1500], []);
    expect(d.min).toBeLessThanOrEqual(20);
    expect(d.max).toBeGreaterThanOrEqual(1500);
    const ticks = ticksOf("linear", d);
    expect(ticks[0]).toBe(d.min);
    expect(ticks.at(-1)).toBe(d.max);
    expect(fraction("linear", d, (d.min + d.max) / 2)).toBeCloseTo(0.5);
    expect(domainOf("linear", [7, 7], []).max).toBeGreaterThan(7);
  });
});

describe("formatting values", () => {
  it("ns reads as ns, µs, ms and s", () => {
    expect(formatValue(1, "ns")).toBe("1 ns");
    expect(formatValue(60, "ns")).toBe("60 ns");
    expect(formatValue(1000, "ns")).toBe("1 µs");
    expect(formatValue(20000, "ns")).toBe("20 µs");
    expect(formatValue(1e7, "ns")).toBe("10 ms");
    expect(formatValue(2.5e9, "ns")).toBe("2.5 s");
    expect(formatValue(0.3, "ns")).toBe("0.3 ns");
  });

  it("B uses the SI symbols, with a lowercase k and decimal steps, never KB", () => {
    expect(formatValue(20, "B")).toBe("20 B");
    expect(formatValue(1500, "B")).toBe("1.5 kB");
    expect(formatValue(1e6, "B")).toBe("1 MB");
    expect(formatValue(3e9, "B")).toBe("3 GB");
    expect(formatValue(2e12, "B")).toBe("2 TB");
    for (const v of [1e3, 4e3, 5e5]) expect(formatValue(v, "B")).not.toMatch(/KB|KiB/);
  });

  it("any other unit is shown as written, and no unit shows the bare number", () => {
    expect(formatValue(4096, "KiB")).toBe("4,096 KiB");
    expect(formatValue(100, "cycles")).toBe("100 cycles");
    expect(formatValue(12.5)).toBe("12.5");
  });

  it("ratios are rounded to what a reader can use", () => {
    expect(formatRatio(1.04)).toBe("1");
    expect(formatRatio(1.5)).toBe("1.5");
    expect(formatRatio(7.26)).toBe("7.3");
    expect(formatRatio(63.4)).toBe("63");
    expect(formatRatio(1234)).toBe("1,200");
  });
});

describe("comparing two values", () => {
  it("on a log scale: the ratio and the orders of magnitude (from one order up)", () => {
    expect(compareValues("log", 1, 60)).toMatchObject({ kind: "ratio", big: 60, small: 1, ratio: 60 });
    expect(compareValues("log", 1, 60)).toHaveProperty("orders", expect.closeTo(1.78, 1));
    expect(compareValues("log", 1, 5)).not.toHaveProperty("orders");
    expect(compareValues("log", 100, 1)).toMatchObject({ big: 100, small: 1 });
  });

  it("on a linear scale: the difference, and the ratio only when both are positive; never orders", () => {
    const c = compareValues("linear", 20, 1500);
    expect(c).toMatchObject({ kind: "difference", diff: 1480, ratio: 75 });
    expect(c).not.toHaveProperty("orders");
    expect(compareValues("linear", -5, 10)).toMatchObject({ kind: "difference", diff: 15 });
    expect(compareValues("linear", -5, 10)).not.toHaveProperty("ratio");
    expect(compareValues("linear", 0, 10)).not.toHaveProperty("ratio");
  });

  it("equal values are the same", () => {
    expect(compareValues("log", 4, 4)).toEqual({ kind: "same" });
    expect(compareValues("linear", 4, 4)).toEqual({ kind: "same" });
  });
});

describe("laying out labels", () => {
  const overlap = (a: { left: number; width: number }, b: { left: number; width: number }) =>
    a.left < b.left + b.width && b.left < a.left + a.width;

  it("puts clustered markers in different lanes so no two labels on one lane touch", () => {
    const xs = [0, 16, 35, 60, 95, 140, 180, 222, 262, 300, 340, 380];
    const placed = horizontalLanes(
      xs.map((x) => ({ x, width: 70 })),
      640,
    );
    expect(placed).toHaveLength(12);
    for (let i = 0; i < placed.length; i++) {
      for (let j = i + 1; j < placed.length; j++) {
        if (placed[i].lane === placed[j].lane) expect(overlap(placed[i], placed[j]), `${i} vs ${j}`).toBe(false);
      }
    }
    expect(Math.max(...placed.map((p) => p.lane))).toBeLessThan(6);
  });

  it("keeps every label inside the axis, and alternates above and below", () => {
    const placed = horizontalLanes(
      [
        { x: 0, width: 80 },
        { x: 300, width: 80 },
        { x: 600, width: 80 },
      ],
      600,
    );
    for (const p of placed) {
      expect(p.left).toBeGreaterThanOrEqual(0);
      expect(p.left + p.width).toBeLessThanOrEqual(600);
    }
    expect(placed[0].lane).toBe(0); // lane 0 is the first above the axis, lane 1 the first below
  });

  it("spreads vertical labels at least a gap apart, in order, inside the height", () => {
    const h = (n: number) => Array(n).fill(44);
    const ys = spreadVertical([10, 12, 14, 200, 205, 430], h(6), 6, 460);
    for (let i = 1; i < ys.length; i++) expect(ys[i] - ys[i - 1]).toBeGreaterThanOrEqual(50 - 1e-9);
    expect(ys[0]).toBeGreaterThanOrEqual(0);
    expect(ys.at(-1)!).toBeLessThanOrEqual(460);
    expect(spreadVertical([100, 300], h(2), 6, 460)).toEqual([100, 300]);
  });

  it("spreads cards of different heights so their edges never touch", () => {
    const heights = [150, 44, 96, 44, 120];
    const ys = spreadVertical([10, 20, 30, 40, 50], heights, 6, 700);
    for (let i = 1; i < ys.length; i++) {
      const gapBetween = ys[i] - heights[i] / 2 - (ys[i - 1] + heights[i - 1] / 2);
      expect(gapBetween, `${i}`).toBeGreaterThanOrEqual(6 - 1e-9);
    }
  });
});

describe("card size from text", () => {
  const long = "A 64-bit time value good for centuries";
  const note = "One uncompressed frame, 1920 × 1080 pixels at three bytes each, before coding";

  it("counts wrapped lines, splitting a word longer than a line", () => {
    expect(wrappedLines("one two", 13, 400)).toBe(1);
    expect(wrappedLines("aaaa bbbb cccc dddd", 13, 9 * 13 * 0.6 + 1)).toBe(2);
    expect(wrappedLines("x".repeat(40), 13, 10 * 13 * 0.6)).toBe(4);
  });

  it("keeps all text: a narrower card is taller, never cut", () => {
    const wide = cardSize(long, note, false, 400);
    const narrow = cardSize(long, note, false, 150);
    expect(narrow.width).toBeLessThanOrEqual(150);
    expect(narrow.height).toBeGreaterThan(wide.height);
    // Enough lines for every character: no clamp to two lines or one.
    expect(narrow.height).toBeGreaterThanOrEqual(
      wrappedLines(long, 13, 150 - 16) * 17 + wrappedLines(note, 12, 150 - 16) * 16,
    );
  });

  it("a short marker stays at the minimum card", () => {
    const c = cardSize("L1", null, false, 200);
    expect(c.height).toBe(44);
  });

  it("stacks levels outward without overlap, using each level's own height", () => {
    const { offsets, extent } = levelOffsets([100, 60, 80], 6);
    expect(offsets).toEqual([0, 106, 172]);
    expect(extent).toBe(258);
  });
});

describe("needed card height", () => {
  it("is the content height plus the card's padding and border, whatever overflows", () => {
    const box = { paddingTop: "4px", paddingBottom: "4px", borderTopWidth: "1px", borderBottomWidth: "1px" };
    expect(neededHeight(120.2, box)).toBe(131);
    expect(neededHeight(50, { ...box, paddingTop: "", borderTopWidth: "" })).toBe(55);
  });
});
