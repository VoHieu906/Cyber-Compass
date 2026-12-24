"use client";

import { ChevronDown, Trophy } from "lucide-react";
import { useTranslations } from "next-intl";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { ProgressTrack } from "@/features/assessment/components/parts";
import { cn } from "@/lib/utils";
import { taskGroups, taskState } from "../task-plan";
import type { Checkpoint, LabDetail } from "../types";
import { ImportanceChip, StateMark, StateText, TypeChip } from "./task-chips";
import { TASK_TITLE_ID, TaskDetails, type AnswerHandler, type ConcludeHandler } from "./task-details";

/**
 * The left side of a lab (ARCHITECTURE §7.3, D118): the map of its tasks, which is the only part that
 * scrolls, and below it the one selected task. On a small screen the map is a bar that opens.
 */
export function TaskPanel({
  lab,
  ordered,
  selected,
  onSelect,
  busy,
  announcement,
  onAnswer,
  onConclude,
  actions,
}: {
  lab: LabDetail;
  /** The tasks in the order the map draws them. */
  ordered: Checkpoint[];
  selected: Checkpoint;
  onSelect: (id: string) => void;
  busy: boolean;
  announcement: string;
  onAnswer: AnswerHandler;
  onConclude: ConcludeHandler;
  actions: ReactNode;
}) {
  const t = useTranslations("labs");
  const [mapOpen, setMapOpen] = useState(false);
  const [chosen, setChosen] = useState("");
  // Conditions already true at the start are kept, not earned, and optional tasks do not complete the lab.
  const required = ordered.filter((task) => !task.starts_true && !task.optional);
  const optional = ordered.filter((task) => !task.starts_true && task.optional);
  const holds = ordered.filter((task) => task.starts_true);
  const passedOf = (tasks: Checkpoint[]) => tasks.filter((task) => task.passed).length;
  const passed = passedOf(required);
  const reviewing = lab.attempt?.debrief != null;
  const position = ordered.indexOf(selected) + 1;
  /** A choice changes a panel somewhere else on the page, so it is also said. */
  const choose = (id: string) => {
    onSelect(id);
    const index = ordered.findIndex((task) => task.id === id);
    if (index >= 0) setChosen(`${t("map.position", { number: index + 1, total: ordered.length })}: ${ordered[index].title}`);
  };
  const extras = [
    ...(optional.length ? [t("map.optionalSummary", { passed: passedOf(optional), total: optional.length })] : []),
    ...(holds.length ? [t("holdsSummary", { ok: passedOf(holds), total: holds.length })] : []),
  ];

  return (
    <aside aria-labelledby="checkpoints-heading" className="flex min-w-0 flex-col gap-3 lg:min-h-0">
      <div className="flex flex-col gap-1.5">
        <div className="flex items-center justify-between gap-3">
          <h2 id="checkpoints-heading" className="scroll-mt-24 text-[length:var(--text-heading-3)]">
            {reviewing ? t("map.review") : t("tasks")}
          </h2>
          {actions}
        </div>
        <ProgressTrack value={Math.round((passed / Math.max(1, required.length)) * 100)} />
        <p className="flex flex-wrap gap-x-3 text-xs">
          <span className="text-ink">{t("checkpoints", { passed, total: required.length })}</span>
          {extras.map((text) => (
            <span key={text}>{text}</span>
          ))}
        </p>
        <p aria-live="polite" className="sr-only">
          {announcement}
        </p>
        <p aria-live="polite" className="sr-only">
          {chosen}
        </p>
        {lab.attempt?.completed_at != null ? (
          <p
            role="status"
            className="flex items-start gap-2 rounded-control border border-accent bg-accent-soft px-3 py-1.5 text-sm text-ink"
          >
            <Trophy aria-hidden className="mt-0.5 size-4 shrink-0 text-accent" />
            {!reviewing && passed < required.length
              ? t("completedBefore")
              : reviewing && lab.phases?.length
                ? t("map.reviewIntro")
                : t("complete")}
          </p>
        ) : null}
      </div>

      <button
        type="button"
        aria-expanded={mapOpen}
        aria-controls="task-map"
        onClick={() => setMapOpen(!mapOpen)}
        className="sticky top-[calc(var(--header-height)+0.5rem)] z-10 flex items-center gap-3 rounded-card border border-rule-2 bg-paper-2 px-3 py-2 text-left text-sm lg:hidden"
      >
        <StateMark state={taskState(selected, ordered)} />
        <span className="min-w-0 flex-1">
          <span className="block text-xs">{t("map.position", { number: position, total: ordered.length })}</span>
          <span className="line-clamp-1 font-medium text-ink">{selected.title}</span>
        </span>
        <span className="text-xs">{mapOpen ? t("map.close") : t("map.open")}</span>
        <ChevronDown aria-hidden className={cn("size-4 shrink-0", mapOpen && "rotate-180")} />
      </button>

      <TaskMap
        lab={lab}
        ordered={ordered}
        selected={selected}
        className={mapOpen ? undefined : "max-lg:hidden"}
        onSelect={(id) => {
          choose(id);
          if (!mapOpen) return;
          setMapOpen(false);
          // The closed map hides the button that had the focus.
          requestAnimationFrame(() => document.getElementById(TASK_TITLE_ID)?.focus());
        }}
      />

      <TaskDetails
        ordered={ordered}
        selected={selected}
        review={lab.attempt?.debrief?.review}
        busy={busy}
        onSelect={choose}
        onAnswer={onAnswer}
        onConclude={onConclude}
      />
    </aside>
  );
}

