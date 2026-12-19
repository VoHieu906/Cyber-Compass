"use client";

import { ArrowDown, ChevronLeft, ChevronRight, Layers, RotateCcw, RotateCw } from "lucide-react";
import { useTranslations } from "next-intl";
import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import { Button } from "@/components/ui/button";
import { BlockIcon } from "@/lib/icons/block-icon";
import { useMediaQuery } from "@/lib/use-media-query";
import { cn } from "@/lib/utils";
import { ItemHeader } from "./item-header";
import { LayerDetails } from "./layer-stack";
import { layoutLayerStack, type LaidLayer, type Layout, type Overlap, type Slot } from "./layer-stack-layout";
import type { LayerStack } from "./schemas";
import { TextVersion } from "./text-version";

/**
 * The recursive layer-stack (F20, D105). The stage: scopes as dashed machine frames, bands placed by depth
 * (deepest on top), items inside their band at their scope, lines from each item down to what it sits on (one layer
 * under the bands, routed through the gaps, never taking the pointer), and the shared points dashed in ink-2. A panel
 * for the selected layer, item or shared point exists only while something is selected: beside the stage under
 * @xl, as tall as it and scrolling inside, otherwise below it. Hover or focus picks a layer out with everything it
 * uses; a legend row (one pinned at a time) picks out a kind. Dimming is opacity plus a ring on what stays: nothing
 * that hover changes moves a box, so the lines are measured only when the layout really changes.
 */
type Item = NonNullable<LaidLayer["layer"]["items"]>[number];
type Sel =
  { kind: "layer"; layer: string } | { kind: "item"; layer: string; item: string } | { kind: "overlap"; index: number };
type Pin = { group: "layer" | "item"; id: string };

const DIM = 0.15;
const STYLE = { base: "solid", built: "dashed", side: "dotted" } as const;
const solid = (s?: Slot) => (s ? `var(--kind-${s})` : undefined);
const tint = (s: Slot) => `color-mix(in oklab, var(--kind-${s}) 12%, var(--color-paper-2))`;
// Without kinds the bands stay neutral, one step stronger per depth.
const neutral = (depth: number) => `color-mix(in oklab, var(--color-ink) ${3 + 3 * depth}%, var(--color-paper-2))`;
const keyOfSel = (s: Sel) =>
  s.kind === "overlap" ? `o:${s.index}` : s.kind === "item" ? `${s.layer}/${s.item}` : s.layer;

