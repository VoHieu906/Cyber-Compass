// @vitest-environment node
import { readdirSync } from "node:fs";

import { describe, expect, it } from "vitest";

import { loadToolOptions, TOOL_LOADERS } from "./index";
import type { Opt } from "./types";

/**
 * Structure only. Whether a sentence is *true* comes from the tool's own page (the url in each tool file)
 * and from review; no test can check that.
 */
const NAME = /^(-[A-Za-z0-9]$|-[A-Za-z][A-Za-z0-9_+-]*[=,]?$|--[A-Za-z][A-Za-z0-9_-]*$)/;

function check(where: string, opts: readonly Opt[]) {
  const seen = new Set<string>();
  for (const opt of opts) {
    expect(opt.names.length, `${where}: names`).toBeGreaterThan(0);
    for (const n of opt.names) {
      expect(n, `${where}: ${n}`).toMatch(NAME);
      expect(seen.has(n), `${where}: duplicate ${n}`).toBe(false);
      seen.add(n);
    }
    expect(opt.text.en.trim(), `${where}: ${opt.names[0]} has a sentence`).not.toBe("");
    expect(opt.text.en.length, `${where}: ${opt.names[0]} is one sentence, not a page`).toBeLessThan(400);
    if (opt.value) expect(["required", "optional"]).toContain(opt.value);
  }
}

describe("option dictionaries", () => {
  for (const name of Object.keys(TOOL_LOADERS)) {
    it(`${name}: structure`, async () => {
      const t = (await loadToolOptions([name], "all"))(name)!;
      expect(t, `${name} loads`).toBeDefined();
      expect(t.url).toMatch(/^https:\/\//);
      expect(t.label.trim()).not.toBe("");
      check(name, t.options);
      for (const [k, v] of Object.entries(t.sub ?? {})) check(`${name} ${k}`, v);
      if (typeof t.bare === "object")
        for (const b of t.bare) expect(b.names.every((n: string) => /^[A-Za-z]$/.test(n))).toBe(true);
      expect(t.options.length + Object.keys(t.sub ?? {}).length).toBeGreaterThan(0);
    });
  }

  it("a tool with no dictionary, or an inherited name, loads nothing", async () => {
    const get = await loadToolOptions(["nosuchtool", "constructor", "toString"]);
    expect(get("nosuchtool")).toBeUndefined();
    expect(get("constructor")).toBeUndefined();
  });

  it("every file in tools/ is registered in index.ts", () => {
    const files = readdirSync(new URL("./tools", import.meta.url)).map((f) => f.replace(/\.ts$/, ""));
    expect(files.filter((f) => !Object.hasOwn(TOOL_LOADERS, f))).toEqual([]);
  });
});
