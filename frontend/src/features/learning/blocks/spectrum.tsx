"use client";

import { BlockIcon } from "@/lib/icons/block-icon";
import { useTranslations } from "next-intl";
import { useMemo, useRef, useState, type KeyboardEvent } from "react";
import { Button } from "@/components/ui/button";
import { useWidth } from "@/lib/charts/use-width";
import { textWidth } from "@/lib/graph/text";
import { cn } from "@/lib/utils";
import { renderInline } from "../components/prose";
import type { Spectrum as SpectrumData, Tone } from "./schemas";
import {
  compareValues,
  domainOf,
  formatRatio,
  formatValue,
  fraction,
  horizontalLanes,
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
const PILL_H = 58;
const LANE_GAP = 8;
const AXIS_ZONE = 52;
const AXIS_Y = 14;
const V_AXIS_X = 64;
const V_PILL_X = 88;
const V_GAP = 64;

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

  const pills = markers.map((m, i) => {
    const second = m.note ?? show(m);
    const w = Math.min(
      150,
      Math.max(textWidth(m.label.slice(0, 18), 13), second ? textWidth(second.slice(0, 22), 12) : 0) +
        22 +
        (m.icon ? 28 : 0),
    );
    return { m, i, x: at(m, i), width: w, second };
  });

  // Geometry for the current orientation.
  let height = 0;
  let placed: { left: number; top: number; width: number; axisX: number; axisY: number; above: boolean }[] = [];
  if (width > 0 && !vertical) {
    const lanes = horizontalLanes(
      pills.map((p) => ({ x: p.x * width, width: p.width })),
      width,
    );
    const aboveLevels = Math.max(0, ...lanes.filter((l) => l.lane % 2 === 0).map((l) => Math.floor(l.lane / 2) + 1));
    const belowLevels = Math.max(0, ...lanes.filter((l) => l.lane % 2 === 1).map((l) => Math.floor(l.lane / 2) + 1));
    const stride = PILL_H + LANE_GAP;
    const aboveH = aboveLevels * stride;
    height = aboveH + AXIS_ZONE + belowLevels * stride;
    placed = lanes.map((l, k) => {
      const level = Math.floor(l.lane / 2);
      const above = l.lane % 2 === 0;
      return {
        left: l.left,
        width: l.width,
        above,
        axisX: pills[k].x * width,
        axisY: aboveH + AXIS_Y,
        top: above ? aboveH - (level + 1) * stride + LANE_GAP : aboveH + AXIS_ZONE + level * stride,
      };
    });
  } else if (width > 0) {
    const pad = PILL_H / 2;
    height = Math.max(300, markers.length * V_GAP + pad * 2);
    const ys = spreadVertical(
      pills.map((p) => pad + p.x * (height - pad * 2)),
      V_GAP,
      height - pad,
    );
    placed = pills.map((p, k) => ({
      left: V_PILL_X,
      width: Math.max(80, width - V_PILL_X),
      above: false,
      axisX: V_AXIS_X,
      axisY: pad + p.x * (height - pad * 2),
      top: ys[k] - PILL_H / 2,
    }));
  }

  const ticks = numeric && domain ? ticksOf(scale, domain) : [];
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

  const axisTop = vertical ? 0 : (placed[0]?.axisY ?? 0);
  void axisTop;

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
                      x={V_AXIS_X - 7}
                      width={14}
                      y={PILL_H / 2 + pos(b.from) * (height - PILL_H)}
                      height={(pos(b.to) - pos(b.from)) * (height - PILL_H)}
                      className={cn("fill-current opacity-25", dotTone[b.tone ?? "accent"])}
                    />
                  ))}
                  <line x1={V_AXIS_X} x2={V_AXIS_X} y1={0} y2={height} className="stroke-rule-2" strokeWidth={2} />
                  {ticks.map((v) => {
                    const y = PILL_H / 2 + pos(v) * (height - PILL_H);
                    return (
                      <g key={v}>
                        <line x1={V_AXIS_X - 5} x2={V_AXIS_X + 5} y1={y} y2={y} className="stroke-rule-2" />
                        <text x={V_AXIS_X - 10} y={y + 4} textAnchor="end" className="fill-muted text-[11px]">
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
                const y2 = vertical ? p.top + PILL_H / 2 : p.above ? p.top + PILL_H : p.top;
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
                  ref={(el) => {
                    buttons.current[k] = el;
                  }}
                  type="button"
                  aria-pressed={on}
                  tabIndex={k === active ? 0 : -1}
                  onFocus={() => setActive(k)}
                  onClick={() => toggle(p.m.id)}
                  title={[p.m.label, show(p.m), p.m.note].filter(Boolean).join(", ")}
                  className={cn(
                    "absolute flex flex-col justify-center overflow-hidden rounded-control border px-2 py-1 text-left leading-tight",
                    "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus",
                    toneClass[p.m.tone ?? "plain"],
                    on && "ring-2 ring-accent",
                  )}
                  style={{ left: pl.left, top: pl.top, width: pl.width, height: PILL_H }}
                >
                  <span className="flex items-center gap-1.5">
                    {p.m.icon ? <BlockIcon id={p.m.icon} className="size-3.5 text-muted" /> : null}
                    <span className="line-clamp-2 text-sm font-medium">{p.m.label}</span>
                  </span>
                  {p.second ? (
                    // A note is a sentence (body font); a formatted value is a measurement (the measured face).
                    <span className={cn("truncate text-xs text-muted", p.m.note ? "tabular-nums" : "measured")}>
                      {p.second}
                    </span>
                  ) : null}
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
                  className="mr-2 inline-flex font-medium text-ink"
                  icon={m.icon ? <BlockIcon id={m.icon} className="size-4 text-muted" /> : null}
                >
                  {m.label}
                </ItemHeader>
                {show(m) ? <span className="measured mr-2">{show(m)}</span> : null}
                {m.detail ? renderInline(m.detail) : null}
              </p>
            ))}
            {compareText ? <p className="font-medium text-ink">{compareText}</p> : null}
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
              {m.detail ? <span className="block">{m.detail}</span> : null}
            </li>
          ))}
        </ol>
        {data.bands?.length ? (
          <>
            <p className="mt-2 font-medium text-ink">{t("bands")}</p>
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
            <span className="font-medium">{m.label}</span>
            {show(m) ? <span>: {show(m)}</span> : null}
            {m.note ? <span> ({m.note})</span> : null}
            {m.detail ? <span className="block">{m.detail}</span> : null}
          </li>
        ))}
      </ol>
    </div>
  );
}
