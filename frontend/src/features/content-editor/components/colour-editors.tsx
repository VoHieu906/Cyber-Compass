"use client";

import { useTranslations } from "next-intl";
import { useId } from "react";
import { slotFill, slotSolid, type Slot } from "@/lib/graph/colours";
import { DIAGRAM_SLOTS } from "@/features/learning/blocks/schemas";
import { errorAt, moveItem, type FieldErrors } from "../editor-state";
import { InputRow, SelectRow } from "./fields";
import { RowControls } from "./list-editors";
import { AddButton, ListError } from "./visual-editors";

/*
 * Author colours on flow, tree, topology and cluster (D112): a picker limited to the palette plus "default", and the
 * legend that says what each colour means. The live preview beside the editor shows every change.
 */

type Payload = Record<string, unknown>;
type Coloured = { color?: Slot };
type LegendEntry = { color: Slot; label: string };

/** Default plus the six palette slots, as radio buttons drawn as swatches; the name of each is read out. */
export function ColourPicker({
  label,
  value,
  error,
  onChange,
}: {
  label: string;
  value: Slot | undefined;
  error?: string;
  onChange: (value: Slot | undefined) => void;
}) {
  const t = useTranslations("content.visual");
  const learn = useTranslations("learn.blocks");
  const name = useId();
  const options: (Slot | "")[] = ["", ...DIAGRAM_SLOTS];
  return (
    <fieldset className="flex min-w-0 flex-col gap-1">
      <legend className="text-sm text-ink">{label}</legend>
      <div className="flex flex-wrap gap-1.5">
        {options.map((o) => {
          const text = o ? learn(`colours.${o}`) : t("diagramColours.default");
          return (
            <label key={o || "default"} className="relative cursor-pointer" title={text}>
              <input
                type="radio"
                name={name}
                value={o}
                checked={(value ?? "") === o}
                onChange={() => onChange(o || undefined)}
                className="peer sr-only"
              />
              <span
                aria-hidden
                className="block size-6 rounded-full border-2 peer-checked:outline-2 peer-checked:outline-offset-2 peer-checked:outline-ink peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-focus"
                style={
                  o
                    ? { background: slotFill(o), borderColor: slotSolid(o) }
                    : { background: "var(--color-paper-2)", borderColor: "var(--color-rule-2)", borderStyle: "dashed" }
                }
              />
              <span className="sr-only">{text}</span>
            </label>
          );
        })}
      </div>
      {error ? <p className="text-sm text-bad">{error}</p> : null}
    </fieldset>
  );
}

/** The block's legend: one row per colour, the first used colour without a meaning offered when adding one. */
export function LegendEditor({
  payload,
  keys,
  at,
  errors,
  replacePayload,
}: {
  payload: Payload;
  keys: string[];
  at: string;
  errors: FieldErrors;
  replacePayload: (payload: Payload) => void;
}) {
  const t = useTranslations("content.visual");
  const learn = useTranslations("learn.blocks");
  const legend = Array.isArray(payload.legend) ? (payload.legend as LegendEntry[]) : [];
  const set = (next: LegendEntry[]) => {
    const rest = { ...payload };
    delete rest.legend;
    replacePayload(next.length ? { ...rest, legend: next } : rest);
  };
  // A key may name another field than `color` ("nodes:edge_color"), as in the validation.
  const used = keys.flatMap((spec) => {
    const [k, field = "color"] = spec.split(":");
    const items = Array.isArray(payload[k]) ? (payload[k] as Record<string, unknown>[]) : [];
    return items.flatMap((x) => (typeof x[field] === "string" ? [x[field] as Slot] : []));
  });
  const free = DIAGRAM_SLOTS.filter((s) => !legend.some((e) => e.color === s));
  const next = free.find((s) => used.includes(s)) ?? free[0];
  const p = `${at}.payload.legend`;
  return (
    <div className="flex min-w-0 flex-col gap-2">
      <p className="text-sm font-medium text-ink">{t("diagramColours.legend")}</p>
      <p className="text-sm text-muted">{t("diagramColours.legendHint")}</p>
      {legend.map((e, i) => (
        <div
          key={i}
          className="flex min-w-0 items-end gap-2"
          role="group"
          aria-label={t("diagramColours.entryN", { n: i + 1 })}
        >
          <div className="grid min-w-0 flex-1 gap-2 sm:grid-cols-2">
            <SelectRow
              label={t("diagramColours.colour")}
              value={e.color}
              error={errorAt(errors, `${p}.${i}.color`) ?? errorAt(errors, `${p}.${i}`)}
              options={DIAGRAM_SLOTS.map((s) => ({ value: s, label: learn(`colours.${s}`) }))}
              onChange={(v) => set(legend.map((x, j) => (j === i ? { ...x, color: v as Slot } : x)))}
            />
            <InputRow
              label={t("diagramColours.meaning")}
              value={e.label}
              error={errorAt(errors, `${p}.${i}.label`)}
              onChange={(v) => set(legend.map((x, j) => (j === i ? { ...x, label: v } : x)))}
            />
          </div>
          <RowControls
            index={i}
            count={legend.length}
            label={t("diagramColours.entryN", { n: i + 1 })}
            onMove={(to) => set(moveItem(legend, i, to))}
            onRemove={() => set(legend.filter((_, j) => j !== i))}
          />
        </div>
      ))}
      <ListError errors={errors} path={p} />
      {next ? (
        <AddButton label={t("diagramColours.addEntry")} onClick={() => set([...legend, { color: next, label: "" }])} />
      ) : null}
    </div>
  );
}