export function RecursiveLayerStack({ data }: { data: LayerStack }) {
  const t = useTranslations("learn.layers");
  const layout = useMemo(() => layoutLayerStack(data), [data]);
  const order = useMemo(() => layout.rows.flat(), [layout]);
  const top = order[0];

  const [selected, setSelected] = useState<Sel | null>(null);
  // While the panel closes with motion on, it keeps showing the last selection until the width has shrunk.
  const [lingering, setLingering] = useState<Sel | null>(null);
  const reduce = useMediaQuery("(prefers-reduced-motion: reduce)");
  const [hover, setHover] = useState<Sel | null>(null);
  const [legendHover, setLegendHover] = useState<Pin | null>(null);
  const [pin, setPin] = useState<Pin | null>(null);
  const [peel, setPeel] = useState<number | null>(null);
  const [active, setActive] = useState(top.key);

  const panelRef = useRef<HTMLDivElement>(null);
  const closePanel = () => {
    if (!selected) return;
    // Focus inside the panel would be lost when it goes: it returns to the stage's current stop.
    if (panelRef.current?.contains(document.activeElement)) refs.current.get(active)?.focus();
    setLingering(reduce ? null : selected);
    setSelected(null);
  };
  // Selecting what is already selected clears it, as Escape does.
  const select = (s: Sel) => {
    if (selected && keyOfSel(selected) === keyOfSel(s)) return closePanel();
    setLingering(null);
    setSelected(s);
  };
  const clear = () => {
    closePanel();
    setPin(null);
    setHover(null);
  };
  useEffect(() => {
    if (!lingering) return;
    // A fallback for when the width does not animate (no transitionend).
    const id = setTimeout(() => setLingering(null), 400);
    return () => clearTimeout(id);
  }, [lingering]);

  const itemKinds = new Map((data.item_kinds ?? []).map((k) => [k.id, k]));
  const layerKinds = new Map((data.layer_kinds ?? []).map((k) => [k.id, k]));
  const scopeLabel = (id?: string) => layout.scopes.find((s) => s.id === id)?.label ?? id ?? "";
  const nameOf = (key: string) => layout.byKey.get(key)?.layer.name ?? key;
  const itemOf = (layer: string, item: string) => layout.byKey.get(layer)?.layer.items?.find((i) => i.id === item);

  // What stays at full strength: a peeled stack, then a legend row, then hover or focus, then a chosen selection.
  const legend = legendHover ?? pin;
  const emphasis = hover ?? selected;
  const peelDepth = peel === null ? null : layout.depthMax - peel;
  const keepLayer = (l: LaidLayer): boolean => {
    if (peelDepth !== null) return l.depth <= peelDepth;
    if (legend)
      return legend.group === "layer"
        ? l.layer.kind === legend.id
        : (l.layer.items ?? []).some((i) => i.kind === legend.id);
    if (!emphasis) return true;
    if (emphasis.kind === "overlap") {
      const o = layout.overlaps[emphasis.index];
      return o.layers.includes(l.key) || o.via === l.key;
    }
    return layout.reach(emphasis.layer).has(l.key);
  };
  const keepItem = (l: LaidLayer, i: Item) => (legend?.group === "item" ? i.kind === legend.id : keepLayer(l));
  const dimming = peelDepth !== null || !!legend || !!emphasis;
  // Hover or focus on an item outlines the other items of its kind.
  const sibling =
    emphasis?.kind === "item"
      ? { kind: itemOf(emphasis.layer, emphasis.item)?.kind, key: `${emphasis.layer}/${emphasis.item}` }
      : undefined;

  // Roving focus: one tab stop; up and down move between bands, left and right through a band's items.
  const refs = useRef(new Map<string, HTMLElement>());
  const bandStops = order.map((l) => [l.key, ...(l.layer.items ?? []).map((i) => `${l.key}/${i.id}`)]);
  const move = (to: string) => {
    setActive(to);
    refs.current.get(to)?.focus();
  };
  function onKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    if (e.key === "Escape") {
      if (!selected && !pin && !hover) return;
      e.preventDefault();
      clear();
      return;
    }
    const b = bandStops.findIndex((stops) => stops.includes(active));
    if (b < 0) return;
    const i = bandStops[b].indexOf(active);
    let to: string | undefined;
    if (e.key === "ArrowDown") to = bandStops[b + 1]?.[0];
    else if (e.key === "ArrowUp") to = bandStops[b - 1]?.[0];
    else if (e.key === "ArrowRight") to = bandStops[b][i + 1];
    else if (e.key === "ArrowLeft") to = bandStops[b][i - 1];
    else if (e.key === "Home") to = bandStops[0][0];
    else if (e.key === "End") to = bandStops[bandStops.length - 1][0];
    if (!to) return;
    e.preventDefault();
    move(to);
  }

  const { stageRef, lines, overlaps: outlines, size } = useGeometry(layout, refs);

  const front = emphasis;
  const lit = (i: number) => {
    const w = layout.connectors[i];
    if (front?.kind === "item")
      return (
        (w.from.layer === front.layer && w.from.item === front.item) ||
        (w.to.layer === front.layer && w.to.item === front.item)
      );
    return front?.kind === "layer" && w.from.layer === front.layer;
  };
  // One layer under the bands: a highlight changes only opacity and stroke width, never a path or the order.
  const wires = lines.map((g, i) => {
    if (!g) return null;
    const w = layout.connectors[i];
    const on = keepLayer(layout.byKey.get(w.from.layer)!) && keepLayer(layout.byKey.get(w.to.layer)!);
    const stroke = solid(w.color) ?? "var(--color-muted)";
    const strong = lit(i);
    return (
      <g key={i} data-wire={i} opacity={on ? 1 : DIM} className="motion-safe:transition-opacity">
        <path d={g.d} fill="none" stroke={stroke} strokeWidth={strong ? 2.5 : 1.5} strokeLinejoin="round" />
        <polygon points={`${g.x2 - 4},${g.y2 - 6} ${g.x2 + 4},${g.y2 - 6} ${g.x2},${g.y2}`} fill={stroke} />
      </g>
    );
  });
  const outlineRects = outlines.map((g, i) => {
    if (!g) return null;
    const o = layout.overlaps[i];
    const on = front?.kind === "overlap" && front.index === i;
    const quiet = !!legend || peelDepth !== null || (!!emphasis && !on);
    return (
      <rect
        key={i}
        data-overlap={`${o.layers.join("+")}@${o.at}`}
        x={g.x}
        y={g.y}
        width={g.w}
        height={g.h}
        rx={8}
        fill="none"
        stroke="var(--color-ink-2)"
        strokeWidth={on ? 2.25 : 1.5}
        strokeDasharray="5 4"
        opacity={quiet ? 0.4 : 1}
        className="motion-safe:transition-opacity"
      />
    );
  });

  const stage = (
    // Narrow containers (a phone) get narrower columns and edges, so three scopes fit without scrolling.
    <div
      className="relative overflow-x-auto px-[var(--edge)] py-2 [--col-min:5.5rem] [--edge:0.75rem] @xl:[--col-min:8.5rem] @xl:[--edge:1.5rem]"
      ref={stageRef}
    >
      {/* Under the bands (z-10): a line is hidden where it passes behind a band, so it never crosses a chip. */}
      <svg
        aria-hidden
        data-testid="layer-wires"
        className="pointer-events-none absolute inset-0 z-0 size-full overflow-visible"
        width={size.w}
        height={size.h}
      >
        {wires}
      </svg>
      <div
        role="group"
        aria-label={t("stage", { count: layout.layers.length, depths: layout.depthMax })}
        onKeyDown={onKeyDown}
        className="relative grid gap-x-3 gap-y-5"
        style={{ gridTemplateColumns: `repeat(${layout.columns}, minmax(var(--col-min), 1fr))` }}
      >
        {layout.scopes.map((s, c) => (
          <div
            key={s.id}
            ref={(el) => void (el ? refs.current.set(`scope:${s.id}`, el) : refs.current.delete(`scope:${s.id}`))}
            aria-hidden
            className="pointer-events-none rounded-card border border-dashed border-rule-2"
            style={{ gridColumn: c + 1, gridRow: `1 / ${layout.rows.length + 2}` }}
          />
        ))}
        {layout.scopes.map((s, c) => (
          <p
            key={s.id}
            className="measured flex items-center justify-center gap-1.5 px-2 pt-2 text-xs text-muted"
            style={{ gridColumn: c + 1, gridRow: 1 }}
          >
            {s.icon ? <BlockIcon id={s.icon} className="size-3.5" /> : null}
            {s.label}
          </p>
        ))}
        {layout.rows.map((row, r) =>
          row.map((l) => (
            <Band
              key={l.key}
              l={l}
              row={r + (layout.scopes.length ? 2 : 1)}
              layout={layout}
              keep={keepLayer(l)}
              heavy={dimming && keepLayer(l)}
              selected={selected}
              active={active}
              sibling={sibling}
              keepItem={(i) => keepItem(l, i)}
              itemKinds={itemKinds}
              refs={refs}
              onSelect={(s) => {
                select(s);
                setActive(keyOfSel(s));
              }}
              onHover={setHover}
            />
          )),
        )}
      </div>
      {/* The shared-point outlines frame bands, so they draw over them; they never take the pointer either. */}
      <svg
        aria-hidden
        data-testid="layer-outlines"
        className="pointer-events-none absolute inset-0 z-20 size-full overflow-visible"
        width={size.w}
        height={size.h}
      >
        {outlineRects}
      </svg>
    </div>
  );

  return (
    <div
      data-testid="layer-stack-stage"
      className="flex flex-col gap-4"
      onKeyDown={(e) => e.key === "Escape" && pin && !e.defaultPrevented && setPin(null)}
    >
      {data.pattern ? (
        <p className="flex items-start gap-2 text-sm text-ink-2">
          <RotateCw aria-hidden className="mt-0.5 size-4 shrink-0 text-muted" />
          <span>{data.pattern}</span>
        </p>
      ) : null}
      <div
        className={cn(
          "grid gap-y-4 @xl:grid-cols-[minmax(0,1fr)_minmax(0,0fr)] @xl:gap-x-0",
          "motion-safe:transition-[grid-template-columns,column-gap] motion-safe:duration-[var(--dur-short)]",
          selected && "@xl:grid-cols-[minmax(0,8fr)_minmax(0,4fr)] @xl:gap-x-4",
        )}
        onTransitionEnd={(e) => {
          if (e.target === e.currentTarget && e.propertyName === "grid-template-columns") setLingering(null);
        }}
      >
        <div className="flex min-w-0 flex-col gap-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <p className="text-sm text-muted">{t("hint")}</p>
            {layout.depthMax > 1 ? (
              <Button
                variant="secondary"
                size="sm"
                aria-pressed={peel !== null}
                onClick={() => setPeel(peel === null ? 0 : null)}
              >
                <Layers aria-hidden />
                {peel === null ? t("peel") : t("peelStop")}
              </Button>
            ) : null}
          </div>
          {peel !== null ? (
            <PeelBar
              step={peel}
              total={layout.depthMax}
              names={order.filter((l) => l.depth === layout.depthMax - peel).map((l) => l.layer.name)}
              onChange={setPeel}
              onRestart={() => {
                setPeel(0);
                clear();
              }}
            />
          ) : null}
          {stage}
          {layout.overlaps.length ? (
            <div className="flex flex-col gap-1.5 text-sm">
              <p className="text-muted">{t("shared")}</p>
              <ul className="flex flex-wrap gap-1.5">
                {layout.overlaps.map((o, i) => (
                  <li key={i}>
                    <button
                      type="button"
                      aria-pressed={selected?.kind === "overlap" && selected.index === i}
                      onClick={() => select({ kind: "overlap", index: i })}
                      onMouseEnter={() => setHover({ kind: "overlap", index: i })}
                      onMouseLeave={() => setHover(null)}
                      onFocus={() => setHover({ kind: "overlap", index: i })}
                      onBlur={() => setHover(null)}
                      className={cn(
                        "rounded-chip border border-dashed border-ink-2 px-2 py-0.5 text-ink",
                        "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus",
                        "aria-pressed:bg-paper-3 aria-pressed:font-medium",
                      )}
                    >
                      {o.label ??
                        t("overlapName", { a: nameOf(o.layers[0]), b: nameOf(o.layers[1]), scope: scopeLabel(o.at) })}
                    </button>
                  </li>
                ))}
              </ul>
            </div>
          ) : null}
          <KindLegend data={data} pin={pin} onPin={setPin} onHover={setLegendHover} />
        </div>
        {(selected ?? lingering) ? (
          // As tall as the stage column under @xl (the panel scrolls inside), so opening it or changing its text
          // never changes the block's height.
          <div className="relative min-w-0 @xl:overflow-hidden">
            <Panel
              ref={panelRef}
              selected={(selected ?? lingering)!}
              layout={layout}
              data={data}
              nameOf={nameOf}
              itemOf={itemOf}
              scopeLabel={scopeLabel}
              itemKinds={itemKinds}
              layerKinds={layerKinds}
            />
          </div>
        ) : null}
      </div>
      <p className="sr-only" aria-live="polite">
        {selected ? titleOf(selected, layout, nameOf, itemOf, scopeLabel, t) : ""}
      </p>
      <LayerTextVersion data={data} layout={layout} nameOf={nameOf} scopeLabel={scopeLabel} />
    </div>
  );
}

