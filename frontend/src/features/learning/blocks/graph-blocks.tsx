"use client";

import { useTranslations } from "next-intl";
import { useMemo, useState } from "react";
import type { Slot } from "@/lib/graph/colours";
import { GraphView, type GraphViewEdge, type GraphViewNode } from "@/lib/graph/graph-view";
import { DiagramLegend, LegendNote, LineMeaning, Meaning, legendLabel, type Legend } from "./diagram-legend";
import type { Flow as FlowData, Tree as TreeData } from "./schemas";
import { NodePopover, SelectHint, useNodeAnchor } from "./node-popover";
import { TextVersion } from "./text-version";

/*
 * flow and tree: auto-laid-out SVG (lib/graph); a node that carries a detail opens it in a popover beside the node
 * (D111), and a text version lists every node, detail and connection. Loaded on demand (dagre).
 */

/** A node's detail beside it (D111). */
function GraphPopover({
  node,
  legend,
  anchor,
  within,
  scope,
  onClose,
}: {
  node: { id: string; label: string; detail?: string; color?: Slot } | undefined;
  legend: Legend;
} & Pick<ReturnType<typeof useNodeAnchor>, "anchor" | "within" | "scope"> & { onClose: () => void }) {
  return (
    <NodePopover
      id={node?.detail ? node.id : null}
      title={node?.label ?? ""}
      anchor={anchor}
      within={within}
      scope={scope}
      announce={
        node ? [node.label, legendLabel(legend, node.color), node.detail].filter(Boolean).join(". ") : undefined
      }
      onClose={onClose}
    >
      <LegendNote legend={legend} color={node?.color} />
      <p className="text-ink-2">{node?.detail}</p>
    </NodePopover>
  );
}

export function Flow({ data }: { data: FlowData }) {
  const t = useTranslations("learn.blocks");
  const [selected, setSelected] = useState<string | null>(null);
  const byId = useMemo(() => new Map(data.nodes.map((n) => [n.id, n])), [data.nodes]);
  const nodes = useMemo<GraphViewNode[]>(
    () =>
      data.nodes.map((n) => ({
        id: n.id,
        label: n.label,
        icon: n.icon,
        shape: n.kind === "decision" ? "diamond" : n.kind === "start" || n.kind === "end" ? "pill" : "box",
        emphasis: n.kind === "start" || n.kind === "end",
        selectable: Boolean(n.detail),
        color: n.color,
      })),
    [data.nodes],
  );
  const edges = useMemo<GraphViewEdge[]>(() => data.edges.map((e) => ({ ...e })), [data.edges]);
  const hasDetails = data.nodes.some((n) => n.detail);
  const current = selected ? byId.get(selected) : undefined;
  const { box, anchor, within, scope } = useNodeAnchor(selected);

  return (
    <div ref={box} className="flex flex-col gap-3">
      <GraphView
        nodes={nodes}
        edges={edges}
        direction={data.direction === "right" ? "LR" : "TB"}
        selected={selected}
        onSelect={(id) => setSelected((s) => (s === id ? null : id))}
        label={t("flowLabel", { count: data.nodes.length })}
      />
      <DiagramLegend legend={data.legend} />
      {hasDetails ? <SelectHint>{t("selectNode")}</SelectHint> : null}
      <GraphPopover
        node={current}
        legend={data.legend}
        anchor={anchor}
        within={within}
        scope={scope}
        onClose={() => setSelected(null)}
      />
      <TextVersion print>
        <DiagramLegend legend={data.legend} text />
        <ol className="flex list-decimal flex-col gap-2 pl-5">
          {data.nodes.map((n) => {
            const out = data.edges.filter((e) => e.from === n.id);
            return (
              <li key={n.id}>
                <span className="text-ink">{n.label}</span>
                {n.kind === "decision" ? <span className="text-muted"> ({t("decision")})</span> : null}
                <Meaning legend={data.legend} color={n.color} />
                {n.detail ? <span className="block">{n.detail}</span> : null}
                {out.length ? (
                  <ul className="mt-1 flex flex-col gap-0.5">
                    {out.map((e, i) => (
                      <li key={i}>
                        {e.label ? `${e.label}: ` : ""}
                        {t("goesTo", { target: byId.get(e.to)?.label ?? e.to })}
                        <Meaning legend={data.legend} color={e.color} />
                      </li>
                    ))}
                  </ul>
                ) : null}
              </li>
            );
          })}
        </ol>
      </TextVersion>
    </div>
  );
}

