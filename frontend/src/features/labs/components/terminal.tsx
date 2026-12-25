"use client";

import { Compass } from "lucide-react";
import { useTranslations } from "next-intl";
import dynamic from "next/dynamic";
import { useEffect, useRef, useState, type KeyboardEvent } from "react";
import { ShellCode } from "@/components/shared/shell-code";
import { Button } from "@/components/ui/button";
import { BlockIcon } from "@/lib/icons/block-icon";
import { cn } from "@/lib/utils";
import { complete, completions } from "../completion";
import type { LabAction, LabActionResult, ShellEdit, ShellEntry, ShellScenario, ShellState } from "../types";
import { OutputVisual, PipeStages } from "./output-visual";

// Only some labs have a toolbox, an editor or a picture (which carries the layout engine, dagre): each loads on demand.
const CommandHelper = dynamic(() => import("./command-helper").then((module) => module.CommandHelper));
const FileEditor = dynamic(() => import("./file-editor").then((module) => module.FileEditor));
const SystemPicture = dynamic(() => import("./system-picture").then((module) => module.SystemPicture), {
  loading: () => <div className="h-48 rounded-card border border-rule bg-paper-3 motion-safe:animate-pulse" />,
});

/**
 * The lab shell's screen. Every command runs on the server (D28); this only draws the
 * transcript and sends what the learner types. The transcript is the attempt's saved history,
 * so it survives a reload; the latest command shows its full output (the saved copy is cut at
 * 4 KB). Up and Down recall earlier commands, Tab completes a word. The picture, the tables and the
 * helper (D120) stand around the terminal and can all be hidden.
 */
