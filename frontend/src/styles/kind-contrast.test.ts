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
 * The layer-stack palette (F20 review 4, DESIGN_SYSTEM §7), read from tokens.css in both themes. Each theme has its
 * own values; the rules are the same:
 * - borders and connectors (--kind-kN, --layer-line, --layer-neutral) reach 4.5:1 on the canvas (paper-2) and on
 *   every band fill they can cross;
 * - a band fill is at least FILL_DL lighter or darker (OKLCH L) than the canvas and the scope column, with chroma of
 *   at least FILL_C, so a band never sinks into its ground; the scope column is within SCOPE_DL of the canvas and
 *   quieter than every band (background only);
 * - every pair of solids stays SOLID_APART apart in OKLab with normal vision and SOLID_APART_CVD with simulated
 *   deuteranopia, protanopia and tritanopia (Machado, Oliveira and Fernandes 2009, severity 1, on linear sRGB), and
 *   every pair of fills FILL_APART (FILL_APART_CVD simulated). The OKLab just-noticeable difference is about 0.02.
 *   4.5:1 on every fill pins the solids to a narrow lightness range, so 0.10 for colour-blind readers is out of
 *   reach with saturated solids; the kinds also differ by border style, shape and line style (review 4);
 * - every solid has chroma of at least SOLID_C, so it reads as a colour, not black or white;
 * - text reaches 4.5:1: the kind ink on its fill, ink on a chip, --layer-on on every connector pill and ∩ badge;
 * - the shared-point outline (--layer-shared) reaches 4.5:1 on the canvas and 3:1 on every fill;
 * - a chip (--layer-chip) is at least FILL_DL from every fill in OKLCH L.
 */
const css = fs.readFileSync(path.resolve(__dirname, "tokens.css"), "utf8");
const SOLID_APART = 0.1;
const SOLID_APART_CVD = 0.08;
const SOLID_C = 0.06;
const FILL_APART = 0.05;
const FILL_APART_CVD = 0.025;
const FILL_DL = 0.08;
const FILL_C = 0.04;
const SCOPE_DL = 0.04;
const SLOTS = ["k1", "k2", "k3", "k4", "k5", "k6"];
const tokens = (selector: string) => tokensIn(css, selector);

function worstPair(solids: Vec[], m: number[][]): [number, string] {
  const labs = solids.map((c) => linearToLab(simulate(m, c)));
  let worst: [number, string] = [Infinity, ""];
  for (let i = 0; i < labs.length; i++)
    for (let j = i + 1; j < labs.length; j++) {
      const d = Math.hypot(...(labs[i].map((v, k) => v - labs[j][k]) as Vec));
      if (d < worst[0]) worst = [d, `${SLOTS[i]}-${SLOTS[j]}`];
    }
  return worst;
}

