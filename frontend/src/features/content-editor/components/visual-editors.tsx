"use client";

import { Plus } from "lucide-react";
import { useTranslations } from "next-intl";
import { useEffect, useId, useState } from "react";
import { Button } from "@/components/ui/button";
import { controlClasses } from "@/components/ui/input";
import { blockSchemas, CALCULATOR_TOOLS, CLUSTER_TONES, DEVICE_KINDS } from "@/features/learning/blocks/schemas";
import { VisualBlock } from "@/features/learning/blocks/visual-block";
import { describeIssues } from "@/sandbox/scene3d/schema";
import { errorAt, errorsUnder, moveItem, type FieldErrors } from "../editor-state";
import { iconedIcon, iconedText, withIcon, withText, type Iconed } from "../icon-items";
import type { BlockTypeInfo } from "../types";
import { InputRow, JsonField, SelectRow, TextArea } from "./fields";
import { IconIdBrowser } from "./icon-gallery";
import { IconField, IconPicker } from "./icon-picker";
import { RowControls } from "./list-editors";
import { ClientIssues } from "./scene-editors";

/*
 * Editors for the generic 2D blocks. Each shows the learner's own renderer as a live preview,
 * fed with the unsaved payload once it passes the shared zod contract; until then the issues
 * are listed with their paths. The server re-validates everything on save.
 */

type Payload = Record<string, unknown>;
type EditorProps = {
  type: string;
  at: string;
  payload: Payload;
  errors: FieldErrors;
  replacePayload: (payload: Payload) => void;
};

function useClientIssues(type: string, payload: Payload) {
  const schema = blockSchemas[type as keyof typeof blockSchemas];
  const result = schema?.safeParse(payload);
  return { valid: Boolean(result?.success), issues: result && !result.success ? describeIssues(result.error) : [] };
}

/** The learner renderer on the latest valid payload; it keeps the last good one while you type. */
export function VisualPreview({ type, payload, valid }: { type: string; payload: Payload; valid: boolean }) {
  const t = useTranslations("content.visual");
  const serialized = JSON.stringify(payload);
  const [shown, setShown] = useState<string | null>(valid ? serialized : null);

  useEffect(() => {
    if (!valid) return;
    const timer = setTimeout(() => setShown(serialized), 250);
    return () => clearTimeout(timer);
  }, [serialized, valid]);

  return (
    <div className="flex min-w-0 flex-col gap-2">
      <p className="text-sm font-medium text-ink">{t("livePreview")}</p>
      {shown ? (
        <div className="@container rounded-control border border-dashed border-rule-2 p-3 sm:p-4">
          <VisualBlock type={type} payload={JSON.parse(shown)} />
        </div>
      ) : (
        <p className="rounded-control border border-dashed border-rule-2 p-6 text-center text-sm">
          {t("previewWaiting")}
        </p>
      )}
    </div>
  );
}

function Layout({
  type,
  payload,
  valid,
  children,
}: {
  type: string;
  payload: Payload;
  valid: boolean;
  children: React.ReactNode;
}) {
  return (
    <div className="grid gap-5 xl:grid-cols-2">
      <div className="flex min-w-0 flex-col gap-4">{children}</div>
      <VisualPreview type={type} payload={payload} valid={valid} />
    </div>
  );
}

// ---------- JSON-edited blocks ----------

type SchemaNode = {
  type?: string | string[];
  properties?: Record<string, SchemaNode>;
  required?: string[];
  items?: SchemaNode;
  enum?: unknown[];
  maxItems?: number;
  minItems?: number;
  maxLength?: number;
  minimum?: number;
  maximum?: number;
  $ref?: string;
  pattern?: string;
};

function describe(node: SchemaNode, defs: Record<string, SchemaNode>): string {
  const resolved = node.$ref ? (defs[node.$ref.split("/").pop()!] ?? node) : node;
  if (resolved.enum) return resolved.enum.join(" | ");
  if (resolved.pattern === "^[a-z0-9][a-z0-9-]{0,39}$") return "id (a-z, 0-9, -)";
  const type = Array.isArray(resolved.type) ? resolved.type.join(" | ") : (resolved.type ?? "");
  if (type === "array") {
    const bounds = `${resolved.minItems ?? 0}–${resolved.maxItems ?? "∞"}`;
    return `list of ${resolved.items?.properties ? "objects" : describe(resolved.items ?? {}, defs)} (${bounds})`;
  }
  if (type === "string" && resolved.maxLength) return `text ≤ ${resolved.maxLength}`;
  if (type === "number" && resolved.maximum !== undefined)
    return `number ${resolved.minimum ?? ""}–${resolved.maximum}`;
  return type;
}

/** Fields of the block, read from the JSON Schema the API serves, two levels deep. */
function SchemaReference({ schema }: { schema: Record<string, unknown> }) {
  const t = useTranslations("content.visual");
  const root = schema as SchemaNode & { $defs?: Record<string, SchemaNode> };
  const defs = root.$defs ?? {};
  const rows: { path: string; required: boolean; description: string }[] = [];
  const walk = (node: SchemaNode, prefix: string, depth: number) => {
    for (const [key, child] of Object.entries(node.properties ?? {})) {
      const path = prefix ? `${prefix}.${key}` : key;
      rows.push({ path, required: (node.required ?? []).includes(key), description: describe(child, defs) });
      const inner = child.items?.properties ? child.items : child.properties ? child : null;
      if (inner && depth < 2) walk(inner, child.items ? `${path}[]` : path, depth + 1);
    }
  };
  walk(root, "", 0);

  return (
    <details className="rounded-control border border-rule px-3 py-2 text-sm">
      <summary className="cursor-pointer rounded-chip font-medium text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus">
        {t("fieldReference")}
      </summary>
      <p className="mt-2 text-muted">{t("fieldReferenceHint")}</p>
      <dl className="mt-2 grid gap-x-4 gap-y-1 sm:grid-cols-[auto_1fr]">
        {rows.map((r) => (
          <div key={r.path} className="contents">
            <dt className="measured text-xs text-ink">
              {r.path}
              {r.required ? <span className="text-attn"> *</span> : null}
            </dt>
            <dd className="text-xs">{r.description}</dd>
          </div>
        ))}
      </dl>
    </details>
  );
}

export function JsonVisualEditor({
  type,
  at,
  payload,
  errors,
  replacePayload,
  blockType,
  onJsonValidity,
}: EditorProps & { blockType: BlockTypeInfo | undefined; onJsonValidity: (invalid: boolean) => void }) {
  const t = useTranslations("content.editor");
  const { valid, issues } = useClientIssues(type, payload);
  return (
    <Layout type={type} payload={payload} valid={valid}>
      <JsonField
        label={t("payload")}
        value={payload}
        errors={errorsUnder(errors, `${at}.payload`)}
        onChange={replacePayload}
        onValidity={onJsonValidity}
      />
      <ClientIssues issues={issues} />
      <IconIdBrowser />
      {blockType ? <SchemaReference schema={blockType.schema} /> : null}
    </Layout>
  );
}