export function Terminal({
  scenario,
  state,
  busy,
  onAction,
}: {
  scenario: ShellScenario;
  state: ShellState;
  busy: boolean;
  onAction: (action: LabAction) => Promise<LabActionResult | null>;
}) {
  const t = useTranslations("labs.shell");
  const [line, setLine] = useState("");
  const [recall, setRecall] = useState<number | null>(null);
  const [latest, setLatest] = useState<{ index: number; text: string } | null>(null);
  const [edit, setEdit] = useState<ShellEdit | null>(null);
  const [saveProblem, setSaveProblem] = useState<string | null>(null);
  const [offered, setOffered] = useState<string[]>([]);
  const [helping, setHelping] = useState(false);
  const [showPicture, setShowPicture] = useState(true);
  const [showVisuals, setShowVisuals] = useState(true);
  const input = useRef<HTMLInputElement>(null);
  const screen = useRef<HTMLDivElement>(null);
  const commands = state.history.map((entry) => entry.command).filter(Boolean);
  const hasVisuals = scenario.changes || state.history.some((entry) => entry.table);

  useEffect(() => {
    screen.current?.scrollTo?.({ top: screen.current.scrollHeight });
  }, [state.history.length, latest, offered]);

  const wasEditing = useRef(false);
  useEffect(() => {
    if (wasEditing.current && !edit) input.current?.focus();
    wasEditing.current = edit !== null;
  }, [edit]);

  useEffect(() => {
    // The box changes height with the window and the picture; the prompt must stay in sight.
    if (!screen.current || typeof ResizeObserver === "undefined") return;
    const box = screen.current;
    const observer = new ResizeObserver(() => box.scrollTo({ top: box.scrollHeight }));
    observer.observe(box);
    return () => observer.disconnect();
  }, [edit]);

  async function act(action: LabAction) {
    const result = await onAction(action);
    if (result?.output.text !== undefined)
      setLatest({ index: (result.attempt.state as ShellState).history.length - 1, text: result.output.text });
    return result;
  }

  async function run() {
    const command = line.trim();
    if (!command || busy) return;
    type("");
    const result = await act({ type: "command", command });
    if (result?.output.edit) {
      setSaveProblem(null);
      setEdit(result.output.edit);
    } else input.current?.focus();
  }

  function type(next: string) {
    setLine(next);
    setRecall(null);
    setOffered([]);
  }

  function onKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    if (event.key === "Enter") {
      event.preventDefault();
      void run();
    } else if (event.key === "Tab" && !event.shiftKey && !event.ctrlKey && !event.altKey) {
      const candidates = completions(line, scenario, state);
      const next = complete(line, candidates);
      // Nothing left to complete: Tab leaves the field as it does everywhere else.
      if (!candidates.length || (next === line && offered.length)) return setOffered([]);
      event.preventDefault();
      setLine(next);
      setOffered(candidates.length > 1 ? candidates : []);
    } else if (event.key === "ArrowUp" && commands.length) {
      event.preventDefault();
      const next = recall === null ? commands.length - 1 : Math.max(0, recall - 1);
      setRecall(next);
      setLine(commands[next]);
    } else if (event.key === "ArrowDown" && recall !== null) {
      event.preventDefault();
      const next = recall + 1;
      setRecall(next >= commands.length ? null : next);
      setLine(next >= commands.length ? "" : commands[next]);
    }
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-3">
      {scenario.toolbox?.length || state.picture || hasVisuals ? (
        <div className="flex flex-wrap items-center gap-2">
          {scenario.toolbox?.length ? (
            <Button variant="secondary" size="sm" disabled={edit !== null} onClick={() => setHelping(true)}>
              <Compass aria-hidden />
              {t("helper.open")}
            </Button>
          ) : null}
          <span className="ml-auto flex flex-wrap gap-2">
            {state.picture ? (
              <Button variant="ghost" size="sm" aria-pressed={showPicture} onClick={() => setShowPicture(!showPicture)}>
                <BlockIcon id={showPicture ? "eye" : "eye-off"} />
                {t("picture.toggle")}
              </Button>
            ) : null}
            {hasVisuals ? (
              <Button variant="ghost" size="sm" aria-pressed={showVisuals} onClick={() => setShowVisuals(!showVisuals)}>
                <BlockIcon id={showVisuals ? "eye" : "eye-off"} />
                {t("visualsToggle")}
              </Button>
            ) : null}
          </span>
        </div>
      ) : null}

      {state.picture || state.known ? (
        <div className="flex flex-col gap-1.5">
          {state.picture && showPicture ? <SystemPicture picture={state.picture} /> : null}
          {state.known ? (
            <details suppressHydrationWarning className="text-sm">
              <summary className="w-fit text-ink underline decoration-rule-2 underline-offset-4">
                {t("known", { count: state.known.length })}
              </summary>
              <ul className="mt-1.5 flex max-h-32 list-disc flex-col gap-0.5 overflow-y-auto pl-5">
                {state.known.map((fact) => (
                  <li key={fact}>{fact}</li>
                ))}
              </ul>
            </details>
          ) : null}
        </div>
      ) : null}

      <section
        aria-label={t("label", { host: scenario.hostname })}
        className="flex min-h-0 flex-col overflow-hidden rounded-card border border-rule bg-paper-3 focus-within:border-accent focus-within:ring-2 focus-within:ring-accent/30 lg:flex-1"
      >
        <div className="flex items-center justify-between gap-3 border-b border-rule px-4 py-2 text-sm">
          <span className="measured text-ink">
            {scenario.user}@{scenario.hostname}
          </span>
          <span>{t(scenario.changes ? "practice" : "readOnly")}</span>
        </div>
        {edit ? (
          <FileEditor
            edit={edit}
            busy={busy}
            problem={saveProblem}
            onClose={() => setEdit(null)}
            onSave={async (text) => {
              const result = await act({ type: "write", path: edit.path, text, sudo: edit.sudo });
              if (result?.output.error) setSaveProblem(result.output.text ?? null);
              else if (result) setEdit(null);
            }}
          />
        ) : (
          <div
            ref={screen}
            onClick={() => {
              // A click that selected text is for copying it.
              if (!window.getSelection()?.toString()) input.current?.focus();
            }}
            className="measured relative h-[26rem] overflow-y-auto px-4 py-3 text-[0.8125rem] leading-relaxed text-ink lg:h-auto lg:min-h-0 lg:flex-1"
          >
            <p className="text-muted">{t("welcome")}</p>
            {/* The log role sits on a wrapper: on the <ol> itself it would strip the list semantics from its items. */}
            <div role="log" aria-label={t("transcript")} aria-live="polite">
              <ol className="flex flex-col gap-1">
                {state.history.map((entry, index) => (
                  <TranscriptEntry
                    key={index}
                    entry={latest?.index === index ? { ...entry, output: latest.text } : entry}
                    visual={showVisuals}
                  />
                ))}
              </ol>
            </div>
            {offered.length ? (
              <p role="status" className="mt-1 text-muted [overflow-wrap:anywhere]">
                {t("completions", { list: offered.join("  ") })}
              </p>
            ) : null}
            <div className="mt-1 flex items-center gap-2">
              <label htmlFor="lab-command" className="shrink-0 text-ink">
                <span className="sr-only">{t("command")} </span>
                {state.prompt}
              </label>
              <input
                id="lab-command"
                ref={input}
                value={line}
                onChange={(event) => type(event.target.value)}
                onKeyDown={onKeyDown}
                maxLength={500}
                autoComplete="off"
                autoCapitalize="off"
                spellCheck={false}
                aria-busy={busy}
                aria-describedby="lab-command-keys"
                className="min-w-0 flex-1 bg-transparent text-ink caret-[var(--color-accent)] outline-none"
              />
            </div>
          </div>
        )}
        <p id="lab-command-keys" className="border-t border-rule px-4 py-1.5 text-xs">
          {t("keys")}
        </p>
      </section>

      {scenario.toolbox?.length ? (
        <CommandHelper
          open={helping}
          toolbox={scenario.toolbox}
          onClose={() => setHelping(false)}
          onUse={(command) => {
            setHelping(false);
            type(command);
            requestAnimationFrame(() => {
              const field = input.current;
              field?.focus();
              // The first <part> to fill in is selected, ready to be typed over.
              const gap = /<[^>]+>/.exec(command);
              if (gap) field?.setSelectionRange(gap.index, gap.index + gap[0].length);
            });
          }}
        />
      ) : null}
    </div>
  );
}

