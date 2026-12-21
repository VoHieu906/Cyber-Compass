/*
 * Author colours on graph-style blocks (D112): a palette slot (k1..k6, tokens.css, the layer stack's palette). A
 * coloured node takes the slot's tint fill, solid edge and ink; a coloured connector the solid colour for its line and
 * arrowhead. Absent: the default look, untouched. diagram-colour-contrast.test.ts holds the pairs.
 */
export type Slot = "k1" | "k2" | "k3" | "k4" | "k5" | "k6";

export const slotFill = (s: Slot) => `var(--kind-${s}-fill)`;
export const slotSolid = (s: Slot) => `var(--kind-${s})`;
export const slotInk = (s: Slot) => `var(--kind-${s}-ink)`;

/**
 * In a coloured drawing, a selection dims everything else instead of recolouring the selected node: the element gets
 * `data-dimmed` and globals.css fades its shapes and lines only, so every label keeps its contrast.
 */
export const DIMMED = { "data-dimmed": "" } as const;
