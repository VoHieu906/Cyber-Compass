"use client";

import { ChevronLeft, ChevronRight, RotateCcw } from "lucide-react";
import { useTranslations } from "next-intl";
import type { KeyboardEvent, ReactNode } from "react";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

const ARROW =
  "inline-flex size-8 items-center justify-center rounded-full border border-rule bg-paper/70 text-ink shadow-sm " +
  "transition-[background-color,opacity] duration-[var(--dur-micro)] hover:bg-paper focus-visible:bg-paper " +
  "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus " +
  "disabled:cursor-not-allowed disabled:opacity-40 @xl:size-9 [&_svg]:size-5";

function Arrow({
  side,
  label,
  disabled,
  onClick,
}: {
  side: "left" | "right";
  label: string;
  disabled: boolean;
  onClick: () => void;
}) {
  const Icon = side === "left" ? ChevronLeft : ChevronRight;
  return (
    // The column is full height and outside every scroll container, so a sticky button can follow the viewport.
    <div
      className={cn(
        // Below @xl the column overlays the block's edges at full height: only the button takes clicks, so a
        // grid column under the column's empty strip (4px past the body padding) is not swallowed.
        "pointer-events-none flex flex-col justify-center",
        "@max-xl:absolute @max-xl:inset-y-0 @max-xl:z-10 @max-xl:px-1",
        side === "left" ? "@max-xl:left-0" : "@max-xl:right-0",
      )}
    >
      <button
        type="button"
        aria-label={label}
        disabled={disabled}
        onClick={onClick}
        // Follows the screen's middle while the visual is in view: top = 50vh - half the button (18px).
        className={cn(ARROW, "pointer-events-auto sticky top-[calc(50vh-1.125rem)] bottom-4")}
      >
        <Icon aria-hidden />
      </button>
    </div>
  );
}

/**
 * The shared frame of the step-by-step blocks (sequence, step-through): a previous arrow on the left
 * and a next arrow on the right of the visual, and a fixed status line above with "Step x of y" and
 * Start over. Left and right arrow keys step while focus is inside the block.
 * Below `@xl` the arrows overlay the edges, small, instead of taking a gutter from a phone's width.
 * The arrows are centred on `children` (the visual) alone; `below` (an explanation that changes height
 * per step) sits under it, so the arrows and the status line never move when the text does.
 */
export function StepFrame({
  current,
  total,
  onChange,
  below,
  unit = "step",
  children,
}: {
  current: number;
  total: number;
  onChange: (step: number) => void;
  below?: ReactNode;
  /** What the arrows move through: steps (the default) or the zoom block's levels. */
  unit?: "step" | "level";
  children: ReactNode;
}) {
  const t = useTranslations("learn.diagrams");
  const k =
    unit === "level"
      ? { status: "level", group: "levels", previous: "previousLevel", next: "nextLevel", restart: "restartLevels" }
      : { status: "step", group: "steps", previous: "previousStep", next: "nextStep", restart: "restart" };

  function onKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    if (e.defaultPrevented || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
    if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
    const el = e.target as HTMLElement;
    if (el.closest("input, textarea, select, [contenteditable]:not([contenteditable=false])")) return;
    // A sideways-scrolling diagram (focusable, so a keyboard can scroll it) keeps its arrow keys.
    if (el.scrollWidth > el.clientWidth) return;
    const next = current + (e.key === "ArrowRight" ? 1 : -1);
    if (next < 0 || next > total - 1) return;
    e.preventDefault();
    onChange(next);
  }

  return (
    <div role="group" aria-label={t(k.group)} onKeyDown={onKeyDown} className="@container flex flex-col gap-3">
      <div className="flex h-9 items-center justify-between gap-2">
        <span className="measured text-sm text-muted">{t(k.status, { current: current + 1, total })}</span>
        <Button variant="secondary" size="sm" disabled={current === 0} onClick={() => onChange(0)}>
          <RotateCcw aria-hidden />
          {t(k.restart)}
        </Button>
      </div>
      <div className="relative grid grid-cols-1 gap-3 @xl:grid-cols-[auto_minmax(0,1fr)_auto]">
        <Arrow side="left" label={t(k.previous)} disabled={current === 0} onClick={() => onChange(current - 1)} />
        <div className="min-w-0">{children}</div>
        <Arrow side="right" label={t(k.next)} disabled={current >= total - 1} onClick={() => onChange(current + 1)} />
      </div>
      {below}
    </div>
  );
}
