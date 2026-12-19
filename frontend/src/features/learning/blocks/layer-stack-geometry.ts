import { wrapLabel } from "@/lib/graph/text";
import type { Connector, LaidLayer, Layout } from "./layer-stack-layout";

/**
 * The geometry of a recursive layer stack (F20 review 3, D106): every scope column, band, chip, line, label and
 * shared-point outline in world pixels at 100 %, computed from the layout and estimated text widths, never measured.
 * The renderer only places these under one transform (pan and zoom), so nothing moves on hover and the clearances
 * below can be proved by tests. When a clearance cannot be met the gap or gutter concerned is widened and the whole
 * drawing is laid out again; Fit then scales it.
 *
 * Spacing is the review-3 mockup's plus 15 % (owner, 2026-12-19): gutters 32 → 37, rows 64 → 74, band padding
 * 14 → 16, chips 8 → 9, parallel lanes 12 → 14.
 */
export const SPACE = {
  gutter: 37,
  rowGap: 74,
  bandPad: 16,
  chipGap: 9,
  lane: 14,
  headerTop: 12,
  headerGap: 10,
  bandBottom: 16,
  topGap: 18,
  scopeHead: 40,
  colMin: 128,
  inset: 8,
  fade: 22,
} as const;
/** Minimum clearances at 100 % (owner, 2026-12-19). */
export const CLEAR = { parallel: 12, label: 8, edge: 8 } as const;
export const FONT = { chip: 17, band: 17, depth: 13, scope: 14, label: 13 } as const;
const CHIP_LINE = 22;
const LABEL_H = 20;
const BADGE_H = 22;

export interface Rect {
  x: number;
  y: number;
  w: number;
  h: number;
}
export type Pt = [number, number];

export interface BandBox extends Rect {
  key: string;
  /** The header text (tag, name, depth): labels keep their distance from it. */
  header: Rect;
  nameLines: string[];
}
export interface ChipBox extends Rect {
  layer: string;
  item: string;
  lines: string[];
  marker: string;
}
export interface Route {
  /** The connector's index in `layout.connectors`. */
  index: number;
  pts: Pt[];
  label?: Rect & { text: string };
  /** Drawn under the bands it crosses, with breaks where it goes behind one: only when no gutter was free. */
  under: boolean;
  breaks: Pt[];
}
export interface Outline {
  index: number;
  rect: Rect;
  badge: Rect & { text: string };
}
export interface Geometry {
  w: number;
  h: number;
  columns: { x: number; w: number }[];
  scopeLabels: Rect[];
  bands: BandBox[];
  chips: ChipBox[];
  routes: Route[];
  outlines: Outline[];
  /** The sum, over every line, of its length beyond the shortest right-angled path between its ends. */
  detour: number;
}

export interface GeometryOptions {
  /** The depth label shown in a band header ("depth 3"), for its width. */
  depthText: (n: number) => string;
  /** Without scopes, items wrap to this width (the stage at 100 %). */
  maxWidth?: number;
}

// Per character class, in em: a flat average under-sizes short labels of capitals and digits ("D2", measured
// 27 px at 17 px semibold against 21 estimated), which the chip then cut off. m and w are wider still ("Memory").
const em = (text: string) =>
  [...text].reduce(
    (n, ch) =>
      n +
      (/[MW]/.test(ch)
        ? 0.92
        : /[mw]/.test(ch)
          ? 0.86
          : /[A-Z]/.test(ch)
            ? 0.74
            : /\d/.test(ch)
              ? 0.68
              : /[a-z]/.test(ch)
                ? 0.56
                : ch === " "
                  ? 0.3
                  : 0.9),
    0,
  );
const bold = (text: string, size: number) => Math.ceil(em(text) * size * 1.12);
const plain = (text: string, size: number) => Math.ceil(em(text) * size * 1.02);
const mono = (text: string, size: number) => Math.ceil(text.length * size * 0.62);

type Gap = { gap: number };
type Gut = { gutter: number };
type SymPt = [number | Gut, number | Gap];
interface Plan {
  index: number;
  pts: SymPt[];
  under: boolean;
}

export function geometry(layout: Layout, opts: GeometryOptions): Geometry {
  const gaps = new Map<number, number>();
  const gutters = new Map<number, number>();
  let g = build(layout, opts, gaps, gutters);
  for (let round = 0; round < 16 && g.needs.size + g.gutterNeeds.size > 0; round++) {
    for (const [k, v] of g.needs) gaps.set(k, (gaps.get(k) ?? 0) + v);
    for (const [k, v] of g.gutterNeeds) gutters.set(k, Math.max(gutters.get(k) ?? 0, v));
    g = build(layout, opts, gaps, gutters);
  }
  return g.geo;
}

