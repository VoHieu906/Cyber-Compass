import fs from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";
import { CLEAR, geometry, OPEN, PORT, problems, segments } from "./layer-stack-geometry";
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
    // A line with a band in the way goes round it through a gutter: two horizontal segments in gaps (A1 sits under
    // its band's name, so the line also steps aside inside band A to reach it).
    const around = route("d2", "a1");
    const inBands = (y: number) => g.bands.some((b) => y > b.y && y < b.y + b.h);
    expect(segments(around.pts).filter(([p, q]) => p[1] === q[1] && !inBands(p[1]))).toHaveLength(2);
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
    // 956 since review 5 (spacing +30 %, chips +10 %, lines end on their chips); 1006 since review 6 (C and E are
    // wider to hold their open label, and their fill reaches the drawing's edge, closing the outer gutter in their row).
    expect(draw(rina).g.detour).toBeLessThanOrEqual(1006);
  });

  it("runs an open side's fill to the drawing's edge with its label inside the band (review 6)", () => {
    for (const [, d, maxWidth] of [
      ["RINA", rina, undefined],
      ["RINA", rina, 320],
    ] as const) {
      const { layout, g } = draw(d, maxWidth);
      const c = g.bands.find((b) => b.key === "c")!;
      const e = g.bands.find((b) => b.key === "e")!;
      expect(c.x).toBe(0);
      expect(e.x + e.w).toBe(g.w);
      // The body (where chips and the header sit) stays in its scope column.
      expect(c.body.x).toBeGreaterThan(0);
      expect(e.body.x + e.body.w).toBeLessThan(g.w);
      // A chevron at the fill's open end; the label inside the body, clear of the outline around the scope column.
      expect(c.opens).toEqual([
        expect.objectContaining({ side: "start", x: c.x + OPEN.margin, w: OPEN.chevron }),
        expect.objectContaining({ side: "start", text: "to neighbour network" }),
      ]);
      expect(e.opens).toEqual([
        expect.objectContaining({ side: "end", x: e.x + e.w - OPEN.margin - OPEN.chevron, w: OPEN.chevron }),
        expect.objectContaining({ side: "end", text: "continues outside" }),
      ]);
      for (const b of [c, e])
        for (const o of b.opens) {
          const within = o.text ? b.body : b;
          expect(o.x).toBeGreaterThanOrEqual(within.x);
          expect(o.x + o.w).toBeLessThanOrEqual(within.x + within.w);
          expect(o.y + o.h).toBeLessThanOrEqual(b.y + b.h);
          // No line crosses it (problems() checks band text).
          expect(b.texts).toContainEqual({ x: o.x, y: o.y, w: o.w, h: o.h });
        }
      expect(problems(layout, g)).toEqual([]);
    }
  });

  it("keeps every line off the header strip of a band it neither starts nor ends in (review 6)", () => {
    const { layout, g } = draw(rina);
    const f1 = g.routes.find((r) => layout.connectors[r.index].from.item === "f1")!;
    const a = g.bands.find((b) => b.key === "a")!;
    // A line moved onto A's header strip, between its name and its depth, is reported.
    const y = a.header.y + a.header.h / 2;
    const moved = {
      ...f1,
      pts: [...f1.pts, [a.header.x + a.header.w / 2 - 20, y], [a.header.x + a.header.w / 2 + 20, y]] as typeof f1.pts,
    };
    const off = { ...g, routes: g.routes.map((r) => (r === f1 ? moved : r)) };
    expect(problems(layout, off).some((p) => p.includes("crosses the header of a"))).toBe(true);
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

  it.each([["RINA", rina] as const, ...lessons])("starts and ends every item line on its chip in %s", (_, d) => {
    const { layout, g } = draw(d);
    let ends = 0;
    for (const r of g.routes) {
      const c = layout.connectors[r.index];
      const fromTop = g.bands.find((b) => b.key === c.from.layer)!.y <= g.bands.find((b) => b.key === c.to.layer)!.y;
      const [first, last] = [r.pts[0], r.pts[r.pts.length - 1]];
      const pairs = [
        { e: fromTop ? c.from : c.to, p: first, head: fromTop ? ["start", "both"] : ["end", "both"] },
        { e: fromTop ? c.to : c.from, p: last, head: fromTop ? ["end", "both"] : ["start", "both"] },
      ];
      const level = g.bands.find((b) => b.key === c.from.layer)!.y === g.bands.find((b) => b.key === c.to.layer)!.y;
      for (const [n, { e, p, head }] of pairs.entries()) {
        if (!e.item) continue;
        ends++;
        const chip = g.chips.find((x) => x.layer === e.layer && x.item === e.item)!;
        // Signed: the upper end below its chip's bottom edge, the lower end above its top edge (level: both bottoms).
        const gap = n === 1 && !level ? chip.y - p[1] : p[1] - (chip.y + chip.h);
        expect(p[0]).toBeGreaterThanOrEqual(chip.x);
        expect(p[0]).toBeLessThanOrEqual(chip.x + chip.w);
        // A plain end is on the chip's border; an arrow's tip stops 2 px short (the owner allows 2 to 3).
        expect(gap).toBe(head.includes(c.arrow) ? PORT.tip : 0);
      }
      // No line crosses a chip that is not one of its ends (problems() also checks it, with the header text).
      for (const chip of g.chips)
        if (
          !(chip.item === c.from.item && chip.layer === c.from.layer) &&
          !(chip.item === c.to.item && chip.layer === c.to.layer)
        )
          for (const [a, b] of segments(r.pts))
            expect(
              a[0] === b[0]
                ? a[0] > chip.x &&
                    a[0] < chip.x + chip.w &&
                    Math.max(a[1], b[1]) > chip.y &&
                    Math.min(a[1], b[1]) < chip.y + chip.h
                : a[1] > chip.y &&
                    a[1] < chip.y + chip.h &&
                    Math.max(a[0], b[0]) > chip.x &&
                    Math.min(a[0], b[0]) < chip.x + chip.w,
            ).toBe(false);
    }
    expect(ends).toBeGreaterThan(0);
  });

  it("spreads the lines on one chip edge at least 10 px apart", () => {
    const { g } = draw(rina);
    const at = new Map<string, number[]>();
    for (const r of g.routes)
      for (const p of [r.pts[0], r.pts[r.pts.length - 1]]) {
        const chip = g.chips.find(
          (c) =>
            p[0] >= c.x &&
            p[0] <= c.x + c.w &&
            (Math.abs(p[1] - c.y) <= PORT.tip || Math.abs(p[1] - c.y - c.h) <= PORT.tip),
        );
        if (!chip) continue;
        const k = `${chip.layer}/${chip.item}/${Math.abs(p[1] - chip.y) <= PORT.tip ? "t" : "b"}`;
        at.set(k, [...(at.get(k) ?? []), p[0]]);
      }
    const d1 = at.get("d/d1/b")!;
    expect(d1.length).toBe(2);
    for (const xs of at.values()) {
      xs.sort((m, n) => m - n);
      for (let i = 1; i < xs.length; i++) expect(xs[i] - xs[i - 1]).toBeGreaterThanOrEqual(PORT.apart);
    }
  });

  it("widens a short chip so many lines still land on it apart", () => {
    const tops = ["t1", "t2", "t3", "t4", "t5", "t6"];
    const d = layerStackSchema.parse({
      layers: [
        { id: "top", name: "Top", description: "Six items.", items: tops.map((id) => ({ id, label: id })) },
        { id: "low", name: "Low", description: "One short item.", items: [{ id: "x", label: "x" }] },
      ],
      links: tops.map((from) => ({ from, to: "x", style: "solid", arrow: "end" })),
    });
    const { layout, g } = draw(d);
    expect(problems(layout, g)).toEqual([]);
    const x = g.chips.find((c) => c.item === "x")!;
    expect(x.w).toBeGreaterThanOrEqual((tops.length + 1) * CLEAR.parallel);
  });

  it("finds the clearance problems it promises to avoid", () => {
    const { layout, g } = draw(rina);
    const [a, b] = g.routes.filter((r) => r.pts.length === 2);
    const near = { ...b, pts: b.pts.map(([, y]) => [a.pts[0][0] + CLEAR.parallel - 1, y]) as typeof b.pts };
    const broken = { ...g, routes: g.routes.map((r) => (r === b ? near : r)) };
    expect(problems(layout, broken).some((p) => p.includes("apart"))).toBe(true);
    // A line that stops at its band's edge instead of on its chip.
    const f1 = g.routes.find((r) => layout.connectors[r.index].from.item === "f1" && r.pts.length === 2)!;
    const short = { ...f1, pts: [f1.pts[0], [f1.pts[1][0], f1.pts[1][1] - 40]] as typeof f1.pts };
    const off = { ...g, routes: g.routes.map((r) => (r === f1 ? short : r)) };
    expect(problems(layout, off).some((p) => p.includes("ends"))).toBe(true);
  });
});
