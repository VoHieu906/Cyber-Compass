"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { useErrorMessage } from "@/features/auth/use-error-message";
import { ApiError, type Issue } from "@/lib/api/client";
import { useIssueText } from "@/lib/api/use-issue-text";
import { fetchPublication, publishWithLessons } from "../api";
import type { AdminCourse, Publication, PublicationRun } from "../types";
import { useItemErrorText } from "./bulk-ui";

type PendingLesson = Publication["lessons"][number];
/** What was confirmed, so "Continue" sends the same lessons, and how many are published so far. */
type Confirmed = { lessons: PendingLesson[]; onlyReady: boolean };
type Outcome = { confirmed: Confirmed; run: PublicationRun; publishedSoFar: number };

const isReady = (lesson: PendingLesson) => !lesson.error;

/** "Publish course and lessons" (F30, D116): what would happen, the confirmation, then the result per lesson. */
export function PublishCourseDialog({ course, onClose }: { course: AdminCourse; onClose: () => void }) {
  const t = useTranslations("content.courses.publication");
  const tCommon = useTranslations("common");
  const errorMessage = useErrorMessage();
  const queryClient = useQueryClient();
  // Outside the "admin" keys and never refetched on its own: a click confirms exactly what is shown.
  const preview = useQuery({
    queryKey: ["course-publication", course.id],
    queryFn: ({ signal }) => fetchPublication(course.id, signal),
    staleTime: Infinity,
    gcTime: 0,
    retry: false,
  });
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  const publish = useMutation({
    mutationFn: ({ lessons, onlyReady }: Confirmed) => publishWithLessons(course.id, lessons, onlyReady),
    onSuccess: (run, confirmed) =>
      setOutcome((previous) => ({ confirmed, run, publishedSoFar: (previous?.publishedSoFar ?? 0) + run.published })),
    onError: (error) => {
      if (isOutOfDate(error)) checkAgain(false);
    },
    onSettled: () => void queryClient.invalidateQueries({ queryKey: ["admin"] }),
  });

  const body = useRef<HTMLDivElement>(null);
  function checkAgain(clearError = true) {
    body.current?.focus(); // the button that was pressed goes away
    setOutcome(null);
    if (clearError) publish.reset();
    void preview.refetch();
  }

  const failure = publish.error;
  const outOfDate = isOutOfDate(failure);
  const answered = failure instanceof ApiError && failure.status > 0 && failure.status < 500;

  return (
    <Dialog
      open
      onClose={onClose}
      locked={publish.isPending}
      title={t("title", { course: course.title })}
      description={course.is_published ? t("bodyLive") : t("body")}
      closeLabel={tCommon("close")}
      className="w-[min(40rem,calc(100vw-2*var(--gutter)))]"
    >
      <div
        ref={body}
        tabIndex={-1}
        className="flex flex-col gap-4 outline-none focus-visible:outline-2 focus-visible:outline-focus"
      >
        {failure ? (
          <Alert tone={outOfDate ? "warning" : "error"}>
            {outOfDate ? t("changed") : answered ? errorMessage(failure) : t("noAnswer")}
          </Alert>
        ) : null}
        {outcome ? (
          <Result
            outcome={outcome}
            pending={publish.isPending}
            onContinue={() => publish.mutate(outcome.confirmed)}
            onCheckAgain={() => checkAgain()}
            onClose={onClose}
          />
        ) : preview.isFetching ? null : preview.isError || (failure && !answered) ? (
          <>
            {preview.isError ? <Alert tone="error">{t("checkFailed")}</Alert> : null}
            <div className="flex flex-wrap justify-end gap-2">
              <Button variant="ghost" onClick={onClose}>
                {t("close")}
              </Button>
              <Button onClick={() => checkAgain()}>{t("checkAgain")}</Button>
            </div>
          </>
        ) : preview.data ? (
          <Confirmation
            plan={preview.data}
            pending={publish.isPending}
            onCancel={onClose}
            onCheckAgain={() => checkAgain()}
            onConfirm={(onlyReady) => publish.mutate({ lessons: preview.data.lessons, onlyReady })}
          />
        ) : null}
        <p role="status" className="text-sm">
          {publish.isPending ? t("publishing") : !outcome && preview.isFetching ? t("checking") : ""}
        </p>
      </div>
    </Dialog>
  );
}

