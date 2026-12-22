import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { buildOutline, headingLevelIssues, threadRails, type OutlineSection } from "./outline";

const h = (id: string, level?: number): OutlineSection => ({
  id,
  type: "prose",
  heading: id.toUpperCase(),
  heading_level: level,
});
const plain = (id: string): OutlineSection => ({ id, type: "prose", heading: null });
const callout = (id: string): OutlineSection => ({ id, type: "callout", heading: "Note" });

const shape = (tree: ReturnType<typeof buildOutline>["tree"]): unknown =>
  tree.map((n) => (n.children.length ? [n.id, shape(n.children)] : n.id));

describe("buildOutline (D113)", () => {
  it("has no headings for a document without any", () => {
    const o = buildOutline([plain("a"), callout("b")]);
    expect(o.tree).toEqual([]);
    expect(o.above).toEqual({ a: [], b: [] });
  });

  it("keeps a document of level 1 headings flat, as before", () => {
    const o = buildOutline([h("a"), plain("x"), h("b"), h("c", 1)]);
    expect(shape(o.tree)).toEqual(["a", "b", "c"]);
    expect(o.owns).toEqual({ a: ["x"], b: [], c: [] });
  });

  it("nests level 2 under 1 and level 3 under 2, and goes back up any number of levels", () => {
    const o = buildOutline([h("a"), h("b", 2), h("c", 3), plain("x"), h("d", 2), h("e", 1), h("f", 2)]);
    expect(shape(o.tree)).toEqual([
      ["a", [["b", ["c"]], "d"]],
      ["e", ["f"]],
    ]);
    expect(o.above).toMatchObject({ a: [], b: ["a"], c: ["a", "b"], x: ["a", "b", "c"], d: ["a"], e: [], f: ["e"] });
    expect(o.owns.a).toEqual(["b", "c", "x", "d"]);
    expect(o.owns.b).toEqual(["c", "x"]);
    expect(o.owns.c).toEqual(["x"]);
  });

  it("puts untitled sections and callouts under the heading above, never as headings", () => {
    const o = buildOutline([plain("intro"), h("a"), callout("n"), plain("p"), h("b", 2), callout("m")]);
    expect(o.headings.map((x) => x.id)).toEqual(["a", "b"]);
    expect(o.above).toMatchObject({ intro: [], n: ["a"], p: ["a"], m: ["a", "b"] });
  });

  it("reads a missing, blank or odd level as 1 and a blank heading as none", () => {
    const o = buildOutline([h("a", undefined), { id: "b", type: "prose", heading: "  ", heading_level: 2 }, h("c", 7)]);
    expect(o.headings.map((x) => [x.id, x.level])).toEqual([
      ["a", 1],
      ["c", 1],
    ]);
  });
});

describe("threadRails (D113)", () => {
  const list = [plain("intro"), h("a"), h("b", 2), h("c", 3), plain("x"), h("d"), h("e", 2), h("f", 3), h("g", 3)];
  const outline = buildOutline(list);
  const rails = (folded: string[] = []) =>
    threadRails(list, outline, {
      isFolded: (id) => folded.includes(id),
      isHidden: (id) => outline.above[id].some((a) => folded.includes(a)),
    }).map((r) => [r.id, r.depth, r.from, r.to, r.rank]);

  it("spans each heading's range, and steps down the feet of headings that end together, innermost first", () => {
    expect(rails()).toEqual([
      ["a", 1, 2, 6, 2],
      ["b", 2, 3, 6, 1],
      ["c", 3, 4, 6, 0],
      ["d", 1, 6, 10, 2],
      ["e", 2, 7, 10, 1],
      ["f", 3, 8, 9, 0],
      ["g", 3, 9, 10, 0],
    ]);
  });

  it("gives a folded heading and everything in it no rail, and no step for a foot that is not there", () => {
    expect(rails(["b", "g"])).toEqual([
      ["a", 1, 2, 6, 0],
      ["d", 1, 6, 10, 1],
      ["e", 2, 7, 10, 0],
      ["f", 3, 8, 9, 0],
    ]);
  });
});

/* D113 parity: the same cases Go's TestHeadingLevelRules reads, with the same issues. */
describe("heading level rules match the backend", () => {
  const cases: {
    name: string;
    sections: { type: string; heading: string | null; heading_level?: unknown }[];
    issues: string[];
  }[] = JSON.parse(
    readFileSync(
      resolve(__dirname, "../../../../backend/contracts/documents/fixtures/heading-levels.cases.json"),
      "utf8",
    ),
  );
  it.each(cases.map((c) => [c.name, c]))("%s", (_name, c) => {
    expect(headingLevelIssues(c.sections).map((i) => `${i.path} ${i.code}`)).toEqual(c.issues);
  });
});
