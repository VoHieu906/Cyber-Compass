"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import { useEffect, useRef, useState } from "react";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { useIssueText } from "@/lib/api/use-issue-text";
import { bulkLessons } from "../api";
import {
  BULK_ACTIONS,
  disabledReason,
  hiddenCount,
  needsConfirm,
  plan,
  runBulk,
  selectedRows,
  without,
  type BulkAction,
  type BulkOutcome,
  type Plan,
  type ItemError,
  type RowSnap,
  type Selection,
} from "../bulk";

type Run = { action: BulkAction; done: number; total: number } | null;
/** What the admin was shown: frozen when the dialog opens, so a refetch cannot change what a click confirms. */
type Confirming = { action: BulkAction } & Plan;

/** The state of a bulk action on the lessons list: what is being confirmed, the progress, the last result (D103). */
export function useBulk(selection: Selection, setSelection: (next: (s: Selection) => Selection) => void, visible: readonly RowSnap[]) {
  const queryClient = useQueryClient();
  const [confirming, setConfirming] = useState<Confirming | null>(null);
  const [run, setRun] = useState<Run>(null);
  const [outcome, setOutcome] = useState<BulkOutcome | null>(null);

  const rows = selectedRows(selection);
  const hidden = hiddenCount(selection, visible);

  async function execute(action: BulkAction, list: readonly RowSnap[]) {
    setConfirming(null);
    setOutcome(null);
    setRun({ action, done: 0, total: list.length });
    const result = await runBulk(action, list, bulkLessons, (done, total) => setRun({ action, done, total }));
    setSelection((s) => without(s, result.succeeded.map((r) => r.id)));
    setOutcome(result);
    setRun(null);
    void queryClient.invalidateQueries({ queryKey: ["admin"] });
  }

  return {
    rows,
    hidden,
    running: run,
    confirming,
    outcome,
    dismiss: () => setOutcome(null),
    start(action: BulkAction) {
      const { run: list } = plan(action, rows);
      if (list.length === 0 || run) return;
      if (needsConfirm(action, list.length)) setConfirming({ action, ...plan(action, rows) });
      else void execute(action, list);
    },
    cancel: () => setConfirming(null),
    confirm: () => confirming && void execute(confirming.action, confirming.run),
  };
}
export type Bulk = ReturnType<typeof useBulk>;

export function BulkBar({ bulk, onClear }: { bulk: Bulk; onClear: () => void }) {
  const t = useTranslations("content.bulk");
  const reasonsId = "bulk-reasons";
  const barRef = useRef<HTMLElement>(null);
  const shown = bulk.rows.length > 0;
  // WCAG 2.4.11: whatever takes focus scrolls clear of the sticky bar. The bar's height (it wraps on a phone)
  // plus its offset becomes the page's scroll-padding-bottom while it is showing.
  useEffect(() => {
    const bar = barRef.current;
    if (!shown || !bar) return;
    const root = document.documentElement;
    const apply = () => (root.style.scrollPaddingBottom = `${bar.offsetHeight + 32}px`);
    apply();
    const observer = new ResizeObserver(apply);
    observer.observe(bar);
    return () => {
      observer.disconnect();
      root.style.scrollPaddingBottom = "";
    };
  }, [shown]);
  if (!shown) return null;
  const busy = bulk.running !== null;
  return (
    <section
      ref={barRef}
      aria-label={t("region")}
      className="panel sticky bottom-4 z-30 flex flex-wrap items-center gap-x-4 gap-y-2 p-3 shadow-[var(--shadow-overlay)]"
    >
      <p role="status" aria-live="polite" className="mr-auto text-sm text-ink">
        {busy && bulk.running
          ? t(`progress.${bulk.running.action}`, { done: bulk.running.done, total: bulk.running.total })
          : t("selected", { count: bulk.rows.length })}
        {!busy && bulk.hidden > 0 ? <span className="text-muted"> · {t("hidden", { count: bulk.hidden })}</span> : null}
      </p>
      <div className="flex flex-wrap items-center gap-2">
        {BULK_ACTIONS.map((action) => {
          const why = disabledReason(action, bulk.rows);
          return (
            <Button
              key={action}
              size="sm"
              variant={action === "publish" ? "primary" : action === "archive" ? "secondary" : "danger"}
              disabled={busy || why !== null}
              title={why ? t(`disabled.${why}`) : undefined}
              aria-describedby={why ? `${reasonsId}-${action}` : undefined}
              onClick={() => bulk.start(action)}
            >
              {t(`actions.${action}`)}
            </Button>
          );
        })}
        <Button size="sm" variant="ghost" disabled={busy} onClick={onClear}>
          {t("clear")}
        </Button>
      </div>
      {BULK_ACTIONS.map((action) => {
        const why = disabledReason(action, bulk.rows);
        return why ? (
          <span key={action} id={`${reasonsId}-${action}`} className="sr-only">
            {t(`disabled.${why}`)}
          </span>
        ) : null;
      })}
    </section>
  );
}

