"use client";

import { ArrowLeft, ChevronRight, Play, RotateCcw } from "lucide-react";
import { useTranslations } from "next-intl";
import dynamic from "next/dynamic";
import Link from "next/link";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { Breadcrumb } from "@/components/shared/breadcrumb";
import { Alert } from "@/components/ui/alert";
import { Button, buttonVariants } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { useErrorMessage } from "@/features/auth/use-error-message";
import { DifficultyChip, Duration } from "@/features/catalog/components/labels";
import { Prose } from "@/features/learning/components/prose";
import { ApiError } from "@/lib/api/client";
import { cn } from "@/lib/utils";
import { goTo, useCompassPageItems } from "@/features/compass/page-items";
import { dismissRestartNotice } from "../api";
import { useLab, useLabAction, useResetLab, useStartLab } from "../hooks";
import { nextOpenTask, taskGroups } from "../task-plan";
import type {
  Engine,
  EvidenceScenario,
  EvidenceState,
  FirewallScenario,
  FirewallState,
  HttpScenario,
  HttpState,
  IncidentState,
  LabAction,
  LabActionResult,
  LabDetail,
  ShellScenario,
  ShellState,
} from "../types";
import { Debrief, hasDebrief } from "./debrief";
import { DIFFICULTY, ENGINE_ICON } from "./labs-list";
import { TASK_TITLE_ID } from "./task-details";
import { TaskPanel } from "./task-panel";
import { Terminal } from "./terminal";

// A lab has one console, so it loads only its own. The terminal, the most used, comes with the page.
const ConsoleLoading = () => <div className="h-96 rounded-card border border-rule bg-paper-3 motion-safe:animate-pulse" />;
const EvidenceConsole = dynamic(() => import("./evidence-console").then((module) => module.EvidenceConsole), { loading: ConsoleLoading });
const FirewallConsole = dynamic(() => import("./firewall-console").then((module) => module.FirewallConsole), { loading: ConsoleLoading });
const HttpConsole = dynamic(() => import("./http-console").then((module) => module.HttpConsole), { loading: ConsoleLoading });
const IncidentConsole = dynamic(() => import("./incident-console").then((module) => module.IncidentConsole), { loading: ConsoleLoading });

export function LabView({ slug }: { slug: string }) {
  const t = useTranslations("labs");
  const lab = useLab(slug);

  if (lab.isError) {
    const missing = lab.error instanceof ApiError && lab.error.status === 404;
    return (
      <div className="container-page flex max-w-[44rem] flex-col items-start gap-3 py-[var(--space-2xl)]">
        <Alert tone="error">{missing ? t("notFound") : t("loadError")}</Alert>
        <Link href="/labs" className={buttonVariants({ variant: "secondary" })}>
          <ArrowLeft aria-hidden />
          {t("backToLabs")}
        </Link>
      </div>
    );
  }
  if (!lab.data) return <div role="status" aria-label={t("loading")} className="min-h-[60vh]" />;

  return <Workspace lab={lab.data} />;
}

