"use client";

import { useTranslations } from "next-intl";
import { slotFill, slotSolid, type Slot } from "@/lib/graph/colours";

/*
 * The key of a coloured graph-style block (D112): what each author colour means, under the drawing and in its text
 * version, so colour is never the only signal. A drawing without a legend shows nothing here.
 */
export type Legend = { color: Slot; label: string }[] | undefined;

/** The meaning of a node's or connector's colour, when the block's legend gives one. */
export const legendLabel = (legend: Legend, color: Slot | undefined) =>
  color ? legend?.find((e) => e.color === color)?.label : undefined;

function Swatch({ color }: { color: Slot }) {
  return (
    <span
      aria-hidden
      className="inline-block size-3.5 shrink-0 rounded-sm border-2"
      style={{ background: slotFill(color), borderColor: slotSolid(color) }}
    />
  );
}

/** The key under the drawing. In a text version (`text`), each entry names its colour in words too. */
export function DiagramLegend({ legend, text }: { legend: Legend; text?: boolean }) {
  const t = useTranslations("learn.blocks");
  if (!legend?.length) return null;
  return (
    <div className="flex flex-col gap-1 text-sm" data-testid={text ? undefined : "diagram-legend"}>
      <p className="text-muted">{t("legend")}</p>
      <ul className={text ? "flex flex-col gap-0.5" : "flex flex-wrap gap-x-4 gap-y-1"}>
        {legend.map((e) => (
          <li key={e.color} className="flex items-center gap-2 text-ink">
            <Swatch color={e.color} />
            {text ? t("legendEntry", { colour: t(`colours.${e.color}`), label: e.label }) : e.label}
          </li>
        ))}
      </ul>
    </div>
  );
}

/** One line in a node's popover saying what its colour means. */
export function LegendNote({ legend, color }: { legend: Legend; color: Slot | undefined }) {
  const t = useTranslations("learn.blocks");
  const label = legendLabel(legend, color);
  if (!label || !color) return null;
  return (
    <p className="flex items-center gap-2 text-muted">
      <Swatch color={color} />
      <span>{t("legendNote", { label })}</span>
    </p>
  );
}

/** A coloured node's or connector's meaning in the text version, when the legend gives one (D112). */
export function Meaning({ legend, color }: { legend: Legend; color?: Slot }) {
  const label = legendLabel(legend, color);
  return label ? <span className="text-muted"> ({label})</span> : null;
}

/** A tree line's colour meaning in the text version: the line from the parent to this node (D112). */
export function LineMeaning({ legend, color }: { legend: Legend; color?: Slot }) {
  const t = useTranslations("learn.blocks");
  const label = legendLabel(legend, color);
  return label ? <span className="text-muted"> ({t("lineMeaning", { label })})</span> : null;
}
