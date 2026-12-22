import fs from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";
import { contrast, lab, labToLinear, linear, oklch, tokens as tokensIn, type Vec } from "@/test/color";

/**
 * D113: each section heading level has its own colour, at least 4.5:1 on the reading background
 * (paper) and on panels (paper-2) in both themes, and none is the body text colour.
 */
const css = fs.readFileSync(path.resolve(__dirname, "tokens.css"), "utf8");
const LEVELS = ["heading-1", "heading-2", "heading-3"];

describe("heading levels", () => {
  for (const [theme, own] of [
    ["light", tokensIn(css, ":root")],
    ["dark", { ...tokensIn(css, ":root"), ...tokensIn(css, ".dark") }],
  ] as const) {
    it(`passes 4.5:1 on paper and paper-2 in the ${theme} theme`, () => {
      for (const level of LEVELS)
        for (const ground of ["color-paper", "color-paper-2"])
          expect(
            contrast(linear(own[level]), linear(own[ground])),
            `${theme} ${level} on ${ground}`,
          ).toBeGreaterThanOrEqual(4.5);
    });

    it(`keeps 4.5:1 for a heading on its own tint, when its rail is pointed at, in the ${theme} theme`, () => {
      for (const level of LEVELS) {
        const [ink, paper] = [lab(oklch(own[level])), lab(oklch(own["color-paper"]))];
        const tint = ink.map((v, i) => 0.14 * v + 0.86 * paper[i]) as Vec; // globals.css .thread-heading[data-lit]
        expect(contrast(labToLinear(ink), labToLinear(tint)), `${theme} ${level}`).toBeGreaterThanOrEqual(4.5);
      }
    });

    it(`gives every level its own colour, never the body text's, in the ${theme} theme`, () => {
      const values = LEVELS.map((l) => own[l]);
      expect(new Set(values).size).toBe(3);
      for (const v of values) expect([own["color-ink"], own["color-ink-2"]]).not.toContain(v);
    });
  }
});
