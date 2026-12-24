"use client";

import { ArrowRight, ChevronLeft, ChevronRight } from "lucide-react";
import { useTranslations } from "next-intl";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { controlClasses } from "@/components/ui/input";
import { nextOpenTask, taskState, unfinishedBefore } from "../task-plan";
import type { Checkpoint, LabActionResult, TaskReview } from "../types";
import { ImportanceChip, StateMark, StateText, TypeChip } from "./task-chips";

export type AnswerHandler = (id: string, value: string) => Promise<LabActionResult | null>;
export type ConcludeHandler = (id: string, option: string, cited: string[]) => Promise<LabActionResult | null>;

/** Where focus goes when the learner moves to another task from inside this panel. */
export const TASK_TITLE_ID = "task-title";

/** The one selected task: what to do, its form and hint, and how it was solved once the lab is complete. */
export function TaskDetails({
  ordered,
  selected,
  review,
  busy,
  onSelect,
  onAnswer,
  onConclude,
}: {
  ordered: Checkpoint[];
  selected: Checkpoint;
  review: TaskReview[] | undefined;
  busy: boolean;
  onSelect: (id: string) => void;
  onAnswer: AnswerHandler;
  onConclude: ConcludeHandler;
}) {
  const t = useTranslations("labs");
  const index = ordered.indexOf(selected);
  const state = taskState(selected, ordered);
  const before = selected.passed ? [] : unfinishedBefore(selected, ordered);
  const next = nextOpenTask(ordered, selected.id);
  const solved = review?.find((entry) => entry.checkpoint === selected.id);
  const hasForm = selected.kind === "answer" || selected.kind === "conclusion";

  return (
    <section
      aria-label={t("map.details")}
      // It can scroll on a short screen, so it must be reachable from the keyboard.
      tabIndex={0}
      className="relative flex shrink-0 flex-col gap-3 rounded-card border border-rule-2 bg-paper-2 p-4 focus-visible:outline-2 focus-visible:outline-accent lg:max-h-[62%] lg:overflow-y-auto lg:[scrollbar-width:thin]"
    >
      <div className="flex items-center justify-between gap-2">
        <p className="text-xs">{t("map.position", { number: index + 1, total: ordered.length })}</p>
        <div className="-my-1.5 flex gap-1">
          <Button
            variant="ghost"
            size="icon"
            className="size-8 aria-disabled:cursor-not-allowed aria-disabled:opacity-50"
            aria-label={t("map.previous")}
            // Not `disabled`: at the last task the button would drop the keyboard focus.
            aria-disabled={index <= 0}
            onClick={() => index > 0 && onSelect(ordered[index - 1].id)}
          >
            <ChevronLeft aria-hidden />
          </Button>
          <Button
            variant="ghost"
            size="icon"
            className="size-8 aria-disabled:cursor-not-allowed aria-disabled:opacity-50"
            aria-label={t("map.next")}
            aria-disabled={index >= ordered.length - 1}
            onClick={() => index < ordered.length - 1 && onSelect(ordered[index + 1].id)}
          >
            <ChevronRight aria-hidden />
          </Button>
        </div>
      </div>

      <h3
        id={TASK_TITLE_ID}
        tabIndex={-1}
        className="text-base leading-snug font-medium text-ink [overflow-wrap:anywhere] outline-none"
      >
        {selected.title}
      </h3>
      <p className="flex flex-wrap items-center gap-2 text-xs">
        <StateMark state={state} />
        <StateText state={state} />
        {selected.type ? <TypeChip type={selected.type} /> : null}
        {selected.starts_true ? null : <ImportanceChip optional={!!selected.optional} />}
      </p>

      {state === "holding" || (state === "broken" && selected.starts_true) ? (
        <p className="text-sm">{t(selected.passed ? "holdingOk" : "holdingBroken")}</p>
      ) : null}
      {state === "broken" && !selected.starts_true ? <p className="text-sm">{t("map.brokenAgain")}</p> : null}
      {before.length ? (
        <p className="text-sm">{t("map.easierAfter", { tasks: before.map((task) => task.title).join(" · ") })}</p>
      ) : null}

      {solved ? (
        <dl className="flex flex-col gap-2 text-sm">
          {solved.how ? (
            <div>
              <dt className="text-xs text-muted">{t(`map.how.${howKey(solved.how.by)}`)}</dt>
              <dd className="font-mono text-[0.8125rem] [overflow-wrap:anywhere] whitespace-pre-wrap text-ink">
                {solved.how.text}
              </dd>
            </div>
          ) : null}
          {solved.why ? (
            <div>
              <dt className="text-xs text-muted">{t("map.why")}</dt>
              <dd>{solved.why}</dd>
            </div>
          ) : null}
        </dl>
      ) : null}

      {!selected.passed && !hasForm ? <p className="text-sm">{t("map.checkedByItself")}</p> : null}
      {/* Every open form stays mounted, so what was typed is still there when the learner comes back to it. */}
      {ordered.map((task) =>
        task.passed ? null : (
          <div key={task.id} hidden={task.id !== selected.id} className="flex flex-col gap-3">
            {task.kind === "answer" ? <AnswerForm checkpoint={task} busy={busy} onAnswer={onAnswer} /> : null}
            {task.kind === "conclusion" && task.options ? (
              <ConclusionForm checkpoint={task} busy={busy} onConclude={onConclude} />
            ) : null}
            {task.hint ? (
              <details suppressHydrationWarning className="text-sm">
                <summary className="w-fit text-ink underline decoration-rule-2 underline-offset-4">{t("hint")}</summary>
                <p className="mt-1.5">{task.hint}</p>
              </details>
            ) : null}
          </div>
        ),
      )}

      {next ? (
        <Button
          variant={selected.passed ? "primary" : "ghost"}
          size="sm"
          className="self-start"
          onClick={() => {
            onSelect(next.id);
            document.getElementById(TASK_TITLE_ID)?.focus();
          }}
        >
          {t("map.nextOpen")}
          <ArrowRight aria-hidden />
        </Button>
      ) : null}
    </section>
  );
}

