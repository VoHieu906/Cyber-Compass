"use client";

import { Fragment, useId, useMemo, type KeyboardEvent } from "react";
import { BlockIcon } from "@/lib/icons/block-icon";
import { cn } from "@/lib/utils";
import { DIMMED, slotFill, slotInk, slotSolid, type Slot } from "./colours";
import { EDGE_LABEL, edgePath, layoutGraph, textWidth, wrapLabel } from "./layout";

export type GraphShape = "box" | "pill" | "diamond";
export type GraphViewNode = {
  id: string;
  label: string;
  note?: string;
  /** A registry icon id, drawn at the node's left; not on a diamond, whose text box has no room. */
  icon?: string;
  shape?: GraphShape;
  emphasis?: boolean;
  selectable?: boolean;
  /** An author colour (D112): tint fill, solid edge, the slot's ink. */
  color?: Slot;
};
export type GraphViewEdge = { from: string; to: string; label?: string; color?: Slot };

const LINE = 17;
const PAD_X = 14;
const PAD_Y = 10;
const ICON_SLOT = 24;

function nodeSize(n: GraphViewNode) {
  const lines = wrapLabel(n.label);
  const textW = Math.max(...lines.map((l) => textWidth(l)), n.note ? textWidth(n.note, 11) : 0);
  let width = Math.max(88, textW + PAD_X * 2 + (n.icon && n.shape !== "diamond" ? ICON_SLOT : 0));
  let height = lines.length * LINE + (n.note ? 15 : 0) + PAD_Y * 2;
  if (n.shape === "diamond") {
    // The text box sits inside the diamond, so the diamond is about twice as big.
    width = Math.round(width * 1.45);
    height = Math.round(height * 1.6);
  }
  return { lines, width, height };
}

/**
 * A static, themed SVG of a laid-out graph. Nodes marked selectable are keyboard buttons that
 * report selection; everything else is decoration over the text alternative the caller renders.
 * Wide graphs scroll inside their own box rather than shrinking text below a legible size.
 */
