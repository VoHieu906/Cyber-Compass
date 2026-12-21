"use client";

import {
  BrickWallShield,
  Cloud,
  Database,
  Globe,
  Laptop,
  Monitor,
  Network,
  Router,
  Server,
  Skull,
  Smartphone,
  Wifi,
  type LucideIcon,
} from "lucide-react";
import { useTranslations } from "next-intl";
import { useState, type KeyboardEvent } from "react";
import { BlockIcon } from "@/lib/icons/block-icon";
import { DIMMED, slotFill, slotInk, slotSolid } from "@/lib/graph/colours";
import { wrapLabel } from "@/lib/graph/layout";
import { DiagramLegend, LegendNote, Meaning, legendLabel } from "./diagram-legend";
import type { DEVICE_KINDS, Topology as TopologyData } from "./schemas";
import { ZONE_TONE } from "./zone-tones";
import { NodePopover, SelectHint, useNodeAnchor } from "./node-popover";
import { TextVersion } from "./text-version";

type Kind = (typeof DEVICE_KINDS)[number];

export const DEVICE_ICONS: Record<Kind, LucideIcon> = {
  router: Router,
  switch: Network,
  firewall: BrickWallShield,
  server: Server,
  database: Database,
  workstation: Monitor,
  laptop: Laptop,
  phone: Smartphone,
  "access-point": Wifi,
  cloud: Cloud,
  internet: Globe,
  attacker: Skull,
};

const WIDTH = 1000;
const HEIGHT = { "16:9": 562, "4:3": 750, "2:1": 500 } as const;
const ICON = 48;
// Devices may sit on the 0 and 100 edges; the drawing area is inset so they stay whole.
const INSET = { x: 80, top: 44, bottom: 84 };
const ZONE_PAD = { x: 50, top: 40, bottom: 70 };

