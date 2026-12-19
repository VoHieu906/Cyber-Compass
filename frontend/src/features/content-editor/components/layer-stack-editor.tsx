"use client";

import { useTranslations } from "next-intl";
import { useState, type ReactNode } from "react";
import { Button } from "@/components/ui/button";
import type { LayerStack } from "@/features/learning/blocks/schemas";
import { errorAt, moveItem, type FieldErrors } from "../editor-state";
import type { BlockTypeInfo } from "../types";
import { InputRow, SelectRow, TextArea } from "./fields";
import { IconField } from "./icon-picker";
import { RowControls } from "./list-editors";
import { ClientIssues } from "./scene-editors";
import { AddButton, JsonVisualEditor, Layout, ListError, useClientIssues } from "./visual-editors";

/*
 * The one editor of the layer-stack block (F20, D105): scopes, layer and item kinds, layers (span, uses, via,
 * kind, items, facts, examples, note), shared points, and connections with their kinds (D107), beside the learner's own renderer. Every id is generated
 * and every reference is a picker, so an author never types an id. "Edit as JSON" switches to the raw payload for
 * anything the form leaves out; both edit the same payload.
 */

type Payload = Record<string, unknown>;
type Data = Partial<LayerStack>;
type Layer = LayerStack["layers"][number];
type Item = NonNullable<Layer["items"]>[number];
type Link = NonNullable<LayerStack["links"]>[number];
type LinkKind = NonNullable<LayerStack["link_kinds"]>[number];
type Props = {
  type: string;
  at: string;
  payload: Payload;
  errors: FieldErrors;
  replacePayload: (payload: Payload) => void;
  blockType: BlockTypeInfo | undefined;
  onJsonValidity: (invalid: boolean) => void;
};

const SLOTS = ["k1", "k2", "k3", "k4", "k5", "k6"] as const;
const SHAPES = ["circle", "diamond", "square", "hexagon", "triangle"] as const;
const TONES = ["plain", "accent", "attn", "muted"] as const;
const LINE_STYLES = ["solid", "dashed", "dotted", "bold"] as const;
const ARROWS = ["end", "start", "both", "none"] as const;

/** Drops optional keys left empty, so the payload stays the shape an author would write by hand. */
function tidy<T extends object>(o: T): T {
  for (const [k, v] of Object.entries(o))
    if (v === undefined || v === "" || (Array.isArray(v) && v.length === 0 && k !== "uses")) delete (o as Payload)[k];
  return o;
}
function freeId(taken: (string | undefined)[], stem: string) {
  let n = taken.filter(Boolean).length + 1;
  while (taken.includes(`${stem}-${n}`)) n++;
  return `${stem}-${n}`;
}

export function LayerStackEditor(props: Props) {
  const t = useTranslations("content.visual.layers");
  const [json, setJson] = useState(false);
  return (
    <div className="flex flex-col gap-3">
      <div>
        <Button variant="ghost" size="sm" aria-pressed={json} onClick={() => setJson(!json)}>
          {json ? t("formMode") : t("jsonMode")}
        </Button>
      </div>
      {json ? <JsonVisualEditor {...props} /> : <LayerStackForm {...props} />}
    </div>
  );
}