type TreeNode = TreeData["nodes"][number];

function Outline({
  node,
  childrenOf,
  legend,
}: {
  node: TreeNode;
  childrenOf: Map<string, TreeNode[]>;
  legend: Legend;
}) {
  const kids = childrenOf.get(node.id) ?? [];
  return (
    <li>
      <span className="text-ink">{node.label}</span>
      {node.note ? <span className="measured text-muted"> {node.note}</span> : null}
      <Meaning legend={legend} color={node.color} />
      <LineMeaning legend={legend} color={node.edge_color} />
      {node.detail ? <span className="block">{node.detail}</span> : null}
      {kids.length ? (
        <ul className="mt-1 flex flex-col gap-1 border-l border-rule pl-4">
          {kids.map((k) => (
            <Outline key={k.id} node={k} childrenOf={childrenOf} legend={legend} />
          ))}
        </ul>
      ) : null}
    </li>
  );
}

export function Tree({ data }: { data: TreeData }) {
  const t = useTranslations("learn.blocks");
  const [selected, setSelected] = useState<string | null>(null);
  const byId = useMemo(() => new Map(data.nodes.map((n) => [n.id, n])), [data.nodes]);
  const childrenOf = useMemo(() => {
    const map = new Map<string, TreeNode[]>();
    for (const n of data.nodes) if (n.parent) map.set(n.parent, [...(map.get(n.parent) ?? []), n]);
    return map;
  }, [data.nodes]);
  const nodes = useMemo<GraphViewNode[]>(
    () =>
      data.nodes.map((n) => ({
        id: n.id,
        label: n.label,
        icon: n.icon,
        note: n.note,
        emphasis: !n.parent,
        selectable: Boolean(n.detail),
        color: n.color,
      })),
    [data.nodes],
  );
  const edges = useMemo<GraphViewEdge[]>(
    () => data.nodes.filter((n) => n.parent).map((n) => ({ from: n.parent!, to: n.id, color: n.edge_color })),
    [data.nodes],
  );
  // Children keep the author's order left to right (the layout would otherwise pick any order).
  const order = useMemo<[string, string][]>(
    () => [...childrenOf.values()].flatMap((kids) => kids.slice(1).map((k, i): [string, string] => [kids[i].id, k.id])),
    [childrenOf],
  );
  const root = data.nodes.find((n) => !n.parent)!;
  const current = selected ? byId.get(selected) : undefined;
  const { box, anchor, within, scope } = useNodeAnchor(selected);

  return (
    <div ref={box} className="flex flex-col gap-3">
      <GraphView
        nodes={nodes}
        edges={edges}
        arrows={false}
        order={order}
        selected={selected}
        onSelect={(id) => setSelected((s) => (s === id ? null : id))}
        label={t("treeLabel", { root: root.label })}
      />
      <DiagramLegend legend={data.legend} />
      {data.nodes.some((n) => n.detail) ? <SelectHint>{t("selectNode")}</SelectHint> : null}
      <GraphPopover
        node={current}
        legend={data.legend}
        anchor={anchor}
        within={within}
        scope={scope}
        onClose={() => setSelected(null)}
      />
      <TextVersion print>
        <DiagramLegend legend={data.legend} text />
        <ul>
          <Outline node={root} childrenOf={childrenOf} legend={data.legend} />
        </ul>
      </TextVersion>
    </div>
  );
}