// ---------- Form-edited blocks ----------

function AddButton({ label, onClick }: { label: string; onClick: () => void }) {
  return (
    <div>
      <Button variant="ghost" size="sm" onClick={onClick}>
        <Plus aria-hidden />
        {label}
      </Button>
    </div>
  );
}

function ListError({ errors, path }: { errors: FieldErrors; path: string }) {
  const message = errorAt(errors, path);
  return message ? <p className="text-sm text-bad">{message}</p> : null;
}

type Comparison = { columns: Iconed<"label">[]; rows: { label: string; values: string[] }[] };

export function ComparisonEditor({ type, at, payload, errors, replacePayload }: EditorProps) {
  const t = useTranslations("content.visual");
  const { valid, issues } = useClientIssues(type, payload);
  const data: Comparison = {
    columns: Array.isArray(payload.columns) ? (payload.columns as Iconed<"label">[]) : [],
    rows: Array.isArray(payload.rows) ? (payload.rows as Comparison["rows"]) : [],
  };
  const p = `${at}.payload`;
  const set = (next: Comparison) => replacePayload({ ...payload, ...next });
  const setColumn = (c: number, value: string) =>
    set({ ...data, columns: data.columns.map((x, i) => (i === c ? withText<"label">(x, "label", value) : x)) });
  const setColumnIcon = (c: number, icon: string | undefined) =>
    set({ ...data, columns: data.columns.map((x, i) => (i === c ? withIcon<"label">(x, "label", icon) : x)) });
  const addColumn = () =>
    set({ columns: [...data.columns, ""], rows: data.rows.map((r) => ({ ...r, values: [...r.values, ""] })) });
  const removeColumn = (c: number) =>
    set({
      columns: data.columns.filter((_, i) => i !== c),
      rows: data.rows.map((r) => ({ ...r, values: r.values.filter((_, i) => i !== c) })),
    });
  const moveColumn = (from: number, to: number) =>
    set({
      columns: moveItem(data.columns, from, to),
      rows: data.rows.map((r) => ({ ...r, values: moveItem(r.values, from, to) })),
    });
  const setRow = (r: number, patch: Partial<Comparison["rows"][number]>) =>
    set({ ...data, rows: data.rows.map((row, i) => (i === r ? { ...row, ...patch } : row)) });

  return (
    <Layout type={type} payload={payload} valid={valid}>
      <fieldset className="flex min-w-0 flex-col gap-2">
        <legend className="mb-1.5 text-sm font-medium text-ink">{t("columns")}</legend>
        <div className="grid gap-2 sm:grid-cols-2">
          {data.columns.map((c, i) => (
            <div key={i} className="flex items-start gap-1">
              <IconPicker
                what={t("columnN", { n: i + 1 })}
                value={iconedIcon(c)}
                onChange={(icon) => setColumnIcon(i, icon)}
                error={errorAt(errors, `${p}.columns.${i}.icon`)}
              />
              <input
                value={iconedText(c, "label")}
                onChange={(e) => setColumn(i, e.target.value)}
                aria-label={t("columnN", { n: i + 1 })}
                aria-invalid={Boolean(errorAt(errors, `${p}.columns.${i}`))}
                className={controlClasses(Boolean(errorAt(errors, `${p}.columns.${i}`)))}
              />
              <RowControls
                index={i}
                count={data.columns.length}
                label={t("columnN", { n: i + 1 })}
                onMove={(to) => moveColumn(i, to)}
                onRemove={data.columns.length > 2 ? () => removeColumn(i) : undefined}
              />
            </div>
          ))}
        </div>
        <ListError errors={errors} path={`${p}.columns`} />
        {data.columns.length < 4 ? <AddButton label={t("addColumn")} onClick={addColumn} /> : null}
      </fieldset>

      <fieldset className="flex min-w-0 flex-col gap-3">
        <legend className="mb-1.5 text-sm font-medium text-ink">{t("rows")}</legend>
        {data.rows.map((row, r) => (
          <div key={r} className="flex flex-col gap-2 rounded-control border border-rule p-3">
            <div className="flex items-start gap-2">
              <input
                value={row.label}
                onChange={(e) => setRow(r, { label: e.target.value })}
                placeholder={t("rowLabel")}
                aria-label={t("rowN", { n: r + 1 })}
                aria-invalid={Boolean(errorAt(errors, `${p}.rows.${r}.label`))}
                className={controlClasses(Boolean(errorAt(errors, `${p}.rows.${r}.label`)), "font-medium")}
              />
              <RowControls
                index={r}
                count={data.rows.length}
                label={t("rowN", { n: r + 1 })}
                onMove={(to) => set({ ...data, rows: moveItem(data.rows, r, to) })}
                onRemove={() => set({ ...data, rows: data.rows.filter((_, i) => i !== r) })}
              />
            </div>
            <div className="grid gap-2 sm:grid-cols-2">
              {data.columns.map((c, ci) => (
                <textarea
                  key={ci}
                  rows={2}
                  value={row.values[ci] ?? ""}
                  onChange={(e) => {
                    const values = data.columns.map((_, i) => (i === ci ? e.target.value : (row.values[i] ?? "")));
                    setRow(r, { values });
                  }}
                  aria-label={`${row.label || t("rowN", { n: r + 1 })}: ${iconedText(c, "label") || t("columnN", { n: ci + 1 })}`}
                  placeholder={iconedText(c, "label")}
                  className={controlClasses(Boolean(errorAt(errors, `${p}.rows.${r}.values.${ci}`)), "h-auto py-2")}
                />
              ))}
            </div>
            <ListError errors={errors} path={`${p}.rows.${r}.values`} />
          </div>
        ))}
        <ListError errors={errors} path={`${p}.rows`} />
        {data.rows.length < 15 ? (
          <AddButton
            label={t("addRow")}
            onClick={() => set({ ...data, rows: [...data.rows, { label: "", values: data.columns.map(() => "") }] })}
          />
        ) : null}
      </fieldset>
      <ClientIssues issues={issues} />
    </Layout>
  );
}

type TimelineEvent = { when: string; title: string; detail?: string; icon?: string };

