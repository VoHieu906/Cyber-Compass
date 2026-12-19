/**
 * Pan and zoom for a diagram drawn in world pixels (F20 review 3, D106): pure view arithmetic, no DOM. A view maps a
 * world point (wx, wy) to the viewport point (x + wx * s, y + wy * s).
 */
export interface View {
  s: number;
  x: number;
  y: number;
}
export interface Size {
  w: number;
  h: number;
}
export const ZOOM = { min: 0.5, max: 2.5, step: 1.25 } as const;

const clamp = (v: number, lo: number, hi: number) => Math.min(Math.max(v, lo), hi);

/** Zooms by `factor` keeping the viewport point (px, py) over the same world point. */
export function zoomAt(v: View, factor: number, px: number, py: number): View {
  const s = clamp(v.s * factor, ZOOM.min, ZOOM.max);
  const k = s / v.s;
  return { s, x: px - (px - v.x) * k, y: py - (py - v.y) * k };
}

/**
 * Fit: the whole width, never above `cap` and never below `floor` (the scale at which the diagram's text is the
 * body size: owner, 2026-12-19, option a). Centred when it fits; otherwise it starts at the left and the learner pans.
 */
export function fitView(world: Size, vp: Size, floor: number, cap: number, pad = 0): View {
  const s = clamp(Math.min(cap, (vp.w - 2 * pad) / world.w), Math.min(floor, cap), cap);
  const x = world.w * s + 2 * pad <= vp.w ? (vp.w - world.w * s) / 2 : pad;
  return clampPan({ s, x, y: pad }, world, vp, pad);
}

/** Keeps the drawing in view: centred on an axis where it fits, otherwise no empty margin past either edge. */
export function clampPan(v: View, world: Size, vp: Size, pad = 0): View {
  const axis = (pos: number, size: number, room: number) =>
    size + 2 * pad <= room ? (room - size) / 2 : clamp(pos, room - size - pad, pad);
  return { s: v.s, x: axis(v.x, world.w * v.s, vp.w), y: axis(v.y, world.h * v.s, vp.h) };
}

/** Whether the drawing is larger than the viewport at this view, so a one-finger drag pans instead of scrolling. */
export function overflows(v: View, world: Size, vp: Size): boolean {
  return world.w * v.s > vp.w + 1 || world.h * v.s > vp.h + 1;
}