function Band({
  l,
  row,
  layout,
  keep,
  heavy,
  selected,
  active,
  sibling,
  keepItem,
  itemKinds,
  refs,
  onSelect,
  onHover,
}: {
  l: LaidLayer;
  row: number;
  layout: Layout;
  keep: boolean;
  heavy: boolean;
  selected: Sel | null;
  active: string;
  sibling?: { kind?: string; key: string };
  keepItem: (i: Item) => boolean;
  itemKinds: Map<string, NonNullable<LayerStack["item_kinds"]>[number]>;
  refs: React.RefObject<Map<string, HTMLElement>>;
  onSelect: (s: Sel) => void;
  onHover: (s: Sel | null) => void;
}) {
  const t = useTranslations("learn.layers");
  const style = STYLE[l.style ?? "base"];
  const openStart = l.layer.open === "start" || l.layer.open === "both";
  const openEnd = l.layer.open === "end" || l.layer.open === "both";
  const fade = "1.25rem";
  const mask =
    openStart || openEnd
      ? `linear-gradient(to right, ${openStart ? `transparent, black ${fade}` : "black"}, ${openEnd ? `black calc(100% - ${fade}), transparent` : "black"})`
      : undefined;
  const bandStyle: CSSProperties = {
    gridColumn: `${l.cols[0] + 1} / ${l.cols[1] + 2}`,
    gridRow: row,
    background: l.color ? tint(l.color) : neutral(l.depth),
    borderColor: l.color ? solid(l.color) : "var(--color-rule-2)",
    borderStyle: style,
    borderWidth: 1.5,
    // The emphasis is a ring outside the border: it never changes the band's box, so nothing reflows on hover.
    boxShadow: heavy ? `0 0 0 1px ${l.color ? solid(l.color) : "var(--color-ink-2)"}` : undefined,
    opacity: keep ? 1 : DIM,
    marginLeft: openStart ? "calc(-1 * var(--edge))" : undefined,
    marginRight: openEnd ? "calc(-1 * var(--edge))" : undefined,
    paddingLeft: openStart ? fade : undefined,
    paddingRight: openEnd ? fade : undefined,
    maskImage: mask,
    WebkitMaskImage: mask,
  };
  const ink = l.color ? `var(--kind-${l.color}-ink)` : undefined;
  const isSel = selected?.kind === "layer" && selected.layer === l.key;
  const register = (key: string) => (el: HTMLElement | null) =>
    void (el ? refs.current.set(key, el) : refs.current.delete(key));
  const items = l.layer.items ?? [];
  const scoped = layout.scopes.length > 0;
  const cells = scoped
    ? Array.from({ length: l.cols[1] - l.cols[0] + 1 }, (_, i) => layout.scopes[l.cols[0] + i].id)
    : [];

  const itemButton = (item: Item) => {
    const key = `${l.key}/${item.id}`;
    const ik = item.kind ? itemKinds.get(item.kind) : undefined;
    const color = layout.itemColor(l, item);
    const rep = layout.repeats.get(key);
    // Without scopes, the item a layer opens into (zoom's focus) is marked, and its line runs to that layer.
    const opens = !scoped && l.layer.via === item.id ? l.layer.uses?.[0] : undefined;
    const sel = selected?.kind === "item" && selected.layer === l.key && selected.item === item.id;
    const s: Sel = { kind: "item", layer: l.key, item: item.id };
    return (
      <button
        key={item.id}
        ref={register(key)}
        type="button"
        data-item={key}
        tabIndex={active === key ? 0 : -1}
        aria-pressed={sel}
        onClick={() => onSelect(s)}
        onMouseEnter={() => onHover(s)}
        onMouseLeave={() => onHover(null)}
        onFocus={() => onHover(s)}
        onBlur={() => onHover(null)}
        style={{ opacity: keepItem(item) ? 1 : DIM }}
        className={cn(
          "inline-flex max-w-full items-center gap-1.5 rounded-chip border bg-paper-2 px-2 py-1 text-left text-sm text-ink",
          "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus",
          color || ik ? "border-rule" : itemTone(item.tone),
          sel && "border-ink-2 shadow-[0_0_0_1.5px_var(--color-ink-2)]",
          sibling?.kind &&
            item.kind === sibling.kind &&
            sibling.key !== key &&
            !sel &&
            "outline-2 outline-offset-1 outline-ink-2 outline-dashed",
        )}
      >
        <ItemHeader
          icon={
            color || ik ? (
              <KindShape shape={ik?.shape ?? "circle"} color={color} />
            ) : item.icon ? (
              <BlockIcon id={item.icon} className="size-4 text-muted" />
            ) : null
          }
          marker={
            rep || opens ? (
              <span className="measured inline-flex items-center gap-1 text-xs text-muted">
                {rep ? (
                  <>
                    <span aria-hidden>↻{rep.count}</span>
                    <span className="sr-only">{t("repeatMarker", { count: rep.count })}</span>
                  </>
                ) : null}
                {opens ? (
                  <>
                    <ArrowDown aria-hidden className="size-3.5" style={{ color: solid(color) }} />
                    <span className="sr-only">
                      {t("opensInto", { name: layout.byKey.get(opens)?.layer.name ?? opens })}
                    </span>
                  </>
                ) : null}
              </span>
            ) : null
          }
        >
          {item.label}
        </ItemHeader>
      </button>
    );
  };

  return (
    <div
      ref={register(`band:${l.key}`)}
      data-layer={l.key}
      data-depth={l.depth}
      style={bandStyle}
      className={cn(
        "relative z-10 flex min-w-0 flex-col gap-2 rounded-control p-2.5 motion-safe:transition-[opacity,box-shadow] motion-safe:duration-[var(--dur-short)]",
        scoped && "grid grid-cols-subgrid",
      )}
    >
      <button
        ref={register(l.key)}
        type="button"
        tabIndex={active === l.key ? 0 : -1}
        aria-pressed={isSel}
        onClick={() => onSelect({ kind: "layer", layer: l.key })}
        onMouseEnter={() => onHover({ kind: "layer", layer: l.key })}
        onMouseLeave={() => onHover(null)}
        onFocus={() => onHover({ kind: "layer", layer: l.key })}
        onBlur={() => onHover(null)}
        className={cn(
          "flex min-w-0 flex-wrap items-baseline gap-x-2 gap-y-0.5 rounded-chip text-left",
          "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus",
          scoped && "col-span-full",
        )}
        style={{ color: ink }}
      >
        {l.layer.tag ? <span className="measured shrink-0 font-medium">{l.layer.tag}</span> : null}
        <ItemHeader
          className={cn("min-w-[9ch] flex-1 text-sm font-title", isSel && "underline decoration-2 underline-offset-4")}
          icon={l.layer.icon ? <BlockIcon id={l.layer.icon} className="size-4" /> : null}
        >
          {l.layer.name}
        </ItemHeader>
        <span className="measured ml-auto shrink-0 text-xs opacity-80">{t("depth", { n: l.depth })}</span>
      </button>
      {scoped
        ? cells.map((scope) => {
            const here = items.filter((i) => i.at === scope);
            return (
              <div key={scope} className="flex min-w-0 flex-wrap content-start justify-center gap-1.5">
                {here.map(itemButton)}
              </div>
            );
          })
        : null}
      {(scoped ? items.filter((i) => !i.at) : items).length ? (
        <div className={cn("flex flex-wrap gap-1.5", scoped && "col-span-full")}>
          {(scoped ? items.filter((i) => !i.at) : items).map(itemButton)}
        </div>
      ) : null}
    </div>
  );
}