function Workspace({ lab }: { lab: LabDetail }) {
  const t = useTranslations();
  const Icon = ENGINE_ICON[lab.engine];
  const start = useStartLab(lab.slug);
  const errorMessage = useErrorMessage();

  const started = lab.attempt !== null;

  return (
    <div className={cn("container-page flex flex-col", started ? "gap-4 py-4" : "gap-8 py-[var(--space-xl)]")}>
      <header className={cn("flex flex-col", started ? "gap-1.5" : "gap-4")}>
        <Breadcrumb
          label={t("common.breadcrumb")}
          items={[{ href: "/labs", label: t("labs.title") }, { label: lab.title }]}
        />
        {/* Once the lab runs, its title steps back so the tasks and the console fit on one screen. */}
        <h1 className={started ? "text-[length:var(--text-title)]" : "text-[length:var(--text-display-s)]"}>
          {lab.title}
        </h1>
        <p className="flex flex-wrap items-center gap-x-5 gap-y-1 text-sm">
          <span className="inline-flex items-center gap-1.5 text-ink">
            <Icon aria-hidden className="size-4 text-accent" />
            {t(`labs.engines.${lab.engine}`)}
          </span>
          <span>{lab.domain.name}</span>
          <DifficultyChip difficulty={DIFFICULTY[lab.difficulty - 1]} />
          <Duration minutes={lab.estimated_minutes} className="text-ink" />
          {lab.lesson ? (
            <Link
              href={`/learn/${lab.lesson.slug}`}
              className="text-ink underline decoration-rule-2 underline-offset-4 hover:decoration-accent"
            >
              {t("labs.practises", { lesson: lab.lesson.title })}
            </Link>
          ) : null}
        </p>
      </header>

      {started ? (
        <details suppressHydrationWarning className="group -mt-2 text-ink-2">
          <summary className="flex w-fit list-none items-center gap-1 text-sm text-ink underline decoration-rule-2 underline-offset-4 hover:decoration-accent">
            <ChevronRight aria-hidden className="size-4 group-open:rotate-90" />
            {t("labs.briefing")}
          </summary>
          <div className="max-w-[48rem] pt-3">
            <Prose text={lab.briefing} />
          </div>
        </details>
      ) : (
        <div className="max-w-[48rem] text-ink-2">
          <Prose text={lab.briefing} />
        </div>
      )}

      {started ? (
        <LearnerPlayground lab={lab} />
      ) : (
        <div className="flex flex-col items-start gap-3">
          <Button onClick={() => start.mutate()} loading={start.isPending}>
            <Play aria-hidden />
            {t("labs.start")}
          </Button>
          {start.isError ? <Alert tone="error">{errorMessage(start.error)}</Alert> : null}
        </div>
      )}
    </div>
  );
}

/**
 * How a playground talks to the server (D77): a learner's attempt, or an admin's preview of a
 * working copy. The version is the one this page last saw; a 409 means another tab, or a changed
 * draft, moved on.
 */
export type LabTransport = {
  act: (version: number, action: LabAction) => Promise<LabActionResult>;
  acting: boolean;
  reset: (version: number) => Promise<unknown>;
  resetting: boolean;
  /** Said when the page was reloaded because the server had moved on (409). */
  staleMessage?: string;
  /** Tells the server the restart notice was read (a learner's attempt only). */
  dismissRestart?: () => void;
};

function LearnerPlayground({ lab }: { lab: LabDetail }) {
  const act = useLabAction(lab.slug);
  const reset = useResetLab(lab.slug);
  const attemptId = lab.attempt!.id;
  const transport: LabTransport = {
    act: (version, action) => act.mutateAsync({ attemptId, version, action }),
    acting: act.isPending,
    reset: (version) => reset.mutateAsync({ attemptId, version }),
    resetting: reset.isPending,
    dismissRestart: () => void dismissRestartNotice(attemptId).catch(() => undefined),
  };
  return <LabPlayground lab={lab} transport={transport} />;
}

type ConsoleProps = {
  lab: LabDetail;
  state: unknown;
  busy: boolean;
  send: (action: LabAction) => Promise<LabActionResult | null>;
};

/** One console per engine key (D77): a new engine adds an entry here and nothing else in this file. */
const CONSOLES: Record<Engine, (props: ConsoleProps) => ReactNode> = {
  "linux-shell": ({ lab, state, busy, send }) => (
    <Terminal
      scenario={lab.scenario as ShellScenario}
      state={state as ShellState}
      busy={busy}
      onAction={send}
    />
  ),
  "firewall-rules": ({ lab, state, busy, send }) => (
    <FirewallConsole
      scenario={lab.scenario as FirewallScenario}
      state={state as FirewallState}
      busy={busy}
      onAction={send}
    />
  ),
  "http-inspector": ({ lab, state, busy, send }) => (
    <HttpConsole scenario={lab.scenario as HttpScenario} state={state as HttpState} busy={busy} onAction={send} />
  ),
  "incident-response": ({ lab, state, busy, send }) => (
    <IncidentConsole state={state as IncidentState} checkpoints={lab.checkpoints} busy={busy} onAction={send} />
  ),
  "evidence-review": ({ lab, state, busy, send }) => (
    <EvidenceConsole
      scenario={lab.scenario as EvidenceScenario}
      state={state as EvidenceState}
      busy={busy}
      onAction={send}
    />
  ),
};

