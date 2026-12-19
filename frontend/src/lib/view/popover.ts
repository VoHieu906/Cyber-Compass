/**
 * Where an anchored popover goes (F20 review 3, D106): right, left, top, then bottom of its anchor, the first side
 * where it fits inside `bounds` without covering the anchor or anything in `avoid` (the anchor's own labels). It may
 * cover other parts of the page. With no such side, the side with the most room, clamped inside the bounds.
 */
export interface Box {
  x: number;
  y: number;
  w: number;
  h: number;
}
export type Side = "right" | "left" | "top" | "bottom";
export interface Placement {
  side: Side;
  x: number;
  y: number;
  /** The arrow's offset along the edge that faces the anchor. */
  arrow: number;
}

const SIDES: Side[] = ["right", "left", "top", "bottom"];
const hit = (a: Box, b: Box) => a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;

export function placePopover(
  anchor: Box,
  size: { w: number; h: number },
  bounds: Box,
  avoid: Box[] = [],
  gap = 12,
  margin = 8,
): Placement {
  const lo = { x: bounds.x + margin, y: bounds.y + margin };
  const hi = { x: bounds.x + bounds.w - margin - size.w, y: bounds.y + bounds.h - margin - size.h };
  const clampX = (x: number) => Math.max(lo.x, Math.min(x, hi.x));
  const clampY = (y: number) => Math.max(lo.y, Math.min(y, hi.y));
  const ax = anchor.x + anchor.w / 2;
  const ay = anchor.y + anchor.h / 2;
  const at = (side: Side) => {
    const x =
      side === "right"
        ? anchor.x + anchor.w + gap
        : side === "left"
          ? anchor.x - gap - size.w
          : clampX(ax - size.w / 2);
    const y =
      side === "bottom"
        ? anchor.y + anchor.h + gap
        : side === "top"
          ? anchor.y - gap - size.h
          : clampY(ay - size.h / 2);
    return { side, x, y };
  };
  const room = (side: Side) =>
    side === "right"
      ? bounds.x + bounds.w - (anchor.x + anchor.w)
      : side === "left"
        ? anchor.x - bounds.x
        : side === "top"
          ? anchor.y - bounds.y
          : bounds.y + bounds.h - (anchor.y + anchor.h);
  const inside = (p: { x: number; y: number }) => p.x >= lo.x && p.y >= lo.y && p.x <= hi.x && p.y <= hi.y;
  const clear = (p: { x: number; y: number }) => {
    const r = { ...p, ...size };
    return ![anchor, ...avoid].some((b) => hit(r, b));
  };
  let pick = SIDES.map(at).find((p) => inside(p) && clear(p));
  if (!pick) {
    const side = [...SIDES].sort((a, b) => room(b) - room(a))[0];
    const p = at(side);
    pick = { side, x: clampX(p.x), y: clampY(p.y) };
  }
  const horizontal = pick.side === "left" || pick.side === "right";
  const along = horizontal ? ay - pick.y : ax - pick.x;
  const length = horizontal ? size.h : size.w;
  return { ...pick, arrow: Math.max(14, Math.min(along, length - 14)) };
}
