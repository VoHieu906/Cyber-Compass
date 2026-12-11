import { niceStep } from "@/lib/charts/scale";

/*
 * Pure helpers for the spectrum block (D92): the axis domain, ticks, positions, readable values, the
 * comparison of two markers and the label lanes. Kept apart from rendering, like lib/graph and lib/charts.
 */

export type SpectrumScale = "linear" | "log" | "ordinal";
export type Domain = { min: number; max: number };

/** The axis range: powers of ten around the data on a log scale, clean steps on a linear one. */
export function domainOf(scale: SpectrumScale, values: number[], bands: { from: number; to: number }[]): Domain {
  const all = [...values, ...bands.flatMap((b) => [b.from, b.to])];
  const lo = Math.min(...all);
  const hi = Math.max(...all);
  if (scale === "log") {
    const a = Math.floor(Math.log10(lo) + 1e-9);
    let b = Math.ceil(Math.log10(hi) - 1e-9);
    if (b <= a) b = a + 1;
    return { min: 10 ** a, max: 10 ** b };
  }
  if (hi === lo) return { min: lo, max: lo + 1 };
  const step = niceStep(hi - lo, 4);
  return { min: Math.floor(lo / step + 1e-9) * step, max: Math.ceil(hi / step - 1e-9) * step };
}

/** Tick values: every power of ten on a log scale, clean steps on a linear one. */
export function ticksOf(scale: SpectrumScale, d: Domain): number[] {
  if (scale === "log") {
    const out: number[] = [];
    for (let e = Math.round(Math.log10(d.min)); e <= Math.round(Math.log10(d.max)); e++) out.push(10 ** e);
    return out;
  }
  const step = niceStep(d.max - d.min, 4);
  const out: number[] = [];
  for (let v = d.min; v <= d.max + step / 2; v += step) out.push(Math.round(v * 1e9) / 1e9);
  return out;
}

/** Where a value sits on the axis, 0 at the low end and 1 at the high end. */
export function fraction(scale: SpectrumScale, d: Domain, v: number): number {
  const f =
    scale === "log"
      ? (Math.log10(v) - Math.log10(d.min)) / (Math.log10(d.max) - Math.log10(d.min))
      : (v - d.min) / (d.max - d.min);
  return Math.min(1, Math.max(0, f));
}

const number = (n: number, digits = 3) => {
  const rounded = Number(n.toPrecision(digits));
  return rounded.toLocaleString("en-US", { maximumFractionDigits: 12 });
};

const NS: [number, string][] = [
  [1e9, "s"],
  [1e6, "ms"],
  [1e3, "µs"],
  [1, "ns"],
];
// The SI symbol for kilo is a lowercase k (kB). Binary sizes (KiB) are a free-text unit, never scaled here.
const BYTES: [number, string][] = [
  [1e12, "TB"],
  [1e9, "GB"],
  [1e6, "MB"],
  [1e3, "kB"],
  [1, "B"],
];

/** A value as a reader says it: 60 ns, 20 µs, 1.5 kB. `ns` and `B` are scaled; other units are shown as written. */
export function formatValue(v: number, unit?: string): string {
  const table = unit === "ns" ? NS : unit === "B" ? BYTES : null;
  if (table) {
    const [factor, symbol] = table.find(([f]) => Math.abs(v) >= f) ?? table[table.length - 1];
    return `${number(v / factor)} ${symbol}`;
  }
  // A free-text unit keeps the author's digits (4,096 KiB stays 4,096 KiB).
  return unit ? `${number(v, 9)} ${unit}` : number(v, 9);
}

/** A ratio rounded to two significant figures: 1.5, 7.3, 63, 1,200. */
export function formatRatio(r: number): string {
  if (r < 10) {
    const one = Math.round(r * 10) / 10;
    return Number.isInteger(one) ? String(one) : one.toFixed(1);
  }
  return number(r, 2);
}

export type Comparison =
  | { kind: "same" }
  | { kind: "ratio"; big: number; small: number; ratio: number; orders?: number }
  | { kind: "difference"; big: number; small: number; diff: number; ratio?: number };

/**
 * How two markers relate. A log scale is about ratios: the ratio, and the orders of magnitude from
 * one order up. A linear scale is about the gap: the difference, and the ratio only when both values
 * are positive. Never "orders of magnitude" on a linear scale.
 */
export function compareValues(scale: SpectrumScale, a: number, b: number): Comparison {
  if (a === b) return { kind: "same" };
  const big = Math.max(a, b);
  const small = Math.min(a, b);
  if (scale === "log") {
    const ratio = big / small;
    return ratio >= 10
      ? { kind: "ratio", big, small, ratio, orders: Math.log10(ratio) }
      : { kind: "ratio", big, small, ratio };
  }
  const out: Comparison = { kind: "difference", big, small, diff: big - small };
  if (small > 0) out.ratio = big / small;
  return out;
}

