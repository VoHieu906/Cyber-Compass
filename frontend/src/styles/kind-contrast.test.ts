import fs from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";

/**
 * The layer and item kind colours k1..k6 (F20, D105), read from tokens.css in both themes:
 * - each solid stays inside sRGB and reaches 3:1 (WCAG 1.4.11) against paper, paper-2, paper-3 and its own tint
 *   (12% of the solid over paper-2, mixed in OKLab as `color-mix(in oklab …)` does);
 * - each -ink stop reaches 4.5:1 on that tint (label text);
 * - every pair of solids stays at least MIN_DELTA apart in OKLab, as seen with normal vision and as simulated for
 *   deuteranopia, protanopia and tritanopia (Machado, Oliveira and Fernandes 2009, severity 1, on linear sRGB).
 *   0.10 is five times the OKLab just-noticeable difference (about 0.02). The brown first proposed for k6 fell to
 *   0.021 from amber under tritanopia and was replaced (owner, 2026-12-18).
 */
const css = fs.readFileSync(path.resolve(__dirname, "tokens.css"), "utf8");
const MIN_DELTA = 0.1;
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
const mix = (a: string, b: string, t: number) => {
  const [x, y] = [lab(oklch(a)), lab(oklch(b))];
  return labToLinear(x.map((v, i) => v * t + y[i] * (1 - t)) as Vec);
};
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

describe("layer and item kind colours", () => {
  for (const [theme, own] of [
    ["light", tokens(":root")],
    ["dark", { ...tokens(":root"), ...tokens(".dark") }],
  ] as const) {
    it(`reach 3:1 on every paper and their own tint, with 4.5:1 labels, in the ${theme} theme`, () => {
      const papers = ["color-paper", "color-paper-2", "color-paper-3"].map((p) => linear(own[p]));
      for (const k of SLOTS) {
        const solid = linear(own[`kind-${k}`]);
        expect(Math.min(...solid), `${theme} ${k} is out of gamut`).toBeGreaterThan(-0.0005);
        expect(Math.max(...solid), `${theme} ${k} is out of gamut`).toBeLessThan(1.0005);
        for (const p of papers) expect(contrast(solid, p), `${theme} ${k} on paper`).toBeGreaterThanOrEqual(3);
        const tint = mix(own[`kind-${k}`], own["color-paper-2"], 0.12);
        expect(contrast(solid, tint), `${theme} ${k} on its tint`).toBeGreaterThanOrEqual(3);
        expect(contrast(linear(own[`kind-${k}-ink`]), tint), `${theme} ${k} label`).toBeGreaterThanOrEqual(4.5);
      }
    });

    // The shared-point outline (D106): ink-2 at 2 px over a 7% ink-2 wash, drawn across the scope column and two
    // bands, so over every band tint and paper-2. Its legend swatch uses the same stroke and wash.
    it(`draw the shared-point outline at 3:1 over every band and its own wash in the ${theme} theme`, () => {
      const stroke = linear(own["color-ink-2"]);
      const under = [
        linear(own["color-paper-2"]),
        ...SLOTS.map((k) => mix(own[`kind-${k}`], own["color-paper-2"], 0.12)),
      ];
      for (const [i, g] of under.entries()) {
        const washed = linearToLab(g).map((v, j) => v * 0.93 + lab(oklch(own["color-ink-2"]))[j] * 0.07) as Vec;
        expect(contrast(stroke, g), `${theme} outline on ground ${i}`).toBeGreaterThanOrEqual(3);
        expect(contrast(stroke, labToLinear(washed)), `${theme} outline on its wash ${i}`).toBeGreaterThanOrEqual(3);
      }
    });

    for (const [vision, m] of Object.entries(VISION)) {
      it(`stay apart pairwise with ${vision} in the ${theme} theme`, () => {
        const [d, pair] = worstPair(
          SLOTS.map((k) => linear(own[`kind-${k}`])),
          m,
        );
        expect(d, `${theme} ${vision}: ${pair} too close`).toBeGreaterThanOrEqual(MIN_DELTA);
      });
    }
  }
});
