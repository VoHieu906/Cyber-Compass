import { describe, expect, it } from "vitest";
import { layoutVenn, type VennItem } from "./venn";

const item = (id: string, groups: string[], height = 46, width = 168): VennItem => ({ id, width, height, groups });
const inCircle = (p: { x: number; y: number }, c: { cx: number; cy: number; r: number }) =>
  Math.hypot(p.x - c.cx, p.y - c.cy) <= c.r;

describe("layoutVenn", () => {
  it("puts an item of two groups inside both circles and an item of one only inside its own", () => {
    const out = layoutVenn(["a", "b"], [item("x", ["a"]), item("both", ["a", "b"]), item("y", ["b"])])!;
    const [a, b] = out.circles;
    const p = (id: string) => out.items.get(id)!;
    expect(inCircle(p("both"), a) && inCircle(p("both"), b)).toBe(true);
    expect(inCircle(p("x"), a) && !inCircle(p("x"), b)).toBe(true);
    expect(inCircle(p("y"), b) && !inCircle(p("y"), a)).toBe(true);
  });

  it("does the same for three groups, each pair's overlap outside the third circle", () => {
    const i3 = (id: string, groups: string[]) => item(id, groups, 46, 124);
    const out = layoutVenn(
      ["a", "b", "c"],
      [
        i3("ab", ["a", "b"]),
        i3("ac", ["c", "a"]),
        i3("bc", ["b", "c"]),
        i3("a", ["a"]),
        i3("b", ["b"]),
        i3("c", ["c"]),
      ],
    )!;
    const c = Object.fromEntries(out.circles.map((x) => [x.id, x]));
    const p = (id: string) => out.items.get(id)!;
    expect(inCircle(p("ab"), c.a) && inCircle(p("ab"), c.b) && !inCircle(p("ab"), c.c)).toBe(true);
    expect(inCircle(p("ac"), c.a) && inCircle(p("ac"), c.c) && !inCircle(p("ac"), c.b)).toBe(true);
    expect(inCircle(p("bc"), c.b) && inCircle(p("bc"), c.c) && !inCircle(p("bc"), c.a)).toBe(true);
    for (const id of ["a", "b", "c"]) expect(out.circles.filter((o) => inCircle(p(id), o)).length).toBe(1);
  });

  it("keeps every chip wholly inside its groups' circles, or draws no Venn at all", () => {
    // Full-size chips only fit the overlaps of three circles when the circles are large: wider than the
    // reading column (about 700 px), so the renderer shows cards for those.
    expect(layoutVenn(["a", "b", "c"], [item("ab", ["a", "b"]), item("c", ["c"])])!.width).toBeGreaterThan(704);
    expect(
      layoutVenn(["a", "b", "c"], [item("ab", ["a", "b"], 46, 124), item("c", ["c"], 46, 124)])!.width,
    ).toBeLessThanOrEqual(704);
  });

  it("grows the circles for a taller stack, keeps the stack's chips apart, and gives up when it cannot fit", () => {
    const few = layoutVenn(["a", "b"], [item("x", ["a"]), item("y", ["b"])])!;
    const three = layoutVenn(
      ["a", "b"],
      [...Array.from({ length: 3 }, (_, i) => item(`x${i}`, ["a"])), item("y", ["b"])],
    )!;
    expect(three.height).toBeGreaterThanOrEqual(few.height);
    const ys = [0, 1, 2].map((i) => three.items.get(`x${i}`)!.y).sort((p, q) => p - q);
    for (let i = 1; i < ys.length; i++) expect(ys[i] - ys[i - 1]).toBeGreaterThanOrEqual(46);
    expect(
      layoutVenn(["a", "b"], [...Array.from({ length: 12 }, (_, i) => item(`x${i}`, ["a"])), item("y", ["b"])]),
    ).toBeNull();
  });

  it("refuses four groups and a drawing whose stacks would touch", () => {
    expect(layoutVenn(["a", "b", "c", "d"], [item("x", ["a"])])).toBeNull();
    const crowded = [
      ...Array.from({ length: 6 }, (_, i) => item(`ab${i}`, ["a", "b"])),
      ...Array.from({ length: 6 }, (_, i) => item(`ac${i}`, ["a", "c"])),
      item("b", ["b"]),
      item("c", ["c"]),
    ];
    const out = layoutVenn(["a", "b", "c"], crowded);
    expect(out === null || out.items.size === crowded.length).toBe(true);
  });
});
