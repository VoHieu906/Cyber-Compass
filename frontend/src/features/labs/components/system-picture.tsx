"use client";

import { useTranslations } from "next-intl";
import { useMemo } from "react";
import { edgePath, layoutGraph } from "@/lib/graph/layout";
import { BlockIcon } from "@/lib/icons/block-icon";
import { cn } from "@/lib/utils";
import type { PictureStatus, ShellPicture } from "../types";

const NODE = { width: 148, height: 68 };

/** Icon, line and tone of each condition; the word beside it says the same (`statusWord`). */
const LOOK: Record<PictureStatus, { icon: string | null; box: string; mark: string; line: string }> = {
  unknown: { icon: "help", box: "border-dashed border-field-edge bg-paper", mark: "text-muted", line: "stroke-field-edge" },
  plain: { icon: null, box: "border-field-edge bg-paper-2", mark: "text-muted", line: "stroke-field-edge" },
  ok: { icon: "check", box: "border-ok bg-ok-soft", mark: "text-ok", line: "stroke-ok" },
  warn: { icon: "warning", box: "border-attn bg-attn-soft", mark: "text-attn", line: "stroke-attn" },
  bad: { icon: "failed", box: "border-bad bg-bad-soft", mark: "text-bad", line: "stroke-bad" },
  off: { icon: "blocked", box: "border-dashed border-rule-2 bg-paper-3", mark: "text-muted", line: "stroke-rule-2" },
};

/**
 * The system of a shell lab as the learner knows it (D120). The server sends only what was found out:
 * a part without a name is drawn as unknown, and a condition nobody has checked says so.
 */
export function SystemPicture({ picture }: { picture: ShellPicture }) {
  const t = useTranslations("labs.shell.picture");
  const { nodes, links } = picture;
  const shape = JSON.stringify([nodes.map((node) => node.id), links.map((link) => [link.from, link.to])]);
  const drawing = useMemo(() => {
    const [ids, pairs] = JSON.parse(shape) as [string[], [string, string][]];
    return layoutGraph(
      ids.map((id) => ({ id, ...NODE })),
      pairs.map(([from, to]) => ({ from, to })),
      { direction: "LR", nodeGap: 14, rankGap: 84, margin: 4 },
    );
  }, [shape]);
  const nameOf = (id: string) => nodes.find((node) => node.id === id)?.label ?? t("unknownPart");
  const statusWord = (status: PictureStatus, text: string | null) => text ?? (status === "plain" ? null : t(`status.${status}`));

  return (
    <div
      role="group"
      aria-label={picture.title}
      // A large system scrolls, so it must be reachable from the keyboard. On a wide screen it shares
      // one screen height with the console, which must keep room to work in.
      tabIndex={0}
      className="overflow-auto lg:max-h-[40dvh] rounded-card border border-rule bg-paper p-3 focus-visible:outline-2 focus-visible:outline-accent"
    >
      <div className="relative mx-auto" style={{ width: drawing.width, height: drawing.height }}>
        <svg aria-hidden width={drawing.width} height={drawing.height} className="absolute inset-0">
          {drawing.edges.map((edge, index) => {
            const status = links[index].status;
            return (
              <path
                key={`${edge.from}-${edge.to}-${index}`}
                d={edgePath(edge.points)}
                fill="none"
                strokeWidth={status === "plain" || status === "off" ? 1.5 : 2.5}
                strokeDasharray={status === "unknown" ? "3 5" : status === "bad" ? "10 5" : status === "off" ? "2 6" : undefined}
                className={cn("transition-[stroke] duration-[var(--dur-long)]", LOOK[status].line)}
              />
            );
          })}
        </svg>
        <ul>
          {nodes.map((node) => {
            const at = drawing.nodes.get(node.id)!;
            const look = LOOK[node.status];
            const word = statusWord(node.status, node.text);
            return (
              <li
                key={node.id}
                data-status={node.status}
                className={cn(
                  "absolute flex items-center gap-2 rounded-control border px-2 transition-[background-color,border-color] duration-[var(--dur-long)]",
                  look.box,
                )}
                style={{ left: at.x - NODE.width / 2, top: at.y - NODE.height / 2, ...NODE }}
              >
                <BlockIcon id={node.icon ?? "help"} className={cn("size-5", node.label ? "text-ink-2" : "text-muted")} />
                <span className="flex min-w-0 flex-col text-xs leading-tight">
                  <span className={cn("line-clamp-2 font-medium", node.label ? "text-ink" : "text-muted")}>
                    {node.label ?? t("unknownPart")}
                  </span>
                  {word && node.label ? (
                    <span className="mt-0.5 flex items-start gap-1 text-ink-2">
                      {look.icon ? <BlockIcon id={look.icon} className={cn("size-3.5", look.mark)} /> : null}
                      <span className="line-clamp-2">{word}</span>
                    </span>
                  ) : null}
                </span>
              </li>
            );
          })}
        </ul>
        {/* A link's condition sits on the line for the eye, and is a sentence for a screen reader. */}
        {links.map((link, index) => {
          const word = link.status === "unknown" ? null : statusWord(link.status, link.text);
          const points = drawing.edges[index].points;
          const middle = points[Math.floor(points.length / 2)];
          if (!word || !middle) return null;
          return (
            <span
              key={index}
              aria-hidden
              className={cn(
                "absolute flex max-w-20 -translate-x-1/2 -translate-y-1/2 items-center gap-0.5 rounded-chip border bg-paper px-1 text-center text-[11px] leading-tight text-ink",
                LOOK[link.status].box,
              )}
              style={{ left: middle.x, top: middle.y }}
            >
              {LOOK[link.status].icon ? (
                <BlockIcon id={LOOK[link.status].icon!} className={cn("size-3", LOOK[link.status].mark)} />
              ) : null}
              {word}
            </span>
          );
        })}
        <ul className="sr-only">
          {links.map((link, index) => (
            <li key={index}>
              {t("link", {
                from: nameOf(link.from),
                to: nameOf(link.to),
                status: statusWord(link.status, link.text) ?? t("connected"),
              })}
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}