/** Devices and links at the author's positions (percent of the canvas), with optional zones. */
export function Topology({ data }: { data: TopologyData }) {
  const t = useTranslations("learn.blocks");
  const [selected, setSelected] = useState<string | null>(null);
  const height = HEIGHT[data.aspect ?? "16:9"];
  const px = (x: number) => INSET.x + (x / 100) * (WIDTH - INSET.x * 2);
  const py = (y: number) => INSET.top + (y / 100) * (height - INSET.top - INSET.bottom);
  const byId = new Map(data.devices.map((d) => [d.id, d]));
  const current = selected ? byId.get(selected) : undefined;
  // Author colours (D112): a coloured drawing marks a selection by dimming the rest, never by recolouring.
  const coloured = data.devices.some((d) => d.color) || data.links.some((l) => l.color);
  const dims = coloured && Boolean(selected);
  const hasDetails = data.devices.some((d) => d.detail);

  const keyDown = (id: string) => (e: KeyboardEvent<SVGGElement>) => {
    if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      setSelected((s) => (s === id ? null : id));
    }
  };

  // The selected device in the drawing, for its popover (D111).
  const { box, anchor, within, scope } = useNodeAnchor(selected);

  return (
    <div ref={box} className="flex flex-col gap-3">
      <div data-graph-scroll className="overflow-x-auto rounded-control border border-rule bg-paper-3">
        <svg
          viewBox={`0 0 ${WIDTH} ${height}`}
          role="group"
          aria-label={t("topologyLabel", { count: data.devices.length })}
          className="block w-full min-w-[40rem]"
        >
          {(data.zones ?? []).map((z) => {
            const colour = ZONE_TONE[z.tone ?? "neutral"];
            // The zone covers its devices' icons and labels: icon radius plus label room below,
            // and room for the zone's own label above. Authors leave about 18% between zones.
            const x = px(z.x) - ZONE_PAD.x;
            const y = py(z.y) - ZONE_PAD.top;
            const w = (z.w / 100) * (WIDTH - INSET.x * 2) + ZONE_PAD.x * 2;
            const h = (z.h / 100) * (height - INSET.top - INSET.bottom) + ZONE_PAD.top + ZONE_PAD.bottom;
            return (
              <g key={z.id} aria-hidden>
                <rect
                  x={Math.max(4, x)}
                  y={Math.max(4, y)}
                  width={Math.min(w, WIDTH - 8 - Math.max(4, x))}
                  height={Math.min(h, height - 8 - Math.max(4, y))}
                  rx={10}
                  strokeWidth={1.5}
                  strokeDasharray="6 5"
                  style={{ stroke: colour, fill: `color-mix(in oklab, ${colour} 7%, transparent)` }}
                />
                <text
                  x={Math.max(4, x) + 12}
                  y={Math.max(4, y) + 26}
                  fontSize={18}
                  fontWeight={500}
                  style={{ fill: colour, fontFamily: "var(--font-display)" }}
                >
                  {z.label}
                </text>
              </g>
            );
          })}

          {data.links.map((l, i) => {
            const a = byId.get(l.from)!;
            const b = byId.get(l.to)!;
            const [x1, y1, x2, y2] = [px(a.x), py(a.y), px(b.x), py(b.y)];
            const style = l.style ?? "wired";
            return (
              <g key={i} aria-hidden {...(dims && l.from !== selected && l.to !== selected ? DIMMED : {})}>
                <line
                  x1={x1}
                  y1={y1}
                  x2={x2}
                  y2={y2}
                  strokeWidth={style === "vpn" ? 2.5 : l.color ? 2.25 : 1.75}
                  strokeDasharray={style === "wireless" ? "2 6" : style === "vpn" ? "10 5" : undefined}
                  strokeLinecap="round"
                  style={{
                    stroke: l.color
                      ? slotSolid(l.color)
                      : style === "vpn"
                        ? "var(--color-accent)"
                        : "var(--color-muted)",
                  }}
                />
                {l.label ? (
                  <text
                    x={(x1 + x2) / 2}
                    y={(y1 + y2) / 2 - 8}
                    textAnchor="middle"
                    fontSize={17}
                    style={{
                      fill: "var(--color-muted)",
                      fontFamily: "var(--font-measured)",
                      paintOrder: "stroke",
                      stroke: "var(--color-paper-3)",
                      strokeWidth: 5,
                    }}
                  >
                    {l.label}
                  </text>
                ) : null}
              </g>
            );
          })}

          {data.devices.map((d) => {
            const Icon = DEVICE_ICONS[d.kind];
            const x = px(d.x);
            const y = py(d.y);
            const active = selected === d.id;
            const lines = wrapLabel(d.label, 14, 2);
            const interactive = Boolean(d.detail);
            const c = d.color;
            const iconColour = c ? slotInk(c) : d.kind === "attacker" ? "var(--color-bad)" : "var(--color-ink)";
            return (
              <g
                key={d.id}
                data-node-id={d.id}
                {...(dims && !active ? DIMMED : {})}
                {...(interactive
                  ? {
                      "data-selects": "",
                      "aria-haspopup": "dialog",
                      role: "button",
                      tabIndex: 0,
                      "aria-pressed": active,
                      "aria-label": d.address ? `${d.label}, ${d.address}` : d.label,
                      onClick: () => setSelected((s) => (s === d.id ? null : d.id)),
                      onKeyDown: keyDown(d.id),
                      className:
                        "cursor-pointer outline-none [&:focus-visible>.device-bg]:[stroke:var(--color-accent)] [&:focus-visible>.device-bg]:[stroke-width:3px]",
                    }
                  : { role: "img", "aria-label": d.address ? `${d.label}, ${d.address}` : d.label })}
              >
                <circle
                  className="device-bg"
                  cx={x}
                  cy={y}
                  r={ICON / 2 + 10}
                  strokeWidth={active ? (coloured ? 3.5 : 2.5) : c ? 2 : 1.5}
                  style={{
                    fill: c ? slotFill(c) : active && !coloured ? "var(--color-accent-soft)" : "var(--color-paper)",
                    stroke: c
                      ? slotSolid(c)
                      : active
                        ? "var(--color-accent)"
                        : d.kind === "attacker"
                          ? "var(--color-bad)"
                          : "var(--color-rule-2)",
                  }}
                />
                {/* A role outlives a colour (D112): a coloured attacker keeps its red ring, drawn outside the colour. */}
                {c && d.kind === "attacker" ? (
                  <circle
                    className="role-mark"
                    data-role="attacker"
                    cx={x}
                    cy={y}
                    r={ICON / 2 + 15}
                    fill="none"
                    strokeWidth={2.5}
                    style={{ stroke: "var(--color-bad)" }}
                  />
                ) : null}
                {/* An author icon replaces the kind's picture (D96); the kinds' own icons stay in this bundle. */}
                {d.icon ? (
                  <BlockIcon
                    id={d.icon}
                    fallback={null}
                    x={x - ICON / 2 + 4}
                    y={y - ICON / 2 + 4}
                    width={ICON - 8}
                    height={ICON - 8}
                    strokeWidth={1.75}
                    style={{ color: iconColour }}
                  />
                ) : (
                  <Icon
                    x={x - ICON / 2 + 4}
                    y={y - ICON / 2 + 4}
                    width={ICON - 8}
                    height={ICON - 8}
                    strokeWidth={1.75}
                    aria-hidden
                    style={{ color: iconColour }}
                  />
                )}
                <text textAnchor="middle" fontSize={20} aria-hidden style={{ fill: "var(--color-ink)" }}>
                  {lines.map((line, i) => (
                    <tspan key={i} x={x} y={y + ICON / 2 + 32 + i * 22}>
                      {line}
                    </tspan>
                  ))}
                  {d.address ? (
                    <tspan
                      x={x}
                      y={y + ICON / 2 + 32 + lines.length * 22}
                      fontSize={16}
                      style={{ fill: "var(--color-muted)", fontFamily: "var(--font-measured)" }}
                    >
                      {d.address}
                    </tspan>
                  ) : null}
                </text>
                {interactive && !active ? (
                  <circle
                    cx={x + ICON / 2 + 6}
                    cy={y - ICON / 2 - 4}
                    r={4}
                    aria-hidden
                    style={{ fill: c ? slotSolid(c) : "var(--color-accent)" }}
                  />
                ) : null}
              </g>
            );
          })}
        </svg>
      </div>

      <DiagramLegend legend={data.legend} />
      {hasDetails ? <SelectHint>{t("selectDevice")}</SelectHint> : null}
      <NodePopover
        id={current?.detail ? current.id : null}
        title={current?.label ?? ""}
        anchor={anchor}
        within={within}
        scope={scope}
        announce={
          current
            ? [current.label, legendLabel(data.legend, current.color), current.detail].filter(Boolean).join(". ")
            : undefined
        }
        onClose={() => setSelected(null)}
      >
        {current?.address ? <p className="measured text-muted">{current.address}</p> : null}
        <LegendNote legend={data.legend} color={current?.color} />
        <p className="text-ink-2">{current?.detail}</p>
      </NodePopover>

      <TextVersion print>
        <div className="flex flex-col gap-3">
          <DiagramLegend legend={data.legend} text />
          {data.zones?.length ? (
            <ul className="flex flex-col gap-1">
              {data.zones.map((z) => {
                const inside = data.devices.filter(
                  (d) => d.x >= z.x && d.x <= z.x + z.w && d.y >= z.y && d.y <= z.y + z.h,
                );
                return (
                  <li key={z.id}>
                    {t("zoneOutline", { zone: z.label, devices: inside.map((d) => d.label).join(", ") || "–" })}
                  </li>
                );
              })}
            </ul>
          ) : null}
          <ul className="flex list-disc flex-col gap-1 pl-5">
            {data.devices.map((d) => {
              const peers = data.links
                .filter((l) => l.from === d.id || l.to === d.id)
                .map((l) => {
                  const notes = [l.label, legendLabel(data.legend, l.color)].filter(Boolean).join(", ");
                  return byId.get(l.from === d.id ? l.to : l.from)!.label + (notes ? ` (${notes})` : "");
                });
              return (
                <li key={d.id}>
                  <span className="text-ink">{d.label}</span>
                  {d.address ? <span className="measured"> {d.address}</span> : null}
                  <Meaning legend={data.legend} color={d.color} />
                  {peers.length ? <span>. {t("connectsTo", { peers: peers.join(", ") })}</span> : null}
                  {d.detail ? <span className="block">{d.detail}</span> : null}
                </li>
              );
            })}
          </ul>
        </div>
      </TextVersion>
    </div>
  );
}