function LayerStackForm({ type, at, payload, errors, replacePayload }: Props) {
  const t = useTranslations("content.visual.layers");
  const tv = useTranslations("content.visual");
  const { valid, issues } = useClientIssues(type, payload);
  const d = payload as Data;
  const p = `${at}.payload`;
  const scopes = d.scopes ?? [];
  const layerKinds = d.layer_kinds ?? [];
  const itemKinds = d.item_kinds ?? [];
  const layers = d.layers ?? [];
  const overlaps = d.overlaps ?? [];
  const linkKinds = d.link_kinds ?? [];
  const links = d.links ?? [];
  const err = (path: string) => errorAt(errors, `${p}.${path}`);
  const set = (patch: Data) => replacePayload(tidy({ ...payload, ...patch }) as Payload);
  const setLayer = (i: number, patch: Partial<Layer>) =>
    set({ layers: layers.map((l, j) => (j === i ? tidy({ ...l, ...patch }) : l)) });
  const setItem = (li: number, ii: number, patch: Partial<Item>) =>
    setLayer(li, { items: (layers[li].items ?? []).map((it, j) => (j === ii ? tidy({ ...it, ...patch }) : it)) });
  // A layer another one points at needs an id; the form gives it one the first time it is picked.
  const ensureId = (i: number, list: Layer[]) => {
    if (list[i].id) return { list, id: list[i].id! };
    const id = freeId(list.map((l) => l.id), "layer");
    return { list: list.map((l, j) => (j === i ? { ...l, id } : l)), id };
  };
  const layerName = (l: Layer, i: number) => l.name || t("layerN", { n: i + 1 });
  // A connection names items by id; removing an item removes its connections.
  const linksWithout = (gone: string[]) => links.filter((k) => !gone.includes(k.from) && !gone.includes(k.to));
  const itemOptions = layers.flatMap((l, li) =>
    (l.items ?? []).map((it, ii) => ({ value: it.id, label: `${layerName(l, li)} · ${it.label || tv("itemN", { n: ii + 1 })}` })),
  );
  const setLink = (i: number, patch: Partial<Link>) => set({ links: links.map((k, j) => (j === i ? tidy({ ...k, ...patch }) : k)) });
  // A kind's new line style restyles its links, so the legend and the lines agree.
  const setLinkKind = (i: number, patch: Partial<LinkKind>) =>
    set({
      link_kinds: linkKinds.map((k, j) => (j === i ? tidy({ ...k, ...patch }) : k)),
      ...(patch.style
        ? { links: links.map((x) => (x.kind === linkKinds[i].id ? { ...x, style: patch.style! } : x)) }
        : {}),
    });

  const removeScope = (i: number) => {
    const id = scopes[i].id;
    set({
      scopes: scopes.filter((_, j) => j !== i),
      layers: layers.map((l) =>
        tidy({
          ...l,
          span: l.span?.filter((s) => s !== id),
          items: l.items?.map((it) => tidy({ ...it, at: it.at === id ? undefined : it.at })),
        }),
      ),
      overlaps: overlaps.filter((o) => o.at !== id),
    });
  };
  const removeLayer = (i: number) => {
    const id = layers[i].id;
    set({
      layers: layers.filter((_, j) => j !== i).map((l) => (id && l.uses ? { ...l, uses: l.uses.filter((u) => u !== id) } : l)),
      overlaps: overlaps.filter((o) => !id || !o.layers.includes(id)),
      links: linksWithout((layers[i].items ?? []).map((it) => it.id)),
    });
  };
  const toggleUses = (i: number, target: number) => {
    const { list, id } = ensureId(target, layers);
    const uses = list[i].uses ?? [];
    const next = uses.includes(id) ? uses.filter((u) => u !== id) : [...uses, id];
    set({ layers: list.map((l, j) => (j === i ? tidy({ ...l, uses: next, via: next.length ? l.via : undefined }) : l)) });
  };

  return (
    <Layout type={type} payload={payload} valid={valid}>
      <TextArea
        label={t("pattern")}
        hint={t("patternHint")}
        value={d.pattern ?? ""}
        rows={2}
        error={err("pattern")}
        onChange={(v) => set({ pattern: v })}
      />

      <Group title={t("scopes")} hint={t("scopesHint")}>
        {scopes.map((s, i) => (
          <Row
            key={s.id}
            title={t("scopeN", { n: i + 1 })}
            index={i}
            count={scopes.length}
            onMove={(to) => set({ scopes: moveItem(scopes, i, to) })}
            onRemove={() => removeScope(i)}
            error={<ListError errors={errors} path={`${p}.scopes.${i}`} />}
          >
            <InputRow
              label={tv("itemLabel")}
              value={s.label}
              error={err(`scopes.${i}.label`)}
              onChange={(v) => set({ scopes: scopes.map((x, j) => (j === i ? { ...x, label: v } : x)) })}
            />
            <IconField
              what={t("scopeN", { n: i + 1 })}
              value={s.icon}
              error={err(`scopes.${i}.icon`)}
              onChange={(icon) => set({ scopes: scopes.map((x, j) => (j === i ? tidy({ ...x, icon }) : x)) })}
            />
          </Row>
        ))}
        {scopes.length < 6 ? (
          <AddButton
            label={t("addScope")}
            onClick={() => set({ scopes: [...scopes, { id: freeId(scopes.map((s) => s.id), "scope"), label: "" }] })}
          />
        ) : null}
      </Group>

      <Group title={t("layerKinds")} hint={t("layerKindsHint")}>
        {layerKinds.map((k, i) => (
          <Row
            key={k.id}
            title={t("layerKindN", { n: i + 1 })}
            index={i}
            count={layerKinds.length}
            onMove={(to) => set({ layer_kinds: moveItem(layerKinds, i, to) })}
            onRemove={() =>
              set({
                layer_kinds: layerKinds.filter((_, j) => j !== i),
                layers: layers.map((l) => (l.kind === k.id ? tidy({ ...l, kind: undefined }) : l)),
              })
            }
            error={<ListError errors={errors} path={`${p}.layer_kinds.${i}`} />}
          >
            <div className="grid gap-2 sm:grid-cols-3">
              <InputRow
                label={tv("itemLabel")}
                value={k.label}
                error={err(`layer_kinds.${i}.label`)}
                onChange={(v) => set({ layer_kinds: layerKinds.map((x, j) => (j === i ? { ...x, label: v } : x)) })}
              />
              <SelectRow
                label={t("colour")}
                value={k.color}
                error={err(`layer_kinds.${i}.color`)}
                options={SLOTS.map((s) => ({ value: s, label: t(`colours.${s}`) }))}
                onChange={(v) =>
                  set({ layer_kinds: layerKinds.map((x, j) => (j === i ? { ...x, color: v as typeof x.color } : x)) })
                }
              />
              <SelectRow
                label={t("border")}
                value={k.style}
                options={(["base", "built", "side"] as const).map((s) => ({ value: s, label: t(`borders.${s}`) }))}
                onChange={(v) =>
                  set({ layer_kinds: layerKinds.map((x, j) => (j === i ? { ...x, style: v as typeof x.style } : x)) })
                }
              />
            </div>
          </Row>
        ))}
        {layerKinds.length < 4 ? (
          <AddButton
            label={t("addLayerKind")}
            onClick={() => {
              const color = SLOTS.find((s) => !layerKinds.some((k) => k.color === s)) ?? "k1";
              set({
                layer_kinds: [...layerKinds, { id: freeId(layerKinds.map((k) => k.id), "kind"), label: "", color, style: "base" }],
              });
            }}
          />
        ) : null}
      </Group>

      <Group title={t("itemKinds")} hint={t("itemKindsHint")}>
        {itemKinds.map((k, i) => (
          <Row
            key={k.id}
            title={t("itemKindN", { n: i + 1 })}
            index={i}
            count={itemKinds.length}
            onMove={(to) => set({ item_kinds: moveItem(itemKinds, i, to) })}
            onRemove={() =>
              set({
                item_kinds: itemKinds.filter((_, j) => j !== i),
                layers: layers.map((l) =>
                  tidy({ ...l, items: l.items?.map((it) => (it.kind === k.id ? tidy({ ...it, kind: undefined }) : it)) }),
                ),
              })
            }
            error={<ListError errors={errors} path={`${p}.item_kinds.${i}`} />}
          >
            <div className="grid gap-2 sm:grid-cols-3">
              <InputRow
                label={tv("itemLabel")}
                value={k.label}
                error={err(`item_kinds.${i}.label`)}
                onChange={(v) => set({ item_kinds: itemKinds.map((x, j) => (j === i ? { ...x, label: v } : x)) })}
              />
              <SelectRow
                label={t("shape")}
                value={k.shape}
                options={SHAPES.map((s) => ({ value: s, label: t(`shapes.${s}`) }))}
                onChange={(v) => set({ item_kinds: itemKinds.map((x, j) => (j === i ? { ...x, shape: v as typeof x.shape } : x)) })}
              />
              <SelectRow
                label={t("colour")}
                value={k.color ?? ""}
                options={[{ value: "", label: t("layerColour") }, ...SLOTS.map((s) => ({ value: s, label: t(`colours.${s}`) }))]}
                onChange={(v) =>
                  set({
                    item_kinds: itemKinds.map((x, j) =>
                      j === i ? tidy({ ...x, color: (v || undefined) as typeof x.color }) : x,
                    ),
                  })
                }
              />
            </div>
            <InputRow
              label={t("kindDescription")}
              optional
              value={k.description ?? ""}
              error={err(`item_kinds.${i}.description`)}
              onChange={(v) => set({ item_kinds: itemKinds.map((x, j) => (j === i ? tidy({ ...x, description: v }) : x)) })}
            />
          </Row>
        ))}
        {itemKinds.length < 6 ? (
          <AddButton
            label={t("addItemKind")}
            onClick={() =>
              set({
                item_kinds: [
                  ...itemKinds,
                  { id: freeId(itemKinds.map((k) => k.id), "item-kind"), label: "", shape: SHAPES[itemKinds.length % 5] },
                ],
              })
            }
          />
        ) : null}
      </Group>

      <Group title={t("layers")} hint={t("layersHint")}>
        {layers.map((l, i) => {
          const lp = `layers.${i}`;
          const items = l.items ?? [];
          const span = l.span ?? [];
          const spanned = scopes.filter((s) => !span.length || span.includes(s.id));
          return (
            <Row
              key={l.id ?? `#${i}`}
              title={layerName(l, i)}
              index={i}
              count={layers.length}
              onMove={(to) => set({ layers: moveItem(layers, i, to) })}
              onRemove={layers.length > 2 ? () => removeLayer(i) : undefined}
              error={<ListError errors={errors} path={`${p}.${lp}`} />}
            >
              <div className="grid gap-2 sm:grid-cols-[minmax(0,5rem)_minmax(0,1fr)_minmax(0,10rem)]">
                <InputRow label={t("tag")} optional measured value={l.tag ?? ""} error={err(`${lp}.tag`)} onChange={(v) => setLayer(i, { tag: v })} />
                <InputRow label={t("name")} value={l.name} error={err(`${lp}.name`)} onChange={(v) => setLayer(i, { name: v })} />
                <InputRow label={t("meta")} optional measured value={l.meta ?? ""} error={err(`${lp}.meta`)} onChange={(v) => setLayer(i, { meta: v })} />
              </div>
              <TextArea
                label={t("description")}
                value={l.description ?? ""}
                rows={2}
                error={err(`${lp}.description`)}
                onChange={(v) => setLayer(i, { description: v })}
              />
              <div className="grid gap-2 sm:grid-cols-3">
                {layerKinds.length ? (
                  <SelectRow
                    label={t("kind")}
                    value={l.kind ?? ""}
                    error={err(`${lp}.kind`)}
                    options={[{ value: "", label: t("none") }, ...layerKinds.map((k) => ({ value: k.id, label: k.label || k.id }))]}
                    onChange={(v) => setLayer(i, { kind: v || undefined })}
                  />
                ) : null}
                <SelectRow
                  label={t("open")}
                  value={l.open ?? ""}
                  options={[
                    { value: "", label: t("none") },
                    ...(["start", "end", "both"] as const).map((o) => ({ value: o, label: t(`opens.${o}`) })),
                  ]}
                  onChange={(v) =>
                    setLayer(i, { open: (v || undefined) as Layer["open"], open_label: v ? l.open_label : undefined })
                  }
                />
                {l.open ? (
                  <InputRow
                    label={t("openText")}
                    optional
                    hint={t("openTextHint")}
                    value={l.open_label ?? ""}
                    error={err(`${lp}.open_label`)}
                    onChange={(v) => setLayer(i, { open_label: v })}
                  />
                ) : null}
                {l.uses?.length ? (
                  <SelectRow
                    label={t("via")}
                    value={l.via ?? ""}
                    error={err(`${lp}.via`)}
                    options={[{ value: "", label: t("none") }, ...items.map((it) => ({ value: it.id, label: it.label || it.id }))]}
                    onChange={(v) => setLayer(i, { via: v || undefined })}
                  />
                ) : null}
              </div>
              {scopes.length ? (
                <Checks
                  label={t("span")}
                  hint={t("spanHint")}
                  error={err(`${lp}.span`)}
                  options={scopes.map((s, si) => ({ id: s.id, label: s.label || t("scopeN", { n: si + 1 }), on: span.includes(s.id) }))}
                  onToggle={(id) => setLayer(i, { span: span.includes(id) ? span.filter((s) => s !== id) : scopes.map((s) => s.id).filter((s) => s === id || span.includes(s)) })}
                />
              ) : null}
              <Checks
                label={t("uses")}
                hint={t("usesHint")}
                error={err(`${lp}.uses`)}
                options={layers
                  .map((o, oi) => ({ id: String(oi), label: layerName(o, oi), on: !!o.id && (l.uses ?? []).includes(o.id) }))
                  .filter((o) => o.id !== String(i))}
                onToggle={(oi) => toggleUses(i, Number(oi))}
              />
              <InputRow
                label={t("repeats")}
                optional
                hint={t("repeatsHint")}
                value={l.repeats ?? ""}
                error={err(`${lp}.repeats`)}
                onChange={(v) => setLayer(i, { repeats: v })}
              />
              <IconField what={layerName(l, i)} value={l.icon} error={err(`${lp}.icon`)} onChange={(icon) => setLayer(i, { icon })} />

              <div className="flex flex-col gap-2 border-l-2 border-rule pl-3">
                <p className="text-sm font-medium text-ink">{t("items")}</p>
                {items.map((it, ii) => {
                  const ip = `${lp}.items.${ii}`;
                  return (
                    <Row
                      key={it.id}
                      title={tv("itemN", { n: ii + 1 })}
                      index={ii}
                      count={items.length}
                      onMove={(to) => setLayer(i, { items: moveItem(items, ii, to) })}
                      onRemove={() =>
                        set({
                          layers: layers.map((x, j) =>
                            j === i ? tidy({ ...x, items: items.filter((_, k) => k !== ii), via: x.via === it.id ? undefined : x.via }) : x,
                          ),
                          links: linksWithout([it.id]),
                        })
                      }
                      error={<ListError errors={errors} path={`${p}.${ip}`} />}
                    >
                      <div className="grid gap-2 sm:grid-cols-3">
                        <InputRow label={tv("itemLabel")} value={it.label} error={err(`${ip}.label`)} onChange={(v) => setItem(i, ii, { label: v })} />
                        {scopes.length ? (
                          <SelectRow
                            label={t("at")}
                            value={it.at ?? ""}
                            error={err(`${ip}.at`)}
                            options={[{ value: "", label: t("none") }, ...spanned.map((s) => ({ value: s.id, label: s.label || s.id }))]}
                            onChange={(v) => setItem(i, ii, { at: v || undefined })}
                          />
                        ) : null}
                        {itemKinds.length ? (
                          <SelectRow
                            label={t("kind")}
                            value={it.kind ?? ""}
                            error={err(`${ip}.kind`)}
                            options={[{ value: "", label: t("none") }, ...itemKinds.map((k) => ({ value: k.id, label: k.label || k.id }))]}
                            onChange={(v) => setItem(i, ii, { kind: v || undefined })}
                          />
                        ) : (
                          <SelectRow
                            label={tv("itemTone")}
                            value={it.tone ?? "plain"}
                            options={TONES.map((tone) => ({ value: tone, label: tv(`zoomTones.${tone}`) }))}
                            onChange={(v) => setItem(i, ii, { tone: v === "plain" ? undefined : (v as Item["tone"]) })}
                          />
                        )}
                      </div>
                      <InputRow label={tv("itemNote")} optional value={it.note ?? ""} error={err(`${ip}.note`)} onChange={(v) => setItem(i, ii, { note: v })} />
                      <TextArea label={tv("itemDetail")} value={it.detail ?? ""} rows={2} error={err(`${ip}.detail`)} onChange={(v) => setItem(i, ii, { detail: v })} />
                      <IconField what={tv("itemN", { n: ii + 1 })} value={it.icon} error={err(`${ip}.icon`)} onChange={(icon) => setItem(i, ii, { icon })} />
                    </Row>
                  );
                })}
                <ListError errors={errors} path={`${p}.${lp}.items`} />
                {items.length < 8 ? (
                  <AddButton
                    label={tv("addItem")}
                    onClick={() =>
                      setLayer(i, { items: [...items, { id: freeId(layers.flatMap((x) => (x.items ?? []).map((y) => y.id)), "item"), label: "" }] })
                    }
                  />
                ) : null}
              </div>

              <Facts
                layer={l}
                errors={errors}
                at={`${p}.${lp}`}
                onChange={(patch) => setLayer(i, patch)}
              />
            </Row>
          );
        })}
        <ListError errors={errors} path={`${p}.layers`} />
        {layers.length < 12 ? (
          <AddButton
            label={t("addLayer")}
            onClick={() => set({ layers: [...layers, { id: freeId(layers.map((l) => l.id), "layer"), name: "" }] })}
          />
        ) : null}
      </Group>

      {scopes.length ? (
        <Group title={t("overlaps")} hint={t("overlapsHint")}>
          {overlaps.map((o, i) => {
            const op = `overlaps.${i}`;
            const named = layers.map((l, li) => ({ value: l.id ?? "", label: layerName(l, li) })).filter((x) => x.value);
            const patch = (next: Partial<typeof o>) => set({ overlaps: overlaps.map((x, j) => (j === i ? tidy({ ...x, ...next }) : x)) });
            return (
              <Row
                key={i}
                title={t("overlapN", { n: i + 1 })}
                index={i}
                count={overlaps.length}
                onMove={(to) => set({ overlaps: moveItem(overlaps, i, to) })}
                onRemove={() => set({ overlaps: overlaps.filter((_, j) => j !== i) })}
                error={<ListError errors={errors} path={`${p}.${op}`} />}
              >
                <div className="grid gap-2 sm:grid-cols-3">
                  <SelectRow label={t("firstLayer")} value={o.layers[0]} error={err(`${op}.layers.0`)} options={named} onChange={(v) => patch({ layers: [v, o.layers[1]] })} />
                  <SelectRow label={t("secondLayer")} value={o.layers[1]} error={err(`${op}.layers.1`) ?? err(`${op}.layers`)} options={named} onChange={(v) => patch({ layers: [o.layers[0], v] })} />
                  <SelectRow label={t("at")} value={o.at} error={err(`${op}.at`)} options={scopes.map((s) => ({ value: s.id, label: s.label || s.id }))} onChange={(v) => patch({ at: v })} />
                </div>
                <InputRow label={tv("itemLabel")} value={o.label} error={err(`${op}.label`)} onChange={(v) => patch({ label: v })} />
                <TextArea label={tv("itemDetail")} value={o.detail ?? ""} rows={2} error={err(`${op}.detail`)} onChange={(v) => patch({ detail: v })} />
              </Row>
            );
          })}
          {overlaps.length < 8 && layers.filter((l) => l.id).length >= 2 ? (
            <AddButton
              label={t("addOverlap")}
              onClick={() => {
                const ids = layers.filter((l) => l.id).map((l) => l.id!);
                set({ overlaps: [...overlaps, { layers: [ids[0], ids[1]], at: scopes[0].id, label: "" }] });
              }}
            />
          ) : null}
        </Group>
      ) : null}

      <Group title={t("linkKinds")} hint={t("linkKindsHint")}>
        {linkKinds.map((k, i) => (
          <Row
            key={k.id}
            title={t("linkKindN", { n: i + 1 })}
            index={i}
            count={linkKinds.length}
            onMove={(to) => set({ link_kinds: moveItem(linkKinds, i, to) })}
            onRemove={() =>
              set({
                link_kinds: linkKinds.filter((_, j) => j !== i),
                links: links.map((x) => (x.kind === k.id ? tidy({ ...x, kind: undefined }) : x)),
              })
            }
            error={<ListError errors={errors} path={`${p}.link_kinds.${i}`} />}
          >
            <div className="grid gap-2 sm:grid-cols-3">
              <InputRow label={tv("itemLabel")} value={k.label} error={err(`link_kinds.${i}.label`)} onChange={(v) => setLinkKind(i, { label: v })} />
              <SelectRow
                label={t("lineStyle")}
                value={k.style}
                error={err(`link_kinds.${i}.style`)}
                options={LINE_STYLES.map((s) => ({ value: s, label: t(`lineStyles.${s}`) }))}
                onChange={(v) => setLinkKind(i, { style: v as LinkKind["style"] })}
              />
              <SelectRow
                label={t("colour")}
                value={k.color ?? ""}
                error={err(`link_kinds.${i}.color`)}
                options={[{ value: "", label: t("none") }, ...SLOTS.map((s) => ({ value: s, label: t(`colours.${s}`) }))]}
                onChange={(v) => setLinkKind(i, { color: (v || undefined) as LinkKind["color"] })}
              />
            </div>
          </Row>
        ))}
        <ListError errors={errors} path={`${p}.link_kinds`} />
        {linkKinds.length < 6 ? (
          <AddButton
            label={t("addLinkKind")}
            onClick={() =>
              set({
                link_kinds: [
                  ...linkKinds,
                  { id: freeId(linkKinds.map((k) => k.id), "link-kind"), label: "", style: LINE_STYLES[linkKinds.length % 4] },
                ],
              })
            }
          />
        ) : null}
      </Group>

      <Group title={t("links")} hint={t("linksHint")}>
        {links.map((k, i) => {
          const lp = `links.${i}`;
          return (
            <Row
              key={i}
              title={t("linkN", { n: i + 1 })}
              index={i}
              count={links.length}
              onMove={(to) => set({ links: moveItem(links, i, to) })}
              onRemove={() => set({ links: links.filter((_, j) => j !== i) })}
              error={<ListError errors={errors} path={`${p}.${lp}`} />}
            >
              <div className="grid gap-2 sm:grid-cols-2">
                <SelectRow label={t("from")} value={k.from} error={err(`${lp}.from`)} options={itemOptions} onChange={(v) => setLink(i, { from: v })} />
                <SelectRow label={t("to")} value={k.to} error={err(`${lp}.to`)} options={itemOptions} onChange={(v) => setLink(i, { to: v })} />
              </div>
              <div className="grid gap-2 sm:grid-cols-3">
                <SelectRow
                  label={t("lineStyle")}
                  value={k.style}
                  options={LINE_STYLES.map((s) => ({ value: s, label: t(`lineStyles.${s}`) }))}
                  onChange={(v) => setLink(i, { style: v as Link["style"] })}
                />
                <SelectRow
                  label={t("arrow")}
                  value={k.arrow}
                  options={ARROWS.map((a) => ({ value: a, label: t(`arrows.${a}`) }))}
                  onChange={(v) => setLink(i, { arrow: v as Link["arrow"] })}
                />
                {linkKinds.length ? (
                  <SelectRow
                    label={t("kind")}
                    value={k.kind ?? ""}
                    error={err(`${lp}.kind`)}
                    options={[{ value: "", label: t("none") }, ...linkKinds.map((x) => ({ value: x.id, label: x.label || x.id }))]}
                    onChange={(v) => {
                      const kind = linkKinds.find((x) => x.id === v);
                      // Picking a kind takes its line style, so the legend and the line agree.
                      setLink(i, { kind: v || undefined, ...(kind ? { style: kind.style } : {}) });
                    }}
                  />
                ) : null}
              </div>
              <InputRow label={t("linkLabel")} optional value={k.label ?? ""} error={err(`${lp}.label`)} onChange={(v) => setLink(i, { label: v })} />
            </Row>
          );
        })}
        <ListError errors={errors} path={`${p}.links`} />
        {links.length < 24 && itemOptions.length >= 2 ? (
          <AddButton
            label={t("addLink")}
            onClick={() =>
              set({ links: [...links, { from: itemOptions[0].value, to: itemOptions[1].value, style: "solid", arrow: "end" }] })
            }
          />
        ) : null}
      </Group>

      <InputRow
        label={t("tagsLabel")}
        optional
        value={d.tags_label ?? ""}
        error={err("tags_label")}
        onChange={(v) => set({ tags_label: v })}
      />
      <ClientIssues issues={issues} />
    </Layout>
  );
}