export function TimelineEditor({ type, at, payload, errors, replacePayload }: EditorProps) {
  const t = useTranslations("content.visual");
  const { valid, issues } = useClientIssues(type, payload);
  const events = Array.isArray(payload.events) ? (payload.events as TimelineEvent[]) : [];
  const p = `${at}.payload.events`;
  const set = (next: TimelineEvent[]) => replacePayload({ ...payload, events: next });
  const update = (i: number, patch: Partial<TimelineEvent>) =>
    set(
      events.map((e, j) => {
        if (j !== i) return e;
        const next = { ...e, ...patch };
        if (!next.detail) delete next.detail;
        if (!next.icon) delete next.icon;
        return next;
      }),
    );

  return (
    <Layout type={type} payload={payload} valid={valid}>
      <fieldset className="flex min-w-0 flex-col gap-3">
        <legend className="mb-1.5 text-sm font-medium text-ink">{t("events")}</legend>
        {events.map((e, i) => (
          <div key={i} className="flex flex-col gap-2 rounded-control border border-rule p-3">
            <div className="flex items-start gap-2">
              <div className="grid min-w-0 flex-1 gap-2 sm:grid-cols-[9rem_1fr]">
                <input
                  value={e.when}
                  onChange={(ev) => update(i, { when: ev.target.value })}
                  placeholder={t("when")}
                  aria-label={`${t("when")} ${i + 1}`}
                  aria-invalid={Boolean(errorAt(errors, `${p}.${i}.when`))}
                  className={controlClasses(Boolean(errorAt(errors, `${p}.${i}.when`)), "measured text-sm")}
                />
                <input
                  value={e.title}
                  onChange={(ev) => update(i, { title: ev.target.value })}
                  placeholder={t("eventTitle")}
                  aria-label={`${t("eventTitle")} ${i + 1}`}
                  aria-invalid={Boolean(errorAt(errors, `${p}.${i}.title`))}
                  className={controlClasses(Boolean(errorAt(errors, `${p}.${i}.title`)))}
                />
              </div>
              <RowControls
                index={i}
                count={events.length}
                label={t("eventN", { n: i + 1 })}
                onMove={(to) => set(moveItem(events, i, to))}
                onRemove={() => set(events.filter((_, j) => j !== i))}
              />
            </div>
            <textarea
              rows={2}
              value={e.detail ?? ""}
              onChange={(ev) => update(i, { detail: ev.target.value })}
              placeholder={t("detailOptional")}
              aria-label={`${t("detail")} ${i + 1}`}
              className={controlClasses(Boolean(errorAt(errors, `${p}.${i}.detail`)), "h-auto py-2")}
            />
            <IconField
              what={t("eventN", { n: i + 1 })}
              value={e.icon}
              onChange={(icon) => update(i, { icon })}
              error={errorAt(errors, `${p}.${i}.icon`)}
            />
            <ListError errors={errors} path={`${p}.${i}.when`} />
            <ListError errors={errors} path={`${p}.${i}.title`} />
          </div>
        ))}
        <ListError errors={errors} path={p} />
        {events.length < 20 ? (
          <AddButton label={t("addEvent")} onClick={() => set([...events, { when: "", title: "" }])} />
        ) : null}
      </fieldset>
      <ClientIssues issues={issues} />
    </Layout>
  );
}

type ZoomItem = { id: string; label: string; note?: string; detail?: string; tone?: string; icon?: string };
type ZoomLevel = {
  title: string;
  caption?: string;
  same_as_above?: string;
  items: ZoomItem[];
  focus?: string;
};

const ZOOM_TONES = ["plain", "accent", "attn", "muted"] as const;

function freeItemId(items: ZoomItem[]): string {
  let n = items.length + 1;
  while (items.some((i) => i.id === `item-${n}`)) n++;
  return `item-${n}`;
}

/** Keeps the levels consistent as they change: a target on every level but the last, none on it, and no "same as above" on the first. */
function fixZoomLevels(levels: ZoomLevel[]): ZoomLevel[] {
  return levels.map((l, i) => {
    const next = { ...l };
    if (i === levels.length - 1) delete next.focus;
    else if (!l.items.some((it) => it.id === l.focus)) next.focus = l.items[0]?.id;
    if (i === 0) delete next.same_as_above;
    return next;
  });
}