function itemTone(tone?: string) {
  switch (tone) {
    case "accent":
      return "border-accent bg-accent-soft";
    case "attn":
      return "border-attn bg-attn-soft";
    case "muted":
      return "border-rule text-muted";
    default:
      return "border-rule-2";
  }
}

/** An item kind's marker: a filled shape with a 2px ring in the panel colour, so it reads on any band tint. */
export function KindShape({ shape, color, size = 12 }: { shape: string; color?: Slot; size?: number }) {
  const fill = solid(color) ?? "var(--color-ink-2)";
  const ring = { stroke: "var(--color-paper-2)", strokeWidth: 2, paintOrder: "stroke" } as const;
  const h = size / 2;
  const shapes: Record<string, ReactNode> = {
    circle: <circle cx={h} cy={h} r={h - 1} fill={fill} {...ring} />,
    square: <rect x={1} y={1} width={size - 2} height={size - 2} fill={fill} {...ring} />,
    diamond: <polygon points={`${h},0.5 ${size - 0.5},${h} ${h},${size - 0.5} 0.5,${h}`} fill={fill} {...ring} />,
    triangle: <polygon points={`${h},0.5 ${size - 0.5},${size - 1} 0.5,${size - 1}`} fill={fill} {...ring} />,
    hexagon: (
      <polygon
        points={[0, 60, 120, 180, 240, 300]
          .map((a) => `${h + (h - 1) * Math.cos((a * Math.PI) / 180)},${h + (h - 1) * Math.sin((a * Math.PI) / 180)}`)
          .join(" ")}
        fill={fill}
        {...ring}
      />
    ),
  };
  return (
    <svg aria-hidden width={size} height={size} viewBox={`0 0 ${size} ${size}`} className="shrink-0 overflow-visible">
      {shapes[shape] ?? shapes.circle}
    </svg>
  );
}