describe("layer-stack palette", () => {
  for (const [theme, own] of [
    ["light", tokens(":root")],
    ["dark", { ...tokens(":root"), ...tokens(".dark") }],
  ] as const) {
    const canvas = own["color-paper-2"];
    const fills = [...SLOTS.map((k) => own[`kind-${k}-fill`]), own["layer-neutral-fill"]];
    const L = (v: string) => oklch(v)[0];

    it(`draws borders and connectors at 4.5:1 on the canvas and every fill in the ${theme} theme`, () => {
      for (const t of [...SLOTS.map((k) => `kind-${k}`), "layer-line", "layer-neutral"]) {
        const c = linear(own[t]);
        if (t.startsWith("kind-")) expect(oklch(own[t])[1], `${theme} ${t} chroma`).toBeGreaterThanOrEqual(SOLID_C);
        expect(Math.min(...c), `${theme} ${t} is out of gamut`).toBeGreaterThan(-0.0005);
        expect(Math.max(...c), `${theme} ${t} is out of gamut`).toBeLessThan(1.0005);
        for (const [i, g] of [canvas, ...fills].entries())
          expect(contrast(c, linear(g)), `${theme} ${t} on ground ${i}`).toBeGreaterThanOrEqual(4.5);
      }
    });

    it(`keeps every band fill apart from the canvas and the scope column in the ${theme} theme`, () => {
      const scope = own["layer-scope"];
      expect(Math.abs(L(scope) - L(canvas)), `${theme} scope column too loud`).toBeLessThanOrEqual(SCOPE_DL);
      for (const k of [...SLOTS.map((k) => `kind-${k}-fill`), "layer-neutral-fill"]) {
        const f = own[k];
        expect(Math.abs(L(f) - L(canvas)), `${theme} ${k} fill vs canvas`).toBeGreaterThanOrEqual(FILL_DL - 1e-9);
        expect(Math.abs(L(f) - L(scope)), `${theme} ${k} fill vs scope`).toBeGreaterThanOrEqual(FILL_DL - 1e-9);
        if (k !== "layer-neutral-fill") expect(oklch(f)[1], `${theme} ${k} fill chroma`).toBeGreaterThanOrEqual(FILL_C);
        expect(contrast(linear(scope), linear(canvas))).toBeLessThan(contrast(linear(f), linear(canvas)));
      }
    });

    // Bands without kinds darken (light) or lighten (dark) by 3 % of --layer-neutral per depth below 1, at most
    // 9 % (depth 4 and below); their edge and the lines still reach 4.5:1 there.
    it(`keeps the deepest neutral band readable in the ${theme} theme`, () => {
      const [a, b] = [lab(oklch(own["layer-neutral"])), lab(oklch(own["layer-neutral-fill"]))];
      const deep = labToLinear(a.map((v, i) => v * 0.09 + b[i] * 0.91) as Vec);
      for (const t of [...SLOTS.map((k) => `kind-${k}`), "layer-line", "layer-neutral"])
        expect(contrast(linear(own[t]), deep), `${theme} ${t} on the deepest neutral band`).toBeGreaterThanOrEqual(4.5);
    });

    it(`reads all text at 4.5:1 in the ${theme} theme`, () => {
      const on = linear(own["layer-on"]);
      for (const k of SLOTS) {
        const fill = linear(own[`kind-${k}-fill`]);
        expect(contrast(linear(own[`kind-${k}-ink`]), fill), `${theme} ${k} label`).toBeGreaterThanOrEqual(4.5);
        expect(contrast(on, linear(own[`kind-${k}`])), `${theme} pill on ${k}`).toBeGreaterThanOrEqual(4.5);
      }
      for (const t of ["layer-line", "layer-shared"])
        expect(contrast(on, linear(own[t])), `${theme} text on ${t}`).toBeGreaterThanOrEqual(4.5);
      expect(
        contrast(linear(own["color-ink"]), linear(own["layer-chip"])),
        `${theme} chip text`,
      ).toBeGreaterThanOrEqual(4.5);
    });

    it(`draws the shared-point outline and keeps chips apart from their band in the ${theme} theme`, () => {
      const shared = linear(own["layer-shared"]);
      expect(contrast(shared, linear(canvas)), `${theme} outline on canvas`).toBeGreaterThanOrEqual(4.5);
      for (const [i, f] of fills.entries()) {
        expect(contrast(shared, linear(f)), `${theme} outline on fill ${i}`).toBeGreaterThanOrEqual(3);
        expect(Math.abs(L(own["layer-chip"]) - L(f)), `${theme} chip vs fill ${i}`).toBeGreaterThanOrEqual(
          FILL_DL - 1e-9,
        );
      }
    });

    // The ∩ badge (review 5): a solid neutral pill, its text at 4.5:1 and its edge at 3:1 against everything it sits
    // on (the canvas and every fill; the pill's own fill is the badge's ground, not its edge's).
    it(`draws the shared-point badge readable in the ${theme} theme`, () => {
      const pill = linear(own["layer-badge"]);
      const edge = linear(own["layer-badge-edge"]);
      expect(contrast(linear(own["layer-badge-ink"]), pill), `${theme} badge text`).toBeGreaterThanOrEqual(4.5);
      for (const [i, g] of [canvas, ...fills].entries())
        expect(contrast(edge, linear(g)), `${theme} badge edge on ground ${i}`).toBeGreaterThanOrEqual(3);
      expect(oklch(own["layer-badge"])[1], `${theme} badge stays neutral`).toBeLessThanOrEqual(0.02);
    });

    for (const [vision, m] of Object.entries(VISION)) {
      it(`keeps solids and fills apart pairwise with ${vision} in the ${theme} theme`, () => {
        const [d, pair] = worstPair(
          SLOTS.map((k) => linear(own[`kind-${k}`])),
          m,
        );
        expect(d, `${theme} ${vision}: solids ${pair} too close`).toBeGreaterThanOrEqual(
          vision === "normal" ? SOLID_APART : SOLID_APART_CVD,
        );
        const [f, fpair] = worstPair(
          SLOTS.map((k) => linear(own[`kind-${k}-fill`])),
          m,
        );
        expect(f, `${theme} ${vision}: fills ${fpair} too close`).toBeGreaterThanOrEqual(
          vision === "normal" ? FILL_APART : FILL_APART_CVD,
        );
      });
    }
  }
});