export function ZoomEditor({ type, at, payload, errors, replacePayload }: EditorProps) {
  const t = useTranslations("content.visual");
  const { valid, issues } = useClientIssues(type, payload);
  const levels = Array.isArray(payload.levels) ? (payload.levels as ZoomLevel[]) : [];
  const p = `${at}.payload.levels`;
  const set = (next: ZoomLevel[]) => replacePayload({ ...payload, levels: fixZoomLevels(next) });
  const patchLevel = (i: number, patch: Partial<ZoomLevel>) => {
    set(
      levels.map((l, j) => {
        if (j !== i) return l;
        const next = { ...l, ...patch };
        for (const k of ["caption", "same_as_above"] as const) if (next[k] === "") delete next[k];
        return next;
      }),
    );
  };
  const patchItems = (i: number, items: ZoomItem[]) => patchLevel(i, { items });
  const patchItem = (i: number, j: number, patch: Partial<ZoomItem>) =>
    patchItems(
      i,
      levels[i].items.map((it, k) => {
        if (k !== j) return it;
        const next = { ...it, ...patch };
        for (const key of ["note", "detail", "icon"] as const) if (!next[key]) delete next[key];
        if (next.tone === "plain") delete next.tone;
        return next;
      }),
    );

  return (
    <Layout type={type} payload={payload} valid={valid}>
      <div className="flex min-w-0 flex-col gap-4">
        <p className="text-sm font-medium text-ink">{t("zoomLevels")}</p>
        {levels.map((level, i) => {
          const last = i === levels.length - 1;
          const lp = `${p}.${i}`;
          return (
            <fieldset
              key={i}
              aria-label={t("levelN", { n: i + 1 })}
              className="flex min-w-0 flex-col gap-3 rounded-control border border-rule p-3"
            >
              <div className="flex items-center justify-between gap-2">
                <p className="text-sm font-medium text-ink">{t("levelN", { n: i + 1 })}</p>
                <RowControls
                  index={i}
                  count={levels.length}
                  label={t("levelN", { n: i + 1 })}
                  onMove={(to) => set(moveItem(levels, i, to))}
                  onRemove={levels.length > 2 ? () => set(levels.filter((_, j) => j !== i)) : undefined}
                />
              </div>
              <InputRow
                label={t("levelTitle")}
                value={level.title ?? ""}
                error={errorAt(errors, `${lp}.title`)}
                onChange={(v) => patchLevel(i, { title: v })}
              />
              <TextArea
                label={t("levelCaption")}
                value={level.caption ?? ""}
                rows={2}
                error={errorAt(errors, `${lp}.caption`)}
                onChange={(v) => patchLevel(i, { caption: v })}
              />
              {i > 0 ? (
                <TextArea
                  label={t("sameAsAbove")}
                  value={level.same_as_above ?? ""}
                  rows={2}
                  hint={t("sameAsAboveHint")}
                  error={errorAt(errors, `${lp}.same_as_above`)}
                  onChange={(v) => patchLevel(i, { same_as_above: v })}
                />
              ) : null}
              {!last ? (
                <SelectRow
                  label={t("zoomTarget")}
                  value={level.focus ?? ""}
                  options={level.items.map((it, j) => ({ value: it.id, label: it.label || t("itemN", { n: j + 1 }) }))}
                  error={errorAt(errors, `${lp}.focus`)}
                  onChange={(v) => patchLevel(i, { focus: v })}
                />
              ) : null}
              <div className="flex min-w-0 flex-col gap-2">
                <p className="text-sm font-medium text-ink">{t("zoomItems")}</p>
                {level.items.map((it, j) => (
                  <div key={j} className="flex flex-col gap-2 rounded-control border border-rule p-3">
                    <div className="flex items-start gap-2">
                      <div className="grid min-w-0 flex-1 gap-2 sm:grid-cols-2">
                        <input
                          value={it.label}
                          onChange={(ev) => patchItem(i, j, { label: ev.target.value })}
                          placeholder={t("itemLabel")}
                          aria-label={`${t("itemLabel")} ${j + 1}`}
                          aria-invalid={Boolean(errorAt(errors, `${lp}.items.${j}.label`))}
                          className={controlClasses(Boolean(errorAt(errors, `${lp}.items.${j}.label`)))}
                        />
                        <input
                          value={it.note ?? ""}
                          onChange={(ev) => patchItem(i, j, { note: ev.target.value })}
                          placeholder={t("itemNote")}
                          aria-label={`${t("itemNote")} ${j + 1}`}
                          aria-invalid={Boolean(errorAt(errors, `${lp}.items.${j}.note`))}
                          className={controlClasses(
                            Boolean(errorAt(errors, `${lp}.items.${j}.note`)),
                            "measured text-sm",
                          )}
                        />
                      </div>
                      <RowControls
                        index={j}
                        count={level.items.length}
                        label={t("itemN", { n: j + 1 })}
                        onMove={(to) => patchItems(i, moveItem(level.items, j, to))}
                        onRemove={
                          level.items.length > 2
                            ? () =>
                                patchItems(
                                  i,
                                  level.items.filter((_, k) => k !== j),
                                )
                            : undefined
                        }
                      />
                    </div>
                    <textarea
                      rows={2}
                      value={it.detail ?? ""}
                      onChange={(ev) => patchItem(i, j, { detail: ev.target.value })}
                      placeholder={t("detailOptional")}
                      aria-label={`${t("itemDetail")} ${j + 1}`}
                      className={controlClasses(Boolean(errorAt(errors, `${lp}.items.${j}.detail`)), "h-auto py-2")}
                    />
                    <select
                      value={it.tone ?? "plain"}
                      onChange={(ev) => patchItem(i, j, { tone: ev.target.value })}
                      aria-label={`${t("itemTone")} ${j + 1}`}
                      className={controlClasses(false)}
                    >
                      {ZOOM_TONES.map((tone) => (
                        <option key={tone} value={tone}>
                          {t(`zoomTones.${tone}`)}
                        </option>
                      ))}
                    </select>
                    <IconField
                      what={t("itemN", { n: j + 1 })}
                      value={it.icon}
                      onChange={(icon) => patchItem(i, j, { icon })}
                      error={errorAt(errors, `${lp}.items.${j}.icon`)}
                    />
                    <ListError errors={errors} path={`${lp}.items.${j}.id`} />
                    <ListError errors={errors} path={`${lp}.items.${j}.label`} />
                    <ListError errors={errors} path={`${lp}.items.${j}.note`} />
                    <ListError errors={errors} path={`${lp}.items.${j}.detail`} />
                  </div>
                ))}
                <ListError errors={errors} path={`${lp}.items`} />
                {level.items.length < 8 ? (
                  <AddButton
                    label={t("addItem")}
                    onClick={() => patchItems(i, [...level.items, { id: freeItemId(level.items), label: "" }])}
                  />
                ) : null}
              </div>
            </fieldset>
          );
        })}
        <ListError errors={errors} path={p} />
        {levels.length < 5 ? (
          <AddButton
            label={t("addLevel")}
            onClick={() =>
              set([
                ...levels,
                {
                  title: "",
                  items: [
                    { id: "item-1", label: "" },
                    { id: "item-2", label: "" },
                  ],
                },
              ])
            }
          />
        ) : null}
      </div>
      <ClientIssues issues={issues} />
    </Layout>
  );
}

type SpectrumMarker = {
  id: string;
  label: string;
  value?: number;
  note?: string;
  detail?: string;
  tone?: string;
  icon?: string;
};
type SpectrumBand = { from?: number; to?: number; label: string; tone?: string };
const SPECTRUM_SCALES = ["linear", "log", "ordinal"] as const;

/** A number field that keeps what you type ("1e", "0.") while the payload holds the number, or nothing when it is not one. */
function NumberRow({
  label,
  value,
  error,
  onChange,
}: {
  label: string;
  value: number | undefined;
  error?: string;
  onChange: (value: number | undefined) => void;
}) {
  const [typed, setTyped] = useState(value === undefined ? "" : String(value));
  // What you typed stays on screen while it still means the payload's value (a partial "1e" means none);
  // when the payload changes from outside (another scale, a reset) the field follows it.
  const parsed = typed.trim() === "" ? undefined : Number(typed);
  const text = (Number.isFinite(parsed) ? parsed === value : value === undefined)
    ? typed
    : value === undefined
      ? ""
      : String(value);
  return (
    <InputRow
      label={label}
      measured
      value={text}
      error={error}
      onChange={(v) => {
        setTyped(v);
        const n = v.trim() === "" ? undefined : Number(v);
        onChange(n !== undefined && Number.isFinite(n) ? n : undefined);
      }}
    />
  );
}