function KindLegend({
  data,
  pin,
  onPin,
  onHover,
}: {
  data: LayerStack;
  pin: Pin | null;
  onPin: (p: Pin | null) => void;
  onHover: (p: Pin | null) => void;
}) {
  const t = useTranslations("learn.layers");
  if (!data.layer_kinds && !data.item_kinds) return null;
  const row = (p: Pin, swatch: ReactNode, label: string, extra?: string) => {
    const on = pin?.group === p.group && pin.id === p.id;
    return (
      <li key={`${p.group}:${p.id}`}>
        <button
          type="button"
          data-legend={`${p.group}:${p.id}`}
          aria-pressed={on}
          onClick={() => onPin(on ? null : p)}
          onMouseEnter={() => onHover(p)}
          onMouseLeave={() => onHover(null)}
          onFocus={() => onHover(p)}
          onBlur={() => onHover(null)}
          className={cn(
            "flex w-full items-center gap-2 rounded-control px-2 py-1 text-left text-sm",
            "hover:bg-paper-3 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus",
            on && "bg-paper-3 font-medium",
          )}
        >
          {swatch}
          <span className="min-w-0 flex-1">
            {label}
            {extra ? <span className="text-muted"> · {extra}</span> : null}
          </span>
        </button>
      </li>
    );
  };
  return (
    <div className="flex flex-col gap-2 text-sm">
      <p className="text-muted">{t("legendHint")}</p>
      <div className="grid gap-3 @xl:grid-cols-2">
        {data.layer_kinds ? (
          <div className="flex flex-col gap-1">
            <p className="font-medium text-ink">{t("layerKinds")}</p>
            <ul className="flex flex-col">
              {data.layer_kinds.map((k) =>
                row(
                  { group: "layer", id: k.id },
                  <span
                    aria-hidden
                    className="h-3.5 w-7 shrink-0 rounded-chip"
                    style={{ background: tint(k.color), border: `1.5px ${STYLE[k.style]} ${solid(k.color)}` }}
                  />,
                  k.label,
                  t(`style.${k.style}`),
                ),
              )}
            </ul>
          </div>
        ) : null}
        {data.item_kinds ? (
          <div className="flex flex-col gap-1">
            <p className="font-medium text-ink">{t("itemKinds")}</p>
            <ul className="flex flex-col">
              {data.item_kinds.map((k) =>
                row(
                  { group: "item", id: k.id },
                  <KindShape shape={k.shape} color={k.color} size={14} />,
                  k.label,
                  k.color ? undefined : t("itemKindLayerColour"),
                ),
              )}
            </ul>
          </div>
        ) : null}
      </div>
    </div>
  );
}

