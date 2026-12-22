import fs from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";
import {
  contrast,
  lab,
  labToLinear,
  linear,
  linearToLab,
  oklch,
  simulate,
  tokens as tokensIn,
  VISION,
  type Vec,
} from "@/test/color";

/**
 * D113: each section heading level has its own colour, at least 4.5:1 on the reading background
 * (paper) and on panels (paper-2) in both themes. The three are far apart in hue and differ in lightness, stay
 * apart in OKLab with normal vision and with simulated deuteranopia, protanopia and tritanopia, and are not
 * mistaken for body text or a link. A rail at rest (`--thread-rest`) still reaches 3:1.
 */
const css = fs.readFileSync(path.resolve(__dirname, "tokens.css"), "utf8");
const LEVELS = ["heading-1", "heading-2", "heading-3"];
const PAIRS = [
  [0, 1],
  [0, 2],
  [1, 2],
];
const APART = 0.2;
// A little under tension-contrast.test.ts (0.1): no light purple, orange and green that also read at 4.5:1 do better
// for protanopia. Size, weight and indentation tell the levels apart too.
const APART_CVD = 0.089;
const distance = (a: string, b: string, m = VISION.normal) => {
  const [x, y] = [a, b].map((c) => linearToLab(simulate(m, linear(c))));
  return Math.hypot(...x.map((v, i) => v - y[i]));
};
const toGamma = (x: number) => (x <= 0.0031308 ? 12.92 * x : 1.055 * x ** (1 / 2.4) - 0.055);
const toLinear = (x: number) => (x <= 0.04045 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4);
/** What a browser draws for a colour with CSS `opacity` over a ground: mixed in sRGB, not in OKLab. */
const over = (a: string, ground: string, opacity: number) => {
  const [x, y] = [a, ground].map((c) => linear(c).map((v) => toGamma(Math.min(1, Math.max(0, v)))));
  return x.map((v, i) => toLinear(opacity * v + (1 - opacity) * y[i])) as Vec;
};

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
        const tint = ink.map((v, i) => 0.08 * v + 0.92 * paper[i]) as Vec; // globals.css .thread-heading[data-lit]
        expect(contrast(labToLinear(ink), labToLinear(tint)), `${theme} ${level}`).toBeGreaterThanOrEqual(4.5);
      }
    });

    it(`uses three hues far apart, each a step lighter or darker, all in gamut, in the ${theme} theme`, () => {
      const c = LEVELS.map((l) => oklch(own[l]));
      for (const [i, j] of PAIRS) {
        const turn = Math.abs(c[i][2] - c[j][2]);
        expect(Math.min(turn, 360 - turn), `${theme} hue ${i + 1}, ${j + 1}`).toBeGreaterThanOrEqual(60);
        expect(Math.abs(c[i][0] - c[j][0]), `${theme} lightness ${i + 1}, ${j + 1}`).toBeGreaterThanOrEqual(0.049);
      }
      for (const l of LEVELS) {
        expect(Math.min(...linear(own[l])), `${theme} ${l}`).toBeGreaterThan(-0.0005);
        expect(Math.max(...linear(own[l])), `${theme} ${l}`).toBeLessThan(1.0005);
      }
    });

    for (const [vision, m] of Object.entries(VISION))
      it(`keeps the three levels apart with ${vision} in the ${theme} theme`, () => {
        for (const [i, j] of PAIRS)
          expect(distance(own[LEVELS[i]], own[LEVELS[j]], m), `${theme} ${i + 1}, ${j + 1}`).toBeGreaterThanOrEqual(
            vision === "normal" ? APART : APART_CVD,
          );
      });

    it(`never looks like body text or a link in the ${theme} theme`, () => {
      for (const l of LEVELS)
        for (const other of ["color-ink", "color-ink-2", "color-accent"])
          expect(distance(own[l], own[other]), `${theme} ${l} and ${other}`).toBeGreaterThanOrEqual(0.135);
    });

    it(`shows a rail at rest at 3:1 in the ${theme} theme`, () => {
      const rest = Number(/--thread-rest:\s*([\d.]+)/.exec(css)![1]);
      for (const l of LEVELS)
        expect(
          contrast(over(own[l], own["color-paper"], rest), linear(own["color-paper"])),
          `${theme} ${l}`,
        ).toBeGreaterThanOrEqual(3);
    });
  }
});
