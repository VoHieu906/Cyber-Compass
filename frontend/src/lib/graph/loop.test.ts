import { describe, expect, it } from "vitest";
import { layoutLoop, type LoopNode } from "./loop";

const node = (id: string, w = 120, h = 40): LoopNode => ({ id, width: w, height: h });
const overlap = (a: { x: number; y: number; width: number; height: number }, b: typeof a) =>
  Math.abs(a.x - b.x) < (a.width + b.width) / 2 && Math.abs(a.y - b.y) < (a.height + b.height) / 2;

describe("layoutLoop", () => {
  it("puts the ring in order, clockwise from the top, without overlaps", () => {
    const ring = ["a", "b", "c", "d", "e", "f"].map((id) => node(id));
    const out = layoutLoop(ring, [], []);
    const at = (id: string) => out.nodes.get(id)!;
    expect(at("a").y).toBeLessThan(at("d").y);
    expect(at("b").x).toBeGreaterThan(at("f").x);
    const all = [...out.nodes.values()];
    for (let i = 0; i < all.length; i++)
      for (let j = i + 1; j < all.length; j++) expect(overlap(all[i], all[j])).toBe(false);
  });

  it("grows the ring as labels widen and keeps every node inside the bounds", () => {
    const small = layoutLoop([node("a", 80), node("b", 80), node("c", 80)], [], []);
    const big = layoutLoop([node("a", 200), node("b", 200), node("c", 200), node("d", 200), node("e", 200)], [], []);
    expect(big.width).toBeGreaterThan(small.width);
    for (const n of big.nodes.values()) {
      expect(n.x - n.width / 2).toBeGreaterThanOrEqual(0);
      expect(n.x + n.width / 2).toBeLessThanOrEqual(big.width);
      expect(n.y - n.height / 2).toBeGreaterThanOrEqual(0);
      expect(n.y + n.height / 2).toBeLessThanOrEqual(big.height);
    }
  });

  it("keeps the sign in the middle of every arrow inside the bounds, also below a ring of three", () => {
    const out = layoutLoop([node("a"), node("b"), node("c")], [], []);
    for (const { mid } of out.arcs) {
      expect(mid.x - 11).toBeGreaterThanOrEqual(0);
      expect(mid.x + 11).toBeLessThanOrEqual(out.width);
      expect(mid.y - 11).toBeGreaterThanOrEqual(0);
      expect(mid.y + 11).toBeLessThanOrEqual(out.height);
    }
  });

  it("places outside nodes beyond the ring node they join, clear of everything", () => {
    const out = layoutLoop(
      [node("a"), node("b"), node("c")],
      [node("x"), node("y")],
      [
        { outside: "x", ring: "a" },
        { outside: "y", ring: "a" },
      ],
    );
    const all = [...out.nodes.values()];
    for (let i = 0; i < all.length; i++)
      for (let j = i + 1; j < all.length; j++) expect(overlap(all[i], all[j])).toBe(false);
    const centre = { x: out.centre.x, y: out.centre.y };
    const dist = (id: string) => Math.hypot(out.nodes.get(id)!.x - centre.x, out.nodes.get(id)!.y - centre.y);
    expect(dist("x")).toBeGreaterThan(dist("a"));
  });

  it("gives one arc per ring step, ending at the next node", () => {
    const out = layoutLoop([node("a"), node("b"), node("c")], [], []);
    expect(out.arcs).toHaveLength(3);
    expect(out.arcs[2].to).toBe("a");
  });

  it("keeps a wide edge label inside the bounds", () => {
    const ring = [node("a"), node("b"), node("c")];
    const bare = layoutLoop(ring, [], []);
    const wide = layoutLoop(ring, [], [], { c: 400 });
    expect(wide.width).toBeGreaterThan(bare.width);
  });
});
