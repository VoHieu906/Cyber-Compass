"use client";

import { BlockIcon } from "@/lib/icons/block-icon";
import { useTranslations } from "next-intl";
import { useCallback, useId, useMemo, useState, type KeyboardEvent } from "react";
import { useWidth } from "@/lib/charts/use-width";
import { textWidth, wrapLabel } from "@/lib/graph/text";
import { labelSpot, layoutLoop } from "@/lib/graph/loop";
import { DIMMED, slotFill, slotInk, slotSolid } from "@/lib/graph/colours";
import { cn } from "@/lib/utils";
import { DiagramLegend, LegendNote, Meaning, legendLabel } from "./diagram-legend";
import { ItemHeader } from "./item-header";
import type { Flow as FlowData } from "./schemas";
import { NodePopover, SelectHint } from "./node-popover";
import { TextVersion } from "./text-version";

/*
 * flow with layout "loop" (D94): a feedback loop drawn as a ring. Each step of the ring may carry an
 * effect (same or opposite direction) and a delay; the loop's kind (reinforcing or balancing) is
 * shown only when the author wrote it. Where the ring does not fit the column it becomes a list that
 * returns to its first step. "Next step" walks the ring and says what each step does to the next.
 */

type Edge = FlowData["edges"][number];
const LINE = 16;

const ICON_SLOT = 22;

function boxOf(label: string, iconed: boolean) {
  const lines = wrapLabel(label, 18, 3);
  return {
    lines,
    width: Math.max(84, Math.max(...lines.map((l) => textWidth(l))) + 24 + (iconed ? ICON_SLOT : 0)),
    height: lines.length * LINE + 18,
  };
}