function Panel({
  ref,
  selected,
  layout,
  data,
  nameOf,
  itemOf,
  scopeLabel,
  itemKinds,
  layerKinds,
}: {
  ref?: React.Ref<HTMLDivElement>;
  selected: Sel;
  layout: Layout;
  data: LayerStack;
  nameOf: (k: string) => string;
  itemOf: (l: string, i: string) => Item | undefined;
  scopeLabel: (id?: string) => string;
  itemKinds: Map<string, NonNullable<LayerStack["item_kinds"]>[number]>;
  layerKinds: Map<string, NonNullable<LayerStack["layer_kinds"]>[number]>;
}) {
  const t = useTranslations("learn.layers");
  const names = (keys: string[]) => keys.map(nameOf).join(", ");
  const usedBy = (key: string) => layout.layers.filter((x) => x.layer.uses?.includes(key)).map((x) => x.key);
  let body: ReactNode;
  if (selected.kind === "overlap") {
    const o: Overlap = layout.overlaps[selected.index];
    body = (
      <>
        <h3 className="text-[length:var(--text-lg)] font-title">
          {o.label ?? t("overlapName", { a: nameOf(o.layers[0]), b: nameOf(o.layers[1]), scope: scopeLabel(o.at) })}
        </h3>
        {o.detail ? <p className="text-ink-2">{o.detail}</p> : null}
        <dl className="grid gap-2 text-sm">
          <Fact label={t("involved")}>{names(o.layers)}</Fact>
          <Fact label={t("where")}>{scopeLabel(o.at)}</Fact>
          {o.via ? <Fact label={t("joinedBy")}>{nameOf(o.via)}</Fact> : null}
        </dl>
      </>
    );
  } else if (selected.kind === "item") {
    const l = layout.byKey.get(selected.layer)!;
    const item = itemOf(selected.layer, selected.item)!;
    const ik = item.kind ? itemKinds.get(item.kind) : undefined;
    const rep = layout.repeats.get(`${l.key}/${item.id}`);
    const down = layout.connectors.filter((c) => c.from.layer === l.key && c.from.item === item.id);
    const up = layout.connectors.filter((c) => c.to.layer === l.key && c.to.item === item.id);
    const label = (c: { layer: string; item?: string }) =>
      c.item ? (itemOf(c.layer, c.item)?.label ?? c.item) : nameOf(c.layer);
    body = (
      <>
        <h3 className="text-[length:var(--text-lg)] font-title">
          <ItemHeader icon={ik ? <KindShape shape={ik.shape} color={layout.itemColor(l, item)} size={14} /> : null}>
            {item.label}
          </ItemHeader>
        </h3>
        {item.note ? <p className="text-ink-2">{item.note}</p> : null}
        {item.detail ? <p className="text-ink-2">{item.detail}</p> : null}
        <dl className="grid gap-2 text-sm">
          <Fact label={t("inLayer")}>
            {l.layer.name} · {t("depth", { n: l.depth })}
            {item.at ? ` · ${scopeLabel(item.at)}` : ""}
          </Fact>
          {ik ? (
            <Fact label={t("kind")}>
              {ik.label}
              {ik.description ? <span className="block text-ink-2">{ik.description}</span> : null}
            </Fact>
          ) : null}
          {down.length ? <Fact label={t("sitsOn")}>{down.map((c) => label(c.to)).join(", ")}</Fact> : null}
          {up.length ? <Fact label={t("carries")}>{up.map((c) => label(c.from)).join(", ")}</Fact> : null}
          {rep ? (
            <Fact label={`↻ ${t("repeats")}`}>
              {t("sameRole", { names: rep.same.map((s) => itemOf(s.layer, s.item)?.label ?? s.item).join(", ") })}
            </Fact>
          ) : null}
        </dl>
      </>
    );
  } else {
    const l = layout.byKey.get(selected.layer)!;
    const lk = l.layer.kind ? layerKinds.get(l.layer.kind) : undefined;
    const by = usedBy(l.key);
    body = (
      <>
        <div className="flex items-baseline gap-3">
          {l.layer.tag ? (
            <span
              className="measured text-[length:var(--text-2xl)] leading-none"
              style={{ color: l.color ? `var(--kind-${l.color}-ink)` : "var(--color-accent)" }}
            >
              {l.layer.tag}
            </span>
          ) : null}
          <h3 className="text-[length:var(--text-lg)] font-title">
            <ItemHeader icon={l.layer.icon ? <BlockIcon id={l.layer.icon} className="size-5 text-accent" /> : null}>
              {l.layer.name}
            </ItemHeader>
          </h3>
        </div>
        <p className="measured text-xs text-muted">
          {t("depth", { n: l.depth })}
          {lk ? ` · ${lk.label}` : ""}
          {l.layer.meta ? ` · ${l.layer.meta}` : ""}
        </p>
        <LayerDetails layer={l.layer} tagsLabel={data.tags_label} />
        <dl className="grid gap-2 text-sm">
          {l.layer.uses?.length ? <Fact label={t("builtOn")}>{names(l.layer.uses)}</Fact> : null}
          {by.length ? <Fact label={t("usedBy")}>{names(by)}</Fact> : null}
          {l.layer.open ? <Fact label={t("openLabel")}>{t(`open.${l.layer.open}`)}</Fact> : null}
          {l.layer.repeats ? <Fact label={`↻ ${t("repeats")}`}>{l.layer.repeats}</Fact> : null}
        </dl>
      </>
    );
  }
  return (
    <div
      ref={ref}
      data-testid="layer-panel"
      className="flex flex-col gap-4 rounded-control border border-rule bg-paper-3 p-5 @xl:absolute @xl:inset-0 @xl:overflow-y-auto"
    >
      {body}
    </div>
  );
}