export function SpectrumEditor({ type, at, payload, errors, replacePayload }: EditorProps) {
  const t = useTranslations("content.visual");
  const { valid, issues } = useClientIssues(type, payload);
  const scale = String(payload.scale ?? "linear");
  const numeric = scale !== "ordinal";
  const ends = (payload.ends ?? {}) as { low?: string; high?: string };
  const markers = Array.isArray(payload.markers) ? (payload.markers as SpectrumMarker[]) : [];
  const bands = Array.isArray(payload.bands) ? (payload.bands as SpectrumBand[]) : [];
  const p = `${at}.payload`;
  const put = (patch: Payload) => {
    const next = { ...payload, ...patch };
    for (const k of Object.keys(next)) if (next[k] === undefined) delete next[k];
    replacePayload(next);
  };
  const setMarkers = (next: SpectrumMarker[]) => put({ markers: next });
  const setBands = (next: SpectrumBand[]) => put({ bands: next.length ? next : undefined });
  const patchMarker = (i: number, patch: Partial<SpectrumMarker>) =>
    setMarkers(
      markers.map((m, j) => {
        if (j !== i) return m;
        const next = { ...m, ...patch };
        for (const key of ["note", "detail", "value", "icon"] as const) {
          if (next[key] === undefined || next[key] === "") delete next[key];
        }
        if (next.tone === "plain") delete next.tone;
        return next;
      }),
    );
  const patchBand = (i: number, patch: Partial<SpectrumBand>) =>
    setBands(
      bands.map((b, j) => {
        if (j !== i) return b;
        const next = { ...b, ...patch };
        if (next.tone === "plain") delete next.tone;
        return next;
      }),
    );
  const freeId = () => {
    let n = markers.length + 1;
    while (markers.some((m) => m.id === `marker-${n}`)) n++;
    return `marker-${n}`;
  };
  function changeScale(next: string) {
    if (next !== "ordinal") return put({ scale: next });
    // An ordinal scale has no numbers: drop the unit, the bands and every value.
    put({
      scale: next,
      unit: undefined,
      bands: undefined,
      markers: markers.map(({ value: _v, ...m }) => (void _v, m)),
    });
  }

  return (
    <Layout type={type} payload={payload} valid={valid}>
      <div className="flex min-w-0 flex-col gap-4">
        <SelectRow
          label={t("spectrumScale")}
          value={scale}
          options={SPECTRUM_SCALES.map((v) => ({ value: v, label: t(`spectrumScales.${v}`) }))}
          error={errorAt(errors, `${p}.scale`)}
          onChange={changeScale}
        />
        {numeric ? (
          <InputRow
            label={t("spectrumUnit")}
            optional
            value={String(payload.unit ?? "")}
            hint={t("spectrumUnitHint")}
            error={errorAt(errors, `${p}.unit`)}
            onChange={(v) => put({ unit: v === "" ? undefined : v })}
          />
        ) : null}
        <div className="grid gap-3 sm:grid-cols-2">
          <InputRow
            label={t("spectrumLow")}
            value={ends.low ?? ""}
            error={errorAt(errors, `${p}.ends.low`)}
            onChange={(v) => put({ ends: { ...ends, low: v } })}
          />
          <InputRow
            label={t("spectrumHigh")}
            value={ends.high ?? ""}
            error={errorAt(errors, `${p}.ends.high`)}
            onChange={(v) => put({ ends: { ...ends, high: v } })}
          />
        </div>

        {numeric ? (
          <div className="flex min-w-0 flex-col gap-2">
            <p className="text-sm font-medium text-ink">{t("spectrumBands")}</p>
            {bands.map((b, i) => (
              <fieldset
                key={i}
                aria-label={t("bandN", { n: i + 1 })}
                className="flex min-w-0 flex-col gap-2 rounded-control border border-rule p-3"
              >
                <div className="flex items-center justify-between gap-2">
                  <p className="text-sm font-medium text-ink">{t("bandN", { n: i + 1 })}</p>
                  <RowControls
                    index={i}
                    count={bands.length}
                    label={t("bandN", { n: i + 1 })}
                    onMove={(to) => setBands(moveItem(bands, i, to))}
                    onRemove={() => setBands(bands.filter((_, j) => j !== i))}
                  />
                </div>
                <div className="grid gap-2 sm:grid-cols-2">
                  <NumberRow
                    label={t("bandFrom")}
                    value={b.from}
                    error={errorAt(errors, `${p}.bands.${i}.from`)}
                    onChange={(v) => patchBand(i, { from: v })}
                  />
                  <NumberRow
                    label={t("bandTo")}
                    value={b.to}
                    error={errorAt(errors, `${p}.bands.${i}.to`)}
                    onChange={(v) => patchBand(i, { to: v })}
                  />
                </div>
                <InputRow
                  label={t("bandLabel")}
                  value={b.label ?? ""}
                  error={errorAt(errors, `${p}.bands.${i}.label`)}
                  onChange={(v) => patchBand(i, { label: v })}
                />
                <SelectRow
                  label={t("itemTone")}
                  value={b.tone ?? "plain"}
                  options={ZOOM_TONES.map((tone) => ({ value: tone, label: t(`zoomTones.${tone}`) }))}
                  onChange={(v) => patchBand(i, { tone: v })}
                />
                <ListError errors={errors} path={`${p}.bands.${i}`} />
              </fieldset>
            ))}
            <ListError errors={errors} path={`${p}.bands`} />
            {bands.length < 4 ? (
              <AddButton label={t("addBand")} onClick={() => setBands([...bands, { label: "" }])} />
            ) : null}
          </div>
        ) : null}

        <div className="flex min-w-0 flex-col gap-2">
          <p className="text-sm font-medium text-ink">{t("spectrumMarkers")}</p>
          {markers.map((m, i) => {
            const mp = `${p}.markers.${i}`;
            return (
              <fieldset
                key={i}
                aria-label={t("markerN", { n: i + 1 })}
                className="flex min-w-0 flex-col gap-2 rounded-control border border-rule p-3"
              >
                <div className="flex items-center justify-between gap-2">
                  <p className="text-sm font-medium text-ink">{t("markerN", { n: i + 1 })}</p>
                  <RowControls
                    index={i}
                    count={markers.length}
                    label={t("markerN", { n: i + 1 })}
                    onMove={(to) => setMarkers(moveItem(markers, i, to))}
                    onRemove={markers.length > 2 ? () => setMarkers(markers.filter((_, j) => j !== i)) : undefined}
                  />
                </div>
                <div className="grid gap-2 sm:grid-cols-2">
                  <InputRow
                    label={t("itemLabel")}
                    value={m.label ?? ""}
                    error={errorAt(errors, `${mp}.label`)}
                    onChange={(v) => patchMarker(i, { label: v })}
                  />
                  {numeric ? (
                    <NumberRow
                      label={t("markerValue")}
                      value={m.value}
                      error={errorAt(errors, `${mp}.value`)}
                      onChange={(v) => patchMarker(i, { value: v })}
                    />
                  ) : null}
                </div>
                <InputRow
                  label={t("itemNote")}
                  optional
                  value={m.note ?? ""}
                  error={errorAt(errors, `${mp}.note`)}
                  onChange={(v) => patchMarker(i, { note: v })}
                />
                <TextArea
                  label={t("itemDetail")}
                  value={m.detail ?? ""}
                  rows={2}
                  error={errorAt(errors, `${mp}.detail`)}
                  onChange={(v) => patchMarker(i, { detail: v })}
                />
                <SelectRow
                  label={t("itemTone")}
                  value={m.tone ?? "plain"}
                  options={ZOOM_TONES.map((tone) => ({ value: tone, label: t(`zoomTones.${tone}`) }))}
                  onChange={(v) => patchMarker(i, { tone: v })}
                />
                <IconField
                  what={t("markerN", { n: i + 1 })}
                  value={m.icon}
                  onChange={(icon) => patchMarker(i, { icon })}
                  error={errorAt(errors, `${mp}.icon`)}
                />
                <ListError errors={errors} path={`${mp}.id`} />
              </fieldset>
            );
          })}
          <ListError errors={errors} path={`${p}.markers`} />
          {markers.length < 12 ? (
            <AddButton label={t("addMarker")} onClick={() => setMarkers([...markers, { id: freeId(), label: "" }])} />
          ) : null}
        </div>
      </div>
      <ClientIssues issues={issues} />
    </Layout>
  );
}

type TensionSetting = {
  id: string;
  label: string;
  position?: number;
  text: string;
  left_effect?: string;
  right_effect?: string;
};
type TensionSide = { label?: string; description?: string };