const howKey = (by: string) =>
  by === "command" ? "command" : by === "write" ? "write" : by === "answer" || by === "conclude" ? "answer" : "action";

function AnswerForm({
  checkpoint,
  busy,
  onAnswer,
}: {
  checkpoint: Checkpoint;
  busy: boolean;
  onAnswer: AnswerHandler;
}) {
  const t = useTranslations("labs");
  const [value, setValue] = useState("");
  const [wrong, setWrong] = useState(false);
  const inputId = `answer-${checkpoint.id}`;

  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={async (event) => {
        event.preventDefault();
        if (!value.trim()) return;
        const result = await onAnswer(checkpoint.id, value);
        if (result) setWrong(result.output.correct === false);
      }}
    >
      <label htmlFor={inputId} className="sr-only">
        {t("yourAnswer")}
      </label>
      <div className="flex gap-2">
        <input
          id={inputId}
          value={value}
          onChange={(event) => {
            setValue(event.target.value);
            setWrong(false);
          }}
          maxLength={200}
          placeholder={t("yourAnswer")}
          autoComplete="off"
          spellCheck={false}
          aria-invalid={wrong || undefined}
          aria-describedby={wrong ? `${inputId}-wrong` : undefined}
          className={controlClasses(wrong, "measured h-9 text-sm")}
        />
        <Button type="submit" size="sm" variant="secondary" disabled={busy}>
          {t("check")}
        </Button>
      </div>
      {wrong ? (
        <p id={`${inputId}-wrong`} role="status" className="text-sm text-bad">
          {t("notQuite")}
        </p>
      ) : null}
    </form>
  );
}

/** A verdict (one option) and the evidence behind it (items the learner has found): checked together by the server. */
function ConclusionForm({
  checkpoint,
  busy,
  onConclude,
}: {
  checkpoint: Checkpoint;
  busy: boolean;
  onConclude: ConcludeHandler;
}) {
  const t = useTranslations("labs.conclusion");
  const [chosenOption, setChosenOption] = useState<string | null>(null);
  const [cited, setCited] = useState<string[]>([]);
  const [wrong, setWrong] = useState(false);
  const citable = checkpoint.citable ?? [];
  const max = checkpoint.max_cited ?? 6;
  // An item that is no longer citable (unmarked meanwhile) drops out of the selection.
  const chosen = cited.filter((id) => citable.some((item) => item.id === id));

  return (
    <form
      className="flex flex-col gap-3"
      onSubmit={async (event) => {
        event.preventDefault();
        if (!chosenOption) return;
        const result = await onConclude(checkpoint.id, chosenOption, chosen);
        if (result) setWrong(result.output.correct === false);
      }}
    >
      <fieldset className="flex flex-col gap-1.5">
        <legend className="text-sm font-medium text-ink">{checkpoint.question}</legend>
        {checkpoint.options!.map((option) => (
          <label key={option.id} className="flex items-start gap-2 text-sm text-ink">
            <input
              type="radio"
              name={`conclusion-${checkpoint.id}`}
              value={option.id}
              checked={chosenOption === option.id}
              onChange={() => {
                setChosenOption(option.id);
                setWrong(false);
              }}
              className="mt-1"
            />
            <span>{option.text}</span>
          </label>
        ))}
      </fieldset>
      <fieldset className="flex flex-col gap-1.5">
        <legend className="text-sm font-medium text-ink">{t("cite", { max })}</legend>
        {citable.length ? (
          citable.map((item) => (
            <label key={item.id} className="flex items-start gap-2 text-sm text-ink">
              <input
                type="checkbox"
                checked={chosen.includes(item.id)}
                disabled={!chosen.includes(item.id) && chosen.length >= max}
                onChange={(event) => {
                  setCited(event.target.checked ? [...chosen, item.id] : chosen.filter((id) => id !== item.id));
                  setWrong(false);
                }}
                className="mt-1"
              />
              <span className="min-w-0 break-words">{item.label}</span>
            </label>
          ))
        ) : (
          <p className="text-sm">{t("nothingToCite")}</p>
        )}
      </fieldset>
      <Button type="submit" size="sm" variant="secondary" className="self-start" disabled={busy || !chosenOption}>
        {t("submit")}
      </Button>
      {wrong ? (
        <p role="status" className="text-sm text-bad">
          {t("notYet")}
        </p>
      ) : null}
    </form>
  );
}
