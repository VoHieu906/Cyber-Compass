"use client";

import { BlockIcon } from "@/lib/icons/block-icon";
import { Shapes } from "lucide-react";
import { useTranslations } from "next-intl";
import { useCallback, useMemo, useState } from "react";
import { useWidth } from "@/lib/charts/use-width";
import { wrapLabel } from "@/lib/graph/text";
import { slotFill, slotInk, slotSolid } from "@/lib/graph/colours";
import { layoutVenn } from "@/lib/graph/venn";
import { cn } from "@/lib/utils";
import { refUrl } from "./cluster-refs";
import { DiagramLegend, LegendNote, Meaning, legendLabel } from "./diagram-legend";
import { ItemHeader } from "./item-header";
import type { Cluster as ClusterData } from "./schemas";
import { NodePopover, SelectHint } from "./node-popover";
import { TextVersion } from "./text-version";
import { DEVICE_ICONS } from "./topology";
import { ZONE_TONE } from "./zone-tones";

/*
 * things grouped by what they have in common (ARCHITECTURE D95). Two or three groups are drawn as
 * overlapping circles, an item of two groups in the overlap; four to six, or any drawing that does not fit
 * its column, as cards that repeat a shared item in both. Every label is HTML at full size (D23, D27).
 * Selecting a group dims everything outside it and shows what its members share; selecting an item shows
 * its detail, its groups and its reference as a link. A text version and a print list carry everything.
 */

type Item = ClusterData["items"][number];
type Selection = { kind: "group" | "item"; id: string; context: string } | null;
const FOCUS_RING = "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus";
// A chip in a drawing of two groups is 168 px wide with an icon; in three groups it is 124 px with no icon,
// the size that fits the overlaps (measured; see lib/graph/venn.ts). Cards use the wide chip.
const CHIP_W = 168;
const CHIP_W3 = 124;

const labelLines = (item: Item, compact: boolean) => wrapLabel(item.label, compact ? 15 : 18, 2);
function chipHeight(item: Item, compact = false) {
  return labelLines(item, compact).length * 16 + (item.ref ? 14 : 0) + 14;
}

function RefLink({ item }: { item: Item }) {
  const t = useTranslations("learn.blocks");
  const url = item.ref ? refUrl(item.ref) : null;
  if (!item.ref || !url) return null;
  return (
    <a
      href={url}
      target="_blank"
      rel="noopener noreferrer"
      aria-label={t("clusterRefOpen", { ref: item.ref, host: new URL(url).hostname })}
      className={cn(
        "measured inline-flex items-center rounded-full border border-rule-2 px-2 py-0.5 text-xs text-ink hover:border-accent",
        FOCUS_RING,
      )}
    >
      {item.ref}
    </a>
  );
}