export function TensionEditor({ type, at, payload, errors, replacePayload }: EditorProps) {
  const t = useTranslations("content.visual");
  const { valid, issues } = useClientIssues(type, payload);
  const left = (payload.left ?? {}) as TensionSide;
  const right = (payload.right ?? {}) as TensionSide;
  const settings = Array.isArray(payload.settings) ? (payload.settings as TensionSetting[]) : [];
  const recommended = payload.recommended as { setting?: string; note?: string } | undefined;
  const p = `${at}.payload`;
  const put = (patch: Payload) => {
    const next = { ...payload, ...patch };
    for (const k of Object.keys(next)) if (next[k] === undefined) delete next[k];
    replacePayload(next);
  };
  const putSide = (key: "left" | "right", patch: Partial<TensionSide>) => {
    const next = { ...(key === "left" ? left : right), ...patch };
    if (next.description === "") delete next.description;
    put({ [key]: next });
  };
  const setSettings = (next: TensionSetting[]) => {
    const has = (id?: string) => next.some((s) => s.id === id);
    put({
      settings: next,
      // A reference to a setting that is gone goes with it.
      initial: has(payload.initial as string) ? payload.initial : undefined,
      recommended: recommended && has(recommended.setting) ? recommended : undefined,
    });
  };
  const patchSetting = (i: number, patch: Partial<TensionSetting>) =>
    setSettings(
      settings.map((s, j) => {
        if (j !== i) return s;
        const next = { ...s, ...patch };
        for (const key of ["left_effect", "right_effect"] as const) if (!next[key]) delete next[key];
        if (next.position === undefined) delete next.position;
        return next;
      }),
    );
  const freeId = () => {
    let n = settings.length + 1;
    while (settings.some((s) => s.id === `setting-${n}`)) n++;
    return `setting-${n}`;
  };
  const addSetting = () => {
    const last = settings.at(-1)?.position ?? 0;
    const position = last < 100 ? Math.round((last + (100 - last) / 2) * 100) / 100 : 100;
    setSettings([...settings, { id: freeId(), label: "", position, text: "" }]);
  };
  const settingOptions = [
    { value: "", label: t("tensionNoSetting") },
    ...settings.map((s, i) => ({ value: s.id, label: s.label || t("settingN", { n: i + 1 }) })),
  ];

  return (
    <Layout type={type} payload={payload} valid={valid}>
      <div className="flex min-w-0 flex-col gap-4">
        {(["left", "right"] as const).map((key) => {
          const side = key === "left" ? left : right;
          return (
            <div key={key} className="grid gap-3 sm:grid-cols-2">
              <InputRow
                label={t(key === "left" ? "tensionLeft" : "tensionRight")}
                value={side.label ?? ""}
                error={errorAt(errors, `${p}.${key}.label`)}
                onChange={(v) => putSide(key, { label: v })}
              />
              <InputRow
                label={t("sideDescription")}
                optional
                value={side.description ?? ""}
                error={errorAt(errors, `${p}.${key}.description`)}
                onChange={(v) => putSide(key, { description: v })}
              />
            </div>
          );
        })}

        <div className="flex min-w-0 flex-col gap-2">
          <p className="text-sm font-medium text-ink">{t("tensionSettings")}</p>
          {settings.map((s, i) => {
            const sp = `${p}.settings.${i}`;
            return (
              <fieldset
                key={s.id}
                aria-label={t("settingN", { n: i + 1 })}
                className="flex min-w-0 flex-col gap-2 rounded-control border border-rule p-3"
              >
                <div className="flex items-center justify-between gap-2">
                  <p className="text-sm font-medium text-ink">{t("settingN", { n: i + 1 })}</p>
                  <RowControls
                    index={i}
                    count={settings.length}
                    label={t("settingN", { n: i + 1 })}
                    onMove={(to) => setSettings(moveItem(settings, i, to))}
                    onRemove={settings.length > 2 ? () => setSettings(settings.filter((_, j) => j !== i)) : undefined}
                  />
                </div>
                <div className="grid gap-2 sm:grid-cols-2">
                  <InputRow
                    label={t("itemLabel")}
                    value={s.label ?? ""}
                    error={errorAt(errors, `${sp}.label`)}
                    onChange={(v) => patchSetting(i, { label: v })}
                  />
                  <NumberRow
                    label={t("settingPosition")}
                    value={s.position}
                    error={errorAt(errors, `${sp}.position`)}
                    onChange={(v) => patchSetting(i, { position: v })}
                  />
                </div>
                <TextArea
                  label={t("settingText")}
                  value={s.text ?? ""}
                  rows={3}
                  error={errorAt(errors, `${sp}.text`)}
                  onChange={(v) => patchSetting(i, { text: v })}
                />
                <InputRow
                  label={t("settingLeftEffect")}
                  optional
                  value={s.left_effect ?? ""}
                  error={errorAt(errors, `${sp}.left_effect`)}
                  onChange={(v) => patchSetting(i, { left_effect: v })}
                />
                <InputRow
                  label={t("settingRightEffect")}
                  optional
                  value={s.right_effect ?? ""}
                  error={errorAt(errors, `${sp}.right_effect`)}
                  onChange={(v) => patchSetting(i, { right_effect: v })}
                />
                <ListError errors={errors} path={`${sp}.id`} />
              </fieldset>
            );
          })}
          <ListError errors={errors} path={`${p}.settings`} />
          {settings.length < 7 ? <AddButton label={t("addSetting")} onClick={addSetting} /> : null}
        </div>

        <div className="grid gap-3 sm:grid-cols-2">
          <SelectRow
            label={t("tensionInitial")}
            value={String(payload.initial ?? "")}
            options={settingOptions}
            error={errorAt(errors, `${p}.initial`)}
            onChange={(v) => put({ initial: v === "" ? undefined : v })}
          />
          <SelectRow
            label={t("tensionRecommended")}
            value={recommended?.setting ?? ""}
            options={settingOptions}
            error={errorAt(errors, `${p}.recommended.setting`)}
            onChange={(v) => put({ recommended: v === "" ? undefined : { ...recommended, setting: v } })}
          />
        </div>
        {recommended ? (
          <InputRow
            label={t("tensionRecommendedNote")}
            optional
            value={recommended.note ?? ""}
            error={errorAt(errors, `${p}.recommended.note`)}
            onChange={(v) =>
              put({ recommended: v === "" ? { setting: recommended.setting } : { ...recommended, note: v } })
            }
          />
        ) : null}
      </div>
      <ClientIssues issues={issues} />
    </Layout>
  );
}

type ClusterGroup = { id: string; label?: string; tone?: string; common?: string };
type ClusterItem = {
  id: string;
  label?: string;
  groups?: string[];
  kind?: string;
  ref?: string;
  detail?: string;
  icon?: string;
};

