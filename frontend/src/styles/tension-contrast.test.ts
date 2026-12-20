import fs from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";
import { COMPARISON_TINT } from "@/features/learning/blocks/simple-blocks";
import { FAVOURED_TINT } from "@/features/learning/blocks/tension";
import {
  contrast,
  lab,
  labToLinear,
  linear,
  linearToLab,
  oklch,
  simulate,
  tokens,
  VISION,
  type Vec,
} from "@/test/color";

/**
 * The colours D110 adds, in both themes:
 * - tension: side A (blue) and side B (orange) stay far apart in OKLab with normal vision and with simulated
 *   deuteranopia, protanopia and tritanopia, and are neither red nor green; each side's hue reads at 3:1 on the
 *   card (its top edge) and against the gradient's neutral centre; the markers on the track (stop dots, the thumb's
 *   edge, the recommended mark) reach 4.5:1 on their paper halo, so they read wherever they sit on the gradient;
 *   the favoured side's text reaches 4.5:1 on its hue's tint;
 * - comparison: the header's kind ink reaches 4.5:1 on the kind fill, and body ink on the value tint (the kind fill
 *   mixed into the canvas, as the block's `color-mix` does).
 */
const css = fs.readFileSync(path.resolve(__dirname, "tokens.css"), "utf8");
const APART = 0.15;
const APART_CVD = 0.1;

const mix = (a: string, b: string, pctA: number): Vec => {
  const [x, y] = [lab(oklch(a)), lab(oklch(b))];
  return labToLinear(x.map((v, i) => (v * pctA + y[i] * (100 - pctA)) / 100) as Vec);
};

describe("tension and comparison colours (D110)", () => {
  for (const [theme, own] of [
    ["light", tokens(css, ":root")],
    ["dark", { ...tokens(css, ":root"), ...tokens(css, ".dark") }],
  ] as const) {
    const [a, b, mid, paper, card] = ["tension-a", "tension-b", "tension-mid", "color-paper", "color-paper-2"].map(
      (k) => own[k],
    );

    it(`keeps the two sides in gamut, blue against orange, in the ${theme} theme`, () => {
      for (const c of [a, b, mid]) {
        expect(Math.min(...linear(c)), `${theme} ${c}`).toBeGreaterThan(-0.0005);
        expect(Math.max(...linear(c)), `${theme} ${c}`).toBeLessThan(1.0005);
      }
      expect(oklch(a)[2]).toBeGreaterThanOrEqual(220);
      expect(oklch(a)[2]).toBeLessThanOrEqual(280);
      expect(oklch(b)[2]).toBeGreaterThanOrEqual(30);
      expect(oklch(b)[2]).toBeLessThanOrEqual(80);
      expect(oklch(mid)[1], `${theme} centre stays neutral`).toBeLessThanOrEqual(0.01);
    });

    for (const [vision, m] of Object.entries(VISION)) {
      it(`keeps side A and side B apart with ${vision} in the ${theme} theme`, () => {
        const [x, y] = [a, b].map((c) => linearToLab(simulate(m, linear(c))));
        expect(Math.hypot(...(x.map((v, i) => v - y[i]) as Vec))).toBeGreaterThanOrEqual(
          vision === "normal" ? APART : APART_CVD,
        );
      });
    }

    it(`shows each side's hue at 3:1 on its card and against the centre in the ${theme} theme`, () => {
      for (const side of [a, b]) {
        expect(contrast(linear(side), linear(card)), `${theme} ${side} on the card`).toBeGreaterThanOrEqual(3);
        expect(contrast(linear(side), linear(mid)), `${theme} ${side} against the centre`).toBeGreaterThanOrEqual(3);
      }
    });

    it(`reads the favoured side's text at 4.5:1 on its hue's tint in the ${theme} theme`, () => {
      for (const side of [a, b])
        for (const text of ["color-ink", "color-ink-2", "color-accent"])
          expect(
            contrast(linear(own[text]), mix(side, card, FAVOURED_TINT)),
            `${theme} ${text} on ${side}`,
          ).toBeGreaterThanOrEqual(4.5);
    });

    it(`keeps every marker at 4.5:1 on its halo in the ${theme} theme`, () => {
      for (const marker of ["color-ink-2", "color-accent"])
        expect(contrast(linear(own[marker]), linear(paper)), `${theme} ${marker}`).toBeGreaterThanOrEqual(4.5);
    });

    it(`reads comparison headers and values at 4.5:1 in the ${theme} theme`, () => {
      for (const k of ["k1", "k2", "k3", "k4"]) {
        const fill = own[`kind-${k}-fill`];
        expect(contrast(linear(own[`kind-${k}-ink`]), linear(fill)), `${theme} ${k} header`).toBeGreaterThanOrEqual(
          4.5,
        );
        // Values are ink; a link in a value is accent.
        for (const text of ["color-ink", "color-accent"])
          expect(
            contrast(linear(own[text]), mix(fill, card, COMPARISON_TINT)),
            `${theme} ${k} ${text} on the value tint`,
          ).toBeGreaterThanOrEqual(4.5);
      }
    });
  }
});
