import { useTranslations } from "next-intl";
import { BlockIcon } from "@/lib/icons/block-icon";
import { cn } from "@/lib/utils";
import type { TaskState } from "../task-plan";
import type { Checkpoint } from "../types";

type TaskType = NonNullable<Checkpoint["type"]>;

/** Each type of task: its registry icon and its slot of the kind palette (tokens.css), whose contrast is tested. */
const TYPES: Record<TaskType, { icon: string; slot: string }> = {
  investigate: { icon: "search", slot: "k1" },
  fix: { icon: "tool", slot: "k2" },
  verify: { icon: "check", slot: "k4" },
  protect: { icon: "shield", slot: "k6" },
  decide: { icon: "split", slot: "k3" },
};

const STATES: Record<TaskState, { icon: string; tone: string }> = {
  done: { icon: "check", tone: "border-accent bg-accent-soft text-accent" },
  open: { icon: "arrow-right", tone: "border-field-edge bg-paper-2 text-ink" },
  later: { icon: "time", tone: "border-dashed border-field-edge bg-paper text-muted" },
  broken: { icon: "warning", tone: "border-bad bg-bad-soft text-bad" },
  holding: { icon: "shield-check", tone: "border-ok bg-ok-soft text-ok" },
};

/** The round mark of a task's state. The word that says the same stands beside it (`StateText`). */
export function StateMark({ state, className }: { state: TaskState; className?: string }) {
  return (
    <span
      aria-hidden
      className={cn("grid size-6 shrink-0 place-items-center rounded-full border", STATES[state].tone, className)}
    >
      <BlockIcon id={STATES[state].icon} className="size-3.5" />
    </span>
  );
}

export function StateText({ state }: { state: TaskState }) {
  const t = useTranslations("labs.map.state");
  return (
    <span className={cn("font-medium", state === "broken" ? "text-bad" : state === "later" ? "text-muted" : "text-ink")}>
      {t(state)}
    </span>
  );
}

export function TypeChip({ type }: { type: TaskType }) {
  const t = useTranslations("labs.map.type");
  const { icon, slot } = TYPES[type];
  return (
    <span
      className="inline-flex items-center gap-1 rounded-chip px-1.5 py-px font-medium"
      style={{ background: `var(--kind-${slot}-fill)`, color: `var(--kind-${slot}-ink)` }}
    >
      <BlockIcon id={icon} className="size-3" />
      {t(type)}
    </span>
  );
}

export function ImportanceChip({ optional }: { optional: boolean }) {
  const t = useTranslations("labs.map");
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1 rounded-chip border px-1.5 py-px",
        optional ? "border-dashed border-field-edge text-muted" : "border-field-edge text-ink",
      )}
    >
      <BlockIcon id={optional ? "idea" : "flag"} className="size-3" />
      {t(optional ? "optional" : "required")}
    </span>
  );
}
