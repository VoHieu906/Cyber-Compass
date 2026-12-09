import fs from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";

/**
 * Every shell colour passes WCAG AA (4.5:1) on the code background in both themes (F15, D98). The
 * colours are read from tokens.css, so a change to a token is checked here.
 */
const css = fs.readFileSync(path.resolve(__dirname, "tokens.css"), "utf8");

function block(selector: string): string {
  const start = css.indexOf(`\n${selector} {`);
  return css.slice(start, css.indexOf("\n}", start));
}

const oklch = (value: string): [number, number, number] => {
  const m = /oklch\(([\d.]+)%\s+([\d.]+)\s+([\d.]+)\)/.exec(value);
  if (!m) throw new Error(`not an oklch colour: ${value}`);
  return [Number(m[1]) / 100, Number(m[2]), Number(m[3])];
};

function toLinear([L, C, H]: [number, number, number]): number[] {
  const a = C * Math.cos((H * Math.PI) / 180);
  const b = C * Math.sin((H * Math.PI) / 180);
  const l = (L + 0.3963377774 * a + 0.2158037573 * b) ** 3;
  const m = (L - 0.1055613458 * a - 0.0638541728 * b) ** 3;
  const s = (L - 0.0894841775 * a - 1.291485548 * b) ** 3;
  return [
    4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
    -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
    -0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s,
  ];
}

const luminance = (rgb: number[]) => 0.2126 * rgb[0] + 0.7152 * rgb[1] + 0.0722 * rgb[2];
const contrast = (a: number[], b: number[]) => {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
};

function tokens(selector: string): Record<string, string> {
  return Object.fromEntries([...block(selector).matchAll(/--([\w-]+):\s*(oklch\([^)]*\))/g)].map((m) => [m[1], m[2]]));
}

const ROLES = ["command", "subcommand", "option", "string", "variable", "quiet"];

describe("shell syntax colours", () => {
  for (const [theme, own] of [
    ["light", tokens(":root")],
    ["dark", { ...tokens(":root"), ...tokens(".dark") }],
  ] as const) {
    it(`pass 4.5:1 on the code background in the ${theme} theme, and stay inside sRGB`, () => {
      const bg = toLinear(oklch(own["color-paper-3"]));
      for (const role of ROLES) {
        const rgb = toLinear(oklch(own[`syntax-${role}`]));
        expect(Math.min(...rgb), `${theme} ${role} is out of gamut`).toBeGreaterThan(-0.0005);
        expect(Math.max(...rgb), `${theme} ${role} is out of gamut`).toBeLessThan(1.0005);
        expect(contrast(rgb, bg), `${theme} ${role}`).toBeGreaterThanOrEqual(4.5);
      }
    });
  }
});