export type Lane = { left: number; width: number; lane: number };

/**
 * Horizontal label lanes. Lane 0 is the first above the axis, 1 the first below, 2 the second above,
 * and so on. Each label is centred on its marker (kept inside the axis) and takes the first lane where
 * it clears the previous label by `gap`; when none is free it takes the lane it overlaps least.
 */
export function horizontalLanes(items: { x: number; width: number }[], axisWidth: number, gap = 8, lanes = 6): Lane[] {
  const edge: number[] = Array(lanes).fill(-Infinity);
  return items.map(({ x, width }) => {
    const left = Math.min(Math.max(0, x - width / 2), Math.max(0, axisWidth - width));
    let lane = edge.findIndex((right) => left >= right + gap);
    if (lane < 0) lane = edge.indexOf(Math.min(...edge));
    edge[lane] = left + width;
    return { left, width, lane };
  });
}

/**
 * Vertical label positions for markers sorted top to bottom. `ys` are the wanted centres and `heights`
 * the cards' own heights: consecutive cards keep `gap` between their edges, all inside [0, bound].
 */
export function spreadVertical(ys: number[], heights: number[], gap: number, bound: number): number[] {
  const need = (i: number) => (heights[i - 1] + heights[i]) / 2 + gap;
  const out = [...ys];
  for (let i = 1; i < out.length; i++) out[i] = Math.max(out[i], out[i - 1] + need(i));
  const overflow = out.length ? out[out.length - 1] - bound : 0;
  if (overflow > 0) {
    out[out.length - 1] = bound;
    for (let i = out.length - 2; i >= 0; i--) out[i] = Math.min(out[i], out[i + 1] - need(i + 1));
  }
  return out;
}

export const CARD = { labelPx: 13, notePx: 12, labelLine: 17, noteLine: 16, padX: 16, padY: 10, icon: 20, min: 44 };

// Wider than textWidth's 0.56: a medium weight label and a long word break late, so an estimate that is
// too small would clip text. The layout also grows a card to its measured height, so this is only a start.
const glyph = (px: number) => px * 0.6;

/** How many lines `text` takes in `inner` px, wrapping on spaces and splitting words longer than a line. */
export function wrappedLines(text: string, px: number, inner: number): number {
  const perLine = Math.max(1, Math.floor(inner / glyph(px)));
  let lines = 1;
  let used = 0;
  for (const word of text.split(/\s+/).filter(Boolean)) {
    const len = word.length;
    if (used === 0) {
      used = len;
    } else if (used + 1 + len <= perLine) {
      used += 1 + len;
    } else {
      lines++;
      used = len;
    }
    while (used > perLine) {
      lines++;
      used -= perLine;
    }
  }
  return lines;
}

/** A marker card: as wide as its text wants up to `maxWidth`, as tall as the wrapped text needs. */
export function cardSize(label: string, second: string | null, hasIcon: boolean, maxWidth: number) {
  const extra = CARD.padX + (hasIcon ? CARD.icon : 0);
  const want = Math.max(label.length * glyph(CARD.labelPx), second ? second.length * glyph(CARD.notePx) : 0) + extra;
  const width = Math.max(CARD.min + 36, Math.min(maxWidth, Math.ceil(want)));
  const inner = width - extra;
  const height =
    CARD.padY +
    wrappedLines(label, CARD.labelPx, inner) * CARD.labelLine +
    (second ? wrappedLines(second, CARD.notePx, width - CARD.padX) * CARD.noteLine : 0);
  return { width, height: Math.max(CARD.min, height) };
}

/**
 * Where lane levels sit: `heights[l]` is the tallest card at level l, level 0 nearest the axis. Returns
 * each level's offset from the axis edge (levels stack outward) and the total extent.
 */
export function levelOffsets(heights: number[], gap: number): { offsets: number[]; extent: number } {
  const offsets: number[] = [];
  let at = 0;
  for (const h of heights) {
    offsets.push(at);
    at += h + gap;
  }
  return { offsets, extent: at };
}

type Box = Pick<CSSStyleDeclaration, "paddingTop" | "paddingBottom" | "borderTopWidth" | "borderBottomWidth">;

/** A card's height from its content's own height plus its vertical padding and border (all of it, not what overflows). */
export function neededHeight(contentHeight: number, box: Box): number {
  const px = (v: string) => Number.parseFloat(v) || 0;
  return Math.ceil(
    contentHeight + px(box.paddingTop) + px(box.paddingBottom) + px(box.borderTopWidth) + px(box.borderBottomWidth),
  );
}