/** The Peel controls, above the stage and never over a band: previous, "Step n of m: <the top layer>", next. */
function PeelBar({
  step,
  total,
  names,
  onChange,
  onRestart,
}: {
  step: number;
  total: number;
  names: string[];
  onChange: (step: number) => void;
  onRestart: () => void;
}) {
  const t = useTranslations("learn");
  return (
    <div role="group" aria-label={t("diagrams.levels")} className="flex flex-wrap items-center gap-2">
      <Button
        variant="secondary"
        size="sm"
        aria-label={t("diagrams.previousLevel")}
        disabled={step === 0}
        onClick={() => onChange(step - 1)}
      >
        <ChevronLeft aria-hidden />
      </Button>
      <p aria-live="polite" className="min-w-0 flex-1 text-sm text-ink">
        {t("layers.peelStep", { current: step + 1, total, names: names.join(", ") })}
      </p>
      <Button
        variant="secondary"
        size="sm"
        aria-label={t("diagrams.nextLevel")}
        disabled={step >= total - 1}
        onClick={() => onChange(step + 1)}
      >
        <ChevronRight aria-hidden />
      </Button>
      <Button variant="secondary" size="sm" disabled={step === 0} onClick={onRestart}>
        <RotateCcw aria-hidden />
        {t("diagrams.restartLevels")}
      </Button>
    </div>
  );
}

/** The selection's name, for the live region that announces it. */
function titleOf(
  s: Sel,
  layout: Layout,
  nameOf: (k: string) => string,
  itemOf: (l: string, i: string) => Item | undefined,
  scopeLabel: (id?: string) => string,
  t: ReturnType<typeof useTranslations<"learn.layers">>,
) {
  if (s.kind === "layer") return nameOf(s.layer);
  if (s.kind === "item") return itemOf(s.layer, s.item)?.label ?? s.item;
  const o = layout.overlaps[s.index];
  return o.label ?? t("overlapName", { a: nameOf(o.layers[0]), b: nameOf(o.layers[1]), scope: scopeLabel(o.at) });
}

function Fact({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-0.5">
      <dt className="text-muted">{label}</dt>
      <dd className="text-ink">{children}</dd>
    </div>
  );
}

/** Layer kinds, then item kinds with where they appear, then layers by depth (deepest first), then shared points. */
function LayerTextVersion({
  data,
  layout,
  nameOf,
  scopeLabel,
}: {
  data: LayerStack;
  layout: Layout;
  nameOf: (k: string) => string;
  scopeLabel: (id?: string) => string;
}) {
  const t = useTranslations("learn.layers");
  const itemKind = new Map((data.item_kinds ?? []).map((k) => [k.id, k.label]));
  const layerKind = new Map((data.layer_kinds ?? []).map((k) => [k.id, k.label]));
  return (
    <TextVersion testId="layer-stack-text">
      <div className="flex flex-col gap-3">
        {data.pattern ? <p>{data.pattern}</p> : null}
        {data.layer_kinds ? (
          <section>
            <h4 className="font-medium">{t("layerKinds")}</h4>
            <ul className="list-disc pl-5">
              {data.layer_kinds.map((k) => (
                <li key={k.id}>
                  {k.label} ({t(`style.${k.style}`)})
                </li>
              ))}
            </ul>
          </section>
        ) : null}
        {data.item_kinds ? (
          <section>
            <h4 className="font-medium">{t("itemKinds")}</h4>
            <ul className="list-disc pl-5">
              {data.item_kinds.map((k) => {
                const where = layout.layers
                  .filter((l) => l.layer.items?.some((i) => i.kind === k.id))
                  .map((l) => l.layer.name);
                return (
                  <li key={k.id}>
                    {k.label}
                    {k.description ? `: ${k.description}` : ""}{" "}
                    {where.length ? t("appearsIn", { names: where.join(", ") }) : ""}
                  </li>
                );
              })}
            </ul>
          </section>
        ) : null}
        <section>
          <h4 className="font-medium">{t("byDepth")}</h4>
          <ol className="list-decimal pl-5">
            {layout.rows.flat().map((l) => (
              <li key={l.key}>
                <p>
                  {l.layer.name} ({t("depth", { n: l.depth })}
                  {l.layer.kind ? `, ${layerKind.get(l.layer.kind)}` : ""})
                  {l.layer.description ? `: ${l.layer.description}` : ""}
                </p>
                {l.layer.uses?.length ? (
                  <p>
                    {t("builtOn")}: {l.layer.uses.map(nameOf).join(", ")}
                  </p>
                ) : null}
                {l.layer.span && layout.scopes.length ? (
                  <p>
                    {t("where")}: {l.layer.span.map(scopeLabel).join(", ")}
                  </p>
                ) : null}
                {l.layer.open ? <p>{t(`open.${l.layer.open}`)}</p> : null}
                {l.layer.repeats ? <p>↻ {l.layer.repeats}</p> : null}
                {l.layer.items?.length ? (
                  <ul className="list-disc pl-5">
                    {l.layer.items.map((i) => (
                      <li key={i.id}>
                        {i.label}
                        {i.kind ? ` (${itemKind.get(i.kind)})` : ""}
                        {i.at ? `, ${scopeLabel(i.at)}` : ""}
                        {i.note ? `: ${i.note}` : ""}
                        {i.detail ? ` ${i.detail}` : ""}
                      </li>
                    ))}
                  </ul>
                ) : null}
              </li>
            ))}
          </ol>
        </section>
        {layout.overlaps.length ? (
          <section>
            <h4 className="font-medium">{t("shared")}</h4>
            <ul className="list-disc pl-5">
              {layout.overlaps.map((o, i) => (
                <li key={i}>
                  {t("overlapName", { a: nameOf(o.layers[0]), b: nameOf(o.layers[1]), scope: scopeLabel(o.at) })}
                  {o.label ? ` (${o.label})` : ""}
                  {o.detail ? `: ${o.detail}` : ""}
                </li>
              ))}
            </ul>
          </section>
        ) : null}
      </div>
    </TextVersion>
  );
}