function TaskMap({
  lab,
  ordered,
  selected,
  onSelect,
  className,
}: {
  lab: LabDetail;
  ordered: Checkpoint[];
  selected: Checkpoint;
  onSelect: (id: string) => void;
  className?: string;
}) {
  const t = useTranslations("labs.map");
  const box = useRef<HTMLElement>(null);
  const groups = taskGroups(lab.phases ?? [], lab.checkpoints);
  const review = new Map(lab.attempt?.debrief?.review?.map((entry) => [entry.checkpoint, entry]));
  const showImportance = ordered.some((task) => task.optional);
  const last = ordered.at(-1);

  // The current task stays in sight: only the map moves, never the page and never the focus.
  useEffect(() => {
    const map = box.current;
    const item = map?.querySelector<HTMLElement>('[aria-current="step"]');
    if (!map || !item) return;
    const [frame, target] = [map.getBoundingClientRect(), item.getBoundingClientRect()];
    const margin = 24;
    const above = target.top - frame.top - margin;
    const below = target.bottom - frame.bottom + margin;
    const reduce = window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
    if (above < 0 || below > 0) map.scrollBy?.({ top: above < 0 ? above : below, behavior: reduce ? "auto" : "smooth" });
  }, [selected.id]);

  return (
    <nav
      ref={box}
      id="task-map"
      aria-label={t("label")}
      className={cn(
        "relative max-h-[50dvh] overflow-y-auto overscroll-contain rounded-card border border-rule bg-paper p-2 [scrollbar-width:thin] lg:max-h-none lg:min-h-[9rem] lg:flex-1",
        className,
      )}
    >
      {groups.map((group) => (
        <div key={group.phase?.id ?? "tasks"}>
          {group.phase ? (
            <h3 className="relative py-1.5 pl-10 text-sm font-semibold text-ink before:absolute before:inset-y-0 before:left-[19px] before:w-px before:bg-rule-2">
              {group.phase.title}
            </h3>
          ) : null}
          <ol>
            {group.rows.map((row) =>
              row.map((task, index) => {
                const branch = row.length > 1;
                const state = taskState(task, ordered);
                const current = task.id === selected.id;
                const how = review.get(task.id)?.how;
                return (
                  <li
                    key={task.id}
                    data-task={task.id}
                    data-state={state}
                    className={cn(
                      "relative before:absolute before:top-0 before:left-[19px] before:w-px before:bg-rule-2",
                      task === last ? "before:h-5" : "before:bottom-0",
                      branch && "pl-6 after:absolute after:top-5 after:left-[19px] after:h-px after:w-4 after:bg-rule-2",
                    )}
                  >
                    {branch && index === 0 ? <p className="pt-1 pl-4 text-xs text-muted">{t("anyOrder")}</p> : null}
                    <button
                      type="button"
                      aria-current={current ? "step" : undefined}
                      onClick={() => onSelect(task.id)}
                      className={cn(
                        "relative z-[1] flex w-full gap-2 rounded-control border border-transparent px-[7px] py-1.5 text-left text-sm hover:bg-paper-3",
                        current && "border-accent bg-paper-2 hover:bg-paper-2",
                      )}
                    >
                      <StateMark state={state} />
                      <span className="flex min-w-0 flex-1 flex-col gap-1">
                        <span className="text-ink">
                          <span className="sr-only">
                            {task.starts_true
                              ? t("conditionNumber", { number: ordered.indexOf(task) + 1 })
                              : t("taskNumber", { number: ordered.indexOf(task) + 1 })}{" "}
                          </span>
                          <span className={cn(!current && "line-clamp-2")}>{task.title}</span>
                        </span>
                        <span className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs">
                          <StateText state={state} />
                          {current ? <span className="font-medium text-accent">{t("current")}</span> : null}
                          {task.type ? <TypeChip type={task.type} /> : null}
                          {showImportance && !task.starts_true ? <ImportanceChip optional={!!task.optional} /> : null}
                        </span>
                        {how ? <span className="measured line-clamp-1 text-xs text-muted">{how.text}</span> : null}
                      </span>
                    </button>
                  </li>
                );
              }),
            )}
          </ol>
        </div>
      ))}
    </nav>
  );
}