export function Cluster({ data }: { data: ClusterData }) {
  const t = useTranslations("learn.blocks");
  const [ref, available] = useWidth<HTMLDivElement>();
  const [selected, setSelected] = useState<Selection>(null);
  // An item in two group cards appears twice: `context` says which copy was chosen, so its popover sits beside it.
  const toggle = (kind: "group" | "item", id: string, context = "") =>
    setSelected((s) => (s && s.kind === kind && s.id === id && s.context === context ? null : { kind, id, context }));
  const groups = useMemo(() => new Map(data.groups.map((g) => [g.id, g])), [data.groups]);
  const itemById = useMemo(() => new Map(data.items.map((i) => [i.id, i])), [data.items]);
  const compact = data.groups.length === 3;
  const venn = useMemo(
    () =>
      layoutVenn(
        data.groups.map((g) => g.id),
        data.items.map((i) => ({
          id: i.id,
          width: compact ? CHIP_W3 : CHIP_W,
          height: chipHeight(i, compact),
          groups: i.groups,
        })),
      ),
    [data, compact],
  );
  const useVenn = venn !== null && (available === 0 || available >= venn.width);

  const member = (item: Item, groupId: string) => item.groups.includes(groupId);
  const dimmed = (item: Item) => {
    if (!selected) return false;
    if (selected.kind === "group") return !member(item, selected.id);
    return item.id !== selected.id;
  };
  const toneOf = (id: string) => ZONE_TONE[groups.get(id)?.tone ?? "neutral"];

  // Render functions, not components: a component defined here would remount its button on every render, dropping
  // focus and the popover's anchor.
  const chip = ({ item, context, small }: { item: Item; context?: string; small?: boolean }) => {
    const Icon = item.kind && item.kind !== "concept" ? DEVICE_ICONS[item.kind] : Shapes;
    const active = selected?.kind === "item" && selected.id === item.id && selected.context === (context ?? "");
    const lines = labelLines(item, small === true);
    const others = item.groups.filter((g) => g !== context);
    const c = item.color;
    // Muted text has no tested contrast on a tint: a coloured chip's secondary lines use its ink (D112).
    const minor = c ? "" : "text-muted";
    return (
      <button
        key={item.id}
        type="button"
        aria-pressed={active}
        onClick={() => toggle("item", item.id, context)}
        data-testid="cluster-item"
        data-item={item.id}
        data-context={context ?? ""}
        data-selects=""
        aria-haspopup="dialog"
        className={cn(
          "flex items-center gap-2 rounded-control border px-2 py-1.5 text-left text-[13px] leading-4 text-ink transition-opacity",
          c ? active && "border-2" : active ? "border-accent bg-accent-soft" : "border-rule-2 bg-paper-2",
          dimmed(item) && "opacity-35",
          FOCUS_RING,
        )}
        style={{
          width: context === undefined ? (small ? CHIP_W3 : CHIP_W) : undefined,
          minHeight: chipHeight(item, small === true),
          ...(c ? { background: slotFill(c), borderColor: slotSolid(c), color: slotInk(c) } : {}),
        }}
      >
        <ItemHeader
          icon={
            small ? null : item.icon ? (
              <BlockIcon
                id={item.icon}
                fallback={<Icon aria-hidden className={cn("size-4 shrink-0", minor)} />}
                className={cn("size-4", minor)}
              />
            ) : (
              <Icon aria-hidden className={cn("size-4 shrink-0", minor)} />
            )
          }
          className="w-full"
        >
          <span className="flex min-w-0 flex-col">
            <span>{lines.join(" ")}</span>
            {item.ref ? <span className={cn("measured text-[11px]", minor)}>{item.ref}</span> : null}
            {context !== undefined && others.length ? (
              <span className={cn("text-[11px]", minor)}>
                {t("clusterAlsoIn", { groups: others.map((g) => groups.get(g)?.label ?? g).join(", ") })}
              </span>
            ) : null}
          </span>
        </ItemHeader>
      </button>
    );
  };

  const groupButton = ({ id, className }: { id: string; className?: string }) => {
    const g = groups.get(id)!;
    const active = selected?.kind === "group" && selected.id === id;
    return (
      <button
        type="button"
        aria-pressed={active}
        onClick={() => toggle("group", id)}
        data-testid="cluster-group"
        data-group={id}
        data-selects=""
        aria-haspopup="dialog"
        className={cn(
          "rounded-full border px-3 py-1 text-sm font-medium text-ink",
          active ? "bg-accent-soft" : "bg-paper-3",
          FOCUS_RING,
          className,
        )}
        style={{ borderColor: toneOf(id), borderWidth: active ? 2 : 1 }}
      >
        {g.label}
      </button>
    );
  };

  const group = selected?.kind === "group" ? groups.get(selected.id) : undefined;
  const picked = selected?.kind === "item" ? itemById.get(selected.id) : undefined;
  const members = group ? data.items.filter((i) => member(i, group.id)) : [];
  // The chosen chip or group label, for the popover (D111).
  const anchor = useCallback(() => {
    if (!selected) return null;
    const id = CSS.escape(selected.id);
    const box = ref.current;
    if (selected.kind === "group") return box?.querySelector<HTMLElement>(`[data-group="${id}"]`);
    // The chosen copy, or the item's first copy once the layout changed (venn to cards and back).
    return (
      box?.querySelector<HTMLElement>(`[data-item="${id}"][data-context="${CSS.escape(selected.context)}"]`) ??
      box?.querySelector<HTMLElement>(`[data-item="${id}"]`)
    );
  }, [ref, selected]);
  const scope = useCallback(() => ref.current, [ref]);

  return (
    <div
      className="@container flex flex-col gap-3"
      ref={ref}
      data-testid="cluster"
      data-layout={useVenn ? "venn" : "cards"}
    >
      {useVenn && venn ? (
        <div className="overflow-x-auto rounded-control border border-rule bg-paper-3 p-2">
          <div className="relative mx-auto" style={{ width: venn.width, height: venn.height }}>
            <svg width={venn.width} height={venn.height} className="absolute inset-0" aria-hidden>
              {venn.circles.map((c) => {
                const active = selected?.kind === "group" && selected.id === c.id;
                const inItem = picked?.groups.includes(c.id);
                return (
                  <circle
                    key={c.id}
                    cx={c.cx}
                    cy={c.cy}
                    r={c.r}
                    fill={toneOf(c.id)}
                    fillOpacity={active ? 0.18 : 0.07}
                    stroke={toneOf(c.id)}
                    strokeWidth={active || inItem ? 3 : 1.5}
                    opacity={selected?.kind === "group" && !active ? 0.5 : 1}
                  />
                );
              })}
            </svg>
            {venn.circles.map((c) => {
              const at = venn.labels.get(c.id)!;
              return (
                <div
                  key={c.id}
                  className="absolute -translate-x-1/2 -translate-y-1/2"
                  style={{ left: at.x, top: at.y }}
                >
                  {groupButton({ id: c.id })}
                </div>
              );
            })}
            {data.items.map((item) => {
              const at = venn.items.get(item.id)!;
              return (
                <div
                  key={item.id}
                  className="absolute -translate-x-1/2 -translate-y-1/2"
                  style={{ left: at.x, top: at.y }}
                >
                  {chip({ item, small: compact })}
                </div>
              );
            })}
          </div>
        </div>
      ) : (
        <div className="grid gap-3 @xl:grid-cols-2 @4xl:grid-cols-3" data-testid="cluster-cards">
          {data.groups.map((g) => (
            <section
              key={g.id}
              aria-label={g.label}
              className={cn(
                "flex flex-col gap-2 rounded-control border border-rule bg-paper-2 p-3 transition-opacity",
                selected?.kind === "group" && selected.id !== g.id && "opacity-60",
              )}
              style={{ borderLeftWidth: 4, borderLeftColor: toneOf(g.id) }}
            >
              {groupButton({ id: g.id, className: "self-start" })}
              <p className="text-sm text-muted">{g.common}</p>
              <div className="flex flex-col gap-2">
                {data.items.filter((i) => member(i, g.id)).map((i) => chip({ item: i, context: g.id }))}
              </div>
            </section>
          ))}
        </div>
      )}

      <DiagramLegend legend={data.legend} />
      <SelectHint>{t("clusterHint")}</SelectHint>
      <NodePopover
        id={selected ? `${selected.kind}:${selected.id}:${selected.context}` : null}
        title={group?.label ?? picked?.label ?? ""}
        anchor={anchor}
        scope={scope}
        announce={
          group
            ? `${group.label}. ${group.common}`
            : picked
              ? `${picked.label}. ${[legendLabel(data.legend, picked.color), picked.detail ?? ""].filter((x) => x !== undefined).join(". ")}`
              : undefined
        }
        onClose={() => setSelected(null)}
      >
        {group ? (
          <>
            <p className="text-ink-2" data-testid="cluster-common">
              {group.common}
            </p>
            <p className="text-muted">
              {t("clusterMembers", { count: members.length, names: members.map((m) => m.label).join(", ") })}
            </p>
          </>
        ) : picked ? (
          <>
            <LegendNote legend={data.legend} color={picked.color} />
            {picked.detail ? <p className="text-ink-2">{picked.detail}</p> : null}
            <p className="text-muted">
              {t("clusterIn", { groups: picked.groups.map((g) => groups.get(g)?.label ?? g).join(", ") })}
            </p>
            {picked.ref ? (
              <p>
                <RefLink item={picked} />
              </p>
            ) : null}
          </>
        ) : null}
      </NodePopover>

      <TextVersion>
        <DiagramLegend legend={data.legend} text />
        <ul className="flex flex-col gap-3">
          {data.groups.map((g) => (
            <li key={g.id}>
              <span className="text-ink">{g.label}</span>
              <span className="block">{g.common}</span>
              <ul className="mt-1 flex list-disc flex-col gap-0.5 pl-5">
                {data.items
                  .filter((i) => member(i, g.id))
                  .map((i) => (
                    <li key={i.id}>
                      <span className="text-ink">{i.label}</span>
                      <Meaning legend={data.legend} color={i.color} />
                      {i.ref ? (
                        <>
                          {" "}
                          <RefLink item={i} />
                        </>
                      ) : null}
                      {i.groups.length > 1 ? (
                        <span className="text-muted">
                          {" "}
                          (
                          {t("clusterAlsoIn", {
                            groups: i.groups
                              .filter((x) => x !== g.id)
                              .map((x) => groups.get(x)?.label ?? x)
                              .join(", "),
                          })}
                          )
                        </span>
                      ) : null}
                      {i.detail ? <span className="block">{i.detail}</span> : null}
                    </li>
                  ))}
              </ul>
            </li>
          ))}
        </ul>
      </TextVersion>

      <ul className="hidden flex-col gap-2 print:flex" data-testid="cluster-print">
        {data.legend?.length ? (
          <li>
            <strong>{t("legend")}</strong>:{" "}
            {data.legend.map((e) => t("legendEntry", { colour: t(`colours.${e.color}`), label: e.label })).join("; ")}
          </li>
        ) : null}
        {data.groups.map((g) => (
          <li key={g.id}>
            <strong>{g.label}</strong>: {g.common}{" "}
            {data.items
              .filter((i) => member(i, g.id))
              .map((i) => {
                const notes = [i.ref, legendLabel(data.legend, i.color)].filter(Boolean).join(", ");
                const also =
                  i.groups.length > 1
                    ? ` [${t("clusterAlsoIn", {
                        groups: i.groups
                          .filter((x) => x !== g.id)
                          .map((x) => groups.get(x)?.label ?? x)
                          .join(", "),
                      })}]`
                    : "";
                return `${i.label}${notes ? ` (${notes})` : ""}${also}`;
              })
              .join("; ")}
          </li>
        ))}
      </ul>
    </div>
  );
}