type ColourList = { key: string; field?: "edge_color"; heading: "nodes" | "connectors" | "lines" };
const LISTS: Record<string, ColourList[]> = {
  flow: [
    { key: "nodes", heading: "nodes" },
    { key: "edges", heading: "connectors" },
  ],
  // A tree's line belongs to the child it leads to (`edge_color`); the root has none.
  tree: [
    { key: "nodes", heading: "nodes" },
    { key: "nodes", field: "edge_color", heading: "lines" },
  ],
  topology: [
    { key: "devices", heading: "nodes" },
    { key: "links", heading: "connectors" },
  ],
};
/** The blocks edited as JSON that also get the colours panel. */
export const COLOUR_PANEL_TYPES = Object.keys(LISTS);

/**
 * Colours for the JSON-edited graph blocks (flow, tree, topology): a picker per node and connector, named by its
 * label, and the legend. Edits go through the same payload as the JSON box, which follows them.
 */
export function DiagramColoursEditor({
  type,
  at,
  payload,
  errors,
  replacePayload,
}: {
  type: string;
  at: string;
  payload: Payload;
  errors: FieldErrors;
  replacePayload: (payload: Payload) => void;
}) {
  const t = useTranslations("content.visual");
  const lists = LISTS[type] ?? [];
  const named = new Map<string, string>();
  for (const { key } of lists)
    for (const x of (Array.isArray(payload[key]) ? payload[key] : []) as { id?: string; label?: string }[])
      if (x.id) named.set(x.id, x.label || x.id);
  const nameOf = (x: { id?: string; label?: string; from?: string; to?: string }) =>
    x.from !== undefined
      ? `${named.get(x.from) ?? x.from} → ${named.get(x.to ?? "") ?? x.to}${x.label ? ` (${x.label})` : ""}`
      : x.label || x.id || "";
  const recolour = (key: string, field: string, i: number, color: Slot | undefined) => {
    const items = (payload[key] as Record<string, unknown>[]).map((x, j) => {
      if (j !== i) return x;
      const rest = { ...x };
      delete rest[field];
      return color ? { ...rest, [field]: color } : rest;
    });
    replacePayload({ ...payload, [key]: items });
  };
  return (
    <details className="rounded-control border border-rule px-3 py-2 text-sm" data-testid="diagram-colours">
      <summary className="cursor-pointer rounded-chip font-medium text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus">
        {t("diagramColours.title")}
      </summary>
      <div className="mt-2 flex flex-col gap-4">
        <p className="text-muted">{t("diagramColours.hint")}</p>
        {lists.map(({ key, field = "color", heading }) => {
          const items = (Array.isArray(payload[key]) ? payload[key] : []) as (Coloured & {
            id?: string;
            label?: string;
            from?: string;
            to?: string;
            parent?: string;
            edge_color?: Slot;
          })[];
          // A tree line is named by its two ends, like a connector; only a child has one.
          const shown = items.flatMap((x, i) => (field === "edge_color" && !x.parent ? [] : [{ x, i }]));
          return shown.length ? (
            <div key={`${key}:${field}`} className="flex flex-col gap-2">
              <p className="font-medium text-ink">{t(`diagramColours.${heading}`)}</p>
              {shown.map(({ x, i }) => (
                <ColourPicker
                  key={i}
                  label={field === "edge_color" ? nameOf({ from: x.parent, to: x.id }) : nameOf(x)}
                  value={field === "edge_color" ? x.edge_color : x.color}
                  error={errorAt(errors, `${at}.payload.${key}.${i}.${field}`)}
                  onChange={(c) => recolour(key, field, i, c)}
                />
              ))}
            </div>
          ) : null;
        })}
        <LegendEditor
          payload={payload}
          keys={lists.map((l) => (l.field ? `${l.key}:${l.field}` : l.key))}
          at={at}
          errors={errors}
          replacePayload={replacePayload}
        />
      </div>
    </details>
  );
}