export function FlowLoop({ data }: { data: FlowData }) {
  const t = useTranslations("learn.blocks");
  const [ref, available] = useWidth<HTMLDivElement>();
  const [selected, setSelected] = useState<string | null>(null);
  const markerId = `loop-arrow-${useId().replace(/:/g, "")}`;
  const ring = data.loop ?? [];
  const byId = useMemo(() => new Map(data.nodes.map((n) => [n.id, n])), [data.nodes]);
  const edgeOf = (a: string, b: string): Edge | undefined => data.edges.find((e) => e.from === a && e.to === b);
  const boxes = useMemo(() => new Map(data.nodes.map((n) => [n.id, boxOf(n.label, Boolean(n.icon))])), [data.nodes]);
  const outside = data.nodes.filter((n) => !ring.includes(n.id));

  const layout = useMemo(
    () =>
      layoutLoop(
        ring.map((id) => ({ id, ...boxes.get(id)! })),
        outside.map((n) => ({ id: n.id, ...boxes.get(n.id)! })),
        outside.flatMap((n) => {
          const e = data.edges.find(
            (x) => (x.from === n.id && ring.includes(x.to)) || (x.to === n.id && ring.includes(x.from)),
          );
          return e ? [{ outside: n.id, ring: e.from === n.id ? e.to : e.from }] : [];
        }),
        Object.fromEntries(data.edges.filter((e) => e.label).map((e) => [e.from, textWidth(e.label!, 11) + 6])),
      ),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [data, boxes],
  );
  const kind = data.loop_kind;
  // Author colours (D112): a coloured drawing marks a selection by dimming the rest, never by recolouring.
  const coloured = data.nodes.some((n) => n.color) || data.edges.some((e) => e.color);
  const dims = coloured && Boolean(selected);
  const slots = [...new Set(data.edges.flatMap((e) => (e.color ? [e.color] : [])))];
  const arrow = (e?: Edge) => `url(#${markerId}${e?.color ? `-${e.color}` : ""})`;
  const hasMarks = data.edges.some((e) => e.effect || e.delay);
  const stacked = available > 0 && layout.width > available;
  const hasDetails = data.nodes.some((n) => n.detail);
  const current = selected ? byId.get(selected) : undefined;
  const position = selected ? ring.indexOf(selected) : -1;
  const effectText = (e?: Edge) =>
    [e?.effect ? t(e.effect === "same" ? "effectSame" : "effectOpposite") : "", e?.delay ? t("delayWord") : ""]
      .filter(Boolean)
      .join(", ");
  const next = () => {
    const to = ring[(position + 1) % ring.length];
    setSelected(to);
  };
  const walkNote = (() => {
    if (position < 0) return t("loopWalkHint");
    const from = ring[position];
    const to = ring[(position + 1) % ring.length];
    const e = edgeOf(from, to);
    const how = effectText(e);
    return `${byId.get(from)?.label} → ${byId.get(to)?.label}${how ? ` (${how})` : ""}`;
  })();
  const kindText = kind ? t(kind === "balancing" ? "loopBalancing" : "loopReinforcing") : null;
  // The selected step in whichever drawing is showing (the ring or the stacked list), for its popover (D111).
  const anchor = useCallback(
    () =>
      selected
        ? ref.current?.querySelector<HTMLElement | SVGGElement>(`[data-node-id="${CSS.escape(selected)}"]`)
        : null,
    [ref, selected],
  );
  const scope = useCallback(() => ref.current, [ref]);
  const keyDown = (id: string) => (event: KeyboardEvent<SVGGElement>) => {
    if (event.key === "Enter" || event.key === " ") {
      event.preventDefault();
      setSelected((s) => (s === id ? null : id));
    }
  };

  return (
    <div className="flex flex-col gap-3" ref={ref} data-testid="loop-block">
      {kindText ? (
        <p className="flex items-center gap-2 text-sm" data-testid="loop-kind">
          <span
            aria-hidden
            className="grid size-6 place-items-center rounded-full border border-rule-2 bg-paper-2 text-xs font-medium text-ink"
          >
            {kind === "balancing" ? "B" : "R"}
          </span>
          <span className="text-ink">{data.loop_label ?? kindText}</span>
          {data.loop_label ? <span className="text-muted">{kindText}</span> : null}
        </p>
      ) : data.loop_label ? (
        <p className="text-sm text-ink">{data.loop_label}</p>
      ) : null}

      {stacked ? (
        <ol
          className="flex flex-col gap-0 rounded-control border border-rule bg-paper-3 p-3"
          aria-label={t("loopLabel", { count: ring.length })}
          data-testid="loop-stacked"
        >
          {ring.map((id, i) => {
            const n = byId.get(id)!;
            const e = edgeOf(id, ring[(i + 1) % ring.length]);
            const active = selected === id;
            return (
              <li key={id} className="flex flex-col items-stretch">
                <button
                  type="button"
                  data-node-id={id}
                  data-selects=""
                  aria-haspopup={n.detail ? "dialog" : undefined}
                  aria-pressed={active}
                  onClick={() => setSelected((s) => (s === id ? null : id))}
                  className={cn(
                    "rounded-control border px-3 py-2 text-left text-sm text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus",
                    n.color
                      ? active && "border-2"
                      : active
                        ? coloured
                          ? "border-2 border-accent bg-paper-2"
                          : "border-accent bg-accent-soft"
                        : "border-rule-2 bg-paper-2",
                    n.kind === "lever" && "border-l-4 border-l-accent",
                  )}
                  style={
                    n.color
                      ? {
                          background: slotFill(n.color),
                          borderColor: slotSolid(n.color),
                          color: slotInk(n.color),
                          // A coloured lever keeps its accent edge (D112).
                          ...(n.kind === "lever" ? { borderLeftColor: "var(--color-accent)" } : {}),
                        }
                      : undefined
                  }
                >
                  <ItemHeader
                    icon={
                      n.icon ? <BlockIcon id={n.icon} className={n.color ? "size-4" : "size-4 text-muted"} /> : null
                    }
                  >
                    {n.label}
                  </ItemHeader>
                </button>
                <span className="measured py-1 pl-4 text-xs text-muted">
                  {i === ring.length - 1 ? "↺ " : "↓ "}
                  {[e?.label, effectText(e)].filter(Boolean).join(" · ") ||
                    (i === ring.length - 1 ? t("loopBackTo", { target: byId.get(ring[0])?.label ?? "" }) : "")}
                  {i === ring.length - 1 && (e?.label || effectText(e))
                    ? ` · ${t("loopBackTo", { target: byId.get(ring[0])?.label ?? "" })}`
                    : ""}
                </span>
              </li>
            );
          })}
          {outside.map((n) => (
            <li
              key={n.id}
              className={cn(
                "mt-2 rounded-control border border-dashed px-3 py-2 text-sm text-ink",
                !n.color && "border-rule-2",
              )}
              style={
                n.color
                  ? { background: slotFill(n.color), borderColor: slotSolid(n.color), color: slotInk(n.color) }
                  : undefined
              }
            >
              <ItemHeader
                icon={n.icon ? <BlockIcon id={n.icon} className={n.color ? "size-4" : "size-4 text-muted"} /> : null}
              >
                {n.label}
              </ItemHeader>
              <span className={cn("block text-xs", !n.color && "text-muted")}>{t("loopOutside")}</span>
            </li>
          ))}
        </ol>
      ) : (
        <div className="overflow-x-auto rounded-control border border-rule bg-paper-3 p-2">
          <svg
            viewBox={`0 0 ${layout.width} ${layout.height}`}
            width={layout.width}
            role="group"
            aria-label={t("loopLabel", { count: ring.length })}
            className="mx-auto block h-auto max-w-full"
            data-testid="loop-svg"
          >
            <defs>
              <marker
                id={markerId}
                viewBox="0 0 10 10"
                refX="9"
                refY="5"
                markerWidth="7"
                markerHeight="7"
                orient="auto"
              >
                <path d="M 0 0 L 10 5 L 0 10 z" style={{ fill: "var(--color-muted)" }} />
              </marker>
              {slots.map((slot) => (
                <marker
                  key={slot}
                  id={`${markerId}-${slot}`}
                  viewBox="0 0 10 10"
                  refX="9"
                  refY="5"
                  markerWidth="7"
                  markerHeight="7"
                  orient="auto"
                >
                  <path d="M 0 0 L 10 5 L 0 10 z" style={{ fill: slotSolid(slot) }} />
                </marker>
              ))}
            </defs>
            {layout.arcs.map((a) => {
              const e = edgeOf(a.from, a.to);
              const lit = position >= 0 && ring[position] === a.from;
              return (
                <g
                  key={`${a.from}>${a.to}`}
                  aria-hidden
                  {...(dims && a.from !== selected && a.to !== selected ? DIMMED : {})}
                >
                  <path
                    d={a.path}
                    fill="none"
                    strokeWidth={lit ? (e?.color ? 3 : 2.5) : e?.color ? 2 : 1.5}
                    style={{
                      stroke: e?.color ? slotSolid(e.color) : lit ? "var(--color-accent)" : "var(--color-rule-2)",
                    }}
                    markerEnd={arrow(e)}
                  />
                  {e?.delay ? (
                    <g
                      transform={`translate(${a.mid.x + (e.effect ? Math.cos(a.mid.angle) * 22 : 0)} ${a.mid.y + (e.effect ? Math.sin(a.mid.angle) * 22 : 0)}) rotate(${(a.mid.angle * 180) / Math.PI})`}
                    >
                      <path d="M -3 -8 L -3 8 M 3 -8 L 3 8" strokeWidth={2} style={{ stroke: "var(--color-ink-2)" }} />
                    </g>
                  ) : null}
                  {e?.effect ? (
                    <g transform={`translate(${a.mid.x} ${a.mid.y})`}>
                      <circle r={10} style={{ fill: "var(--color-paper-3)", stroke: "var(--color-rule-2)" }} />
                      <text
                        textAnchor="middle"
                        dominantBaseline="central"
                        fontSize={14}
                        style={{ fill: "var(--color-ink)" }}
                      >
                        {e.effect === "same" ? "+" : "−"}
                      </text>
                    </g>
                  ) : null}
                  {e?.label ? (
                    <text
                      x={labelSpot(a.mid).x}
                      y={labelSpot(a.mid).y}
                      textAnchor={labelSpot(a.mid).anchor}
                      dominantBaseline="central"
                      fontSize={11}
                      style={{ fill: "var(--color-muted)", fontFamily: "var(--font-measured)" }}
                    >
                      {e.label}
                    </text>
                  ) : null}
                </g>
              );
            })}
            {data.edges
              .filter((e) => !ring.includes(e.from) || !ring.includes(e.to))
              .map((e, i) => {
                const a = layout.nodes.get(e.from)!;
                const b = layout.nodes.get(e.to)!;
                const clip = (n: typeof a, o: typeof a) => {
                  const dx = o.x - n.x;
                  const dy = o.y - n.y;
                  const k = Math.min(
                    dx ? n.width / 2 / Math.abs(dx) : Infinity,
                    dy ? n.height / 2 / Math.abs(dy) : Infinity,
                  );
                  return { x: n.x + dx * k, y: n.y + dy * k };
                };
                const p = clip(a, b);
                const q = clip(b, a);
                return (
                  <path
                    key={i}
                    aria-hidden
                    d={`M ${p.x} ${p.y} L ${q.x} ${q.y}`}
                    fill="none"
                    strokeWidth={e.color ? 2 : 1.5}
                    strokeDasharray="4 3"
                    markerEnd={arrow(e)}
                    style={{ stroke: e.color ? slotSolid(e.color) : "var(--color-rule-2)" }}
                    {...(dims && e.from !== selected && e.to !== selected ? DIMMED : {})}
                  />
                );
              })}
            {kind ? (
              <g aria-hidden transform={`translate(${layout.centre.x} ${layout.centre.y})`}>
                <circle r={20} style={{ fill: "var(--color-paper-2)", stroke: "var(--color-rule-2)" }} />
                <text
                  textAnchor="middle"
                  dominantBaseline="central"
                  fontSize={16}
                  fontWeight={600}
                  style={{ fill: "var(--color-ink)" }}
                >
                  {kind === "balancing" ? "B" : "R"}
                </text>
              </g>
            ) : null}
            {data.nodes.map((n) => {
              const at = layout.nodes.get(n.id)!;
              const { lines } = boxes.get(n.id)!;
              const active = selected === n.id;
              const lever = n.kind === "lever";
              const selectable = Boolean(n.detail) || ring.includes(n.id);
              const top = at.y - ((lines.length - 1) * LINE) / 2;
              const c = n.color;
              return (
                <g
                  key={n.id}
                  data-node-id={n.id}
                  {...(dims && !active ? DIMMED : {})}
                  {...(selectable
                    ? {
                        "data-selects": "",
                        ...(n.detail ? { "aria-haspopup": "dialog" as const } : {}),
                        role: "button",
                        tabIndex: 0,
                        "aria-pressed": active,
                        "aria-label": n.label,
                        onClick: () => setSelected((s) => (s === n.id ? null : n.id)),
                        onKeyDown: keyDown(n.id),
                        className:
                          "cursor-pointer outline-none [&:focus-visible>.node-shape]:[stroke-width:3px] [&:focus-visible>.node-shape]:[stroke:var(--color-accent)]",
                      }
                    : { role: "img", "aria-label": n.label })}
                >
                  <rect
                    className="node-shape"
                    x={at.x - at.width / 2}
                    y={at.y - at.height / 2}
                    width={at.width}
                    height={at.height}
                    rx={lever ? 4 : 10}
                    strokeWidth={active && coloured ? 3 : active || lever ? 2 : c ? 1.75 : 1.25}
                    strokeDasharray={ring.includes(n.id) ? undefined : "4 3"}
                    style={{
                      fill: c ? slotFill(c) : active && !coloured ? "var(--color-accent-soft)" : "var(--color-paper-2)",
                      stroke: c ? slotSolid(c) : active || lever ? "var(--color-accent)" : "var(--color-rule-2)",
                    }}
                  />
                  {/* A role outlives a colour (D112): a coloured lever keeps its accent edge, drawn outside the colour. */}
                  {c && lever ? (
                    <rect
                      className="role-mark"
                      data-role="lever"
                      x={at.x - at.width / 2 - 4}
                      y={at.y - at.height / 2 - 4}
                      width={at.width + 8}
                      height={at.height + 8}
                      rx={7}
                      fill="none"
                      strokeWidth={2}
                      style={{ stroke: "var(--color-accent)" }}
                    />
                  ) : null}
                  {n.icon ? (
                    <BlockIcon
                      id={n.icon}
                      fallback={null}
                      x={at.x - at.width / 2 + 10}
                      y={at.y - 8}
                      width={16}
                      height={16}
                      strokeWidth={1.75}
                      style={{ color: c ? slotInk(c) : "var(--color-muted)" }}
                    />
                  ) : null}
                  <text
                    textAnchor="middle"
                    fontSize={13}
                    aria-hidden
                    style={{ fill: c ? slotInk(c) : "var(--color-ink)" }}
                  >
                    {lines.map((line, i) => (
                      <tspan
                        key={i}
                        x={at.x + (n.icon ? ICON_SLOT / 2 : 0)}
                        y={top + i * LINE}
                        dominantBaseline="central"
                      >
                        {line}
                      </tspan>
                    ))}
                  </text>
                </g>
              );
            })}
          </svg>
        </div>
      )}

      {hasMarks ? (
        <ul className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted" data-testid="loop-legend">
          {data.edges.some((e) => e.effect) ? (
            <>
              <li>
                <span aria-hidden className="measured text-ink">
                  +
                </span>{" "}
                {t("effectSame")}
              </li>
              <li>
                <span aria-hidden className="measured text-ink">
                  −
                </span>{" "}
                {t("effectOpposite")}
              </li>
            </>
          ) : null}
          {data.edges.some((e) => e.delay) ? (
            <li>
              <span aria-hidden className="measured text-ink">
                ||
              </span>{" "}
              {t("delayWord")}
            </li>
          ) : null}
        </ul>
      ) : null}

      <div className="flex flex-wrap items-center gap-3 print:hidden">
        <button
          type="button"
          data-selects=""
          onClick={next}
          className="rounded-control border border-rule-2 bg-paper-2 px-3 py-1.5 text-sm text-ink hover:border-accent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
        >
          {position < 0 ? t("loopWalkStart") : t("loopWalkNext")}
        </button>
        <p className="text-sm text-muted" aria-live="polite" data-testid="loop-walk">
          {walkNote}
        </p>
      </div>
      <DiagramLegend legend={data.legend} />
      {hasDetails ? <SelectHint>{t("loopSelect")}</SelectHint> : null}
      <NodePopover
        id={current?.detail ? current.id : null}
        title={current?.label ?? ""}
        anchor={anchor}
        scope={scope}
        announce={[legendLabel(data.legend, current?.color), current?.detail].filter(Boolean).join(". ")}
        onClose={() => setSelected(null)}
      >
        <LegendNote legend={data.legend} color={current?.color} />
        <p className="text-ink-2">{current?.detail}</p>
      </NodePopover>

      <TextVersion print>
        <DiagramLegend legend={data.legend} text />
        <ol className="flex list-decimal flex-col gap-2 pl-5">
          {ring.map((id, i) => {
            const n = byId.get(id)!;
            const to = ring[(i + 1) % ring.length];
            const e = edgeOf(id, to);
            return (
              <li key={id}>
                <span className="text-ink">{n.label}</span>
                {n.kind === "lever" ? <span className="text-muted"> ({t("loopLever")})</span> : null}
                <Meaning legend={data.legend} color={n.color} />
                {n.detail ? <span className="block">{n.detail}</span> : null}
                <span className="block">
                  {e?.label ? `${e.label}: ` : ""}
                  {t("goesTo", { target: byId.get(to)?.label ?? to })}
                  {effectText(e) ? ` (${effectText(e)})` : ""}
                  <Meaning legend={data.legend} color={e?.color} />
                </span>
              </li>
            );
          })}
        </ol>
        {outside.length ? (
          <ul className="mt-3 flex flex-col gap-1">
            {outside.map((n) => (
              <li key={n.id}>
                <span className="text-ink">{n.label}</span> <span className="text-muted">({t("loopOutside")})</span>
                <Meaning legend={data.legend} color={n.color} />
                {data.edges
                  .filter((e) => e.from === n.id)
                  .map((e, i) => (
                    <span key={i} className="block">
                      {t("goesTo", { target: byId.get(e.to)?.label ?? e.to })}
                      <Meaning legend={data.legend} color={e.color} />
                    </span>
                  ))}
              </li>
            ))}
          </ul>
        ) : null}
      </TextVersion>
    </div>
  );
}