/** The server compared the confirmation with the lessons and refused: they changed since they were shown. */
function isOutOfDate(error: unknown): boolean {
  return (
    error instanceof ApiError &&
    (error.code === "course_changed" || error.issues.some((issue) => issue.code === "lessons_not_ready"))
  );
}

function Confirmation({
  plan,
  pending,
  onCancel,
  onCheckAgain,
  onConfirm,
}: {
  plan: Publication;
  pending: boolean;
  onCancel: () => void;
  onCheckAgain: () => void;
  onConfirm: (onlyReady: boolean) => void;
}) {
  const t = useTranslations("content.courses.publication");
  const tCommon = useTranslations("common");
  const ready = plan.lessons.filter(isReady);
  const blocked = plan.lessons.filter((lesson) => !isReady(lesson));
  const broken = plan.lessons.filter((lesson) => lesson.broken_count > 0);
  const newLessons = plan.lessons.filter((lesson) => lesson.state === "new");
  const canPublish = ready.length > 0 || blocked.length === 0;
  const neverLive = plan.lessons.length === 0 && plan.up_to_date === 0;
  const nothing = !neverLive && plan.lessons.length === 0 && plan.is_published && plan.waiting === 0;

  const counts = [
    ["new", newLessons.length],
    ["changed", plan.lessons.length - newLessons.length],
    ["upToDate", plan.up_to_date],
    ["archived", plan.archived],
  ] as const;

  return (
    <>
      <dl className="grid grid-cols-2 gap-x-4 gap-y-3 sm:grid-cols-4">
        {counts.map(([name, count]) => (
          <div key={name} className="flex flex-col-reverse justify-end">
            <dt className="text-xs">{t(`counts.${name}`)}</dt>
            <dd className="text-[length:var(--text-lg)] font-medium text-ink tabular-nums">{count}</dd>
          </div>
        ))}
      </dl>
      {blocked.length > 0 ? (
        <Alert tone="error">
          <p className="font-medium">{t("blocked", { count: blocked.length })}</p>
          <ul className="mt-1 flex max-h-48 list-disc flex-col gap-1.5 overflow-auto pl-5">
            {blocked.map((lesson) => (
              <li key={lesson.id}>
                <LessonLink lesson={lesson} />
                <Reasons lesson={lesson} />
              </li>
            ))}
          </ul>
          <p className="mt-2">{t("blockedHint")}</p>
        </Alert>
      ) : null}
      {broken.length > 0 ? (
        <Alert tone="warning">
          <p>{t("broken", { count: broken.length })}</p>
          <ul className="mt-1 max-h-32 list-disc overflow-auto pl-5">
            {broken.map((lesson) => (
              <li key={lesson.id}>
                <LessonLink lesson={lesson} />
              </li>
            ))}
          </ul>
        </Alert>
      ) : null}
      {ready.length > 0 ? (
        <div className="flex flex-col gap-1.5 text-sm">
          <p className="font-medium text-ink">{t("ready", { count: ready.length })}</p>
          <ul
            tabIndex={0}
            aria-label={t("ready", { count: ready.length })}
            className="max-h-56 overflow-auto rounded-control border border-rule bg-paper px-3 py-1"
          >
            {ready.map((lesson) => (
              <li key={lesson.id} className="flex items-baseline justify-between gap-3 py-1">
                <span className="text-ink">{lesson.title}</span>
                <span className="shrink-0 text-xs">{t(`state.${lesson.state}`)}</span>
              </li>
            ))}
          </ul>
        </div>
      ) : null}
      {nothing ? <p className="text-sm text-ink">{t("nothing")}</p> : null}
      {neverLive ? <p className="text-sm text-ink">{t("noneReady")}</p> : null}
      {plan.waiting > 0 ? <p className="text-sm">{t("waiting", { count: plan.waiting })}</p> : null}
      {canPublish && plan.to_announce > 0 ? <p className="text-sm">{t("notify", { count: plan.to_announce })}</p> : null}
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="ghost" onClick={onCancel} disabled={pending}>
          {nothing || neverLive ? t("close") : tCommon("cancel")}
        </Button>
        {blocked.length > 0 ? (
          <>
            {ready.length > 0 ? (
              <Button variant="secondary" loading={pending} onClick={() => onConfirm(true)}>
                {t("onlyReady", { count: ready.length })}
              </Button>
            ) : null}
            <Button onClick={onCheckAgain} disabled={pending}>
              {t("checkAgain")}
            </Button>
          </>
        ) : nothing || neverLive ? null : (
          <Button loading={pending} onClick={() => onConfirm(false)}>
            {t(plan.is_published ? "confirmLive" : "confirm", { count: ready.length })}
          </Button>
        )}
      </div>
    </>
  );
}

