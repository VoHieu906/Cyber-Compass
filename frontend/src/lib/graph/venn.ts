/*
 * Layout of a two or three group cluster (D95) as overlapping circles. An item is in one group or two,
 * so a region is one group alone or one overlap of two; the items of a region are stacked as chips
 * around its anchor and the circles grow until every chip lies wholly inside the circles of its groups
 * and outside the others. A drawing whose stacks would touch each other, or that needs circles larger
 * than MAX_RADIUS, returns null, and the renderer shows cards instead (it also shows cards when the
 * drawing is wider than its column). Pure and deterministic.
 */

export type VennItem = { id: string; width: number; height: number; groups: string[] };
export type VennLayout = {
  width: number;
  height: number;
  circles: { id: string; cx: number; cy: number; r: number }[];
  /** The centre of each item's chip. */
  items: Map<string, { x: number; y: number }>;
  /** Where each group's label button sits (centre). */
  labels: Map<string, { x: number; y: number }>;
};

type Point = { x: number; y: number };
const GAP = 8;
const LABEL_ZONE = 56;
const MAX_RADIUS = 330;

const away = (from: Point, to: Point, by: number): Point => {
  const dx = to.x - from.x;
  const dy = to.y - from.y;
  const len = Math.hypot(dx, dy) || 1;
  return { x: to.x + (dx / len) * by, y: to.y + (dy / len) * by };
};
const mid = (p: Point, q: Point): Point => ({ x: (p.x + q.x) / 2, y: (p.y + q.y) / 2 });

/** The circles, the anchor of every region and the canvas for radius r. */
function geometry(groupIds: string[], r: number) {
  const key = (...ids: string[]) => [...ids].sort().join("+");
  if (groupIds.length === 2) {
    const width = 3 * r;
    const [a, b] = groupIds;
    return {
      width,
      height: 2 * r,
      circles: [
        { id: a, cx: width / 2 - r / 2, cy: r, r },
        { id: b, cx: width / 2 + r / 2, cy: r, r },
      ],
      anchors: new Map<string, Point>([
        [key(a), { x: width / 2 - r, y: r }],
        [key(a, b), { x: width / 2, y: r }],
        [key(b), { x: width / 2 + r, y: r }],
      ]),
      topLabels: [true, true],
    };
  }
  // Three circles with their centres one radius apart (an equilateral triangle): the measured best fit
  // for chips of about 124 px, whose pair-only regions are otherwise too narrow.
  const width = 3 * r;
  const cx = width / 2;
  const h = (Math.sqrt(3) / 2) * r;
  const [a, b, c] = groupIds;
  const A = { x: cx - r / 2, y: r };
  const B = { x: cx + r / 2, y: r };
  const C = { x: cx, y: r + h };
  const g = { x: cx, y: r + h / 3 };
  return {
    width,
    height: r + h + r,
    circles: [
      { id: a, cx: A.x, cy: A.y, r },
      { id: b, cx: B.x, cy: B.y, r },
      { id: c, cx: C.x, cy: C.y, r },
    ],
    anchors: new Map<string, Point>([
      [key(a), away(g, A, 0.5 * r)],
      [key(b), away(g, B, 0.5 * r)],
      [key(c), away(g, C, 0.5 * r)],
      [key(a, b), away(C, mid(A, B), 0.45 * r)],
      [key(a, c), away(B, mid(A, C), 0.45 * r)],
      [key(b, c), away(A, mid(B, C), 0.45 * r)],
    ]),
    topLabels: [true, true, false],
  };
}

export function layoutVenn(groupIds: string[], items: VennItem[]): VennLayout | null {
  if (groupIds.length < 2 || groupIds.length > 3) return null;
  const regions = new Map<string, VennItem[]>();
  for (const it of items) {
    const k = [...it.groups].sort().join("+");
    regions.set(k, [...(regions.get(k) ?? []), it]);
  }
  const stackH = (list: VennItem[]) => list.reduce((s, it) => s + it.height, 0) + GAP * Math.max(0, list.length - 1);
  const tallest = Math.max(0, ...[...regions.values()].map(stackH));
  const base = Math.max(groupIds.length === 2 ? 210 : 225, tallest / 2 + LABEL_ZONE);

  for (let r = base; r <= MAX_RADIUS; r += 10) {
    const geo = geometry(groupIds, r);
    const placed = new Map<string, Point>();
    const boxes: { x0: number; y0: number; x1: number; y1: number }[] = [];
    let ok = true;
    for (const [k, list] of regions) {
      const at = geo.anchors.get(k);
      if (!at) return null;
      const w = Math.max(...list.map((it) => it.width));
      const h = stackH(list);
      boxes.push({ x0: at.x - w / 2, y0: at.y - h / 2, x1: at.x + w / 2, y1: at.y + h / 2 });
      let y = at.y - h / 2;
      for (const it of list) {
        placed.set(it.id, { x: at.x, y: y + it.height / 2 });
        y += it.height + GAP;
      }
    }
    // Every chip corner is inside the circles of the chip's groups and outside the others.
    for (const it of items) {
      const at = placed.get(it.id)!;
      for (const sx of [-1, 1]) {
        for (const sy of [-1, 1]) {
          const x = at.x + (sx * it.width) / 2;
          const y = at.y + (sy * it.height) / 2;
          for (const c of geo.circles) {
            if (Math.hypot(x - c.cx, y - c.cy) <= c.r !== it.groups.includes(c.id)) ok = false;
          }
        }
      }
    }
    const inside = boxes.every((b) => b.x0 >= 0 && b.x1 <= geo.width && b.y0 >= 0 && b.y1 <= geo.height);
    const apart = boxes.every((a, i) =>
      boxes
        .slice(i + 1)
        .every((b) => a.x1 + GAP <= b.x0 || b.x1 + GAP <= a.x0 || a.y1 + GAP <= b.y0 || b.y1 + GAP <= a.y0),
    );
    if (!ok || !inside || !apart) continue;

    const labels = new Map<string, Point>();
    geo.circles.forEach((c, i) => {
      // The label sits on the circle's outer side: above the top two, below the third.
      labels.set(c.id, { x: c.cx, y: geo.topLabels[i] ? c.cy - c.r + 26 : c.cy + c.r - 26 });
    });
    return { width: geo.width, height: geo.height, circles: geo.circles, items: placed, labels };
  }
  return null;
}
