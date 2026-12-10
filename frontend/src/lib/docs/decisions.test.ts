import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

/*
 * ARCHITECTURE.md §9 keeps a decision index (D-number, title, status) and the table of decisions;
 * moved rows live in ARCHITECTURE_APPENDIX.md. This test keeps the three consistent and makes sure
 * every D-number cited anywhere in the repository exists. It reads the docs (the api container
 * cannot), so it lives with the frontend tests.
 */
const root = resolve(__dirname, "../../../..");
const read = (p: string) => readFileSync(resolve(root, p), "utf8");
const main = read("docs/ARCHITECTURE.md");
const appendix = read("docs/ARCHITECTURE_APPENDIX.md");

const indexPart = main.slice(main.indexOf("### Decision index"), main.indexOf("### Decisions"));
const index = [...indexPart.matchAll(/^\| D(\d+) \| (.*?) \| (.*?) \|$/gm)].map((m) => ({
  n: Number(m[1]),
  title: m[2],
  status: m[3],
}));
const rowNumbers = (text: string) => [...text.matchAll(/^\| D(\d+) \|/gm)].map((m) => Number(m[1]));
const tablePart = main.slice(main.indexOf("### Decisions"));
const mainRows = rowNumbers(tablePart);
const appendixRows = rowNumbers(appendix);
const indexed = new Set(index.map((e) => e.n));
const dupes = (list: number[]) => list.filter((n, i) => list.indexOf(n) !== i);

const trackedText = () =>
  execFileSync("git", ["ls-files", "-z"], { cwd: root, maxBuffer: 64 << 20 })
    .toString()
    .split("\0")
    .filter((f) => f && !/(lock\.json|\.lock|\.generated\.|\.(png|jpe?g|webp|gif|ico|woff2?|zip|pdf|svg)|\.tsbuildinfo)$/i.test(f));

describe("decision index", () => {
  it("has entries", () => expect(index.length).toBeGreaterThan(90));

  it("lists each D-number once", () => expect(dupes(index.map((e) => e.n))).toEqual([]));

  it("has one main-table row per D-number and no D-number twice in the appendix", () => {
    expect(dupes(mainRows)).toEqual([]);
    expect(dupes(appendixRows)).toEqual([]);
    expect([...mainRows].sort((a, b) => a - b)).toEqual([...indexed].sort((a, b) => a - b));
  });

  it("finds every indexed decision in the main file or the appendix", () => {
    const known = new Set([...mainRows, ...appendixRows]);
    expect([...indexed].filter((n) => !known.has(n))).toEqual([]);
  });

  it("gives every entry a status of the allowed kind", () => {
    for (const e of index) {
      expect(e.status, `D${e.n}`).toMatch(
        /^(Active( \(shortened; full text in appendix\))?|Carried: .+ \(appendix\)|Historical \(appendix\)|Superseded by D\d+ \(appendix\))$/,
      );
    }
  });

  it("keeps moved rows in the appendix and active rows out of it", () => {
    const inAppendix = new Set(appendixRows);
    for (const e of index) {
      const moved = e.status.includes("appendix");
      expect(inAppendix.has(e.n), `D${e.n}`).toBe(moved);
    }
  });

  it("points a superseding status at an existing decision", () => {
    for (const e of index) {
      const m = /^Superseded by D(\d+)/.exec(e.status);
      if (m) expect(indexed.has(Number(m[1])), `D${e.n} -> D${m[1]}`).toBe(true);
    }
  });

  it("leaves a stub (not a full row) in the main table for every moved row", () => {
    for (const e of index.filter((x) => /^(Carried|Historical|Superseded)/.test(x.status))) {
      expect(tablePart, `D${e.n}`).toMatch(new RegExp(`^\\| D${e.n} \\| → appendix\\. `, "m"));
    }
  });
});

describe("cited D-numbers", () => {
  it("all exist in the index", () => {
    const missing: string[] = [];
    for (const file of trackedText()) {
      let text: string;
      try {
        text = read(file);
      } catch {
        continue;
      }
      if (text.includes("\0")) continue;
      for (const m of text.matchAll(/(?<![\w-])D(\d{1,3})(?![\w])/g)) {
        if (!indexed.has(Number(m[1]))) missing.push(`${file}: D${m[1]}`);
      }
    }
    expect([...new Set(missing)]).toEqual([]);
  });
});