/** The tasks and the console of a lab, for a learner and for an admin's preview. */
export function LabPlayground({ lab, transport }: { lab: LabDetail; transport: LabTransport }) {
  const t = useTranslations("labs");
  const errorMessage = useErrorMessage();
  const [notice, setNotice] = useState<string | null>(null);
  // Latched: the server tells a learner once that the lab started over, and a refetch must not take the notice away.
  const [restarted, setRestarted] = useState(lab.attempt!.restarted);
  const attempt = lab.attempt!;
  const tc = useTranslations("compass");
  const ordered = taskGroups(lab.phases ?? [], lab.checkpoints).flatMap((group) => group.rows.flat());
  const firstTask = (tasks: typeof ordered) => (nextOpenTask(tasks, null) ?? tasks[0])?.id;
  const [selectedId, setSelectedId] = useState(() => firstTask(ordered));
  const [announcement, setAnnouncement] = useState("");
  const [runs, setRuns] = useState(0);
  const selected = ordered.find((task) => task.id === selectedId) ?? ordered[0];
  const open = nextOpenTask(ordered, null);
  // The debrief appears when the lab is completed: bring the reader to it. A page that loads with one already there is left alone.
  const hadDebrief = useRef(hasDebrief(attempt.debrief));
  useEffect(() => {
    if (!hasDebrief(attempt.debrief)) {
      hadDebrief.current = false;
      return;
    }
    if (hadDebrief.current) return;
    hadDebrief.current = true;
    const heading = document.getElementById("debrief-heading");
    heading?.focus({ preventScroll: true });
    const reduce = window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
    heading?.scrollIntoView?.({ block: "start", behavior: reduce ? "auto" : "smooth" });
  }, [attempt.debrief]);
  useCompassPageItems([
    { id: "tasks", label: tc("pageTasks"), run: () => goTo(document.getElementById("checkpoints-heading")) },
    {
      id: "console",
      label: tc("pageConsole"),
      run: () =>
        goTo(
          document.querySelector<HTMLElement>("#lab-console :is(input, select, textarea):not(:disabled)") ??
            document.getElementById("lab-console"),
        ),
    },
    ...(open
      ? [
          {
            id: "next",
            label: tc("pageNextTask"),
            run: () => {
              setSelectedId(open.id);
              goTo(document.getElementById(TASK_TITLE_ID));
            },
          },
        ]
      : []),
  ]);

  /** After an action: says what passed or broke, and goes on to the next task unless the learner is typing or the lab is done. */
  function moveOn(action: LabAction, result: LabActionResult) {
    const titleOf = (id: string) => result.checkpoints.find((task) => task.id === id)?.title ?? id;
    const broke = result.checkpoints.filter(
      (task) => !task.passed && ordered.some((old) => old.id === task.id && old.passed),
    );
    const after = ordered.map((old) => result.checkpoints.find((task) => task.id === old.id) ?? old);
    // A reset keeps completed_at, so the review is what says that this run was finished just now.
    const completed = result.attempt.debrief !== null && attempt.debrief === null;
    const next = nextOpenTask(after, selectedId);
    const moves = result.newly_passed.includes(selectedId) && next !== null && !completed && !isTyping();
    const said = [
      ...result.newly_passed.map((id) => t("map.announceDone", { task: titleOf(id) })),
      ...broke.map((task) => t("map.announceBroken", { task: task.title })),
      ...(completed ? [t("complete")] : []),
      ...(moves ? [t("map.announceNext", { task: next.title })] : []),
    ];
    if (said.length) setAnnouncement(said.join(" "));
    if (moves) setSelectedId(next.id);
    // The form that had the focus is gone once its task passed. A debrief that just opened takes the focus instead.
    if (result.newly_passed.length && !(completed && hasDebrief(result.attempt.debrief)) && (action.type === "answer" || action.type === "conclude"))
      requestAnimationFrame(() => document.getElementById(TASK_TITLE_ID)?.focus({ preventScroll: true }));
  }

  /** Sends one action with the version this page last saw; failures become a message, not a throw. */
  async function send(action: LabAction): Promise<LabActionResult | null> {
    setNotice(null);
    try {
      const result = await transport.act(attempt.version, action);
      setRestarted(false);
      moveOn(action, result);
      return result;
    } catch (error) {
      if (error instanceof ApiError && error.status === 409) setNotice(transport.staleMessage ?? t("staleReloaded"));
      else if (error instanceof ApiError && error.status === 429) setNotice(t("tooFast"));
      else setNotice(errorMessage(error) || t("actionError"));
      return null;
    }
  }

  if (!selected) return null;

  return (
    // On lg+ the workspace fills the screen below the header, so tasks and console are readable together.
    <div className="flex flex-col gap-4">
      {restarted ? (
        <Alert tone="info">
          <span className="flex flex-wrap items-center justify-between gap-3">
            <span>{t("restarted")}</span>
            <Button
              variant="ghost"
              size="sm"
              className="-my-1.5"
              onClick={() => {
                setRestarted(false);
                transport.dismissRestart?.();
              }}
            >
              {t("dismiss")}
            </Button>
          </span>
        </Alert>
      ) : null}
      <div className="grid grid-cols-[minmax(0,1fr)] gap-6 lg:h-[calc(100dvh-var(--header-height)-10.5rem)] lg:min-h-[32rem] lg:grid-cols-[minmax(0,22rem)_minmax(0,1fr)] lg:grid-rows-[minmax(0,1fr)]">
        <TaskPanel
          key={`tasks-${runs}`}
          lab={lab}
          ordered={ordered}
          selected={selected}
          onSelect={setSelectedId}
          busy={transport.acting}
          announcement={announcement}
          onAnswer={(checkpoint, value) => send({ type: "answer", checkpoint, value })}
          onConclude={(checkpoint, option, cited) => send({ type: "conclude", checkpoint, option, cited })}
          actions={
            <ResetButton
              lab={lab}
              transport={transport}
              onReset={() => {
                setSelectedId(firstTask(ordered.map((task) => ({ ...task, passed: task.starts_true }))));
                setAnnouncement("");
                setRuns(runs + 1);
              }}
            />
          }
        />
        <div
          key={`console-${runs}`}
          id="lab-console"
          // A region that scrolls must be reachable from the keyboard even when nothing inside it takes focus (an ended incident).
          {...(lab.engine !== "linux-shell" ? { role: "region", tabIndex: 0, "aria-label": tc("pageConsole") } : {})}
          className={cn(
            "flex min-w-0 flex-col gap-3 lg:min-h-0",
            lab.engine !== "linux-shell" &&
              "focus-visible:outline-2 focus-visible:outline-accent lg:-m-1 lg:overflow-y-auto lg:p-1",
          )}
        >
          {notice ? <Alert tone="error">{notice}</Alert> : null}
          {CONSOLES[lab.engine]({ lab, state: attempt.state, busy: transport.acting, send })}
        </div>
      </div>
      {/* Full width below the lab, where it can be read in full; focus moves to its heading when it first appears. */}
      {hasDebrief(attempt.debrief) ? <Debrief debrief={attempt.debrief} /> : null}
    </div>
  );
}