export function GraphView({
  nodes,
  edges,
  direction = "TB",
  arrows = true,
  order,
  selected,
  onSelect,
  label,
}: {
  nodes: GraphViewNode[];
  edges: GraphViewEdge[];
  direction?: "TB" | "LR";
  /** Same-rank pairs that must keep this left-to-right order. */
  order?: [string, string][];
  arrows?: boolean;
  selected?: string | null;
  onSelect?: (id: string) => void;
  label: string;
}) {
  const markerId = `arrow-${useId().replace(/:/g, "")}`;
  const sized = useMemo(() => new Map(nodes.map((n) => [n.id, nodeSize(n)])), [nodes]);
  const graph = useMemo(
    () =>
      layoutGraph(
        nodes.map((n) => ({ id: n.id, ...sized.get(n.id)! })),
        edges,
        { direction, rankGap: edges.some((e) => e.label) ? 56 : 44, order },
      ),
    [nodes, edges, direction, sized, order],
  );

  // Only a drawing with author colours dims on selection (D112); one without keeps its look exactly.
  const coloured = nodes.some((n) => n.color) || edges.some((e) => e.color);
  const dims = coloured && Boolean(selected);
  const slots = [...new Set(edges.flatMap((e) => (e.color ? [e.color] : [])))];

  const keyDown = (id: string) => (event: KeyboardEvent<SVGGElement>) => {
    if (event.key === "Enter" || event.key === " ") {
      event.preventDefault();
      onSelect?.(id);
    }
  };

  return (
    <div data-graph-scroll className="overflow-x-auto rounded-control border border-rule bg-paper-3 p-2">
      <svg
        viewBox={`0 0 ${graph.width} ${graph.height}`}
        width={graph.width}
        role="group"
        aria-label={label}
        className="mx-auto block h-auto max-w-full"
        style={{ minWidth: Math.min(graph.width, 560) }}
      >
        <defs>
          <marker
            id={markerId}
            viewBox="0 0 10 10"
            refX="9"
            refY="5"
            markerWidth="7"
            markerHeight="7"
            orient="auto-start-reverse"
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
              orient="auto-start-reverse"
            >
              <path d="M 0 0 L 10 5 L 0 10 z" style={{ fill: slotSolid(slot) }} />
            </marker>
          ))}
        </defs>

        {graph.edges.map((e, i) => {
          const colour = edges[i].color;
          const away = dims && e.from !== selected && e.to !== selected;
          return (
            <g key={i} aria-hidden {...(away ? DIMMED : {})}>
              <path
                d={edgePath(e.points)}
                fill="none"
                style={{ stroke: colour ? slotSolid(colour) : "var(--color-rule-2)" }}
                strokeWidth={colour ? 2 : 1.5}
                markerEnd={arrows ? `url(#${markerId}${colour ? `-${colour}` : ""})` : undefined}
              />
              {e.label && e.labelAt ? (
                <g transform={`translate(${e.labelAt.x} ${e.labelAt.y})`}>
                  <rect
                    x={-Math.min(EDGE_LABEL.width, textWidth(e.label, 11) + 12) / 2}
                    y={-EDGE_LABEL.height / 2}
                    width={Math.min(EDGE_LABEL.width, textWidth(e.label, 11) + 12)}
                    height={EDGE_LABEL.height}
                    rx={4}
                    style={{ fill: "var(--color-paper-3)" }}
                  />
                  <text
                    textAnchor="middle"
                    dominantBaseline="central"
                    fontSize={11}
                    style={{ fill: "var(--color-muted)", fontFamily: "var(--font-measured)" }}
                  >
                    {e.label}
                  </text>
                </g>
              ) : null}
            </g>
          );
        })}

        {nodes.map((n) => {
          const at = graph.nodes.get(n.id)!;
          const { lines } = sized.get(n.id)!;
          const active = selected === n.id;
          const x = at.x - at.width / 2;
          const y = at.y - at.height / 2;
          const c = n.color;
          // In a coloured drawing the selected node keeps its fill; a thicker edge and the dimmed rest mark it.
          const recolour = active && !coloured;
          const fill = recolour
            ? "var(--color-accent-soft)"
            : c
              ? slotFill(c)
              : n.emphasis
                ? "var(--color-paper)"
                : "var(--color-paper-2)";
          const stroke = c
            ? slotSolid(c)
            : active
              ? "var(--color-accent)"
              : n.emphasis
                ? "var(--color-ink-2)"
                : "var(--color-rule-2)";
          const ink = c ? slotInk(c) : undefined;
          const textTop = at.y - ((lines.length - 1) * LINE) / 2 - (n.note ? 7 : 0);
          const interactive = n.selectable && onSelect;
          const iconed = Boolean(n.icon) && n.shape !== "diamond";
          const textX = at.x + (iconed ? ICON_SLOT / 2 : 0);
          // The name holds every word the node shows, in order (WCAG 2.5.3): the label, then its note.
          const name = n.note ? `${n.label}, ${n.note}` : n.label;
          return (
            <g
              key={n.id}
              data-node-id={n.id}
              {...(dims && !active ? DIMMED : {})}
              {...(interactive
                ? {
                    "data-selects": "",
                    "aria-haspopup": "dialog",
                    role: "button",
                    tabIndex: 0,
                    "aria-pressed": active,
                    "aria-label": name,
                    onClick: () => onSelect(n.id),
                    onKeyDown: keyDown(n.id),
                    className:
                      "cursor-pointer outline-none [&:focus-visible>.node-shape]:[stroke-width:3px] [&:focus-visible>.node-shape]:[stroke:var(--color-accent)]",
                  }
                : { "aria-label": name, role: "img" })}
            >
              {n.shape === "diamond" ? (
                <polygon
                  className="node-shape"
                  points={`${at.x},${y} ${x + at.width},${at.y} ${at.x},${y + at.height} ${x},${at.y}`}
                  style={{ fill, stroke }}
                  strokeWidth={active ? (coloured ? 3 : 2) : c ? 1.75 : 1.25}
                />
              ) : (
                <rect
                  className="node-shape"
                  x={x}
                  y={y}
                  width={at.width}
                  height={at.height}
                  rx={n.shape === "pill" ? at.height / 2 : 6}
                  style={{ fill, stroke }}
                  strokeWidth={active ? (coloured ? 3 : 2) : c ? 1.75 : 1.25}
                />
              )}
              {iconed ? (
                <BlockIcon
                  id={n.icon!}
                  fallback={null}
                  x={x + PAD_X - 2}
                  y={at.y - 8}
                  width={16}
                  height={16}
                  strokeWidth={1.75}
                  style={{ color: ink ?? "var(--color-muted)" }}
                />
              ) : null}
              {/* One <text> per line with a space between them: SVG draws no text outside a <text>, but
                  the space keeps the words of wrapped lines apart for anything that reads the text (axe). */}
              {lines.map((line, i) => (
                <Fragment key={i}>
                  {i > 0 ? " " : null}
                  <text
                    x={textX}
                    y={textTop + i * LINE}
                    textAnchor="middle"
                    dominantBaseline="central"
                    fontSize={13}
                    style={{ fill: ink ?? "var(--color-ink)" }}
                    aria-hidden
                  >
                    {line}
                  </text>
                </Fragment>
              ))}
              {n.note ? " " : null}
              {n.note ? (
                <text
                  x={textX}
                  y={textTop + lines.length * LINE + 1}
                  textAnchor="middle"
                  dominantBaseline="central"
                  fontSize={11}
                  style={{ fill: ink ?? "var(--color-muted)", fontFamily: "var(--font-measured)" }}
                  aria-hidden
                >
                  {n.note}
                </text>
              ) : null}
              {n.selectable && !active ? (
                <circle
                  cx={x + at.width - 8}
                  cy={y + 8}
                  r={2.5}
                  style={{ fill: c ? slotSolid(c) : "var(--color-accent)" }}
                  aria-hidden
                  className={cn(n.shape === "diamond" && "hidden")}
                />
              ) : null}
            </g>
          );
        })}
      </svg>
    </div>
  );
}
