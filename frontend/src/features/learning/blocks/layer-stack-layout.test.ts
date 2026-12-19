import { describe, expect, it } from "vitest";
import valid from "../../../../../backend/contracts/blocks/fixtures/layer-stack.valid.json";
import memory from "../../../../../backend/internal/content/blocks/testdata/upgrade/memory-hierarchy.layer-stack.json";
import { isPlainStack, layoutLayerStack } from "./layer-stack-layout";
import { layerStackSchema, type LayerStack } from "./schemas";

const parse = (p: unknown) => layerStackSchema.parse(p) as LayerStack;
const rina = parse(valid.find((p) => "scopes" in p));

describe("layoutLayerStack: the RINA fixture (owner's picture, 2026-12-18)", () => {
  const l = layoutLayerStack(rina);

  it("gives depth 1 to layers that use nothing and 1 + the deepest used layer otherwise", () => {
    const depth = Object.fromEntries(l.layers.map((x) => [x.key, x.depth]));
    expect(depth).toEqual({ f: 3, d: 2, c: 1, e: 1, a: 1, b: 1 });
    expect(l.depthMax).toBe(3);
  });

  it("puts the deepest layer on top, and layers of one depth in lanes that never share a scope", () => {
    expect(l.rows.map((r) => r.map((x) => x.key))).toEqual([["f"], ["d"], ["c", "e"], ["a"], ["b"]]);
    const span = Object.fromEntries(l.layers.map((x) => [x.key, x.cols]));
    expect(span).toMatchObject({ a: [0, 1], b: [1, 2], c: [0, 0], e: [2, 2], d: [0, 2], f: [0, 2] });
  });

  it("finds the overlaps where a layer above uses two layers at one scope, and keeps the author's words", () => {
    const found = l.overlaps.map((o) => `${o.layers.join("+")}@${o.at}${o.via ? ` via ${o.via}` : ""}`).sort();
    expect(found).toEqual(["a+b@core via d", "c+d@edge-1 via f", "d+e@edge-2 via f"]);
    const ab = l.overlaps.find((o) => o.at === "core")!;
    expect(ab.label).toBe("Relay point");
  });

  it("wires each item to the items at its scope in the layers it uses, coloured by the lower item", () => {
    const wires = l.connectors.map((c) => `${c.from.item}>${c.to.item}`).sort();
    expect(wires).toEqual(["d1>a2", "d1>b1", "d2>a1", "d3>b2", "f1>c1", "f1>d2", "f2>d3", "f2>e1"].sort());
    expect(l.connectors.find((c) => c.to.item === "b1")!.color).toBe("k1"); // relay is k1, B1 is a link-kind IPC process
  });

  it("marks an item whose kind appears lower with the number of depths below that hold it", () => {
    expect(l.repeats.get("f/f1")?.count).toBe(2);
    expect(l.repeats.get("d/d2")?.count).toBe(1);
    expect(l.repeats.get("a/a1")).toBeUndefined();
    expect(l.repeats.get("f/f1")?.same.map((s) => s.item)).toContain("c1");
  });

  it("reaches every layer a layer uses, transitively", () => {
    expect([...l.reach("f")].sort()).toEqual(["a", "b", "c", "d", "e", "f"]);
    expect([...l.reach("d")].sort()).toEqual(["a", "b", "d"]);
    expect([...l.reach("a")]).toEqual(["a"]);
  });
});

describe("layoutLayerStack: a converted zoom block", () => {
  const l = layoutLayerStack(parse(memory));

  it("stacks the outer level on top and wires its focus item down to the whole band below", () => {
    expect(l.rows.map((r) => r[0].key)).toEqual(["level-1", "level-2", "level-3", "level-4"]);
    expect(l.connectors.map((c) => `${c.from.layer}/${c.from.item}>${c.to.layer}/${c.to.item ?? "*"}`)).toEqual([
      "level-1/core>level-2/*",
      "level-2/set25>level-3/*",
      "level-3/w1>level-4/*",
    ]);
    expect(l.overlaps).toEqual([]);
  });

  it("colours the line from the focus item like that item, so the part a layer opens is linked to the layer below", () => {
    const kinded = structuredClone(memory) as typeof memory & { item_kinds?: unknown };
    kinded.item_kinds = [{ id: "path", label: "On the path to the byte", shape: "diamond", color: "k1" }];
    (kinded.layers[0].items[0] as Record<string, unknown>).kind = "path";
    const k = layoutLayerStack(parse(kinded));
    expect(k.connectors.map((c) => c.color)).toEqual(["k1", undefined, undefined]);
  });
});

describe("isPlainStack", () => {
  it("is true for a layer-stack as it was before F20 and false once anything recursive is used", () => {
    expect(isPlainStack(parse(valid[0]))).toBe(true);
    expect(isPlainStack(parse(valid[1]))).toBe(true);
    expect(isPlainStack(rina)).toBe(false);
    expect(isPlainStack(parse(memory))).toBe(false);
  });

  it("keeps the array order as the visual order when every layer has depth 1", () => {
    const l = layoutLayerStack(parse(valid[0]));
    expect(l.rows.map((r) => r.map((x) => x.index))).toEqual([[0], [1]]);
  });
});

describe("layoutLayerStack: links (D107)", () => {
  it("keeps two links between the same items in opposite directions; only a derived line is replaced", () => {
    const both = parse({
      ...rina,
      links: [
        { from: "f1", to: "c1", style: "dashed", arrow: "end", label: "down" },
        { from: "c1", to: "f1", style: "dotted", arrow: "end", label: "up" },
      ],
    });
    const mine = layoutLayerStack(both).connectors.filter((c) => c.link !== undefined);
    expect(mine.map((c) => c.label)).toEqual(["down", "up"]);
    // f1 → c1 is also a derived line, which the first link replaces; the second is a line of its own.
    expect(mine.map((c) => c.uses)).toEqual([true, false]);
  });
});
