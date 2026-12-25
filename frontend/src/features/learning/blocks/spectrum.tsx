"use client";

import { BlockIcon } from "@/lib/icons/block-icon";
import { useTranslations } from "next-intl";
import { useCallback, useEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";
import { Button } from "@/components/ui/button";
import { useWidth } from "@/lib/charts/use-width";
import { cn } from "@/lib/utils";
import { renderInline } from "../components/prose";
import type { Spectrum as SpectrumData, Tone } from "./schemas";
import {
  CARD,
  cardSize,
  compareValues,
  domainOf,
  formatRatio,
  formatValue,
  fraction,
  horizontalLanes,
  levelOffsets,
  neededHeight,
  spreadVertical,
  ticksOf,
} from "./spectrum-scale";
import { ItemHeader } from "./item-header";
import { toneClass } from "./simple-blocks";
import { TextVersion } from "./text-version";

/*
 * Things placed along one scale (ARCHITECTURE D92). Laid out at the block's real pixel width, like the
 * dashboard charts (D32): no viewBox scaling, so text keeps its size. Wide: a horizontal axis with the
 * labels staggered into lanes above and below it. Narrow: a vertical axis with the labels pushed apart.
 * Selecting two markers compares them. A text version and a print list carry the same content.
 */

type Marker = SpectrumData["markers"][number];

const VERTICAL_BELOW = 440; // px of block width
const CARD_MAX = 200; // px, widest card on a horizontal axis; text wraps past it
const CARD_GAP = 6; // between stacked cards
const AXIS_ZONE = 52;
const AXIS_Y = 14;
const V_AXIS_MIN = 64; // px left of a vertical axis; longer tick labels move the axis
const TICK_GAP = 10;
const TICK_CHAR = 6.8; // px, a wide 11 px character
const PILL_GAP = 24; // between a vertical axis and its cards

const dotTone: Record<Tone, string> = {
  accent: "text-accent",
  attn: "text-attn",
  muted: "text-muted",
  plain: "text-ink-2",
};

export function Spectrum({ data }: { data: SpectrumData }) {
  const t = useTranslations("learn.spectrum");
  const [ref, width] = useWidth<HTMLDivElement>();
  const [selected, setSelected] = useState<string[]>([]);
  const [active, setActive] = useState(0);
  const buttons = useRef<(HTMLButtonElement | null)[]>([]);
  const { scale, unit } = data;
  const numeric = scale !== "ordinal";

  // Markers in axis order: by value on a numeric scale, as written on an ordinal one.
  const markers = useMemo(
    () => (numeric ? [...data.markers].sort((a, b) => a.value! - b.value!) : data.markers),
    [data.markers, numeric],
  );
  const domain = useMemo(
    () =>
      numeric
        ? domainOf(
            scale,
            data.markers.map((m) => m.value!),
            data.bands ?? [],
          )
        : null,
    [data.markers, data.bands, numeric, scale],
  );
  const at = (m: Marker, i: number) =>
    numeric && domain ? fraction(scale, domain, m.value!) : (i + 0.5) / markers.length;
  const show = (m: Marker) => (numeric ? formatValue(m.value!, unit) : null);
  const vertical = width < VERTICAL_BELOW;

  function toggle(id: string) {
    setSelected((s) => (s.includes(id) ? s.filter((x) => x !== id) : [...s.slice(-1), id]));
  }

  function onKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    if (e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
    const i = buttons.current.findIndex((b) => b === document.activeElement);
    if (i < 0) return;
    const last = markers.length - 1;
    const next =
      e.key === "ArrowRight" || e.key === "ArrowDown"
        ? Math.min(last, i + 1)
        : e.key === "ArrowLeft" || e.key === "ArrowUp"
          ? Math.max(0, i - 1)
          : e.key === "Home"
            ? 0
            : e.key === "End"
              ? last
              : -1;
    if (next < 0) return;
    e.preventDefault();
    buttons.current[next]?.focus();
  }

  // A card is as tall as its wrapped text needs. The estimate is only the first guess: the card's content
  // element is measured (its own height, so overflow does not matter) and observed, so a late web font,
  // a zoom or a text-size change that wraps the text differently re-measures it.
  const [measured, setMeasured] = useState<Record<string, number>>({});
  const contents = useRef(new Map<string, HTMLElement>());
  const observer = useRef<ResizeObserver | null>(null);
  const measureAll = useCallback(() => {
    const next: Record<string, number> = {};
    contents.current.forEach((el, id) => {
      const card = el.parentElement;
      if (card) next[id] = neededHeight(el.offsetHeight, getComputedStyle(card));
    });
    setMeasured((prev) => (Object.keys(next).every((id) => prev[id] === next[id]) ? prev : { ...prev, ...next }));
  }, []);
  useEffect(() => {
    if (typeof ResizeObserver !== "undefined") {
      observer.current = new ResizeObserver(measureAll);
      contents.current.forEach((el) => observer.current?.observe(el));
    }
    void document.fonts?.ready.then(measureAll);
    return () => {
      observer.current?.disconnect();
      observer.current = null;
    };
  }, [measureAll]);
  // Two stable ref callbacks (React 19 cleanup form) shared by every card, so refs stay attached across renders.
  const cardRef = useCallback((el: HTMLButtonElement | null) => {
    if (!el) return;
    const k = Number(el.dataset.index);
    buttons.current[k] = el;
    return () => {
      if (buttons.current[k] === el) buttons.current[k] = null;
    };
  }, []);
  const contentRef = useCallback((el: HTMLElement | null) => {
    if (!el) return;
    const id = el.dataset.id!;
    contents.current.set(id, el);
    observer.current?.observe(el);
    return () => {
      if (contents.current.get(id) === el) contents.current.delete(id);
      observer.current?.unobserve(el);
    };
  }, []);
  const ticks = numeric && domain ? ticksOf(scale, domain) : [];
  const longestTick = Math.max(0, ...ticks.map((value) => formatValue(value, unit).length));
  const axisX = Math.max(V_AXIS_MIN, Math.ceil(longestTick * TICK_CHAR) + TICK_GAP);
  const pillX = axisX + PILL_GAP;
  const maxCard = vertical ? Math.max(120, width - pillX) : CARD_MAX;
  const pills = markers.map((m, i) => {
    const second = m.note ?? show(m);
    const size = cardSize(m.label, second, Boolean(m.icon), maxCard);
    return { m, i, x: at(m, i), width: size.width, h: Math.max(CARD.min, measured[m.id] ?? size.height), second };
  });

  // Geometry for the current orientation.
  let height = 0;
  let placed: {
    left: number;
    top: number;
    width: number;
    h: number;
    axisX: number;
    axisY: number;
    above: boolean;
  }[] = [];
  if (width > 0 && !vertical) {
    const lanes = horizontalLanes(
      pills.map((p) => ({ x: p.x * width, width: p.width })),
      width,
    );
    const tallest = (above: boolean) => {
      const out: number[] = [];
      lanes.forEach((l, k) => {
        if ((l.lane % 2 === 0) !== above) return;
        const level = Math.floor(l.lane / 2);
        out[level] = Math.max(out[level] ?? 0, pills[k].h);
      });
      return Array.from(out, (h) => h ?? 0);
    };
    const up = levelOffsets(tallest(true), CARD_GAP);
    const down = levelOffsets(tallest(false), CARD_GAP);
    height = up.extent + AXIS_ZONE + down.extent;
    placed = lanes.map((l, k) => {
      const level = Math.floor(l.lane / 2);
      const above = l.lane % 2 === 0;
      const h = pills[k].h;
      return {
        left: l.left,
        width: l.width,
        h,
        above,
        axisX: pills[k].x * width,
        axisY: up.extent + AXIS_Y,
        top: above ? up.extent - up.offsets[level] - h : up.extent + AXIS_ZONE + down.offsets[level],
      };
    });
  } else if (width > 0) {
    const pad = Math.max(...pills.map((p) => p.h), 0) / 2;
    const stack = pills.reduce((sum, p) => sum + p.h + CARD_GAP, 0);
    height = Math.max(300, stack + pad);
    const ys = spreadVertical(
      pills.map((p) => pad + p.x * (height - pad * 2)),
      pills.map((p) => p.h),
      CARD_GAP,
      height - pills[pills.length - 1].h / 2,
    );
    placed = pills.map((p, k) => ({
      left: pillX,
      width: Math.min(p.width, Math.max(80, width - pillX)),
      h: p.h,
      above: false,
      axisX,
      axisY: pad + p.x * (height - pad * 2),
      top: ys[k] - p.h / 2,
    }));
  }

  const pos = (v: number) => (numeric && domain ? fraction(scale, domain, v) : 0);
  const chosen = selected.map((id) => markers.find((m) => m.id === id)).filter((m): m is Marker => Boolean(m));
  const comparison =
    numeric && chosen.length === 2
      ? { a: chosen[0], b: chosen[1], c: compareValues(scale, chosen[0].value!, chosen[1].value!) }
      : null;
  const labelOf = (value: number) =>
    (comparison && comparison.a.value === value ? comparison.a.label : comparison?.b.label) ?? "";
  const compareText = (() => {
    if (!comparison) return null;
    const { a, b, c } = comparison;
    if (c.kind === "same") return t("compareSame", { a: a.label, b: b.label });
    const big = labelOf(c.big);
    const small = a.value === c.big ? b.label : a.label;
    if (c.kind === "ratio") {
      return c.orders === undefined
        ? t("compareLog", { big, small, ratio: formatRatio(c.ratio) })
        : t("compareLogOrders", { big, small, ratio: formatRatio(c.ratio), orders: Math.round(c.orders * 10) / 10 });
    }
    const diff = formatValue(c.diff, unit);
    return c.ratio === undefined
      ? t("compareLinear", { big, small, diff })
      : t("compareLinearRatio", { big, small, diff, ratio: formatRatio(c.ratio) });
  })();

  const VPAD = vertical && pills.length ? Math.max(...pills.map((p) => p.h)) / 2 : 0;

  return (
    <div
      ref={ref}
      data-testid="spectrum"
      data-orientation={vertical ? "vertical" : "horizontal"}
      className="@container flex flex-col gap-3"
    >
      {width > 0 ? (
        <div
          role="group"
          aria-label={t("label", { count: markers.length })}
          onKeyDown={onKeyDown}
          className="flex flex-col gap-2"
        >
          <div className={cn("flex justify-between gap-3 text-sm text-muted", vertical && "flex-col")}>
            <span>{data.ends.low}</span>
            {!vertical ? <span className="text-right">{data.ends.high}</span> : null}
          </div>
          {data.bands?.length ? (
            <ul className="flex flex-wrap gap-x-4 gap-y-1 text-sm">
              {data.bands.map((b, i) => (
                <li key={i} className="flex items-center gap-1.5">
                  <span
                    aria-hidden
                    className={cn("size-3 rounded-sm bg-current opacity-30", dotTone[b.tone ?? "accent"])}
                  />
                  <span className="text-ink-2">{b.label}</span>
                </li>
              ))}
            </ul>
          ) : null}

          <div data-testid="spectrum-axis" className="relative" style={{ height }}>
            <svg aria-hidden width={width} height={height} className="absolute inset-0 overflow-visible">
              {vertical ? (
                <>
                  {(data.bands ?? []).map((b, i) => (
                    <rect
                      key={i}
                      x={axisX - 7}
                      width={14}
                      y={VPAD + pos(b.from) * (height - VPAD * 2)}
                      height={(pos(b.to) - pos(b.from)) * (height - VPAD * 2)}
                      className={cn("fill-current opacity-25", dotTone[b.tone ?? "accent"])}
                    />
                  ))}
                  <line x1={axisX} x2={axisX} y1={0} y2={height} className="stroke-rule-2" strokeWidth={2} />
                  {ticks.map((v) => {
                    const y = VPAD + pos(v) * (height - VPAD * 2);
                    return (
                      <g key={v}>
                        <line x1={axisX - 5} x2={axisX + 5} y1={y} y2={y} className="stroke-rule-2" />
                        <text x={axisX - TICK_GAP} y={y + 4} textAnchor="end" className="fill-muted text-[11px]">
                          {formatValue(v, unit)}
                        </text>
                      </g>
                    );
                  })}
                </>
              ) : (
                <>
                  {(data.bands ?? []).map((b, i) => (
                    <rect
                      key={i}
                      x={pos(b.from) * width}
                      width={(pos(b.to) - pos(b.from)) * width}
                      y={(placed[0]?.axisY ?? 0) - 7}
                      height={14}
                      className={cn("fill-current opacity-25", dotTone[b.tone ?? "accent"])}
                    />
                  ))}
                  <line
                    x1={0}
                    x2={width}
                    y1={placed[0]?.axisY ?? 0}
                    y2={placed[0]?.axisY ?? 0}
                    className="stroke-rule-2"
                    strokeWidth={2}
                  />
                  {ticks.map((v) => {
                    const x = pos(v) * width;
                    const y = placed[0]?.axisY ?? 0;
                    return (
                      <g key={v}>
                        <line x1={x} x2={x} y1={y - 5} y2={y + 5} className="stroke-rule-2" />
                        <text
                          x={x}
                          y={y + 24}
                          textAnchor={x < 24 ? "start" : x > width - 24 ? "end" : "middle"}
                          className="fill-muted text-[11px]"
                        >
                          {formatValue(v, unit)}
                        </text>
                      </g>
                    );
                  })}
                </>
              )}
              {placed.map((p, k) => {
                const tone = pills[k].m.tone ?? "plain";
                const isOn = selected.includes(pills[k].m.id);
                const x2 = vertical ? p.left : p.axisX;
                const y2 = vertical ? p.top + p.h / 2 : p.above ? p.top + p.h : p.top;
                return (
                  <g key={pills[k].m.id} className={dotTone[tone]}>
                    <line x1={p.axisX} y1={p.axisY} x2={x2} y2={y2} className="stroke-current opacity-50" />
                    <circle
                      cx={p.axisX}
                      cy={p.axisY}
                      r={isOn ? 6 : 4.5}
                      className={cn("fill-current stroke-paper", isOn && "stroke-ink")}
                      strokeWidth={isOn ? 2 : 1.5}
                    />
                  </g>
                );
              })}
            </svg>
            {pills.map((p, k) => {
              const pl = placed[k];
              if (!pl) return null;
              const on = selected.includes(p.m.id);
              return (
                <button
                  key={p.m.id}
                  ref={cardRef}
                  data-index={k}
                  type="button"
                  aria-pressed={on}
                  tabIndex={k === active ? 0 : -1}
                  onFocus={() => setActive(k)}
                  onClick={() => toggle(p.m.id)}
                  className={cn(
                    "absolute flex flex-col justify-center overflow-hidden rounded-control border px-2 py-1 text-left leading-tight",
                    "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus",
                    toneClass[p.m.tone ?? "plain"],
                    on && "ring-2 ring-accent",
                  )}
                  style={{ left: pl.left, top: pl.top, width: pl.width, height: pl.h }}
                >
                  <span ref={contentRef} data-id={p.m.id} data-card-content="" className="flex flex-col">
                    <span className="flex items-center gap-1.5">
                      {p.m.icon ? <BlockIcon id={p.m.icon} className="size-3.5 text-muted" /> : null}
                      <span className="text-sm font-title [overflow-wrap:anywhere]">{p.m.label}</span>
                    </span>
                    {p.second ? (
                      // A note is a sentence (body font); a formatted value is a measurement (the measured face).
                      <span
                        className={cn(
                          "text-xs [overflow-wrap:anywhere] text-muted",
                          p.m.note ? "tabular-nums" : "measured",
                        )}
                      >
                        {p.second}
                      </span>
                    ) : null}
                  </span>
                </button>
              );
            })}
          </div>
          {vertical ? <div className="text-sm text-muted">{data.ends.high}</div> : null}
        </div>
      ) : (
        <div className="h-40" />
      )}

      <div
        data-testid="spectrum-panel"
        aria-live="polite"
        className="flex flex-col gap-2 rounded-control border border-rule bg-paper-2 p-3 text-sm print:hidden"
      >
        {chosen.length === 0 ? (
          <p>{t("hint")}</p>
        ) : (
          <>
            {chosen.map((m) => (
              <p key={m.id} className="text-ink-2">
                <ItemHeader
                  className="mr-2 inline-flex font-title text-ink"
                  icon={m.icon ? <BlockIcon id={m.icon} className="size-4 text-muted" /> : null}
                >
                  {m.label}
                </ItemHeader>
                {show(m) ? <span className="measured mr-2">{show(m)}</span> : null}
                {m.detail ? renderInline(m.detail) : null}
              </p>
            ))}
            {compareText ? <p className="font-title text-ink">{compareText}</p> : null}
            <div>
              <Button variant="ghost" size="sm" onClick={() => setSelected([])}>
                {t("clear")}
              </Button>
            </div>
          </>
        )}
      </div>

      <TextVersion testId="spectrum-text">
        <p>{t(scale === "log" ? "scaleLog" : scale === "linear" ? "scaleLinear" : "scaleOrdinal")}</p>
        <p>{t("ends", { low: data.ends.low, high: data.ends.high })}</p>
        <ol className="mt-2 flex list-decimal flex-col gap-1 pl-5">
          {markers.map((m) => (
            <li key={m.id}>
              <span className="text-ink">{m.label}</span>
              {show(m) ? <span>: {show(m)}</span> : null}
              {m.note ? <span className="text-muted"> ({m.note})</span> : null}
              {m.detail ? <span className="block">{renderInline(m.detail)}</span> : null}
            </li>
          ))}
        </ol>
        {data.bands?.length ? (
          <>
            <p className="mt-2 font-title text-ink">{t("bands")}</p>
            <ul className="flex list-disc flex-col gap-0.5 pl-5">
              {data.bands.map((b, i) => (
                <li key={i}>
                  {t("bandRange", { label: b.label, from: formatValue(b.from, unit), to: formatValue(b.to, unit) })}
                </li>
              ))}
            </ul>
          </>
        ) : null}
      </TextVersion>

      <ol data-testid="spectrum-print" className="hidden list-decimal flex-col gap-1 pl-5 text-sm print:block">
        {markers.map((m) => (
          <li key={m.id}>
            <span className="font-title">{m.label}</span>
            {show(m) ? <span>: {show(m)}</span> : null}
            {m.note ? <span> ({m.note})</span> : null}
            {m.detail ? <span className="block">{renderInline(m.detail)}</span> : null}
          </li>
        ))}
      </ol>
    </div>
  );
}
