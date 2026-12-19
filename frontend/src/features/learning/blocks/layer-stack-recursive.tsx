"use client";

import { ChevronsLeft, ChevronsRight, Expand, Layers, Minus, Plus, RotateCw, Shrink } from "lucide-react";
import { useTranslations } from "next-intl";
import {
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import { AnchoredPopover } from "@/components/shared/anchored-popover";
import { Button } from "@/components/ui/button";
import { BlockIcon } from "@/lib/icons/block-icon";
import { useMediaQuery } from "@/lib/use-media-query";
import { cn } from "@/lib/utils";
import { usePanZoom } from "@/lib/view/use-pan-zoom";
import { ItemHeader } from "./item-header";
import { LayerDetails } from "./layer-stack";
import { FONT, geometry, type Geometry, type Pt } from "./layer-stack-geometry";
import {
  layoutLayerStack,
  type Connector,
  type LaidLayer,
  type Layout,
  type LineStyle,
  type Slot,
} from "./layer-stack-layout";
import { PeelBar } from "./layer-stack-peel";
import type { LayerStack } from "./schemas";
import { TextVersion } from "./text-version";

/**
 * The recursive layer-stack (F20, D105; review 3, D106 and D107). One drawing in world pixels from
 * `layer-stack-geometry` (bands, chips, lines, labels, shared points), placed under a single transform that the
 * learner pans and zooms; nothing is measured from the page, so hover, selection and lines stay right at any zoom.
 * Details open in a popover anchored to what is selected, which never changes the layout. Hover or focus picks a
 * thing out with what it is built on; a legend row (one pinned at a time) picks out a kind.
 */
type Item = NonNullable<LaidLayer["layer"]["items"]>[number];
type Sel =
  | { kind: "layer"; layer: string }
  | { kind: "item"; layer: string; item: string }
  | { kind: "overlap"; index: number }
  | { kind: "link"; index: number };
type Pin = { group: "layer" | "item" | "link"; id: string };

const DIM = 0.15;
/** Chip text is 19 px at 100 % (review 5), so Fit never goes below the 16 px body size (D106, owner option a). */
const FLOOR = 16 / FONT.chip;
const PAD = 8;
const CONTROLS_H = 52;
const DERIVED = "__uses";
const BORDER = { base: "solid", built: "dashed", side: "dotted" } as const;
// Review 4 (DESIGN_SYSTEM §7): 2 px lines, 3.5 px bold; dashes and dots long enough to read at Fit (dots need round caps).
const WIDTH: Record<LineStyle, number> = { solid: 2, dashed: 2, dotted: 2.5, bold: 3.5 };
const DASH: Record<LineStyle, string | undefined> = {
  solid: undefined,
  dashed: "9 6",
  dotted: "0.5 6",
  bold: undefined,
};
/** A band border's dash pattern, drawn as an SVG stroke so it reads at Fit (a CSS dashed border is too fine). */
const BAND_DASH = { solid: undefined, dashed: "10 6", dotted: "0.5 6" } as const;
const solid = (s?: Slot) => (s ? `var(--kind-${s})` : undefined);
const tint = (s: Slot) => `var(--kind-${s}-fill)`;
// Without kinds the bands stay neutral, 3 % stronger per depth below 1, at most 9 % (4.5:1 for lines, kind-contrast).
const neutral = (depth: number) =>
  `color-mix(in oklab, var(--layer-neutral) ${3 * Math.min(3, Math.max(0, depth - 1))}%, var(--layer-neutral-fill))`;
const keyOfSel = (s: Sel) =>
  s.kind === "overlap"
    ? `o:${s.index}`
    : s.kind === "link"
      ? `link:${s.index}`
      : s.kind === "item"
        ? `${s.layer}/${s.item}`
        : s.layer;

export function RecursiveLayerStack({ data }: { data: LayerStack }) {
  const t = useTranslations("learn.layers");
  const layout = useMemo(() => layoutLayerStack(data), [data]);
  const order = useMemo(() => layout.rows.flat(), [layout]);
  const top = order[0];
  const rowOf = useMemo(() => new Map(layout.rows.flatMap((r, i) => r.map((l) => [l.key, i] as const))), [layout]);

  const [selected, setSelected] = useState<Sel | null>(null);
  const hitClip = `hit${useId().replace(/[^\w-]/g, "")}`;
  const [hover, setHover] = useState<Sel | null>(null);
  const [legendHover, setLegendHover] = useState<Pin | null>(null);
  const [pin, setPin] = useState<Pin | null>(null);
  const [peel, setPeel] = useState<number | null>(null);
  const [active, setActive] = useState(top.key);
  const [expanded, setExpanded] = useState<"native" | "dialog" | null>(null);
  const [smooth, setSmooth] = useState(false);
  const reduce = useMediaQuery("(prefers-reduced-motion: reduce)");

  const rootRef = useRef<HTMLDivElement>(null);
  const boxRef = useRef<HTMLDivElement>(null);
  const refs = useRef(new Map<string, HTMLElement>());
  const register = (key: string) => (el: HTMLElement | null) =>
    void (el ? refs.current.set(key, el) : refs.current.delete(key));

  // The viewport's width (and, expanded, its height) drive Fit; widths are rounded so a resize does not relayout
  // the drawing on every pixel.
  const [box, setBox] = useState({ w: 0, h: 0 });
  useLayoutEffect(() => {
    const el = boxRef.current;
    if (!el) return;
    const read = () =>
      setBox({ w: el.clientWidth, h: Math.max(240, window.innerHeight - el.getBoundingClientRect().top - 16) });
    read();
    if (typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(read);
    ro.observe(el);
    return () => ro.disconnect();
  }, [expanded]);
  const depthSample = t("depth", { n: 9 });
  const openDefault = t("openDefault");
  const wrapWidth = box.w ? Math.max(320, Math.round(box.w / 40) * 40) : 720;
  const geo = useMemo(
    () =>
      geometry(layout, {
        depthText: (n) => depthSample.replace("9", String(n)),
        openText: openDefault,
        maxWidth: wrapWidth,
      }),
    [layout, depthSample, openDefault, wrapWidth],
  );
  const cap = expanded ? 1.5 : 1;
  const fitScale = Math.min(cap, Math.max(FLOOR, (box.w - 2 * PAD) / geo.w));
  // Fit stops at body text size (D106, option (a)): on a narrow stage the drawing starts at the left, wider than it.
  const fitOverflows = box.w > 0 && fitScale * geo.w > box.w - 2 * PAD + 1;
  const vpH = expanded ? box.h : Math.round(geo.h * fitScale + 2 * PAD + CONTROLS_H);
  const world = useMemo(() => ({ w: geo.w, h: geo.h }), [geo]);
  const viewport = useMemo(() => ({ w: box.w || geo.w, h: vpH - CONTROLS_H }), [box.w, geo.w, vpH]);
  // Touch (review 4): one finger scrolls the page over an inline stage until the learner taps it once ("armed");
  // a press anywhere outside disarms it. The expanded view always pans.
  const [armed, setArmed] = useState(false);
  useEffect(() => {
    if (!armed) return;
    const off = (e: PointerEvent) => {
      if (!rootRef.current?.contains(e.target as Node)) setArmed(false);
    };
    // Capture phase: a handler elsewhere that stops propagation must not keep the stage armed.
    document.addEventListener("pointerdown", off, true);
    return () => document.removeEventListener("pointerdown", off, true);
  }, [armed]);
  // Expanding or collapsing starts the inline view disarmed again: a tap inside the expanded view never arms it.
  const [wasExpanded, setWasExpanded] = useState(!!expanded);
  if (wasExpanded !== !!expanded) {
    setWasExpanded(!!expanded);
    setArmed(false);
  }
  const { ref: stageRef, ...pz } = usePanZoom({
    world,
    viewport,
    floor: FLOOR,
    cap,
    pad: PAD,
    touchPan: armed || !!expanded,
    onTouchTap: expanded ? undefined : () => setArmed(true),
  });

  const itemKinds = new Map((data.item_kinds ?? []).map((k) => [k.id, k]));
  const layerKinds = new Map((data.layer_kinds ?? []).map((k) => [k.id, k]));
  const linkKinds = new Map((data.link_kinds ?? []).map((k) => [k.id, k]));
  const scopeLabel = (id?: string) => layout.scopes.find((s) => s.id === id)?.label ?? id ?? "";
  const nameOf = (key: string) => layout.byKey.get(key)?.layer.name ?? key;
  const itemOf = (layer: string, item: string) => layout.byKey.get(layer)?.layer.items?.find((i) => i.id === item);
  const endName = (e: Connector["from"]) => (e.item ? (itemOf(e.layer, e.item)?.label ?? e.item) : nameOf(e.layer));
  const linkName = (c: Connector) =>
    t("linkName", { from: endName(c.from), to: endName(c.to), arrow: ARROW_TEXT[c.arrow] }) +
    (c.label ? `: ${c.label}` : "");

  const select = (s: Sel) => {
    setSelected((cur) => (cur && keyOfSel(cur) === keyOfSel(s) ? null : s));
    if (s.kind === "layer" || s.kind === "item") setActive(keyOfSel(s));
  };
  const clear = () => {
    setSelected(null);
    setPin(null);
    setHover(null);
  };

  // What stays at full strength: a peeled stack, then a legend row, then hover or focus, then the selection.
  const legend = legendHover ?? pin;
  const emphasis = hover ?? selected;
  const peelDepth = peel === null ? null : layout.depthMax - peel;
  const ofLinkPin = (c: Connector) => (legend?.id === DERIVED ? c.link === undefined : c.kind === legend?.id);
  const keepLayer = (l: LaidLayer): boolean => {
    if (peelDepth !== null) return l.depth <= peelDepth;
    if (legend)
      return legend.group === "layer"
        ? l.layer.kind === legend.id
        : legend.group === "item"
          ? (l.layer.items ?? []).some((i) => i.kind === legend.id)
          : layout.connectors.some((c) => ofLinkPin(c) && (c.from.layer === l.key || c.to.layer === l.key));
    if (!emphasis) return true;
    if (emphasis.kind === "overlap") {
      const o = layout.overlaps[emphasis.index];
      return o.layers.includes(l.key) || o.via === l.key;
    }
    if (emphasis.kind === "link") {
      const c = layout.connectors[emphasis.index];
      return c.from.layer === l.key || c.to.layer === l.key;
    }
    return layout.reach(emphasis.layer).has(l.key);
  };
  const keepItem = (l: LaidLayer, i: Item) => {
    if (legend?.group === "item") return i.kind === legend.id;
    if (legend?.group === "link")
      return layout.connectors.some(
        (c) =>
          ofLinkPin(c) &&
          ((c.from.layer === l.key && c.from.item === i.id) || (c.to.layer === l.key && c.to.item === i.id)),
      );
    if (!legend && peelDepth === null && emphasis?.kind === "link") {
      const c = layout.connectors[emphasis.index];
      return (c.from.layer === l.key && c.from.item === i.id) || (c.to.layer === l.key && c.to.item === i.id);
    }
    return keepLayer(l);
  };
  const dimming = peelDepth !== null || !!legend || !!emphasis;
  const sibling =
    emphasis?.kind === "item"
      ? { kind: itemOf(emphasis.layer, emphasis.item)?.kind, key: `${emphasis.layer}/${emphasis.item}` }
      : undefined;
  const lit = (i: number) => {
    const w = layout.connectors[i];
    if (legend?.group === "link") return ofLinkPin(w);
    const f = emphasis;
    if (f?.kind === "link") return f.index === i;
    if (f?.kind === "item")
      return (w.from.layer === f.layer && w.from.item === f.item) || (w.to.layer === f.layer && w.to.item === f.item);
    return f?.kind === "layer" && w.from.layer === f.layer;
  };

  // Roving focus: one tab stop; up and down move between bands, left and right through a band's items. The view
  // pans to keep the new stop in sight.
  const bandStops = order.map((l) => [l.key, ...(l.layer.items ?? []).map((i) => `${l.key}/${i.id}`)]);
  const reveal = (el: HTMLElement) => {
    const vp = stageRef.current;
    if (!vp) return;
    // Focus may already have scrolled the clipped box to the element; undo that first, then pan instead.
    vp.scrollLeft = 0;
    vp.scrollTop = 0;
    const v = vp.getBoundingClientRect();
    const r = el.getBoundingClientRect();
    const m = 24;
    const dx = r.left < v.left + m ? v.left + m - r.left : r.right > v.right - m ? v.right - m - r.right : 0;
    const dy =
      r.top < v.top + m ? v.top + m - r.top : r.bottom > v.bottom - CONTROLS_H ? v.bottom - CONTROLS_H - r.bottom : 0;
    if (dx || dy) pz.apply({ ...pz.view, x: pz.view.x + dx, y: pz.view.y + dy });
  };
  const move = (to: string) => {
    setActive(to);
    const el = refs.current.get(to);
    if (!el) return;
    el.focus({ preventScroll: true });
    reveal(el);
  };
  function onKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    if (e.shiftKey && PAN_KEYS[e.key]) return;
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
  // + and − zoom, 0 fits, while focus is anywhere in the stage.
  function onZoomKey(e: KeyboardEvent<HTMLDivElement>) {
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    // Shift + arrows pan the view; plain arrows move the selection (onKeyDown).
    const pan = e.shiftKey ? PAN_KEYS[e.key] : undefined;
    if (pan) {
      e.preventDefault();
      setSmooth(!reduce);
      pz.panBy(pan[0] * PAN_STEP, pan[1] * PAN_STEP);
      return;
    }
    const act =
      e.key === "+" || e.key === "="
        ? pz.zoomIn
        : e.key === "-" || e.key === "_"
          ? pz.zoomOut
          : e.key === "0"
            ? pz.fit
            : null;
    if (!act) return;
    e.preventDefault();
    setSmooth(!reduce);
    act();
  }

  // Expand: the Fullscreen API where there is one, else a full-viewport dialog.
  const toggleExpand = async () => {
    const root = rootRef.current;
    if (!root) return;
    if (expanded === "native") return void document.exitFullscreen?.();
    if (expanded === "dialog") return setExpanded(null);
    if (document.fullscreenEnabled && root.requestFullscreen) {
      try {
        await root.requestFullscreen();
        return;
      } catch {
        // Refused (an iframe without the permission): the dialog does the same job.
      }
    }
    setExpanded("dialog");
  };
  useEffect(() => {
    const on = () => setExpanded(document.fullscreenElement === rootRef.current ? "native" : null);
    document.addEventListener("fullscreenchange", on);
    return () => document.removeEventListener("fullscreenchange", on);
  }, []);

  const anchorKey = selected ? keyOfSel(selected) : null;
  const anchorEl = useCallback(() => (anchorKey ? refs.current.get(anchorKey) : null), [anchorKey]);
  const stageEl = useCallback(() => stageRef.current, [stageRef]);
  const avoid = useCallback(() => {
    if (!selected) return [];
    // The anchor's own connector labels stay visible.
    const mine = layout.connectors
      .map((c, i) => ({ c, i }))
      .filter(({ c, i }) =>
        selected.kind === "item"
          ? (c.from.layer === selected.layer && c.from.item === selected.item) ||
            (c.to.layer === selected.layer && c.to.item === selected.item)
          : selected.kind === "link"
            ? i === selected.index
            : selected.kind === "layer" && (c.from.layer === selected.layer || c.to.layer === selected.layer),
      );
    return mine.map(({ i }) => refs.current.get(`label:${i}`));
  }, [selected, layout]);

  const routes = geo.routes.map((r) => {
    const c = layout.connectors[r.index];
    const on =
      keepLayer(layout.byKey.get(c.from.layer)!) &&
      keepLayer(layout.byKey.get(c.to.layer)!) &&
      (legend?.group !== "link" || ofLinkPin(c));
    const strong = lit(r.index);
    const stroke = solid(c.color) ?? "var(--layer-line)";
    const w = WIDTH[c.style] + (strong ? 1 : 0);
    const d = roundedPath(r.pts);
    // Heads follow from and to; the route runs from its upper end, so "to" is its last point unless the link points up.
    const startIsFrom = rowOf.get(c.from.layer)! <= rowOf.get(c.to.layer)!;
    const atTo = startIsFrom ? "last" : "first";
    const heads: ReactNode[] = [];
    const head = (where: "first" | "last") => {
      const [tip, from] = where === "last" ? [r.pts[r.pts.length - 1], r.pts[r.pts.length - 2]] : [r.pts[0], r.pts[1]];
      return <Head key={where} tip={tip} from={from} color={stroke} width={w} />;
    };
    if (c.arrow === "end" || c.arrow === "both") heads.push(head(atTo));
    if (c.arrow === "start" || c.arrow === "both") heads.push(head(atTo === "last" ? "first" : "last"));
    // A dot sits beside its end, along the line, so it never covers the chip's border.
    if (c.arrow === "none")
      for (const [p, q] of [
        [r.pts[0], r.pts[1]],
        [r.pts[r.pts.length - 1], r.pts[r.pts.length - 2]],
      ]) {
        const len = Math.hypot(q[0] - p[0], q[1] - p[1]) || 1;
        const [cx, cy] = [p[0] + ((q[0] - p[0]) * 3.5) / len, p[1] + ((q[1] - p[1]) * 3.5) / len];
        heads.push(<circle key={p.join()} cx={cx} cy={cy} r={3.5} fill={stroke} />);
      }
    return (
      <g key={r.index} data-wire={r.index} opacity={on ? 1 : DIM} className="motion-safe:transition-opacity">
        <path d={d} fill="none" stroke="var(--color-paper-2)" strokeWidth={w + 4} strokeLinejoin="round" />
        <path
          d={d}
          fill="none"
          stroke={stroke}
          strokeWidth={w}
          strokeDasharray={DASH[c.style]}
          strokeLinecap={c.style === "dotted" ? "round" : undefined}
          strokeLinejoin="round"
        />
        {heads}
        {r.breaks.map(([x, y], i) => (
          <line
            key={i}
            x1={x - 6}
            x2={x + 6}
            y1={y + (i % 2 ? 4 : -4)}
            y2={y + (i % 2 ? 4 : -4)}
            stroke={stroke}
            strokeWidth={1.5}
          />
        ))}
        {/* A wide invisible stroke takes the pointer; the drawn line never does. 12 px: inside a band a line keeps 6 px
            from other chips, so the stroke never reaches over one. */}
        <path
          d={d}
          data-selects=""
          fill="none"
          stroke="transparent"
          strokeWidth={12}
          clipPath={`url(#${hitClip})`}
          pointerEvents="stroke"
          className="cursor-pointer"
          onMouseEnter={() => setHover({ kind: "link", index: r.index })}
          onMouseLeave={() => setHover(null)}
          onClick={() => select({ kind: "link", index: r.index })}
        />
      </g>
    );
  });

  const quietOutlines = !!legend || peelDepth !== null || (!!emphasis && emphasis.kind !== "overlap");
  const stage = (
    <div
      ref={stageRef}
      {...pz.handlers}
      onPointerDown={(e) => {
        setSmooth(false);
        pz.handlers.onPointerDown(e);
      }}
      onWheel={() => smooth && setSmooth(false)}
      onKeyDown={onZoomKey}
      data-testid="layer-viewport"
      // Focus or find-in-page may scroll a clipped box; only the transform moves the drawing.
      onScroll={(e) => {
        e.currentTarget.scrollLeft = 0;
        e.currentTarget.scrollTop = 0;
      }}
      className={cn(
        "relative overflow-hidden rounded-control border border-rule bg-paper-2 select-none print:overflow-visible",
        // Print draws the world unscaled, so the stage takes its full height there.
        "h-(--vp-h) print:h-(--print-h)",
        // The empty canvas drags at every zoom; chips, lines and badges keep the pointer cursor.
        "cursor-grab active:cursor-grabbing",
        armed || expanded ? "touch-none" : "touch-pan-y",
      )}
      // A double-click on the empty canvas recentres at the same zoom (Fit and 0 reset everything).
      onDoubleClick={(e) => {
        if ((e.target as Element).closest("button, [data-selects], [data-layer], [role=toolbar]")) return;
        setSmooth(!reduce);
        pz.centre();
      }}
      style={{ "--vp-h": `${vpH}px`, "--print-h": `${geo.h}px` } as CSSProperties}
    >
      <div
        className={cn(
          "absolute top-0 left-0 origin-top-left print:!transform-none",
          smooth && "transition-transform duration-150",
        )}
        style={{
          width: geo.w,
          height: geo.h,
          transform: `translate(${pz.view.x}px, ${pz.view.y}px) scale(${pz.view.s})`,
        }}
        onTransitionEnd={() => setSmooth(false)}
        // Any focus (Tab, a screen reader, a script) pans the view to what took it, not only the arrow keys.
        onFocusCapture={(e) => reveal(e.target as HTMLElement)}
      >
        {geo.columns.length > 1
          ? geo.columns.map((c, i) => (
              <div
                key={i}
                aria-hidden
                className="absolute top-0 rounded-card"
                style={{
                  left: c.x,
                  width: c.w,
                  height: geo.h,
                  background: "var(--layer-scope)",
                }}
              />
            ))
          : null}
        {layout.scopes.map((s, i) => {
          const r = geo.scopeLabels[i];
          return (
            <p
              key={s.id}
              className="absolute flex items-center justify-center gap-1.5 truncate text-sm text-muted"
              style={{ left: r.x, top: r.y, width: r.w, height: r.h }}
            >
              {s.icon ? <BlockIcon id={s.icon} className="size-3.5 shrink-0" /> : null}
              {s.label}
            </p>
          );
        })}
        <div
          role="group"
          aria-label={t("stage", { count: layout.layers.length, depths: layout.depthMax })}
          onKeyDown={onKeyDown}
        >
          {geo.bands.map((g) => {
            const l = layout.byKey.get(g.key)!;
            return (
              <Band
                key={l.key}
                l={l}
                g={g}
                geo={geo}
                layout={layout}
                keep={keepLayer(l)}
                heavy={dimming && keepLayer(l)}
                selected={selected}
                hovered={hover}
                active={active}
                sibling={sibling}
                keepItem={(i) => keepItem(l, i)}
                itemKinds={itemKinds}
                register={register}
                onSelect={select}
                onHover={setHover}
              />
            );
          })}
        </div>
        {/* Lines run from chip to chip, so they sit over the band fills; the geometry keeps them off every chip and
            header text (review 5). */}
        <svg
          aria-hidden
          data-testid="layer-wires"
          className="pointer-events-none absolute top-0 left-0 z-[15] overflow-visible"
          width={geo.w}
          height={geo.h}
        >
          {/* The hit strokes are cut out of the band headers, so a click on a header always selects its layer. */}
          <defs>
            <clipPath id={hitClip} clipPathUnits="userSpaceOnUse">
              <path
                clipRule="evenodd"
                d={`M-9999 -9999H99999V99999H-9999Z${geo.bands
                  .map((b) => `M${b.header.x} ${b.header.y}h${b.header.w}v${b.header.h}h${-b.header.w}Z`)
                  .join("")}`}
              />
            </clipPath>
          </defs>
          {routes}
        </svg>
        <svg
          aria-hidden
          data-testid="layer-outlines"
          className="pointer-events-none absolute top-0 left-0 z-20 overflow-visible"
          width={geo.w}
          height={geo.h}
        >
          {geo.outlines.map((o) => {
            const ov = layout.overlaps[o.index];
            const on = emphasis?.kind === "overlap" && emphasis.index === o.index;
            return (
              <rect
                key={o.index}
                data-overlap={`${ov.layers.join("+")}@${ov.at}`}
                x={o.rect.x}
                y={o.rect.y}
                width={o.rect.w}
                height={o.rect.h}
                rx={12}
                fill="color-mix(in oklab, var(--layer-shared) 8%, transparent)"
                stroke="var(--layer-shared)"
                strokeWidth={on ? 3 : 2}
                strokeDasharray="10 3 2 3"
                opacity={quietOutlines && !on ? 0.35 : 1}
                className="motion-safe:transition-opacity"
              />
            );
          })}
        </svg>
        {geo.outlines.map((o) => (
          <button
            key={o.index}
            ref={register(`o:${o.index}`)}
            type="button"
            tabIndex={-1}
            data-selects=""
            data-badge={o.index}
            onClick={() => select({ kind: "overlap", index: o.index })}
            onMouseEnter={() => setHover({ kind: "overlap", index: o.index })}
            onMouseLeave={() => setHover(null)}
            className="absolute z-30 truncate rounded-full border-2 border-[var(--layer-badge-edge)] bg-[var(--layer-badge)] px-2 text-xs leading-[18px] font-semibold text-[var(--layer-badge-ink)]"
            style={{
              left: o.badge.x,
              top: o.badge.y,
              width: o.badge.w,
              height: o.badge.h,
              // A badge is a label: it stays readable while the outline itself quietens.
            }}
          >
            {o.badge.text}
          </button>
        ))}
        {geo.routes.map((r) => {
          const c = layout.connectors[r.index];
          const strong = lit(r.index) && dimming;
          const anchor = r.label ? { x: r.label.x + r.label.w / 2, y: r.label.y + r.label.h / 2 } : midpoint(r.pts);
          return (
            <span key={r.index}>
              {r.label ? (
                <span
                  ref={register(`label:${r.index}`)}
                  data-selects=""
                  data-link-label={r.index}
                  onClick={() => select({ kind: "link", index: r.index })}
                  onMouseEnter={() => setHover({ kind: "link", index: r.index })}
                  onMouseLeave={() => setHover(null)}
                  className={cn(
                    "absolute z-30 flex cursor-pointer items-center justify-center truncate rounded-[6px] px-1.5 text-[13px] font-semibold text-[var(--layer-on)]",
                    strong && "outline-2 outline-offset-1 outline-ink",
                  )}
                  style={{
                    background: solid(c.color) ?? "var(--layer-line)",
                    left: r.label.x,
                    top: r.label.y,
                    width: r.label.w,
                    height: r.label.h,
                    opacity:
                      keepLayer(layout.byKey.get(c.from.layer)!) && keepLayer(layout.byKey.get(c.to.layer)!) ? 1 : DIM,
                  }}
                >
                  {r.label.text}
                </span>
              ) : null}
              <span
                ref={register(`link:${r.index}`)}
                aria-hidden
                className="pointer-events-none absolute size-px"
                style={{ left: anchor.x, top: anchor.y }}
              />
            </span>
          );
        })}
      </div>
      {pz.overflowing && pz.fitted ? (
        <>
          <span
            aria-hidden
            className="pointer-events-none absolute inset-y-0 right-0 w-10 bg-gradient-to-l from-paper-2 to-transparent"
          />
        </>
      ) : null}
      <div
        role="toolbar"
        aria-label={t("view")}
        // Zooming keeps the popover open: it follows its anchor (D106).
        data-selects=""
        className="absolute right-2 bottom-2 z-40 flex items-center gap-0.5 rounded-control border border-rule-2 bg-paper p-1 shadow-[var(--shadow-overlay)] print:hidden"
        onPointerDown={(e) => e.stopPropagation()}
      >
        <ToolButton label={t("zoomOut")} onClick={() => (setSmooth(!reduce), pz.zoomOut())}>
          <Minus aria-hidden className="size-4" />
        </ToolButton>
        <span
          className="measured min-w-12 text-center text-xs text-muted"
          aria-label={t("zoomLevel", { pct: Math.round(pz.view.s * 100) })}
        >
          {Math.round(pz.view.s * 100)}%
        </span>
        <ToolButton label={t("zoomIn")} onClick={() => (setSmooth(!reduce), pz.zoomIn())}>
          <Plus aria-hidden className="size-4" />
        </ToolButton>
        <span aria-hidden className="mx-1 h-5 w-px bg-rule-2" />
        <ToolButton label={t("fitLabel")} onClick={() => (setSmooth(!reduce), pz.fit())}>
          {t("fit")}
        </ToolButton>
        <ToolButton label={t("actualLabel")} onClick={() => (setSmooth(!reduce), pz.actual())}>
          100%
        </ToolButton>
        <span aria-hidden className="mx-1 h-5 w-px bg-rule-2" />
        <ToolButton label={expanded ? t("collapse") : t("expand")} onClick={toggleExpand}>
          {expanded ? <Shrink aria-hidden className="size-4" /> : <Expand aria-hidden className="size-4" />}
        </ToolButton>
      </div>
    </div>
  );
  // Below the stage, never over the toolbar; kept in place (only hidden) after a zoom so nothing below moves.
  // The live region is always there, so a screen reader hears the "armed" text when it appears.
  const showArmed = armed && !expanded;
  const dragHint = (
    <>
      <p aria-live="polite" className={showArmed ? "-mt-2 text-xs text-muted print:hidden" : "sr-only"}>
        {showArmed ? t("armed") : ""}
      </p>
      {!showArmed && fitOverflows ? (
        <p className={cn("-mt-2 text-xs text-muted print:hidden", !(pz.overflowing && pz.fitted) && "invisible")}>
          {t("dragMore")}
        </p>
      ) : null}
    </>
  );

  const hasDerived = layout.connectors.some((c) => c.link === undefined);
  return (
    <div
      ref={rootRef}
      data-testid="layer-stack-stage"
      role={expanded === "dialog" ? "dialog" : undefined}
      aria-modal={expanded === "dialog" ? true : undefined}
      aria-label={expanded === "dialog" ? t("largeView") : undefined}
      className={cn(
        "flex flex-col gap-4 [&:fullscreen]:overflow-y-auto [&:fullscreen]:bg-paper [&:fullscreen]:p-4",
        expanded === "dialog" && "fixed inset-0 z-50 overflow-y-auto bg-paper p-4",
      )}
      onKeyDown={(e) => {
        if (e.key !== "Escape" || e.defaultPrevented) return;
        if (pin) setPin(null);
        else if (expanded === "dialog") setExpanded(null);
      }}
    >
      {data.pattern ? (
        <p className="flex items-start gap-2 text-sm text-ink-2">
          <RotateCw aria-hidden className="mt-0.5 size-4 shrink-0 text-muted" />
          <span>{data.pattern}</span>
        </p>
      ) : null}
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
      <div ref={boxRef} role="group" aria-label={t("viewport")} className="min-w-0">
        {stage}
      </div>
      {dragHint}
      {selected ? (
        <AnchoredPopover
          key={anchorKey}
          anchor={anchorEl}
          avoid={avoid}
          within={stageEl}
          version={`${pz.view.x},${pz.view.y},${pz.view.s},${geo.w}`}
          label={titleOf(selected, layout, nameOf, itemOf, scopeLabel, linkName, t)}
          closeLabel={t("close")}
          onClose={() => setSelected(null)}
          testId="layer-popover"
        >
          <Details
            selected={selected}
            layout={layout}
            data={data}
            nameOf={nameOf}
            itemOf={itemOf}
            scopeLabel={scopeLabel}
            itemKinds={itemKinds}
            layerKinds={layerKinds}
            linkKinds={linkKinds}
            linkName={linkName}
          />
        </AnchoredPopover>
      ) : null}
      {layout.overlaps.length ? (
        <SelectList
          title={t("shared")}
          items={layout.overlaps.map((o, i) => ({
            key: `o:${i}`,
            sel: { kind: "overlap", index: i } as Sel,
            text:
              o.label ?? t("overlapName", { a: nameOf(o.layers[0]), b: nameOf(o.layers[1]), scope: scopeLabel(o.at) }),
          }))}
          selected={selected}
          onSelect={select}
          onHover={setHover}
        />
      ) : null}
      {layout.connectors.length ? (
        <SelectList
          title={t("connections")}
          items={layout.connectors.map((c, i) => ({
            key: `link:${i}`,
            sel: { kind: "link", index: i } as Sel,
            text: linkName(c),
          }))}
          selected={selected}
          onSelect={select}
          onHover={setHover}
        />
      ) : null}
      <KindLegend
        data={data}
        pin={pin}
        onPin={setPin}
        onHover={setLegendHover}
        shared={layout.overlaps.length > 0}
        derived={hasDerived}
      />
      <p className="sr-only" aria-live="polite">
        {selected ? titleOf(selected, layout, nameOf, itemOf, scopeLabel, linkName, t) : ""}
      </p>
      <LayerTextVersion data={data} layout={layout} nameOf={nameOf} scopeLabel={scopeLabel} linkName={linkName} />
    </div>
  );
}

const PAN_STEP = 48;
const PAN_KEYS: Record<string, [number, number]> = {
  ArrowLeft: [1, 0],
  ArrowRight: [-1, 0],
  ArrowUp: [0, 1],
  ArrowDown: [0, -1],
};

const ARROW_TEXT = { end: "→", start: "←", both: "↔", none: "–" } as const;

function midpoint(pts: Pt[]) {
  // The middle of the longest segment.
  let best = { len: -1, x: pts[0][0], y: pts[0][1] };
  for (let i = 1; i < pts.length; i++) {
    const len = Math.abs(pts[i][0] - pts[i - 1][0]) + Math.abs(pts[i][1] - pts[i - 1][1]);
    if (len > best.len) best = { len, x: (pts[i][0] + pts[i - 1][0]) / 2, y: (pts[i][1] + pts[i - 1][1]) / 2 };
  }
  return best;
}

/** Right-angled path with 8 px rounded corners. */
function roundedPath(pts: Pt[], r = 8) {
  let d = `M${pts[0][0]} ${pts[0][1]}`;
  for (let i = 1; i < pts.length - 1; i++) {
    const [x0, y0] = pts[i - 1];
    const [x1, y1] = pts[i];
    const [x2, y2] = pts[i + 1];
    const a = Math.min(r, Math.hypot(x1 - x0, y1 - y0) / 2);
    const b = Math.min(r, Math.hypot(x2 - x1, y2 - y1) / 2);
    const [ux, uy] = [Math.sign(x1 - x0), Math.sign(y1 - y0)];
    const [vx, vy] = [Math.sign(x2 - x1), Math.sign(y2 - y1)];
    d += `L${x1 - ux * a} ${y1 - uy * a}Q${x1} ${y1} ${x1 + vx * b} ${y1 + vy * b}`;
  }
  const last = pts[pts.length - 1];
  return `${d}L${last[0]} ${last[1]}`;
}

function Head({ tip, from, color, width }: { tip: Pt; from: Pt; color: string; width: number }) {
  const len = Math.hypot(tip[0] - from[0], tip[1] - from[1]) || 1;
  const [ux, uy] = [(tip[0] - from[0]) / len, (tip[1] - from[1]) / len];
  const s = 4 + width * 1.2;
  const [px, py] = [-uy, ux];
  const back = [tip[0] - ux * s * 1.6, tip[1] - uy * s * 1.6];
  return (
    <polygon
      points={`${tip[0]},${tip[1]} ${back[0] + px * s},${back[1] + py * s} ${back[0] - px * s},${back[1] - py * s}`}
      fill={color}
      stroke="var(--color-paper-2)"
      strokeWidth={2}
      paintOrder="stroke"
    />
  );
}

function ToolButton({ label, onClick, children }: { label: string; onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      onClick={onClick}
      className="inline-flex h-8 min-w-8 items-center justify-center rounded-control px-2 text-sm font-medium text-ink hover:bg-paper-3 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-focus"
    >
      {children}
    </button>
  );
}

function SelectList({
  title,
  items,
  selected,
  onSelect,
  onHover,
}: {
  title: string;
  items: { key: string; sel: Sel; text: string }[];
  selected: Sel | null;
  onSelect: (s: Sel) => void;
  onHover: (s: Sel | null) => void;
}) {
  return (
    <div className="flex flex-col gap-1.5 text-sm">
      <p className="text-muted">{title}</p>
      <ul className="flex flex-wrap gap-1.5">
        {items.map((it) => (
          <li key={it.key}>
            <button
              type="button"
              data-selects=""
              aria-pressed={!!selected && keyOfSel(selected) === it.key}
              onClick={() => onSelect(it.sel)}
              onMouseEnter={() => onHover(it.sel)}
              onMouseLeave={() => onHover(null)}
              onFocus={() => onHover(it.sel)}
              onBlur={() => onHover(null)}
              className={cn(
                "rounded-chip border border-rule-2 px-2 py-0.5 text-ink",
                "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus",
                "aria-pressed:bg-paper-3 aria-pressed:font-medium",
              )}
            >
              {it.text}
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}

function Band({
  l,
  g,
  geo,
  layout,
  keep,
  heavy,
  selected,
  hovered,
  active,
  sibling,
  keepItem,
  itemKinds,
  register,
  onSelect,
  onHover,
}: {
  l: LaidLayer;
  g: Geometry["bands"][number];
  geo: Geometry;
  layout: Layout;
  keep: boolean;
  heavy: boolean;
  selected: Sel | null;
  hovered: Sel | null;
  active: string;
  sibling?: { kind?: string; key: string };
  keepItem: (i: Item) => boolean;
  itemKinds: Map<string, NonNullable<LayerStack["item_kinds"]>[number]>;
  register: (key: string) => (el: HTMLElement | null) => void;
  onSelect: (s: Sel) => void;
  onHover: (s: Sel | null) => void;
}) {
  const t = useTranslations("learn.layers");
  const openStart = l.layer.open === "start" || l.layer.open === "both";
  const openEnd = l.layer.open === "end" || l.layer.open === "both";
  const ink = l.color ? `var(--kind-${l.color}-ink)` : undefined;
  const isSel = selected?.kind === "layer" && selected.layer === l.key;
  const stacked = g.header.h > 24 * g.nameLines.length;
  const items = new Map((l.layer.items ?? []).map((i) => [i.id, i]));
  const chips = geo.chips.filter((c) => c.layer === l.key);
  return (
    <div
      ref={register(`band:${l.key}`)}
      data-layer={l.key}
      data-depth={l.depth}
      className="absolute z-10 rounded-control motion-safe:transition-[opacity,box-shadow] motion-safe:duration-[var(--dur-short)]"
      style={{
        left: g.x,
        top: g.y,
        width: g.w,
        height: g.h,
        opacity: keep ? 1 : DIM,
        boxShadow: heavy ? `0 0 0 1px ${l.color ? solid(l.color) : "var(--layer-neutral)"}` : undefined,
      }}
    >
      <svg aria-hidden className="pointer-events-none absolute inset-0 overflow-visible" width={g.w} height={g.h}>
        <BandEdge
          w={g.w}
          h={g.h}
          style={BORDER[l.style ?? "base"]}
          color={solid(l.color) ?? "var(--layer-neutral)"}
          fill={l.color ? tint(l.color) : neutral(l.depth)}
          openStart={openStart}
          openEnd={openEnd}
        />
      </svg>
      {/* An open side: a chevron at the fill's open end, pointing out of the drawing; the label inside the body. */}
      {g.opens.map((o) => {
        const Chevron = o.side === "start" ? ChevronsLeft : ChevronsRight;
        const at = { left: o.x - g.x, top: o.y - g.y, height: o.h, color: ink ?? "var(--color-ink-2)" };
        return o.text ? (
          <span
            key={`${o.side}-label`}
            data-open-label={o.side}
            aria-hidden
            className="absolute text-[13px] leading-[18px] font-semibold whitespace-nowrap"
            style={at}
          >
            {o.text}
          </span>
        ) : (
          <span key={o.side} data-open={o.side} aria-hidden className="absolute flex items-center" style={at}>
            <Chevron className="size-[14px] shrink-0" strokeWidth={2.5} />
          </span>
        );
      })}
      <button
        ref={register(l.key)}
        type="button"
        data-selects=""
        tabIndex={active === l.key ? 0 : -1}
        aria-pressed={isSel}
        onClick={() => onSelect({ kind: "layer", layer: l.key })}
        onMouseEnter={() => onHover({ kind: "layer", layer: l.key })}
        onMouseLeave={() => onHover(null)}
        onFocus={() => onHover({ kind: "layer", layer: l.key })}
        onBlur={() => onHover(null)}
        className={cn(
          "absolute flex gap-x-2 rounded-chip text-left focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus",
          stacked ? "flex-col items-start" : "items-baseline",
        )}
        style={{ left: g.header.x - g.x, top: g.header.y - g.y, width: g.header.w, color: ink }}
      >
        <span
          className={cn(
            "flex min-w-0 items-baseline gap-2 text-[17px] leading-6 font-semibold",
            isSel && "underline decoration-2 underline-offset-4",
          )}
        >
          {l.layer.tag ? <span className="measured shrink-0">{l.layer.tag}</span> : null}
          {l.layer.icon ? <BlockIcon id={l.layer.icon} className="size-4 shrink-0 self-center" /> : null}
          <span className="min-w-0">
            {g.nameLines.map((line, i) => (
              <span key={i} className="block truncate">
                {line}
              </span>
            ))}
          </span>
        </span>
        <span className={cn("measured shrink-0 text-[13px] opacity-80", !stacked && "ml-auto")}>
          {t("depth", { n: l.depth })}
        </span>
      </button>
      {chips.map((c) => {
        const item = items.get(c.item)!;
        const key = `${l.key}/${item.id}`;
        const ik = item.kind ? itemKinds.get(item.kind) : undefined;
        const color = layout.itemColor(l, item);
        const rep = layout.repeats.get(key);
        const opens = !layout.scopes.length && l.layer.via === item.id ? l.layer.uses?.[0] : undefined;
        const sel = selected?.kind === "item" && selected.layer === l.key && selected.item === item.id;
        const hov = hovered?.kind === "item" && hovered.layer === l.key && hovered.item === item.id;
        const s: Sel = { kind: "item", layer: l.key, item: item.id };
        return (
          <button
            key={item.id}
            ref={register(key)}
            type="button"
            data-item={key}
            data-selects=""
            tabIndex={active === key ? 0 : -1}
            aria-pressed={sel}
            onClick={() => onSelect(s)}
            onMouseEnter={() => onHover(s)}
            onMouseLeave={() => onHover(null)}
            onFocus={() => onHover(s)}
            onBlur={() => onHover(null)}
            style={{
              left: c.x - g.x,
              top: c.y - g.y,
              width: c.w,
              height: c.h,
              opacity: keepItem(item) ? 1 : DIM,
              borderColor: solid(color),
            }}
            className={cn(
              "absolute inline-flex items-center gap-[8px] rounded-chip border bg-[var(--layer-chip)] px-[13px] text-left text-[19px] leading-[24px] font-semibold text-ink select-none",
              "focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-focus",
              color || ik ? "border-rule-2" : itemTone(item.tone),
              hov && !sel && "shadow-[0_0_0_1px_var(--color-ink)]",
              sel && "shadow-[0_0_0_2px_var(--color-paper-2),0_0_0_4px_var(--color-ink)]",
              sibling?.kind &&
                item.kind === sibling.kind &&
                sibling.key !== key &&
                !sel &&
                !hov &&
                "outline-2 outline-offset-1 outline-ink-2 outline-dashed",
            )}
          >
            {color || ik ? (
              <KindShape shape={ik?.shape ?? "circle"} color={color} />
            ) : item.icon ? (
              <BlockIcon id={item.icon} className="size-3 shrink-0 text-muted" />
            ) : null}
            <span className="min-w-0 flex-1">
              {c.lines.map((line, i) => (
                <span key={i} className="block truncate">
                  {line}
                </span>
              ))}
            </span>
            {c.marker ? (
              <span className="measured shrink-0 text-[15px] font-normal text-muted">
                <span aria-hidden>{c.marker}</span>
                {rep ? <span className="sr-only">{t("repeatMarker", { count: rep.count })}</span> : null}
                {opens ? (
                  <span className="sr-only">
                    {t("opensInto", { name: layout.byKey.get(opens)?.layer.name ?? opens })}
                  </span>
                ) : null}
              </span>
            ) : null}
          </button>
        );
      })}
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

/** "Layer C continues outside the drawing: to neighbour network", for the popover and the text version. */
function continuesOutside(t: ReturnType<typeof useTranslations<"learn.layers">>, layer: LayerStack["layers"][number]) {
  return layer.open_label
    ? t("continuesOutsideTo", { name: layer.name, label: layer.open_label })
    : t("continuesOutside", { name: layer.name });
}

/**
 * A band: its fill and its 2 px edge in its kind's solid colour; the dash pattern shows its style (D105). An open
 * side (review 6) has no edge: the fill runs on to it unbroken and only the top and bottom edges reach it.
 */
function BandEdge({
  w,
  h,
  style,
  color,
  fill = "none",
  openStart = false,
  openEnd = false,
}: {
  w: number;
  h: number;
  style: keyof typeof BAND_DASH;
  color: string;
  fill?: string;
  openStart?: boolean;
  openEnd?: boolean;
}) {
  const edge = {
    stroke: color,
    strokeWidth: 2,
    strokeDasharray: BAND_DASH[style],
    strokeLinecap: style === "dotted" ? ("round" as const) : undefined,
  };
  if (!openStart && !openEnd)
    return <rect x={1} y={1} width={Math.max(0, w - 2)} height={Math.max(0, h - 2)} rx={5} fill={fill} {...edge} />;
  const r = 5;
  const [x0, x1, y0, y1] = [openStart ? 0 : 1, openEnd ? w : w - 1, 1, h - 1];
  // The closed sides are rounded; an open side is the fill's straight end, with no stroke.
  const start = openStart
    ? ""
    : `M${x0 + r} ${y1}Q${x0} ${y1} ${x0} ${y1 - r}L${x0} ${y0 + r}Q${x0} ${y0} ${x0 + r} ${y0}`;
  const end = openEnd ? "" : `M${x1 - r} ${y0}Q${x1} ${y0} ${x1} ${y0 + r}L${x1} ${y1 - r}Q${x1} ${y1} ${x1 - r} ${y1}`;
  const [a, b] = [openStart ? x0 : x0 + r, openEnd ? x1 : x1 - r];
  const body = `M${a} ${y0}L${b} ${y0}${openEnd ? `L${x1} ${y1}` : `Q${x1} ${y0} ${x1} ${y0 + r}L${x1} ${y1 - r}Q${x1} ${y1} ${b} ${y1}`}L${a} ${y1}${openStart ? `L${x0} ${y0}` : `Q${x0} ${y1} ${x0} ${y1 - r}L${x0} ${y0 + r}Q${x0} ${y0} ${a} ${y0}`}Z`;
  return (
    <>
      <path d={body} fill={fill} />
      <path data-band-edge="" d={`M${a} ${y0}L${b} ${y0}M${a} ${y1}L${b} ${y1}${start}${end}`} fill="none" {...edge} />
    </>
  );
}

/** An item kind's marker: a filled shape with a 2px ring in the panel colour, so it reads on any band tint. */
export function KindShape({ shape, color, size = 13 }: { shape: string; color?: Slot; size?: number }) {
  const fill = solid(color) ?? "var(--color-ink-2)";
  const ring = { stroke: "var(--layer-chip)", strokeWidth: 2, paintOrder: "stroke" } as const;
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

/** Legend swatches are 44 × 22 px with a 2 px edge, so every pattern (a dotted border too) shows. */
function LineSwatch({ style, color }: { style: LineStyle; color?: Slot }) {
  const stroke = solid(color) ?? "var(--layer-line)";
  return (
    <svg aria-hidden width={44} height={22} className="shrink-0">
      <line
        x1={3}
        y1={11}
        x2={33}
        y2={11}
        stroke={stroke}
        strokeWidth={WIDTH[style]}
        strokeDasharray={DASH[style]}
        strokeLinecap={style === "dotted" ? "round" : undefined}
      />
      <polygon points="42,11 33,6 33,16" fill={stroke} />
    </svg>
  );
}

function KindLegend({
  data,
  pin,
  onPin,
  onHover,
  shared,
  derived,
}: {
  data: LayerStack;
  pin: Pin | null;
  onPin: (p: Pin | null) => void;
  onHover: (p: Pin | null) => void;
  shared: boolean;
  derived: boolean;
}) {
  const t = useTranslations("learn.layers");
  const links = !!data.link_kinds || (!!data.links && derived);
  const open = data.layers.some((l) => l.open);
  if (!data.layer_kinds && !data.item_kinds && !shared && !open && !links) return null;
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
  const group = (title: string, body: ReactNode) => (
    <div className="flex flex-col gap-1">
      <p className="font-medium text-ink">{title}</p>
      <ul className="flex flex-col">{body}</ul>
    </div>
  );
  return (
    <div className="flex flex-col gap-2 text-sm">
      <p className="text-muted">{t("legendHint")}</p>
      <div className="grid gap-3 @xl:grid-cols-2">
        {data.layer_kinds
          ? group(
              t("layerKinds"),
              data.layer_kinds.map((k) =>
                row(
                  { group: "layer", id: k.id },
                  <svg aria-hidden width={44} height={22} className="shrink-0">
                    <BandEdge w={44} h={22} style={BORDER[k.style]} color={solid(k.color)!} fill={tint(k.color)} />
                  </svg>,
                  k.label,
                  t(`style.${k.style}`),
                ),
              ),
            )
          : null}
        {shared || open ? (
          <div className="flex flex-col gap-1">
            <p className="font-medium text-ink">{t("whereMeet")}</p>
            {shared ? (
              <p className="flex items-center gap-2 px-2 py-1">
                <svg aria-hidden width={44} height={22} className="shrink-0">
                  <rect
                    x={1.5}
                    y={1.5}
                    width={41}
                    height={19}
                    rx={6}
                    fill="color-mix(in oklab, var(--layer-shared) 8%, transparent)"
                    stroke="var(--layer-shared)"
                    strokeWidth={2}
                    strokeDasharray="10 3 2 3"
                  />
                  <text x={22} y={15} textAnchor="middle" fontSize={11} fontWeight={700} fill="var(--color-ink)">
                    ∩
                  </text>
                </svg>
                <span>
                  {t("sharedPoint")}
                  <span className="text-muted"> · {t("sharedPointHint")}</span>
                </span>
              </p>
            ) : null}
            {open ? (
              <p className="flex items-center gap-2 px-2 py-1">
                <svg aria-hidden width={44} height={22} className="shrink-0 overflow-visible">
                  <BandEdge w={44} h={22} style="solid" color="var(--layer-neutral)" fill={neutral(1)} openEnd />
                  <path
                    d="M26 7l4 4-4 4M32 7l4 4-4 4"
                    fill="none"
                    stroke="var(--color-ink-2)"
                    strokeWidth={2}
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  />
                </svg>
                <span>
                  {t("openLegend")}
                  <span className="text-muted"> · {t("openLegendHint")}</span>
                </span>
              </p>
            ) : null}
          </div>
        ) : null}
        {data.item_kinds
          ? group(
              t("itemKinds"),
              data.item_kinds.map((k) =>
                row(
                  { group: "item", id: k.id },
                  <KindShape shape={k.shape} color={k.color} size={14} />,
                  k.label,
                  k.color ? undefined : t("itemKindLayerColour"),
                ),
              ),
            )
          : null}
        {links
          ? group(t("connections"), [
              ...(data.link_kinds ?? []).map((k) =>
                row(
                  { group: "link", id: k.id },
                  <LineSwatch style={k.style} color={k.color} />,
                  k.label,
                  t(`linkStyle.${k.style}`),
                ),
              ),
              ...(derived ? [row({ group: "link", id: DERIVED }, <LineSwatch style="solid" />, t("linkDefault"))] : []),
            ])
          : null}
      </div>
    </div>
  );
}

function Details({
  selected,
  layout,
  data,
  nameOf,
  itemOf,
  scopeLabel,
  itemKinds,
  layerKinds,
  linkKinds,
  linkName,
}: {
  selected: Sel;
  layout: Layout;
  data: LayerStack;
  nameOf: (k: string) => string;
  itemOf: (l: string, i: string) => Item | undefined;
  scopeLabel: (id?: string) => string;
  itemKinds: Map<string, NonNullable<LayerStack["item_kinds"]>[number]>;
  layerKinds: Map<string, NonNullable<LayerStack["layer_kinds"]>[number]>;
  linkKinds: Map<string, NonNullable<LayerStack["link_kinds"]>[number]>;
  linkName: (c: Connector) => string;
}) {
  const t = useTranslations("learn.layers");
  const names = (keys: string[]) => keys.map(nameOf).join(", ");
  const usedBy = (key: string) => layout.layers.filter((x) => x.layer.uses?.includes(key)).map((x) => x.key);
  const label = (c: { layer: string; item?: string }) =>
    c.item ? (itemOf(c.layer, c.item)?.label ?? c.item) : nameOf(c.layer);
  if (selected.kind === "link") {
    const c = layout.connectors[selected.index];
    const k = c.kind ? linkKinds.get(c.kind) : undefined;
    return (
      <>
        <h3 className="pr-6 text-[length:var(--text-lg)] font-title">{c.label ?? t("connection")}</h3>
        <dl className="grid gap-2 text-sm">
          <Fact label={t("fromTo")}>{linkName({ ...c, label: undefined })}</Fact>
          <Fact label={t("lineStyle")}>
            {t(`linkStyle.${c.style}`)} · {t(`arrow.${c.arrow}`)}
          </Fact>
          {k ? <Fact label={t("kind")}>{k.label}</Fact> : null}
          {c.uses ? <Fact label={t("builtOn")}>{t("usesLine", { from: label(c.from), to: label(c.to) })}</Fact> : null}
        </dl>
      </>
    );
  }
  if (selected.kind === "overlap") {
    const o = layout.overlaps[selected.index];
    return (
      <>
        <h3 className="pr-6 text-[length:var(--text-lg)] font-title">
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
  }
  if (selected.kind === "item") {
    const l = layout.byKey.get(selected.layer)!;
    const item = itemOf(selected.layer, selected.item)!;
    const ik = item.kind ? itemKinds.get(item.kind) : undefined;
    const rep = layout.repeats.get(`${l.key}/${item.id}`);
    const touches = (c: Connector, side: "from" | "to") => c[side].layer === l.key && c[side].item === item.id;
    const down = layout.connectors.filter((c) => c.uses && touches(c, "from"));
    const up = layout.connectors.filter((c) => c.uses && touches(c, "to"));
    const other = layout.connectors.filter((c) => !c.uses && (touches(c, "from") || touches(c, "to")));
    return (
      <>
        <h3 className="pr-6 text-[length:var(--text-lg)] font-title">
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
          {down.length ? (
            <Fact label={t("sitsOn")}>
              {down.map((c) => label(c.to) + (c.label ? ` (${c.label})` : "")).join(", ")}
            </Fact>
          ) : null}
          {up.length ? (
            <Fact label={t("carries")}>
              {up.map((c) => label(c.from) + (c.label ? ` (${c.label})` : "")).join(", ")}
            </Fact>
          ) : null}
          {other.length ? <Fact label={t("connections")}>{other.map(linkName).join("; ")}</Fact> : null}
          {rep ? (
            <Fact label={`↻ ${t("repeats")}`}>
              {t("sameRole", { names: rep.same.map((s) => itemOf(s.layer, s.item)?.label ?? s.item).join(", ") })}
            </Fact>
          ) : null}
        </dl>
      </>
    );
  }
  const l = layout.byKey.get(selected.layer)!;
  const lk = l.layer.kind ? layerKinds.get(l.layer.kind) : undefined;
  const by = usedBy(l.key);
  return (
    <>
      <div className="flex items-baseline gap-3 pr-6">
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
        {l.layer.repeats ? <Fact label={`↻ ${t("repeats")}`}>{l.layer.repeats}</Fact> : null}
      </dl>
      {l.layer.open ? <p className="text-sm">{continuesOutside(t, l.layer)}</p> : null}
    </>
  );
}

/** The selection's name, for the popover's label and the live region that announces it. */
function titleOf(
  s: Sel,
  layout: Layout,
  nameOf: (k: string) => string,
  itemOf: (l: string, i: string) => Item | undefined,
  scopeLabel: (id?: string) => string,
  linkName: (c: Connector) => string,
  t: ReturnType<typeof useTranslations<"learn.layers">>,
) {
  if (s.kind === "layer") return nameOf(s.layer);
  if (s.kind === "item") return itemOf(s.layer, s.item)?.label ?? s.item;
  if (s.kind === "link") return linkName(layout.connectors[s.index]);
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

/** Kinds, then layers by depth (deepest first), shared points and connections: the drawing at full size, unscaled. */
function LayerTextVersion({
  data,
  layout,
  nameOf,
  scopeLabel,
  linkName,
}: {
  data: LayerStack;
  layout: Layout;
  nameOf: (k: string) => string;
  scopeLabel: (id?: string) => string;
  linkName: (c: Connector) => string;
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
                {l.layer.open ? <p>{continuesOutside(t, l.layer)}</p> : null}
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
        {data.links?.length ? (
          <section>
            <h4 className="font-medium">{t("connections")}</h4>
            <ul className="list-disc pl-5">
              {layout.connectors
                .filter((c) => c.link !== undefined)
                .map((c) => (
                  <li key={c.link}>
                    {t("linkText", { name: linkName({ ...c, label: undefined }), style: t(`linkStyle.${c.style}`) })}
                    {c.label ? `: ${c.label}` : ""}
                  </li>
                ))}
            </ul>
          </section>
        ) : null}
      </div>
    </TextVersion>
  );
}