/** Facts, examples and the note of one layer (the plain stack's panel content). */
function Facts({
  layer,
  errors,
  at,
  onChange,
}: {
  layer: Layer;
  errors: FieldErrors;
  at: string;
  onChange: (patch: Partial<Layer>) => void;
}) {
  const t = useTranslations("content.visual.layers");
  const facts = layer.facts ?? [];
  const note = layer.note;
  return (
    <details className="flex flex-col gap-2 text-sm">
      <summary className="font-medium text-ink">{t("more")}</summary>
      <div className="mt-2 flex flex-col gap-2">
        {facts.map((f, i) => (
          <div key={i} className="grid gap-2 sm:grid-cols-[minmax(0,1fr)_minmax(0,2fr)_auto]">
            <InputRow label={t("factLabel")} value={f.label} error={errorAt(errors, `${at}.facts.${i}.label`)} onChange={(v) => onChange({ facts: facts.map((x, j) => (j === i ? { ...x, label: v } : x)) })} />
            <InputRow label={t("factValue")} value={f.value} error={errorAt(errors, `${at}.facts.${i}.value`)} onChange={(v) => onChange({ facts: facts.map((x, j) => (j === i ? { ...x, value: v } : x)) })} />
            <div className="self-end">
              <RowControls index={i} count={facts.length} label={t("factN", { n: i + 1 })} onMove={(to) => onChange({ facts: moveItem(facts, i, to) })} onRemove={() => onChange({ facts: facts.filter((_, j) => j !== i) })} />
            </div>
          </div>
        ))}
        {facts.length < 6 ? <AddButton label={t("addFact")} onClick={() => onChange({ facts: [...facts, { label: "", value: "" }] })} /> : null}
        <InputRow
          label={t("examples")}
          optional
          hint={t("examplesHint")}
          value={(layer.tags ?? []).join(", ")}
          error={errorAt(errors, `${at}.tags`)}
          onChange={(v) => onChange({ tags: v.split(",").map((s) => s.trim()).filter(Boolean) })}
        />
        <div className="grid gap-2 sm:grid-cols-[minmax(0,10rem)_minmax(0,1fr)]">
          <SelectRow
            label={t("noteTone")}
            value={note?.tone ?? ""}
            options={[{ value: "", label: t("none") }, ...(["info", "tip", "warning"] as const).map((x) => ({ value: x, label: t(`noteTones.${x}`) }))]}
            onChange={(v) => onChange({ note: v ? { tone: v as "info", text: note?.text ?? "", label: note?.label } : undefined })}
          />
          {note ? (
            <InputRow label={t("noteLabel")} optional value={note.label ?? ""} error={errorAt(errors, `${at}.note.label`)} onChange={(v) => onChange({ note: tidy({ ...note, label: v }) })} />
          ) : null}
        </div>
        {note ? (
          <TextArea label={t("noteText")} value={note.text} rows={2} error={errorAt(errors, `${at}.note.text`)} onChange={(v) => onChange({ note: { ...note, text: v } })} />
        ) : null}
      </div>
    </details>
  );
}