function chipOf(layout: Layout, l: LaidLayer, item: NonNullable<LaidLayer["layer"]["items"]>[number]) {
  const rep = layout.repeats.get(`${l.key}/${item.id}`);
  const opens = !layout.scopes.length && l.layer.via === item.id;
  const marker = `${rep ? `↻${rep.count}` : ""}${opens ? (rep ? " ↓" : "↓") : ""}`;
  const lines = wrapLabel(item.label, 18, 2);
  const icon = !!(item.kind || layout.itemColor(l, item) || item.icon);
  const w =
    26 + (icon ? 19 : 0) + Math.max(...lines.map((t) => bold(t, FONT.chip))) + (marker ? 6 + plain(marker, 14) : 0);
  return { w, h: 14 + CHIP_LINE * lines.length, lines, marker, item };
}

function build(layout: Layout, opts: GeometryOptions, gapExtra: Map<number, number>, gutExtra: Map<number, number>) {
  const scoped = layout.scopes.length > 0;
  const C = layout.columns;
  const rows = layout.rows;
  const rowOf = new Map<string, number>();
  rows.forEach((r, i) => r.forEach((l) => rowOf.set(l.key, i)));

  // Band headers: tag, name (up to two lines), depth.
  const headers = new Map(
    layout.layers.map((l) => {
      const nameLines = wrapLabel(l.layer.name, 26, 2);
      const open =
        (l.layer.open === "start" || l.layer.open === "both" ? SPACE.fade : 0) +
        (l.layer.open === "end" || l.layer.open === "both" ? SPACE.fade : 0);
      const name =
        (l.layer.tag ? bold(l.layer.tag, FONT.band) + 8 : 0) +
        (l.layer.icon ? 22 : 0) +
        Math.max(...nameLines.map((t) => bold(t, FONT.band)));
      const depth = mono(opts.depthText(l.depth), FONT.depth);
      // One line (name, then the depth at the right) when the band is wide enough, else the depth under the name.
      return [
        l.key,
        {
          stacked: false,
          w: 2 * SPACE.bandPad + open + name + 16 + depth,
          narrow: 2 * SPACE.bandPad + open + Math.max(name, depth),
          h: 24 * nameLines.length,
          nameLines,
        },
      ];
    }),
  );
  const chipsOf = new Map(layout.layers.map((l) => [l.key, (l.layer.items ?? []).map((i) => chipOf(layout, l, i))]));
  const groupW = (cs: { w: number }[]) => cs.reduce((s, c) => s + c.w, 0) + SPACE.chipGap * Math.max(0, cs.length - 1);

  // Column widths from their content.
  const gut = Array.from({ length: C + 1 }, (_, i) => Math.max(SPACE.gutter, gutExtra.get(i) ?? 0));
  const cw = Array.from({ length: C }, (): number => SPACE.colMin);
  const maxW = Math.max(SPACE.colMin, (opts.maxWidth ?? 720) - 2 * SPACE.gutter);
  if (scoped) {
    layout.scopes.forEach((s, c) => (cw[c] = Math.max(cw[c], plain(s.label, FONT.scope) + (s.icon ? 22 : 0) + 24)));
    for (const l of layout.layers)
      for (let c = l.cols[0]; c <= l.cols[1]; c++) {
        const here = chipsOf.get(l.key)!.filter((x) => x.item.at === layout.scopes[c].id);
        if (here.length) cw[c] = Math.max(cw[c], groupW(here) + 2 * SPACE.bandPad);
      }
    const spanW = (l: LaidLayer) => {
      let w = 0;
      for (let c = l.cols[0]; c <= l.cols[1]; c++) w += cw[c] + (c > l.cols[0] ? gut[c] : 0);
      return w;
    };
    for (const l of [...layout.layers].sort((a, b) => a.cols[1] - a.cols[0] - (b.cols[1] - b.cols[0]))) {
      const loose = chipsOf.get(l.key)!.filter((x) => !x.item.at);
      const need = Math.max(headers.get(l.key)!.narrow, loose.length ? groupW(loose) + 2 * SPACE.bandPad : 0);
      const short = need - spanW(l);
      if (short > 0) cw[l.cols[1]] += short;
    }
  } else {
    for (const l of layout.layers) {
      const natural = groupW(chipsOf.get(l.key)!) + 2 * SPACE.bandPad;
      cw[0] = Math.max(cw[0], headers.get(l.key)!.narrow, Math.min(natural, maxW));
    }
  }
  const colX: number[] = [];
  let x = gut[0];
  for (let c = 0; c < C; c++) {
    colX.push(x);
    x += cw[c] + gut[c + 1];
  }
  const worldW = x;

  const spanOf = (l: LaidLayer) => colX[l.cols[1]] + cw[l.cols[1]] - colX[l.cols[0]];
  for (const l of layout.layers) {
    const hd = headers.get(l.key)!;
    if (spanOf(l) < hd.w) Object.assign(hd, { h: hd.h + 18, stacked: true });
  }

  // Chip rows inside each band, then band heights.
  type Placed = { w: number; h: number; dx: number; dy: number; lines: string[]; marker: string; id: string };
  const inner = new Map<string, { placed: Placed[]; h: number }>();
  for (const l of layout.layers) {
    const cs = chipsOf.get(l.key)!;
    const placed: Placed[] = [];
    let h = 0;
    const left = colX[l.cols[0]];
    const put = (row: typeof cs, cx: number, dy: number) => {
      let px = cx - groupW(row) / 2;
      for (const c of row) {
        placed.push({ w: c.w, h: c.h, dx: Math.round(px - left), dy, lines: c.lines, marker: c.marker, id: c.item.id });
        px += c.w + SPACE.chipGap;
      }
      return Math.max(0, ...row.map((c) => c.h));
    };
    const bandW = colX[l.cols[1]] + cw[l.cols[1]] - left;
    if (scoped) {
      for (let c = l.cols[0]; c <= l.cols[1]; c++)
        h = Math.max(
          h,
          put(
            cs.filter((i) => i.item.at === layout.scopes[c].id),
            colX[c] + cw[c] / 2,
            0,
          ),
        );
      const loose = cs.filter((i) => !i.item.at);
      if (loose.length) h += (h ? SPACE.chipGap : 0) + put(loose, left + bandW / 2, h ? h + SPACE.chipGap : 0);
    } else {
      // Wrap into rows that fit the band, each row centred.
      let row: typeof cs = [];
      const flush = () => {
        if (!row.length) return;
        h += (h ? SPACE.chipGap : 0) + put(row, left + bandW / 2, h ? h + SPACE.chipGap : 0);
        row = [];
      };
      for (const c of cs) {
        if (row.length && groupW([...row, c]) > bandW - 2 * SPACE.bandPad) flush();
        row.push(c);
      }
      flush();
    }
    inner.set(l.key, { placed, h });
  }
  const bandH = (l: LaidLayer) => {
    const head = headers.get(l.key)!.h;
    const ch = inner.get(l.key)!.h;
    return SPACE.headerTop + head + (ch ? SPACE.headerGap + ch : 0) + SPACE.bandBottom;
  };
  const rowH = rows.map((r) => Math.max(...r.map(bandH)));
  const rowTop: number[] = [];
  let y = (scoped ? SPACE.scopeHead : 0) + SPACE.topGap + (gapExtra.get(-1) ?? 0);
  rows.forEach((_, r) => {
    rowTop.push(y);
    y += rowH[r] + SPACE.rowGap + (gapExtra.get(r) ?? 0);
  });
  // A gap k runs from the bottom of row k to the top of row k + 1; the last one is the space under the drawing.
  const gapTop = (k: number) => (k < 0 ? (scoped ? SPACE.scopeHead : 0) : rowTop[k] + rowH[k]);
  const gapBottom = (k: number) =>
    k + 1 < rows.length ? rowTop[k + 1] : gapTop(k) + SPACE.rowGap + (gapExtra.get(k) ?? 0);

  const bands: BandBox[] = layout.layers.map((l) => {
    const r = rowOf.get(l.key)!;
    const bx = colX[l.cols[0]];
    const bw = colX[l.cols[1]] + cw[l.cols[1]] - bx;
    const hd = headers.get(l.key)!;
    const openStart = l.layer.open === "start" || l.layer.open === "both";
    const openEnd = l.layer.open === "end" || l.layer.open === "both";
    const hx = bx + SPACE.bandPad + (openStart ? SPACE.fade : 0);
    return {
      key: l.key,
      x: bx,
      y: rowTop[r],
      w: bw,
      h: rowH[r],
      header: {
        x: hx,
        y: rowTop[r] + SPACE.headerTop,
        w: bx + bw - SPACE.bandPad - (openEnd ? SPACE.fade : 0) - hx,
        h: hd.h,
      },
      nameLines: hd.nameLines,
    };
  });
  const bandOf = new Map(bands.map((b) => [b.key, b]));
  const chips: ChipBox[] = [];
  for (const l of layout.layers) {
    const b = bandOf.get(l.key)!;
    const top = b.y + SPACE.headerTop + headers.get(l.key)!.h + SPACE.headerGap;
    for (const p of inner.get(l.key)!.placed)
      chips.push({
        layer: l.key,
        item: p.id,
        x: b.x + p.dx,
        y: top + p.dy,
        w: p.w,
        h: p.h,
        lines: p.lines,
        marker: p.marker,
      });
  }
  const chipOfKey = new Map(chips.map((c) => [`${c.layer}/${c.item}`, c]));

  // Routing. A vertical at x through rows r1..r2 is free when no band there comes within the edge clearance
  // (the two end bands excepted).
  const blocked = (vx: number, r1: number, r2: number, ends: string[]) =>
    bands.some((b) => {
      const r = rowOf.get(b.key)!;
      return r >= r1 && r <= r2 && !ends.includes(b.key) && vx > b.x - CLEAR.edge && vx < b.x + b.w + CLEAR.edge;
    });
  const gutterFree = (gi: number, r1: number, r2: number) =>
    !bands.some((b) => {
      const r = rowOf.get(b.key)!;
      const left = gi === 0 ? -Infinity : colX[gi - 1] + cw[gi - 1];
      const right = gi === C ? Infinity : colX[gi];
      return r >= r1 && r <= r2 && b.x < left && b.x + b.w > right;
    });
  const gutterMid = (gi: number) => (gi === 0 ? gut[0] / 2 : gi === C ? worldW - gut[C] / 2 : colX[gi] - gut[gi] / 2);

  type End = { layer: string; item?: string; row: number };
  const endOf = (e: Connector["from"]): End => ({ ...e, row: rowOf.get(e.layer)! });
  // Ports: the lines leaving (bottom) or reaching (top) one item spread on lanes, ordered by the other end.
  const centreOf = (e: End) => {
    const c = e.item ? chipOfKey.get(`${e.layer}/${e.item}`) : undefined;
    const b = bandOf.get(e.layer)!;
    return c ? c.x + c.w / 2 : b.x + b.w / 2;
  };
  const conns = layout.connectors.map((c, index) => {
    const a = endOf(c.from);
    const b = endOf(c.to);
    const flip = a.row > b.row;
    return { index, up: flip ? b : a, down: flip ? a : b };
  });
  const portX = new Map<string, number>();
  const ports = new Map<string, { i: number; other: number }[]>();
  const portKey = (e: End, side: string) => `${side}:${e.layer}/${e.item ?? ""}`;
  for (const c of conns) {
    const sameRow = c.up.row === c.down.row;
    const pk = [portKey(c.up, "b"), portKey(c.down, sameRow ? "b" : "t")];
    ports.set(pk[0], [...(ports.get(pk[0]) ?? []), { i: c.index, other: centreOf(c.down) }]);
    ports.set(pk[1], [...(ports.get(pk[1]) ?? []), { i: c.index, other: centreOf(c.up) }]);
  }
  for (const [k, list] of ports) {
    list.sort((p, q) => p.other - q.other);
    const [, rest] = k.split(":");
    const [layer, item] = rest.split("/");
    const e = { layer, item: item || undefined, row: rowOf.get(layer)! };
    const centre = centreOf(e);
    const chip = item ? chipOfKey.get(`${layer}/${item}`) : undefined;
    list.forEach((p, n) => {
      let px = centre + (n - (list.length - 1) / 2) * SPACE.lane;
      if (!chip)
        px = Math.min(Math.max(p.other, bandOf.get(layer)!.x + 16), bandOf.get(layer)!.x + bandOf.get(layer)!.w - 16);
      portX.set(`${k}#${p.i}`, Math.round(px));
    });
  }

  const plans: Plan[] = conns.map((c) => {
    const ends = [c.up.layer, c.down.layer];
    const ub = bandOf.get(c.up.layer)!;
    const db = bandOf.get(c.down.layer)!;
    const xa0 = portX.get(`${portKey(c.up, "b")}#${c.index}`)!;
    if (c.up.row === c.down.row) {
      const xa = xa0;
      // Two items in one row: down from both into the gap under the row, joined there.
      const xb = portX.get(`${portKey(c.down, "b")}#${c.index}`)!;
      const yb = ub.y + ub.h;
      return {
        index: c.index,
        under: false,
        pts: [
          [xa, yb],
          [xa, { gap: c.up.row }],
          [xb, { gap: c.up.row }],
          [xb, db.y + db.h],
        ],
      };
    }
    let xa = xa0;
    let xb = portX.get(`${portKey(c.down, "t")}#${c.index}`)!;
    const chipB = c.down.item ? chipOfKey.get(`${c.down.layer}/${c.down.item}`) : undefined;
    const chipA = c.up.item ? chipOfKey.get(`${c.up.layer}/${c.up.item}`) : undefined;
    if (!c.down.item) xb = Math.min(Math.max(xa, db.x + 16), db.x + db.w - 16);
    const ya = ub.y + ub.h;
    const yb = db.y;
    const ru = c.up.row;
    const rl = c.down.row;
    // One column, one straight line: an end follows the other's lane when that lane is over its item.
    const straight =
      xa === xb
        ? xa
        : chipB && xa >= chipB.x + 6 && xa <= chipB.x + chipB.w - 6
          ? xa
          : chipA && xb >= chipA.x + 6 && xb <= chipA.x + chipA.w - 6
            ? xb
            : null;
    if (straight !== null && !blocked(straight, ru + 1, rl - 1, ends))
      return {
        index: c.index,
        under: false,
        pts: [
          [straight, ya],
          [straight, yb],
        ],
      };
    if (!c.down.item) xb = Math.min(Math.max(xa, db.x + 16), db.x + db.w - 16);
    xa = Math.round(xa);
    xb = Math.round(xb);
    for (let k = ru; k < rl; k++)
      if (!blocked(xa, ru + 1, k, ends) && !blocked(xb, k + 1, rl - 1, ends))
        return {
          index: c.index,
          under: false,
          pts: [
            [xa, ya],
            [xa, { gap: k }],
            [xb, { gap: k }],
            [xb, yb],
          ],
        };
    // Around a band: through the nearest free gutter, out in the gap above the obstacle and back in the gap below.
    let best: { cost: number; pts: SymPt[] } | undefined;
    for (let gi = 0; gi <= C; gi++) {
      const gx = gutterMid(gi);
      const cost = Math.abs(gx - xa) + Math.abs(gx - xb);
      if (best && cost >= best.cost) continue;
      for (let k1 = ru; k1 < rl && !blocked(xa, ru + 1, k1, ends); k1++)
        for (let k2 = rl - 1; k2 > k1; k2--) {
          if (blocked(xb, k2 + 1, rl - 1, ends) || !gutterFree(gi, k1 + 1, k2)) continue;
          if (!best || cost < best.cost)
            best = {
              cost,
              pts: [
                [xa, ya],
                [xa, { gap: k1 }],
                [{ gutter: gi }, { gap: k1 }],
                [{ gutter: gi }, { gap: k2 }],
                [xb, { gap: k2 }],
                [xb, yb],
              ],
            };
        }
    }
    if (best) return { index: c.index, under: false, pts: best.pts };
    return {
      index: c.index,
      under: true,
      pts: [
        [xa, ya],
        [xa, { gap: ru }],
        [xb, { gap: ru }],
        [xb, yb],
      ],
    };
  });

  // Lanes: horizontal segments in one gap, and verticals in one gutter, never closer than the parallel clearance.
  const needs = new Map<number, number>();
  const gutterNeeds = new Map<number, number>();
  // Gutter lanes first (they depend only on which gaps a line joins), so the horizontal order sees real x values.
  const vByGut = new Map<number, { key: string; r0: number; r1: number }[]>();
  for (const p of plans)
    p.pts.forEach((pt, i) => {
      const next = p.pts[i + 1];
      if (next && typeof pt[0] !== "number" && typeof next[0] !== "number") {
        const r = [(pt[1] as Gap).gap, (next[1] as Gap).gap].sort((m, n) => m - n);
        vByGut.set(pt[0].gutter, [...(vByGut.get(pt[0].gutter) ?? []), { key: `${p.index}:${i}`, r0: r[0], r1: r[1] }]);
      }
    });
  const vLane = new Map<string, number>();
  const gutLanes = new Map<number, number>();
  for (const [gi, segs] of vByGut) {
    const lanes: { r0: number; r1: number }[][] = [];
    for (const s of segs) {
      let j = lanes.findIndex((lane) => lane.every((o) => s.r0 > o.r1 || s.r1 < o.r0));
      if (j < 0) j = lanes.push([]) - 1;
      lanes[j].push(s);
      vLane.set(s.key, j);
    }
    gutLanes.set(gi, lanes.length);
    // Edge clearance plus the outline inset on both sides, so a gutter line never runs on a shared-point outline.
    const need = 2 * (CLEAR.edge + SPACE.inset) + (lanes.length - 1) * SPACE.lane;
    if (gut[gi] < need) gutterNeeds.set(gi, need);
  }
  /** The x of a plan's point: a number, or its lane in its gutter. */
  const xAt = (p: Plan, i: number) => {
    const pt = p.pts[i][0];
    if (typeof pt === "number") return pt;
    const j = vLane.get(`${p.index}:${i}`) ?? vLane.get(`${p.index}:${i - 1}`) ?? 0;
    const n = gutLanes.get(pt.gutter) ?? 1;
    return Math.round(gutterMid(pt.gutter) + (j - (n - 1) / 2) * SPACE.lane);
  };

  const hLane = new Map<string, number>();
  const hByGap = new Map<number, { key: string; x0: number; x1: number; up: number | null; down: number | null }[]>();
  for (const p of plans)
    p.pts.forEach((pt, i) => {
      const next = p.pts[i + 1];
      if (!next || typeof pt[1] === "number" || typeof next[1] === "number" || pt[1].gap !== next[1].gap) return;
      const [a, b] = [xAt(p, i), xAt(p, i + 1)].sort((m, n) => m - n);
      const gy = gapTop(pt[1].gap);
      const yAt = (q: SymPt) => (typeof q[1] === "number" ? q[1] : gapTop(q[1].gap));
      const prev = p.pts[i - 1];
      const after = p.pts[i + 2];
      // The vertical that reaches this segment from above, and the one that leaves it downwards.
      const up = prev && yAt(prev) < gy + 1 ? xAt(p, i) : null;
      const down = after && yAt(after) > gy ? xAt(p, i + 1) : null;
      hByGap.set(pt[1].gap, [...(hByGap.get(pt[1].gap) ?? []), { key: `${p.index}:${i}`, x0: a, x1: b, up, down }]);
    });
  const laneCount = new Map<number, number>();
  for (const [k, segs] of hByGap) {
    // A segment's vertical from above (at `up`) must end before another's vertical down (at `down`) starts when the
    // two share an x: the first takes a higher lane. Ordered by those constraints, then by x.
    const before = (s: (typeof segs)[number], t: (typeof segs)[number]) =>
      s.up !== null && t.down !== null && Math.abs(s.up - t.down) < CLEAR.parallel;
    const order: typeof segs = [];
    const rest = [...segs].sort((m, n) => m.x0 - n.x0);
    while (rest.length) {
      const i = Math.max(
        0,
        rest.findIndex((s) => !rest.some((t) => t !== s && before(t, s))),
      );
      order.push(rest.splice(i, 1)[0]);
    }
    const lanes: { x0: number; x1: number }[][] = [];
    for (const s of order) {
      const floor =
        Math.max(-1, ...order.filter((t) => hLane.has(t.key) && before(t, s)).map((t) => hLane.get(t.key)!)) + 1;
      let j = lanes.findIndex(
        (lane, n) => n >= floor && lane.every((o) => s.x0 > o.x1 + CLEAR.parallel || s.x1 < o.x0 - CLEAR.parallel),
      );
      if (j < 0) {
        while (lanes.length < floor) lanes.push([]);
        j = lanes.push([]) - 1;
      }
      lanes[j].push(s);
      hLane.set(s.key, j);
    }
    laneCount.set(k, lanes.length);
    const need = 2 * 12 + (lanes.length - 1) * SPACE.lane;
    if (gapBottom(k) - gapTop(k) < need) needs.set(k, need - (gapBottom(k) - gapTop(k)));
  }
  const laneY = (k: number, j: number) => {
    const n = laneCount.get(k) ?? 1;
    return Math.round((gapTop(k) + gapBottom(k)) / 2 + (j - (n - 1) / 2) * SPACE.lane);
  };
  const routes: Route[] = plans.map((p) => {
    const pts: Pt[] = p.pts.map((pt, i) => {
      const segKey = (j: number) => `${p.index}:${j}`;
      const px = xAt(p, i);
      let py: number;
      if (typeof pt[1] === "number") py = pt[1];
      else {
        const j = hLane.get(segKey(i)) ?? hLane.get(segKey(i - 1)) ?? 0;
        py = laneY(pt[1].gap, j);
      }
      return [px, py];
    });
    const breaks: Pt[] = [];
    if (p.under)
      segments(pts).forEach(([a, b]) => {
        for (const band of bands) {
          if (band.key === layout.connectors[p.index].from.layer || band.key === layout.connectors[p.index].to.layer)
            continue;
          if (a[0] === b[0] && a[0] > band.x && a[0] < band.x + band.w) {
            const [y0, y1] = [a[1], b[1]].sort((m, n) => m - n);
            if (y0 < band.y && y1 > band.y + band.h) breaks.push([a[0], band.y], [a[0], band.y + band.h]);
          }
        }
      });
    return { index: p.index, pts, under: p.under, breaks };
  });

  // Labels on their line, in a gap, clear of everything they do not belong to; then the shared-point badges.
  const placed: Rect[] = [];
  const scopeLabels: Rect[] = scoped
    ? layout.scopes.map((s, c) => {
        const w = Math.min(cw[c] - 8, plain(s.label, FONT.scope) + (s.icon ? 22 : 0));
        return { x: Math.round(colX[c] + (cw[c] - w) / 2), y: 12, w, h: 20 };
      })
    : [];
  const fixed = [...chips, ...bands.map((b) => b.header), ...scopeLabels];
  const free = (r: Rect, own: number | null) =>
    !fixed.some((f) => overlaps(r, f, CLEAR.label)) &&
    !placed.some((f) => overlaps(r, f, CLEAR.label)) &&
    !bands.some((b) => overlaps(r, b, 0)) &&
    !routes.some((rt) => rt.index !== own && segments(rt.pts).some(([a, b]) => segHitsRect(a, b, r, CLEAR.label)));
  for (const rt of routes) {
    const c = layout.connectors[rt.index];
    if (!c.label) continue;
    const w = plain(c.label, FONT.label) + 14;
    let spot: Rect | undefined;
    let widest = { gap: -2, len: 0 };
    const inWorld = (r: Rect) => r.x >= 2 && r.x + r.w <= worldW - 2 && r.y >= 0;
    for (let k = -1; k < rows.length && !spot; k++) {
      const t0 = gapTop(k);
      const t1 = gapBottom(k);
      for (const [a, b] of segments(rt.pts)) {
        if (spot) break;
        if (a[1] === b[1]) {
          if (a[1] <= t0 || a[1] >= t1) continue;
          const len = Math.abs(b[0] - a[0]);
          if (len > widest.len) widest = { gap: k, len };
          for (const t of [0.5, 0.3, 0.7, 0.15, 0.85]) {
            const r = box(a[0] + (b[0] - a[0]) * t, a[1], w, LABEL_H);
            if (inWorld(r) && free(r, rt.index)) {
              spot = r;
              break;
            }
          }
        } else {
          const y0 = Math.max(Math.min(a[1], b[1]), t0);
          const y1 = Math.min(Math.max(a[1], b[1]), t1);
          if (y1 - y0 < LABEL_H + 2 * CLEAR.label) {
            if (y1 > y0 && y1 - y0 > widest.len) widest = { gap: k, len: y1 - y0 };
            continue;
          }
          if (y1 - y0 > widest.len) widest = { gap: k, len: y1 - y0 };
          for (const t of [0.5, 0.3, 0.7, 0.2, 0.8]) {
            const r = box(a[0], y0 + (y1 - y0) * t, w, LABEL_H);
            if (inWorld(r) && free(r, rt.index) && r.y >= t0 && r.y + r.h <= t1) {
              spot = r;
              break;
            }
          }
        }
      }
    }
    if (spot) {
      rt.label = { ...spot, text: c.label };
      placed.push(spot);
    } else needs.set(widest.gap, Math.max(needs.get(widest.gap) ?? 0, 20));
  }

  const nameOf = (key: string) => {
    const l = layout.byKey.get(key)!.layer;
    return l.tag ?? l.name;
  };
  const outlines: Outline[] = [];
  layout.overlaps.forEach((o, index) => {
    const c = layout.scopes.findIndex((s) => s.id === o.at);
    const pair = o.layers.map((k) => bandOf.get(k)).filter((b): b is BandBox => !!b);
    if (c < 0 || pair.length !== 2) return;
    const top = Math.min(...pair.map((b) => b.y));
    const bottom = Math.max(...pair.map((b) => b.y + b.h));
    const rect = {
      x: colX[c] - SPACE.inset,
      y: top - SPACE.inset,
      w: cw[c] + 2 * SPACE.inset,
      h: bottom - top + 2 * SPACE.inset,
    };
    const text = `∩ ${o.label ?? `${nameOf(o.layers[0])} · ${nameOf(o.layers[1])}`}`;
    const w = Math.min(plain(text, FONT.label) * 1.1 + 20, rect.w - 8);
    const xs = [rect.x + 10, rect.x + (rect.w - w) / 2, rect.x + rect.w - 10 - w];
    let spot: Rect | undefined;
    for (const ey of [rect.y, rect.y + rect.h])
      for (const bx of xs) {
        const r = { x: Math.round(bx), y: Math.round(ey - BADGE_H / 2), w: Math.round(w), h: BADGE_H };
        // A badge sits on its outline's edge, over the band's border but clear of its header and of every chip.
        const clear =
          !fixed.some((f) => overlaps(r, f, CLEAR.label)) &&
          !placed.some((f) => overlaps(r, f, CLEAR.label)) &&
          !routes.some((rt) => segments(rt.pts).some(([a, b]) => segHitsRect(a, b, r, CLEAR.label)));
        if (!spot && clear) spot = r;
      }
    if (!spot) {
      const upper = pair.reduce((m, b) => (b.y < m.y ? b : m));
      const k = rowOf.get(upper.key)! - 1;
      needs.set(k, Math.max(needs.get(k) ?? 0, 20));
      spot = { x: Math.round(xs[0]), y: Math.round(rect.y - BADGE_H / 2), w: Math.round(w), h: BADGE_H };
    } else placed.push(spot);
    outlines.push({ index, rect, badge: { ...spot, text } });
  });

  const all: Rect[] = [...bands, ...placed, ...outlines.map((o) => o.rect)];
  const h = Math.ceil(
    Math.max(...all.map((r) => r.y + r.h), ...routes.flatMap((r) => r.pts.map((p) => p[1]))) + SPACE.topGap,
  );
  const detour = routes.reduce((sum, r) => {
    const len = segments(r.pts).reduce((s, [a, b]) => s + Math.abs(b[0] - a[0]) + Math.abs(b[1] - a[1]), 0);
    const first = r.pts[0];
    const last = r.pts[r.pts.length - 1];
    return sum + len - (Math.abs(last[0] - first[0]) + Math.abs(last[1] - first[1]));
  }, 0);

  const geo: Geometry = {
    w: Math.ceil(worldW),
    h,
    columns: colX.map((cx, c) => ({ x: cx, w: cw[c] })),
    scopeLabels,
    bands,
    chips,
    routes,
    outlines,
    detour,
  };
  return { geo, needs, gutterNeeds };
}

