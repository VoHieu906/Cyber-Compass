import fs from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";
import { CLEAR, geometry, problems, segments } from "./layer-stack-geometry";
import { layoutLayerStack } from "./layer-stack-layout";
import { layerStackSchema, type LayerStack } from "./schemas";

const fixtures = path.resolve(__dirname, "../../../../../backend/contracts/blocks/fixtures");
const read = (f: string) => JSON.parse(fs.readFileSync(path.join(fixtures, f), "utf8"));
const rina: LayerStack = layerStackSchema.parse(
  (read("layer-stack.valid.json") as { scopes?: unknown }[]).find((p) => p.scopes),
);
const lessons = Object.entries(read("layer-stack.lessons.json") as Record<string, unknown>).map(
  ([slug, p]) => [slug, layerStackSchema.parse(p)] as const,
);
const opts = { depthText: (n: number) => `depth ${n}` };
const draw = (d: LayerStack, maxWidth?: number) => {
  const layout = layoutLayerStack(d);
  return { layout, g: geometry(layout, { ...opts, maxWidth }) };
};

describe("layer-stack geometry (D106)", () => {
  it.each([["RINA", rina] as const, ...lessons])("keeps every clearance in %s", (_, d) => {
    const { layout, g } = draw(d);
    expect(problems(layout, g)).toEqual([]);
  });

  it("keeps the clearances in a narrow stage too", () => {
    for (const [, d] of lessons) {
      const { layout, g } = draw(d, 320);
      expect(problems(layout, g)).toEqual([]);
    }
  });

  it("draws an item and what it uses in one column as one straight segment", () => {
    const { layout, g } = draw(rina);
    const route = (from: string, to: string) =>
      g.routes.find((r) => layout.connectors[r.index].from.item === from && layout.connectors[r.index].to.item === to)!;
    for (const [a, b] of [
      ["f1", "d2"],
      ["f2", "d3"],
      ["d1", "a2"],
    ])
      expect(route(a, b).pts).toHaveLength(2);
    // A line with a band in the way goes round it through a gutter: two horizontal segments, both in gaps.
    const around = route("d2", "a1");
    expect(segments(around.pts).filter(([p, q]) => p[1] === q[1])).toHaveLength(2);
  });

  it("draws one connector per relation, a link replacing the derived line", () => {
    const { layout, g } = draw(rina);
    const pairs = g.routes.map((r) => {
      const c = layout.connectors[r.index];
      return [c.from.item, c.to.item].sort().join("+");
    });
    expect(new Set(pairs).size).toBe(pairs.length);
    const f1d2 = layout.connectors.find((c) => c.from.item === "f1" && c.to.item === "d2")!;
    expect(f1d2).toMatchObject({ style: "dashed", label: "flow allocation", uses: true, link: 1 });
  });

  it("keeps detours short (a regression number for RINA)", () => {
    // The sum of every line's length beyond its shortest right-angled path, at 100 %. Lower is better: a change
    // that raises it routes some line the long way round.
    // 988 since chips are sized per character class (wider capitals and digits: no label is cut off).
    expect(draw(rina).g.detour).toBeLessThanOrEqual(988);
  });

  it("centres each item in its scope column and snaps every coordinate to a whole pixel", () => {
    const { g } = draw(rina);
    const col = (x: number) => g.columns.findIndex((c) => x >= c.x && x <= c.x + c.w);
    for (const chip of g.chips.filter((c) => ["c1", "a1", "d2", "f1"].includes(c.item))) {
      const c = g.columns[col(chip.x)];
      expect(Math.abs(chip.x + chip.w / 2 - (c.x + c.w / 2))).toBeLessThanOrEqual(1);
    }
    for (const o of g.outlines) for (const v of Object.values(o.rect)) expect(Number.isInteger(v)).toBe(true);
    for (const r of g.routes) for (const p of r.pts) expect(p.every(Number.isInteger)).toBe(true);
  });

  it("frames a shared point on exactly its column and its two bands, the same inset on every side", () => {
    const { layout, g } = draw(rina);
    for (const o of g.outlines) {
      const ov = layout.overlaps[o.index];
      const c = g.columns[layout.scopes.findIndex((s) => s.id === ov.at)];
      const pair = ov.layers.map((k) => g.bands.find((b) => b.key === k)!);
      const top = Math.min(...pair.map((b) => b.y));
      const bottom = Math.max(...pair.map((b) => b.y + b.h));
      const inset = c.x - o.rect.x;
      expect(inset).toBeGreaterThan(0);
      expect(o.rect.x + o.rect.w - (c.x + c.w)).toBe(inset);
      expect(top - o.rect.y).toBe(inset);
      expect(o.rect.y + o.rect.h - bottom).toBe(inset);
    }
  });

  it("finds the clearance problems it promises to avoid", () => {
    const { layout, g } = draw(rina);
    const [a, b] = g.routes.filter((r) => r.pts.length === 2);
    const near = { ...b, pts: b.pts.map(([, y]) => [a.pts[0][0] + CLEAR.parallel - 1, y]) as typeof b.pts };
    const broken = { ...g, routes: g.routes.map((r) => (r === b ? near : r)) };
    expect(problems(layout, broken).some((p) => p.includes("apart"))).toBe(true);
  });
});