export function ClusterEditor({ type, at, payload, errors, replacePayload }: EditorProps) {
  const t = useTranslations("content.visual");
  const { valid, issues } = useClientIssues(type, payload);
  const groups = Array.isArray(payload.groups) ? (payload.groups as ClusterGroup[]) : [];
  const items = Array.isArray(payload.items) ? (payload.items as ClusterItem[]) : [];
  const p = `${at}.payload`;
  const set = (next: { groups?: ClusterGroup[]; items?: ClusterItem[] }) => replacePayload({ ...payload, ...next });
  const clean = <T extends object>(o: T, keys: (keyof T)[]) => {
    for (const k of keys) if (!o[k]) delete o[k];
    return o;
  };
  const patchGroup = (i: number, patch: Partial<ClusterGroup>) =>
    set({ groups: groups.map((g, j) => (j === i ? clean({ ...g, ...patch }, ["tone"]) : g)) });
  // Removing a group takes it out of every item that named it.
  const removeGroup = (i: number) =>
    set({
      groups: groups.filter((_, j) => j !== i),
      items: items.map((it) => ({ ...it, groups: (it.groups ?? []).filter((g) => g !== groups[i].id) })),
    });
  const patchItem = (i: number, patch: Partial<ClusterItem>) =>
    set({
      items: items.map((it, j) => (j === i ? clean({ ...it, ...patch }, ["kind", "ref", "detail", "icon"]) : it)),
    });
  const freeId = (list: { id: string }[], stem: string) => {
    let n = list.length + 1;
    while (list.some((x) => x.id === `${stem}-${n}`)) n++;
    return `${stem}-${n}`;
  };
  const toggleGroup = (i: number, groupId: string) => {
    const has = items[i].groups ?? [];
    patchItem(i, { groups: has.includes(groupId) ? has.filter((g) => g !== groupId) : [...has, groupId] });
  };

  return (
    <Layout type={type} payload={payload} valid={valid}>
      <div className="flex min-w-0 flex-col gap-4">
        <div className="flex min-w-0 flex-col gap-2">
          <p className="text-sm font-medium text-ink">{t("clusterGroups")}</p>
          {groups.map((g, i) => {
            const gp = `${p}.groups.${i}`;
            return (
              <fieldset
                key={g.id}
                aria-label={t("groupN", { n: i + 1 })}
                className="flex min-w-0 flex-col gap-2 rounded-control border border-rule p-3"
              >
                <div className="flex items-center justify-between gap-2">
                  <p className="text-sm font-medium text-ink">{t("groupN", { n: i + 1 })}</p>
                  <RowControls
                    index={i}
                    count={groups.length}
                    label={t("groupN", { n: i + 1 })}
                    onMove={(to) => set({ groups: moveItem(groups, i, to) })}
                    onRemove={groups.length > 2 ? () => removeGroup(i) : undefined}
                  />
                </div>
                <div className="grid gap-2 sm:grid-cols-2">
                  <InputRow
                    label={t("itemLabel")}
                    value={g.label ?? ""}
                    error={errorAt(errors, `${gp}.label`)}
                    onChange={(v) => patchGroup(i, { label: v })}
                  />
                  <SelectRow
                    label={t("itemTone")}
                    value={g.tone ?? ""}
                    options={[
                      { value: "", label: t("clusterTones.default") },
                      ...CLUSTER_TONES.map((tone) => ({ value: tone, label: t(`clusterTones.${tone}`) })),
                    ]}
                    onChange={(v) => patchGroup(i, { tone: v })}
                  />
                </div>
                <TextArea
                  label={t("groupCommon")}
                  value={g.common ?? ""}
                  rows={2}
                  error={errorAt(errors, `${gp}.common`)}
                  onChange={(v) => patchGroup(i, { common: v })}
                />
                <ListError errors={errors} path={`${gp}.id`} />
                <ListError errors={errors} path={gp} />
              </fieldset>
            );
          })}
          <ListError errors={errors} path={`${p}.groups`} />
          {groups.length < 6 ? (
            <AddButton
              label={t("addGroup")}
              onClick={() => set({ groups: [...groups, { id: freeId(groups, "group"), label: "", common: "" }] })}
            />
          ) : null}
        </div>

        <div className="flex min-w-0 flex-col gap-2">
          <p className="text-sm font-medium text-ink">{t("clusterItems")}</p>
          {items.map((it, i) => {
            const ip = `${p}.items.${i}`;
            const chosen = it.groups ?? [];
            return (
              <fieldset
                key={it.id}
                aria-label={t("clusterItemN", { n: i + 1 })}
                className="flex min-w-0 flex-col gap-2 rounded-control border border-rule p-3"
              >
                <div className="flex items-center justify-between gap-2">
                  <p className="text-sm font-medium text-ink">{t("clusterItemN", { n: i + 1 })}</p>
                  <RowControls
                    index={i}
                    count={items.length}
                    label={t("clusterItemN", { n: i + 1 })}
                    onMove={(to) => set({ items: moveItem(items, i, to) })}
                    onRemove={items.length > 2 ? () => set({ items: items.filter((_, j) => j !== i) }) : undefined}
                  />
                </div>
                <div className="grid gap-2 sm:grid-cols-3">
                  <InputRow
                    label={t("itemLabel")}
                    value={it.label ?? ""}
                    error={errorAt(errors, `${ip}.label`)}
                    onChange={(v) => patchItem(i, { label: v })}
                  />
                  <SelectRow
                    label={t("clusterKind")}
                    value={it.kind ?? ""}
                    options={[
                      { value: "", label: t("clusterTones.default") },
                      ...["concept", ...DEVICE_KINDS].map((k) => ({ value: k, label: k })),
                    ]}
                    onChange={(v) => patchItem(i, { kind: v })}
                  />
                  <InputRow
                    label={t("clusterRef")}
                    optional
                    measured
                    value={it.ref ?? ""}
                    hint={t("clusterRefHint")}
                    error={errorAt(errors, `${ip}.ref`)}
                    onChange={(v) => patchItem(i, { ref: v })}
                  />
                </div>
                <TextArea
                  label={t("itemDetail")}
                  value={it.detail ?? ""}
                  rows={2}
                  error={errorAt(errors, `${ip}.detail`)}
                  onChange={(v) => patchItem(i, { detail: v })}
                />
                <div role="group" aria-label={t("clusterItemGroups")} className="flex flex-wrap gap-x-4 gap-y-1">
                  {groups.map((g, gi) => {
                    const on = chosen.includes(g.id);
                    return (
                      <label key={g.id} className="flex items-center gap-1.5 text-sm text-ink">
                        <input
                          type="checkbox"
                          checked={on}
                          disabled={!on && chosen.length >= 2}
                          onChange={() => toggleGroup(i, g.id)}
                        />
                        {g.label || t("groupN", { n: gi + 1 })}
                      </label>
                    );
                  })}
                </div>
                <IconField
                  what={t("clusterItemN", { n: i + 1 })}
                  value={it.icon}
                  onChange={(icon) => patchItem(i, { icon })}
                  error={errorAt(errors, `${ip}.icon`)}
                />
                <ListError errors={errors} path={`${ip}.groups`} />
                <ListError errors={errors} path={`${ip}.id`} />
                <ListError errors={errors} path={ip} />
              </fieldset>
            );
          })}
          <ListError errors={errors} path={`${p}.items`} />
          {items.length < 24 ? (
            <AddButton
              label={t("addClusterItem")}
              onClick={() =>
                set({
                  items: [...items, { id: freeId(items, "item"), label: "", groups: groups[0] ? [groups[0].id] : [] }],
                })
              }
            />
          ) : null}
        </div>
      </div>
      <ClientIssues issues={issues} />
    </Layout>
  );
}

