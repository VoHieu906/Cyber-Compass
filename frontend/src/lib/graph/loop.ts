/*
 * Layout of a feedback loop (flow with layout "loop", D94): the ring's nodes sit on an ellipse,
 * clockwise from the top, and the ellipse grows until no two boxes touch; nodes outside the ring
 * sit just beyond the ring node they join. Pure and deterministic, like the other graph layouts.
 */

export type LoopNode = { id: string; width: number; height: number };
export type LoopPlaced = LoopNode & { x: number; y: number };
export type LoopArc = {
  from: string;
  to: string;
  /** SVG path along the ellipse, from the edge of one box to the edge of the next. */
  path: string;
  /** Where the effect marker and the delay mark sit: the middle of the arc, and the direction there. */
  mid: { x: number; y: number; angle: number };
};
export type LoopLayout = {
  nodes: Map<string, LoopPlaced>;
  arcs: LoopArc[];
  centre: { x: number; y: number };
  width: number;
  height: number;
};

const GAP = 22;
const MARGIN = 16;
const ASPECT = 1.35;

const hit = (a: LoopPlaced, b: LoopPlaced, gap = GAP) =>
  Math.abs(a.x - b.x) < (a.width + b.width) / 2 + gap && Math.abs(a.y - b.y) < (a.height + b.height) / 2 + gap;

/** Ring neighbours keep room for an arc, its effect marker and a short label between them. */
const RING_GAP = 56;
/** The loop's kind badge sits in the middle of the ring. */
/** Half the width of the sign drawn in the middle of an arrow. */
const SIGN = 11;
const BADGE: LoopPlaced = { id: "", x: 0, y: 0, width: 44, height: 44 };

function ringAt(ring: LoopNode[], rx: number, ry: number): LoopPlaced[] {
  return ring.map((n, i) => {
    const angle = -Math.PI / 2 + (i * 2 * Math.PI) / ring.length;
    return { ...n, x: rx * Math.cos(angle), y: ry * Math.sin(angle) };
  });
}

/** Where an edge label sits beside its arc: above or below it, or to the side where the arc runs up or down. */
export function labelSpot(mid: LoopArc["mid"]): { x: number; y: number; anchor: "start" | "middle" | "end" } {
  const sin = Math.sin(mid.angle);
  const cos = Math.cos(mid.angle);
  if (Math.abs(sin) > 0.5) return { x: mid.x + sin * 16, y: mid.y, anchor: sin > 0 ? "start" : "end" };
  return { x: mid.x + sin * 22, y: mid.y - cos * 22, anchor: "middle" };
}

/** labelWidths: the drawn width of each edge's label, by the id the edge leaves from, so the bounds hold them. */
export function layoutLoop(
  ring: LoopNode[],
  outside: LoopNode[],
  joins: { outside: string; ring: string }[],
  labelWidths: Record<string, number> = {},
): LoopLayout {
  let ry = 60;
  let placed = ringAt(ring, ry * ASPECT, ry);
  const clear = (list: LoopPlaced[]) =>
    list.every((a, i) => !hit(a, BADGE, 14) && list.slice(i + 1).every((b) => !hit(a, b, RING_GAP)));
  while (!clear(placed) && ry < 2000) {
    ry += 6;
    placed = ringAt(ring, ry * ASPECT, ry);
  }
  const rx = ry * ASPECT;

  // Outside nodes: along the ray from the centre through the ring node they join, spread sideways
  // when several join the same node, pushed further out until clear of everything placed.
  const all: LoopPlaced[] = [...placed];
  const byRing = new Map(placed.map((n) => [n.id, n]));
  const count = new Map<string, number>();
  for (const o of outside) {
    const join = joins.find((j) => j.outside === o.id);
    const anchor = (join && byRing.get(join.ring)) ?? placed[0];
    const k = count.get(anchor.id) ?? 0;
    count.set(anchor.id, k + 1);
    const len = Math.hypot(anchor.x, anchor.y) || 1;
    const dir = { x: anchor.x / len, y: anchor.y / len };
    const side = { x: -dir.y, y: dir.x };
    const lateral = (k % 2 === 0 ? 1 : -1) * Math.ceil(k / 2) * (o.height + GAP);
    let push = Math.max(anchor.width, anchor.height) / 2 + Math.max(o.width, o.height) / 2 + GAP;
    let at: LoopPlaced;
    do {
      at = { ...o, x: anchor.x + dir.x * push + side.x * lateral, y: anchor.y + dir.y * push + side.y * lateral };
      push += 8;
    } while (all.some((b) => hit(at, b)) && push < 1200);
    all.push(at);
  }

  const makeArcs = (dx: number, dy: number): LoopArc[] =>
    placed.map((a, i) => {
      const b = placed[(i + 1) % placed.length];
      const step = (2 * Math.PI) / placed.length;
      const a0 = -Math.PI / 2 + i * step;
      // How far along the ellipse a box reaches, in angle, so the arc starts and stops at its border.
      const reach = (n: LoopPlaced) => Math.min(step * 0.42, (Math.hypot(n.width, n.height) / 2 + 3) / ((rx + ry) / 2));
      const s = a0 + reach(a) * 0.9;
      const e = a0 + step - reach(b) * 0.9;
      const pt = (t: number) => ({ x: rx * Math.cos(t) + dx, y: ry * Math.sin(t) + dy });
      const p0 = pt(s);
      const p1 = pt(e);
      const m = (s + e) / 2;
      const mid = pt(m);
      // The outward normal at the middle of the arc, for labels placed beside it.
      const tangent = Math.atan2(ry * Math.cos(m), -rx * Math.sin(m));
      return {
        from: a.id,
        to: b.id,
        path: `M ${p0.x.toFixed(1)} ${p0.y.toFixed(1)} A ${rx.toFixed(1)} ${ry.toFixed(1)} 0 ${e - s > Math.PI ? 1 : 0} 1 ${p1.x.toFixed(1)} ${p1.y.toFixed(1)}`,
        mid: { ...mid, angle: tangent },
      };
    });

  const bare = makeArcs(0, 0);
  const xs = all.flatMap((n) => [n.x - n.width / 2, n.x + n.width / 2]);
  const ys = all.flatMap((n) => [n.y - n.height / 2, n.y + n.height / 2]);
  for (const a of bare) {
    // The sign on the arrow; below a ring of three it is the lowest point of the drawing.
    xs.push(a.mid.x - SIGN, a.mid.x + SIGN);
    ys.push(a.mid.y - SIGN, a.mid.y + SIGN);
    const w = labelWidths[a.from];
    if (!w) continue;
    const at = labelSpot(a.mid);
    xs.push(
      at.anchor === "middle" ? at.x - w / 2 : at.anchor === "start" ? at.x : at.x - w,
      at.anchor === "middle" ? at.x + w / 2 : at.anchor === "start" ? at.x + w : at.x,
    );
    ys.push(at.y - 8, at.y + 8);
  }
  const minX = Math.min(...xs);
  const minY = Math.min(...ys);
  const maxX = Math.max(...xs);
  const maxY = Math.max(...ys);
  const dx = MARGIN - minX;
  const dy = MARGIN - minY;
  const nodes = new Map(all.map((n) => [n.id, { ...n, x: n.x + dx, y: n.y + dy }]));
  const centre = { x: dx, y: dy };
  const arcs = makeArcs(dx, dy);

  return { nodes, arcs, centre, width: maxX - minX + MARGIN * 2, height: maxY - minY + MARGIN * 2 };
}