function box(cx: number, cy: number, w: number, h: number): Rect {
  return { x: Math.round(cx - w / 2), y: Math.round(cy - h / 2), w: Math.round(w), h };
}

export function segments(pts: Pt[]): [Pt, Pt][] {
  return pts.slice(1).map((p, i) => [pts[i], p]);
}

export function overlaps(a: Rect, b: Rect, pad: number): boolean {
  return a.x < b.x + b.w + pad && b.x < a.x + a.w + pad && a.y < b.y + b.h + pad && b.y < a.y + a.h + pad;
}

/** Whether an axis-aligned segment comes within `pad` of a rectangle. */
export function segHitsRect(a: Pt, b: Pt, r: Rect, pad: number): boolean {
  const x0 = Math.min(a[0], b[0]);
  const x1 = Math.max(a[0], b[0]);
  const y0 = Math.min(a[1], b[1]);
  const y1 = Math.max(a[1], b[1]);
  return x0 < r.x + r.w + pad && x1 > r.x - pad && y0 < r.y + r.h + pad && y1 > r.y - pad;
}

/**
 * Every clearance the drawing promises, as a list of what breaks it (empty when the geometry is sound). The tests
 * hold the RINA fixture and the five lessons to an empty list.
 */
export function problems(layout: Layout, g: Geometry): string[] {
  const out: string[] = [];
  const name = (i: number) => {
    const c = layout.connectors[i];
    return `${c.from.item ?? c.from.layer}→${c.to.item ?? c.to.layer}`;
  };
  for (const r of g.routes) {
    if (r.under) out.push(`${name(r.index)} goes under a band`);
    const c = layout.connectors[r.index];
    const ends = [c.from.layer, c.to.layer];
    for (const [a, b] of segments(r.pts)) {
      for (const band of g.bands)
        if (!ends.includes(band.key) && segHitsRect(a, b, band, 0))
          out.push(`${name(r.index)} crosses band ${band.key}`);
      for (const chip of g.chips)
        if (
          !(ends.includes(chip.layer) && (chip.item === c.from.item || chip.item === c.to.item)) &&
          segHitsRect(a, b, chip, 0)
        )
          out.push(`${name(r.index)} crosses chip ${chip.item}`);
      if (a[0] === b[0])
        for (const band of g.bands) {
          if (ends.includes(band.key)) continue;
          const [y0, y1] = [a[1], b[1]].sort((m, n) => m - n);
          const beside = y0 < band.y + band.h && y1 > band.y;
          const d = Math.min(Math.abs(a[0] - band.x), Math.abs(a[0] - band.x - band.w));
          if (beside && d < CLEAR.edge) out.push(`${name(r.index)} runs ${d}px from band ${band.key}`);
        }
    }
  }
  // Parallel segments of different lines.
  const segs = g.routes.flatMap((r) => segments(r.pts).map((s) => ({ r: r.index, s })));
  for (let i = 0; i < segs.length; i++)
    for (let j = i + 1; j < segs.length; j++) {
      const p = segs[i];
      const q = segs[j];
      if (p.r === q.r) continue;
      const [[a0, a1], [b0, b1]] = [p.s, q.s];
      const vert = a0[0] === a1[0] && b0[0] === b1[0];
      const horiz = a0[1] === a1[1] && b0[1] === b1[1];
      if (!vert && !horiz) continue;
      const ax = vert ? 0 : 1;
      const along = 1 - ax;
      const lo = Math.max(Math.min(a0[along], a1[along]), Math.min(b0[along], b1[along]));
      const hi = Math.min(Math.max(a0[along], a1[along]), Math.max(b0[along], b1[along]));
      const d = Math.abs(a0[ax] - b0[ax]);
      if (hi - lo > 1 && d < CLEAR.parallel) out.push(`${name(p.r)} and ${name(q.r)} run ${d}px apart`);
    }
  // Labels and badges.
  const labels = [
    ...g.routes.filter((r) => r.label).map((r) => ({ who: `label of ${name(r.index)}`, own: r.index, rect: r.label! })),
    ...g.outlines.map((o) => ({ who: `badge ${o.badge.text}`, own: -1, rect: o.badge as Rect })),
  ];
  labels.forEach((l, i) => {
    for (const m of labels.slice(i + 1))
      if (overlaps(l.rect, m.rect, CLEAR.label)) out.push(`${l.who} is near ${m.who}`);
    for (const c of g.chips) if (overlaps(l.rect, c, CLEAR.label)) out.push(`${l.who} is near chip ${c.item}`);
    for (const b of g.bands)
      if (overlaps(l.rect, b.header, CLEAR.label)) out.push(`${l.who} is near the header of ${b.key}`);
    if (l.own >= 0) for (const b of g.bands) if (overlaps(l.rect, b, 0)) out.push(`${l.who} overlaps band ${b.key}`);
    for (const r of g.routes)
      if (r.index !== l.own && segments(r.pts).some(([a, b]) => segHitsRect(a, b, l.rect, CLEAR.label)))
        out.push(`${l.who} is near ${name(r.index)}`);
  });
  return out;
}
