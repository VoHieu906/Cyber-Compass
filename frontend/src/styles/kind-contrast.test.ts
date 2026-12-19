import fs from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";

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

function block(selector: string): string {
  const start = css.indexOf(`\n${selector} {`);
  return css.slice(start, css.indexOf("\n}", start));
}
function tokens(selector: string): Record<string, string> {
  return Object.fromEntries([...block(selector).matchAll(/--([\w-]+):\s*(oklch\([^)]*\))/g)].map((m) => [m[1], m[2]]));
}

type Vec = [number, number, number];
const oklch = (value: string): Vec => {
  const m = /oklch\(([\d.]+)%\s+([\d.]+)\s+([\d.]+)\)/.exec(value);
  if (!m) throw new Error(`not an oklch colour: ${value}`);
  return [Number(m[1]) / 100, Number(m[2]), Number(m[3])];
};
const lab = ([L, C, H]: Vec): Vec => [L, C * Math.cos((H * Math.PI) / 180), C * Math.sin((H * Math.PI) / 180)];
function labToLinear([L, a, b]: Vec): Vec {
  const l = (L + 0.3963377774 * a + 0.2158037573 * b) ** 3;
  const m = (L - 0.1055613458 * a - 0.0638541728 * b) ** 3;
  const s = (L - 0.0894841775 * a - 1.291485548 * b) ** 3;
  return [
    4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
    -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
    -0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s,
  ];
}
function linearToLab([r, g, b]: Vec): Vec {
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  return [
    0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s,
    1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s,
    0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s,
  ];
}
const linear = (value: string) => labToLinear(lab(oklch(value)));
const luminance = (c: Vec) => 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2];
const contrast = (a: Vec, b: Vec) => {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
};

const VISION: Record<string, number[][]> = {
  normal: [
    [1, 0, 0],
    [0, 1, 0],
    [0, 0, 1],
  ],
  deuteranopia: [
    [0.367322, 0.860646, -0.227968],
    [0.280085, 0.672501, 0.047413],
    [-0.01182, 0.04294, 0.968881],
  ],
  protanopia: [
    [0.152286, 1.052583, -0.204868],
    [0.114503, 0.786281, 0.099216],
    [-0.003882, -0.048116, 1.051998],
  ],
  tritanopia: [
    [1.255528, -0.076749, -0.178779],
    [-0.078411, 0.930809, 0.147602],
    [0.004733, 0.691367, 0.3039],
  ],
};
const simulate = (m: number[][], c: Vec) =>
  m.map((row) => Math.min(1, Math.max(0, row[0] * c[0] + row[1] * c[1] + row[2] * c[2]))) as Vec;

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