type Line = { d: string; x2: number; y2: number } | null;
type Box = { x: number; y: number; w: number; h: number } | null;

/**
 * Measures the stage after layout and on every resize (never on hover): connector paths and shared-point outlines,
 * in stage pixels. A connector leaves the bottom edge of its band under its item, takes its own lane in the gap
 * below that band, and ends with an arrowhead on the top edge of the band it sits on, above its target item.
 */
function useGeometry(layout: Layout, refs: React.RefObject<Map<string, HTMLElement>>) {
  const stageRef = useRef<HTMLDivElement>(null);
  const [geo, setGeo] = useState<{ lines: Line[]; overlaps: Box[]; size: { w: number; h: number } }>({
    lines: [],
    overlaps: [],
    size: { w: 0, h: 0 },
  });
  const measure = useCallback(() => {
    const stage = stageRef.current;
    if (!stage) return;
    const base = stage.getBoundingClientRect();
    const box = (key: string) => {
      const r = refs.current.get(key)?.getBoundingClientRect();
      return r ? { x: r.left - base.left + stage.scrollLeft, y: r.top - base.top, w: r.width, h: r.height } : null;
    };
    const tops = layout.layers.map((l) => box(`band:${l.key}`)?.y).filter((y): y is number => y !== undefined);
    const fan = new Map<string, number>();
    const ends = layout.connectors.map((c) => {
      const fromKey = `${c.from.layer}/${c.from.item ?? ""}`;
      const n = layout.connectors.filter((x) => `${x.from.layer}/${x.from.item ?? ""}` === fromKey).length;
      const k = fan.get(fromKey) ?? 0;
      fan.set(fromKey, k + 1);
      const fromBand = box(`band:${c.from.layer}`);
      const toBand = box(`band:${c.to.layer}`);
      const item = c.from.item ? box(`${c.from.layer}/${c.from.item}`) : null;
      const target = c.to.item ? box(`${c.to.layer}/${c.to.item}`) : null;
      if (!fromBand || !toBand || (c.from.item && !item) || (c.to.item && !target)) return null;
      const src = item ?? fromBand;
      const x1 = src.x + src.w / 2 + (k - (n - 1) / 2) * Math.min(10, src.w / (n + 1));
      // A line to a whole band stays vertical where the band is below it.
      const x2 = target ? target.x + target.w / 2 : Math.min(Math.max(x1, toBand.x + 12), toBand.x + toBand.w - 12);
      const y1 = fromBand.y + fromBand.h;
      const gapEnd = Math.min(toBand.y, ...tops.filter((y) => y > y1 + 1));
      return { x1, y1, x2, y2: toBand.y, gapEnd };
    });
    // Lanes: the bends that share a gap get evenly spaced heights in it, left to right.
    const gaps = new Map<number, number[]>();
    ends.forEach((e, i) => {
      if (!e || Math.abs(e.x1 - e.x2) < 1) return;
      const key = Math.round(e.y1);
      gaps.set(key, [...(gaps.get(key) ?? []), i]);
    });
    const lane = new Map<number, number>();
    for (const list of gaps.values()) {
      list.sort((a, b) => ends[a]!.x1 - ends[b]!.x1);
      list.forEach((i, n) => {
        const e = ends[i]!;
        lane.set(i, e.y1 + ((e.gapEnd - 6 - e.y1) * (n + 1)) / (list.length + 1));
      });
    }
    const lines: Line[] = ends.map((e, i) => {
      if (!e) return null;
      const bend = lane.get(i);
      const d = bend === undefined ? `M${e.x1} ${e.y1}V${e.y2}` : `M${e.x1} ${e.y1}V${bend}H${e.x2}V${e.y2}`;
      return { d, x2: e.x2, y2: e.y2 };
    });
    const overlaps: Box[] = layout.overlaps.map((o) => {
      const col = box(`scope:${o.at}`);
      const bands = o.layers.map((k) => box(`band:${k}`));
      if (!col || bands.some((b) => !b)) return null;
      const top = Math.min(...bands.map((b) => b!.y)) - 4;
      const bottom = Math.max(...bands.map((b) => b!.y + b!.h)) + 4;
      return { x: col.x + 3, y: top, w: col.w - 6, h: bottom - top };
    });
    setGeo({ lines, overlaps, size: { w: stage.scrollWidth, h: stage.scrollHeight } });
  }, [layout, refs]);

  useLayoutEffect(() => {
    measure();
    const stage = stageRef.current;
    if (!stage || typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(measure);
    ro.observe(stage);
    for (const el of stage.querySelectorAll("[data-layer]")) ro.observe(el);
    return () => ro.disconnect();
  }, [measure]);

  return { ...geo, stageRef };
}