function Group({ title, hint, children }: { title: string; hint?: string; children: ReactNode }) {
  return (
    <div className="flex min-w-0 flex-col gap-2">
      <p className="text-sm font-medium text-ink">{title}</p>
      {hint ? <p className="text-sm text-muted">{hint}</p> : null}
      {children}
    </div>
  );
}

function Row({
  title,
  index,
  count,
  onMove,
  onRemove,
  error,
  children,
}: {
  title: string;
  index: number;
  count: number;
  onMove: (to: number) => void;
  onRemove?: () => void;
  error?: ReactNode;
  children: ReactNode;
}) {
  return (
    <fieldset aria-label={title} className="flex min-w-0 flex-col gap-2 rounded-control border border-rule p-3">
      <div className="flex items-center justify-between gap-2">
        <p className="truncate text-sm font-medium text-ink">{title}</p>
        <RowControls index={index} count={count} label={title} onMove={onMove} onRemove={onRemove} />
      </div>
      {children}
      {error}
    </fieldset>
  );
}

function Checks({
  label,
  hint,
  error,
  options,
  onToggle,
}: {
  label: string;
  hint?: string;
  error?: string;
  options: { id: string; label: string; on: boolean }[];
  onToggle: (id: string) => void;
}) {
  if (!options.length) return null;
  return (
    <div role="group" aria-label={label} className="flex flex-col gap-1">
      <p className="text-sm font-medium text-ink">{label}</p>
      {hint ? <p className="text-sm text-muted">{hint}</p> : null}
      <div className="flex flex-wrap gap-x-4 gap-y-1">
        {options.map((o) => (
          <label key={o.id} className="flex items-center gap-1.5 text-sm text-ink">
            <input type="checkbox" checked={o.on} onChange={() => onToggle(o.id)} />
            {o.label}
          </label>
        ))}
      </div>
      {error ? <p className="text-sm text-bad">{error}</p> : null}
    </div>
  );
}