/** One command and what it printed: as text, or drawn, with what it did to the system underneath. */
function TranscriptEntry({ entry, visual }: { entry: ShellEntry; visual: boolean }) {
  const t = useTranslations("labs.shell");
  const [asText, setAsText] = useState(false);
  const drawn = visual && entry.table && !asText;

  return (
    <li className="flex flex-col">
      <span className="[overflow-wrap:anywhere]">
        <span aria-hidden className="text-accent">
          $&nbsp;
        </span>
        <ShellCode code={entry.command} language="bash" />
      </span>
      {drawn ? (
        <OutputVisual table={entry.table!} />
      ) : entry.output ? (
        <pre className={cn("whitespace-pre-wrap [overflow-wrap:anywhere]", entry.error && "text-bad")}>{entry.output}</pre>
      ) : null}
      {visual && entry.table ? (
        <button
          type="button"
          onClick={() => setAsText(!asText)}
          className="w-fit py-0.5 font-sans text-xs text-ink underline decoration-rule-2 underline-offset-4"
        >
          {asText ? t(entry.table.as === "chart" ? "asChart" : "asTable") : t("asText")}
        </button>
      ) : null}
      {visual && entry.stages && !entry.error ? <PipeStages stages={entry.stages} /> : null}
      {entry.consequence ? (
        <p
          className={cn(
            "my-1 flex w-fit items-start gap-2 rounded-control border px-2.5 py-1 font-sans text-sm text-ink",
            entry.harm ? "border-attn bg-attn-soft" : "border-rule-2 bg-paper-2",
          )}
        >
          <BlockIcon
            id={entry.harm ? "warning" : "info"}
            className={cn("mt-0.5 size-4", entry.harm ? "text-attn" : "text-muted")}
          />
          <span>
            <span className="font-medium">{t(entry.harm ? "harm" : "effect")}</span> {entry.consequence}
          </span>
        </p>
      ) : null}
    </li>
  );
}