/** The confirmation: every selected title, what is skipped and why, and how many the filters hide. */
export function BulkDialog({ bulk }: { bulk: Bulk }) {
  const t = useTranslations("content.bulk");
  const tCommon = useTranslations("common");
  const action = bulk.confirming?.action ?? null;
  const { run, skipped } = bulk.confirming ?? { run: [], skipped: [] };
  const archived = action === "publish" ? run.filter((r) => r.status === "archived").length : 0;
  const destructive = action === "delete" || action === "discard_draft";
  return (
    <Dialog
      open={action !== null}
      onClose={bulk.cancel}
      title={action ? t(`title.${action}`, { count: run.length }) : ""}
      description={action ? t(`body.${action}`) : undefined}
      closeLabel={tCommon("close")}
    >
      {action ? (
        <div className="flex flex-col gap-4">
          <ul aria-label={t("listLabel")} className="max-h-56 list-disc overflow-auto rounded-control border border-rule bg-paper p-3 pl-7 text-sm text-ink">
            {run.map((r) => (
              <li key={r.id}>{r.title}</li>
            ))}
          </ul>
          {skipped.length > 0 ? (
            <div className="text-sm">
              <p className="font-medium text-ink">{t("skippedHeading", { count: skipped.length })}</p>
              <ul className="mt-1 max-h-32 list-disc overflow-auto pl-5">
                {skipped.map(({ row, reason }) => (
                  <li key={row.id}>{t("skippedItem", { title: row.title, reason: t(`skip.${reason}`) })}</li>
                ))}
              </ul>
            </div>
          ) : null}
          {archived > 0 ? <p className="text-sm">{t("archivedNote", { count: archived })}</p> : null}
          {bulk.hidden > 0 ? <p className="text-sm">{t("hiddenNote", { count: bulk.hidden })}</p> : null}
          <div className="flex flex-wrap justify-end gap-2">
            <Button variant="ghost" onClick={bulk.cancel}>
              {tCommon("cancel")}
            </Button>
            <Button variant={destructive ? "danger" : "primary"} onClick={bulk.confirm}>
              {t(`confirm.${action}`, { count: run.length })}
            </Button>
          </div>
        </div>
      ) : null}
    </Dialog>
  );
}

/** Why the server refused one lesson, in the UI language. */
export function useItemErrorText() {
  const t = useTranslations("content.bulk");
  const { text } = useIssueText();
  return (error: ItemError, action: BulkAction = "publish"): string => {
    if (error.code === "conflict") return t(action === "delete" ? "reason.conflict_delete" : "reason.conflict_publish");
    if (error.code === "validation_failed" && error.issues?.[0]) return t("reason.validation_failed", { detail: text(error.issues[0]) });
    return t.has(`reason.${error.code}`) ? t(`reason.${error.code}`) : error.message || t("reason.unknown");
  };
}

/** "4 published, 1 failed" and, under it, each failure with its reason. The failed rows stay selected. */
export function BulkResult({ outcome: o, onDismiss }: { outcome: BulkOutcome | null; onDismiss: () => void }) {
  const t = useTranslations("content.bulk");
  const reasonOf = useItemErrorText();
  const ref = useRef<HTMLDivElement>(null);
  // A live region: move focus to the summary so a keyboard user lands on it, not on a vanished button.
  useEffect(() => {
    if (o) ref.current?.focus();
  }, [o]);
  if (!o) return null;

  const stop = o.stoppedBy ? (t.has(`stop.${o.stoppedBy.status}`) ? t(`stop.${o.stoppedBy.status}`) : t("stop.other")) : null;

  const parts = [
    o.succeeded.length > 0 ? t(`result.${o.action}`, { count: o.succeeded.length }) : null,
    o.failed.length > 0 ? t("result.failed", { count: o.failed.length }) : null,
  ].filter(Boolean);

  return (
    <div
      ref={ref}
      tabIndex={-1}
      role="status"
      aria-live="polite"
      aria-label={t("result.region")}
      className="panel flex flex-col gap-2 p-4 text-sm outline-none focus-visible:outline-2 focus-visible:outline-focus"
    >
      <div className="flex items-start justify-between gap-3">
        <p className="font-medium text-ink">{parts.length > 0 ? parts.join(", ") : t("result.nothing")}</p>
        <Button size="sm" variant="ghost" onClick={onDismiss}>
          {t("result.dismiss")}
        </Button>
      </div>
      {o.failed.length > 0 ? (
        <ul className="list-disc pl-5">
          {o.failed.map(({ row, error }) => (
            <li key={row.id}>{t("result.failure", { title: row.title, reason: reasonOf(error, o.action) })}</li>
          ))}
        </ul>
      ) : null}
      {stop ? <p className="text-ink">{t("result.stopped", { reason: stop })}</p> : null}
      {o.notAttempted.length > 0 ? (
        <>
          <p>{t("result.notAttempted", { count: o.notAttempted.length })}</p>
          <ul className="list-disc pl-5">
            {o.notAttempted.map((r) => (
              <li key={r.id}>{r.title}</li>
            ))}
          </ul>
        </>
      ) : null}
    </div>
  );
}