function LessonLink({ lesson }: { lesson: PendingLesson }) {
  return (
    <Link href={`/admin/lessons/${lesson.id}`} className="font-medium text-ink underline underline-offset-4">
      {lesson.title}
    </Link>
  );
}

function Reasons({ lesson }: { lesson: PendingLesson }) {
  const t = useTranslations("content.courses.publication");
  const { text } = useIssueText();
  const errorText = useItemErrorText();
  if (!lesson.error) return null;
  const { issues } = lesson.error;
  if (!issues?.length) return <p>{errorText(lesson.error)}</p>;
  const where = (issue: Issue) => {
    const [field, index] = issue.path.split(".");
    if (field === "sections" && index !== undefined) return t("where.block", { number: Number(index) + 1 });
    return t.has(`where.${field}`) ? t(`where.${field}`) : field;
  };
  return (
    <ul>
      {issues.map((issue, index) => (
        <li key={index}>{t("reason", { where: where(issue), text: text(issue) })}</li>
      ))}
    </ul>
  );
}

function Result({
  outcome: { confirmed, run, publishedSoFar },
  pending,
  onContinue,
  onCheckAgain,
  onClose,
}: {
  outcome: Outcome;
  pending: boolean;
  onContinue: () => void;
  onCheckAgain: () => void;
  onClose: () => void;
}) {
  const t = useTranslations("content.courses.publication");
  const errorText = useItemErrorText();
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    ref.current?.focus();
  }, [run]);

  const total = confirmed.lessons.filter(isReady).length;
  const titleOf = new Map(confirmed.lessons.map((lesson) => [lesson.id, lesson.title]));
  const missed = run.results.filter((result) => result.error?.code === "not_attempted");
  const failed = run.results.filter((result) => result.error && result.error.code !== "not_attempted");

  return (
    <>
      <div
        ref={ref}
        tabIndex={-1}
        role="region"
        aria-label={t("result.region")}
        className="flex flex-col gap-3 text-sm outline-none focus-visible:outline-2 focus-visible:outline-focus"
      >
        <Alert tone={run.finished ? "success" : "warning"}>
          <p className="font-medium">
            {run.finished
              ? t("result.done", { count: publishedSoFar })
              : t("result.partial", { done: publishedSoFar, total })}
          </p>
          <p>
            {run.finished
              ? t("result.announced", { count: run.announced })
              : `${run.is_published ? "" : `${t("result.hidden")} `}${t("result.waiting", { count: run.waiting })}`}
          </p>
        </Alert>
        {failed.length > 0 ? (
          <div>
            <p className="font-medium text-ink">{t("result.failed", { count: failed.length })}</p>
            <ul className="max-h-40 list-disc overflow-auto pl-5">
              {failed.map(({ id, error }) => (
                <li key={id}>{t("reason", { where: titleOf.get(id) ?? id, text: error ? errorText(error) : "" })}</li>
              ))}
            </ul>
          </div>
        ) : null}
        {missed.length > 0 ? (
          <div>
            <p className="font-medium text-ink">{t("result.left", { count: missed.length })}</p>
            <ul className="max-h-40 list-disc overflow-auto pl-5">
              {missed.map(({ id }) => (
                <li key={id}>{titleOf.get(id)}</li>
              ))}
            </ul>
          </div>
        ) : null}
      </div>
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant={run.finished ? "primary" : "ghost"} onClick={onClose} disabled={pending}>
          {t("close")}
        </Button>
        {run.finished ? null : failed.length > 0 ? (
          <Button onClick={onCheckAgain} disabled={pending}>
            {t("checkAgain")}
          </Button>
        ) : (
          <Button loading={pending} onClick={onContinue}>
            {t("continue")}
          </Button>
        )}
      </div>
    </>
  );
}
