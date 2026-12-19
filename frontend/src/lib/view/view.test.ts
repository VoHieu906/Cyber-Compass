import { describe, expect, it } from "vitest";
import { clampPan, fitView, overflows, zoomAt, ZOOM } from "./pan-zoom";
import { placePopover } from "./popover";

describe("pan and zoom (D106)", () => {
  it("keeps the point under the cursor fixed when zooming", () => {
    const v = { s: 1, x: 40, y: 10 };
    const px = 300;
    const py = 200;
    const world = { x: (px - v.x) / v.s, y: (py - v.y) / v.s };
    const z = zoomAt(v, 1.25, px, py);
    expect(z.s).toBe(1.25);
    expect(z.x + world.x * z.s).toBeCloseTo(px);
    expect(z.y + world.y * z.s).toBeCloseTo(py);
  });

  it("stays between 50 % and 250 %", () => {
    expect(zoomAt({ s: 2.4, x: 0, y: 0 }, 2, 0, 0).s).toBe(ZOOM.max);
    expect(zoomAt({ s: 0.6, x: 0, y: 0 }, 0.5, 0, 0).s).toBe(ZOOM.min);
  });

  it("fits the width, centred, capped at 100 %", () => {
    const v = fitView({ w: 600, h: 400 }, { w: 800, h: 500 }, 0.94, 1);
    expect(v.s).toBe(1);
    expect(v.x).toBe(100);
  });

  it("scales a wide drawing down to fit, but never below the body-text floor", () => {
    expect(fitView({ w: 800, h: 400 }, { w: 760, h: 500 }, 0.9, 1).s).toBeCloseTo(0.95);
    const phone = fitView({ w: 660, h: 900 }, { w: 340, h: 900 }, 16 / 17, 1);
    expect(phone.s).toBeCloseTo(16 / 17);
    // Starts at the left edge; the rest is reached by panning.
    expect(phone.x).toBe(0);
    expect(overflows(phone, { w: 660, h: 900 }, { w: 340, h: 900 })).toBe(true);
  });

  it("never pans the drawing out of view", () => {
    const world = { w: 1000, h: 300 };
    const vp = { w: 400, h: 300 };
    expect(clampPan({ s: 1, x: 200, y: 0 }, world, vp).x).toBe(0);
    expect(clampPan({ s: 1, x: -900, y: 0 }, world, vp).x).toBe(-600);
  });
});

describe("popover placement (D106)", () => {
  const bounds = { x: 0, y: 0, w: 1280, h: 900 };
  const size = { w: 280, h: 160 };

  it("goes right of its anchor when there is room", () => {
    const p = placePopover({ x: 100, y: 300, w: 60, h: 30 }, size, bounds);
    expect(p.side).toBe("right");
    expect(p.x).toBe(172);
  });

  it("goes left at the right edge, then top, then bottom", () => {
    expect(placePopover({ x: 1150, y: 300, w: 60, h: 30 }, size, bounds).side).toBe("left");
    const narrow = { x: 0, y: 0, w: 375, h: 812 };
    expect(placePopover({ x: 150, y: 400, w: 60, h: 30 }, size, narrow).side).toBe("top");
    expect(placePopover({ x: 150, y: 40, w: 60, h: 30 }, size, narrow).side).toBe("bottom");
  });

  it("never covers the anchor's own labels, and stays inside the bounds", () => {
    const anchor = { x: 100, y: 300, w: 60, h: 30 };
    const label = { x: 170, y: 290, w: 120, h: 20 };
    const p = placePopover(anchor, size, bounds, [label]);
    expect(p.side).not.toBe("right");
    const r = { ...p, ...size };
    expect(r.x + r.w <= label.x || r.x >= label.x + label.w || r.y + r.h <= label.y || r.y >= label.y + label.h).toBe(
      true,
    );
    for (const a of [
      { x: 0, y: 0, w: 10, h: 10 },
      { x: 1270, y: 890, w: 10, h: 10 },
    ]) {
      const q = placePopover(a, size, bounds);
      expect(q.x).toBeGreaterThanOrEqual(8);
      expect(q.y).toBeGreaterThanOrEqual(8);
      expect(q.x + size.w).toBeLessThanOrEqual(1272);
      expect(q.y + size.h).toBeLessThanOrEqual(892);
    }
  });

  it("points its arrow at the anchor", () => {
    const p = placePopover({ x: 100, y: 300, w: 60, h: 30 }, size, bounds);
    expect(p.y + p.arrow).toBe(315);
  });
});
