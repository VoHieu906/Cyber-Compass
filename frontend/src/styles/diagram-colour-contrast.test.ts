import fs from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";
import { contrast, linear, tokens as tokensIn } from "@/test/color";

/**
 * Author colours on flow, tree, topology and cluster (D112) reuse the layer-stack palette (kind-contrast.test.ts holds
 * the palette itself). The pairs these blocks add, in both themes:
 * - a coloured connector, arrowhead and node edge (--kind-kN) reach 3:1 on the drawing's ground (paper-3) and the
 *   page (paper, paper-2): graphics, WCAG 1.4.11;
 * - a coloured node's label, note and icon (--kind-kN-ink) reach 4.5:1 on its tint (--kind-kN-fill);
 * - the "has details" dot (--kind-kN) reaches 3:1 on the node's own tint;
 * - the legend swatch's edge reaches 3:1 on the page;
 * - a role mark kept outside a colour (a coloured attacker's red ring, a coloured lever's accent edge) reaches 3:1 on
 *   the drawing's ground, where it is drawn.
 */
const css = fs.readFileSync(path.resolve(__dirname, "tokens.css"), "utf8");
const SLOTS = ["k1", "k2", "k3", "k4", "k5", "k6"];

describe("diagram colours", () => {
  for (const [theme, own] of [
    ["light", tokensIn(css, ":root")],
    ["dark", { ...tokensIn(css, ":root"), ...tokensIn(css, ".dark") }],
  ] as const) {
    const c = (name: string) => linear(own[name]);

    it(`draws coloured connectors and node edges at 3:1 on every ground in the ${theme} theme`, () => {
      for (const k of SLOTS)
        for (const ground of ["color-paper-3", "color-paper", "color-paper-2"])
          expect(contrast(c(`kind-${k}`), c(ground)), `${theme} ${k} on ${ground}`).toBeGreaterThanOrEqual(3);
    });

    it(`reads a coloured node's label at 4.5:1 and sees its dot at 3:1 in the ${theme} theme`, () => {
      for (const k of SLOTS) {
        const fill = c(`kind-${k}-fill`);
        expect(contrast(c(`kind-${k}-ink`), fill), `${theme} ${k} label`).toBeGreaterThanOrEqual(4.5);
        expect(contrast(c(`kind-${k}`), fill), `${theme} ${k} dot`).toBeGreaterThanOrEqual(3);
      }
    });

    it(`draws the role marks kept under a colour at 3:1 on the drawing in the ${theme} theme`, () => {
      for (const mark of ["color-bad", "color-accent"])
        expect(contrast(c(mark), c("color-paper-3")), `${theme} ${mark} on paper-3`).toBeGreaterThanOrEqual(3);
    });
  }
});