/** Whether the learner is in the middle of writing something, other than the answer they just gave. */
function isTyping(): boolean {
  const active = document.activeElement;
  if (!(active instanceof HTMLInputElement || active instanceof HTMLTextAreaElement)) return false;
  if (active instanceof HTMLInputElement && active.type !== "text") return false;
  return active.value.trim() !== "" && !active.id.startsWith("answer-");
}

function ResetButton({ lab, transport, onReset }: { lab: LabDetail; transport: LabTransport; onReset: () => void }) {
  const t = useTranslations();
  const [open, setOpen] = useState(false);
  const attempt = lab.attempt!;

  return (
    <>
      <Button variant="ghost" size="sm" className="-my-1.5" onClick={() => setOpen(true)}>
        <RotateCcw aria-hidden />
        {t("labs.reset")}
      </Button>
      <Dialog
        open={open}
        onClose={() => setOpen(false)}
        title={t("labs.resetTitle")}
        description={t("labs.resetBody")}
        closeLabel={t("common.close")}
      >
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="ghost" onClick={() => setOpen(false)}>
            {t("common.cancel")}
          </Button>
          <Button
            variant="danger"
            loading={transport.resetting}
            onClick={() => {
              transport
                .reset(attempt.version)
                .then(onReset)
                .catch(() => undefined)
                .finally(() => setOpen(false));
            }}
          >
            {t("labs.reset")}
          </Button>
        </div>
      </Dialog>
    </>
  );
}