export function CalculatorEditor({ type, at, payload, errors, replacePayload }: EditorProps) {
  const t = useTranslations("content.visual");
  const { valid } = useClientIssues(type, payload);
  const tool = String(payload.tool ?? "cidr");
  return (
    <Layout type={type} payload={payload} valid={valid}>
      <SelectRow
        label={t("tool")}
        value={tool}
        options={CALCULATOR_TOOLS.map((v) => ({ value: v, label: t(`tools.${v}`) }))}
        error={errorAt(errors, `${at}.payload.tool`)}
        onChange={(v) => {
          const { initial: _drop, ...rest } = payload;
          void _drop;
          replacePayload({ ...rest, tool: v });
        }}
      />
      <InputRow
        label={t("initial")}
        optional
        measured
        value={String(payload.initial ?? "")}
        error={errorAt(errors, `${at}.payload.initial`) ?? (valid ? undefined : t("initialInvalid"))}
        hint={t(`initialHint.${tool}`)}
        onChange={(v) => {
          const { initial: _drop, ...rest } = payload;
          void _drop;
          replacePayload(v === "" ? rest : { ...rest, initial: v });
        }}
      />
    </Layout>
  );
}

type Option = { text: string; correct: boolean };
type Question = { prompt: string; options: Option[]; explanation: string };

export function KnowledgeCheckEditor({ type, at, payload, errors, replacePayload }: EditorProps) {
  const t = useTranslations("content.visual");
  const { valid, issues } = useClientIssues(type, payload);
  const questions = Array.isArray(payload.questions) ? (payload.questions as Question[]) : [];
  const p = `${at}.payload.questions`;
  const set = (next: Question[]) => replacePayload({ ...payload, questions: next });
  const update = (q: number, patch: Partial<Question>) =>
    set(questions.map((x, i) => (i === q ? { ...x, ...patch } : x)));
  const blank = (): Question => ({
    prompt: "",
    options: [
      { text: "", correct: true },
      { text: "", correct: false },
    ],
    explanation: "",
  });

  return (
    <Layout type={type} payload={payload} valid={valid}>
      <p className="text-sm text-muted">{t("ungradedNote")}</p>
      {questions.map((q, qi) => (
        <QuestionEditor
          key={qi}
          index={qi}
          count={questions.length}
          question={q}
          errors={errors}
          prefix={`${p}.${qi}`}
          onChange={(patch) => update(qi, patch)}
          onMove={(to) => set(moveItem(questions, qi, to))}
          onRemove={questions.length > 1 ? () => set(questions.filter((_, i) => i !== qi)) : undefined}
        />
      ))}
      <ListError errors={errors} path={p} />
      {questions.length < 3 ? (
        <AddButton label={t("addQuestion")} onClick={() => set([...questions, blank()])} />
      ) : null}
      <ClientIssues issues={issues} />
    </Layout>
  );
}

function QuestionEditor({
  index,
  count,
  question,
  errors,
  prefix,
  onChange,
  onMove,
  onRemove,
}: {
  index: number;
  count: number;
  question: Question;
  errors: FieldErrors;
  prefix: string;
  onChange: (patch: Partial<Question>) => void;
  onMove: (to: number) => void;
  onRemove?: () => void;
}) {
  const t = useTranslations("content.visual");
  const groupId = useId();
  const options = question.options ?? [];
  const setOption = (o: number, patch: Partial<Option>) =>
    onChange({ options: options.map((x, i) => (i === o ? { ...x, ...patch } : x)) });

  return (
    <fieldset className="flex min-w-0 flex-col gap-3 rounded-control border border-rule p-3">
      <legend className="sr-only">{t("questionN", { n: index + 1 })}</legend>
      <div className="flex items-center justify-between gap-2">
        <p aria-hidden className="text-sm font-medium text-ink">
          {t("questionN", { n: index + 1 })}
        </p>
        <RowControls
          index={index}
          count={count}
          label={t("questionN", { n: index + 1 })}
          onMove={onMove}
          onRemove={onRemove}
        />
      </div>
      <TextArea
        label={t("prompt")}
        value={question.prompt ?? ""}
        rows={2}
        error={errorAt(errors, `${prefix}.prompt`)}
        onChange={(v) => onChange({ prompt: v })}
      />
      <div className="flex flex-col gap-2">
        <p id={`${groupId}-options`} className="text-sm font-medium text-ink">
          {t("options")}
        </p>
        <p className="text-sm text-muted">{t("optionsHint")}</p>
        <ul className="flex flex-col gap-2" aria-labelledby={`${groupId}-options`}>
          {options.map((o, oi) => (
            <li key={oi} className="flex items-start gap-2">
              <label className="mt-2.5 flex shrink-0 items-center gap-1.5 text-xs text-muted">
                <input
                  type="checkbox"
                  checked={o.correct}
                  onChange={(e) => setOption(oi, { correct: e.target.checked })}
                  className="accent-[var(--color-accent)]"
                />
                {t("correct")}
              </label>
              <input
                value={o.text}
                onChange={(e) => setOption(oi, { text: e.target.value })}
                aria-label={t("optionN", { n: oi + 1 })}
                aria-invalid={Boolean(errorAt(errors, `${prefix}.options.${oi}.text`))}
                className={controlClasses(Boolean(errorAt(errors, `${prefix}.options.${oi}.text`)))}
              />
              <RowControls
                index={oi}
                count={options.length}
                label={t("optionN", { n: oi + 1 })}
                onMove={(to) => onChange({ options: moveItem(options, oi, to) })}
                onRemove={
                  options.length > 2 ? () => onChange({ options: options.filter((_, i) => i !== oi) }) : undefined
                }
              />
            </li>
          ))}
        </ul>
        <ListError errors={errors} path={`${prefix}.options`} />
        {options.length < 6 ? (
          <AddButton
            label={t("addOption")}
            onClick={() => onChange({ options: [...options, { text: "", correct: false }] })}
          />
        ) : null}
      </div>
      <TextArea
        label={t("explanation")}
        value={question.explanation ?? ""}
        rows={2}
        hint={t("explanationHint")}
        error={errorAt(errors, `${prefix}.explanation`)}
        onChange={(v) => onChange({ explanation: v })}
      />
    </fieldset>
  );
}

/** JSON-edited visual types get the generic editor; the four form types have their own. */
export const FORM_VISUAL_EDITORS = {
  comparison: ComparisonEditor,
  timeline: TimelineEditor,
  zoom: ZoomEditor,
  spectrum: SpectrumEditor,
  tension: TensionEditor,
  cluster: ClusterEditor,
  calculator: CalculatorEditor,
  "knowledge-check": KnowledgeCheckEditor,
} as const;
