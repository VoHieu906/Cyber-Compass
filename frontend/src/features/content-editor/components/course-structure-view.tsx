"use client";

import { BookOpen, BookUp, Check, Eye, EyeOff, FileDown, FileText, FileUp, Pencil, Plus, SquarePen, X } from "lucide-react";
import { useTranslations } from "next-intl";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { useId, useState } from "react";
import { Alert } from "@/components/ui/alert";
import { Button, buttonVariants } from "@/components/ui/button";
import { controlClasses } from "@/components/ui/input";
import { useErrorMessage } from "@/features/auth/use-error-message";
import { aiGuideUrl, chapterOverviewUrl, courseOverviewUrl } from "@/features/content-packages/api";
import { ExportDialog } from "@/features/content-packages/components/export-dialog";
import { ImportDialog } from "@/features/content-packages/components/import-dialog";
import { moveItem } from "../editor-state";
import {
  useAdminCourses,
  useCourseMeta,
  useCreateChapter,
  useRenameChapter,
  useReorderChapters,
  useReorderLessons,
  useSetCoursePublished,
} from "../hooks";
import type { AdminCourse } from "../types";
import { CourseFormDialog } from "./course-form";
import { CourseGraphPanel } from "./course-graph-panel";
import { ConfirmDialog } from "./document-editor";
import { BrokenChip, LessonStatusBadge, UnpublishedChip } from "./labels";
import { RowControls } from "./list-editors";
import { PublishCourseDialog } from "./publish-course-dialog";

/**
 * A course's chapters and lessons in learner order. Order and chapter names apply at once
 * (they are structure, not drafted content), and each change is in the audit log.
 */
export function CourseStructureView() {
  const t = useTranslations("content.courses");
  const tPackages = useTranslations("content.packages");
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const courses = useAdminCourses();
  const selectId = useId();

  const queryClient = useQueryClient();
  // An applied package changes the structure, the details and the map: refetch all of them.
  const refreshAll = () => void queryClient.invalidateQueries({ queryKey: ["admin"] });
  const [dialog, setDialog] = useState<"new" | "import" | null>(null);

  if (courses.isError) return <Alert tone="error">{t("loadError")}</Alert>;
  if (!courses.data) return <div aria-hidden className="h-96 rounded-card bg-paper-3" />;

  const wanted = Number(params.get("course"));
  const course = courses.data.find((c) => c.id === wanted) ?? courses.data[0];

  return (
    <div className="flex flex-col gap-6">
      <h1 className="text-[length:var(--text-2xl)]">{t("title")}</h1>
      <p className="max-w-[44rem] text-sm">{t("intro")}</p>
      <div className="flex flex-wrap items-center gap-2">
        <Button size="sm" onClick={() => setDialog("new")}>
          <Plus aria-hidden />
          {t("new")}
        </Button>
        <Button variant="secondary" size="sm" onClick={() => setDialog("import")}>
          <FileUp aria-hidden />
          {tPackages("importButton")}
        </Button>
      </div>
      {dialog === "new" ? (
        <CourseFormDialog
          open
          onClose={() => setDialog(null)}
          onSaved={(saved) => router.replace(`${pathname}?course=${saved.id}`, { scroll: false })}
        />
      ) : null}
      <ImportDialog open={dialog === "import"} onClose={() => setDialog(null)} onApplied={refreshAll} />
      {courses.data.length === 0 ? <p className="text-sm">{t("none")}</p> : null}
      {courses.data.length > 0 ? <div className="flex flex-col gap-1.5">
        <label htmlFor={selectId} className="text-sm font-medium text-ink">
          {t("course")}
        </label>
        <select
          id={selectId}
          className={controlClasses(false, "sm:max-w-[24rem]")}
          value={course?.id ?? ""}
          onChange={(e) => router.replace(`${pathname}?course=${e.target.value}`, { scroll: false })}
        >
          {courses.data.map((c) => (
            <option key={c.id} value={c.id}>
              {c.title}
            </option>
          ))}
        </select>
      </div> : null}
      {course ? <CourseDetails key={`details-${course.id}`} course={course} /> : null}
      {course ? (
        <CoursePackages key={`packages-${course.id}`} course={course} onApplied={refreshAll} />
      ) : null}
      {course ? <CourseOutline key={course.id} course={course} /> : null}
    </div>
  );
}

/** The course's own details: edit them, and publish or unpublish it (unpublishing keeps learners' data). */
function CourseDetails({ course }: { course: AdminCourse }) {
  const t = useTranslations("content.courses");
  const errorMessage = useErrorMessage();
  const meta = useCourseMeta(course.id);
  const publish = useSetCoursePublished(course.id);
  const [editing, setEditing] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const [publishingAll, setPublishingAll] = useState(false);
  const next = !course.is_published;

  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-2">
        <Button variant="secondary" size="sm" disabled={!meta.data} onClick={() => setEditing(true)}>
          <SquarePen aria-hidden />
          {t("edit")}
        </Button>
        <Button variant="secondary" size="sm" onClick={() => setConfirming(true)}>
          {next ? <Eye aria-hidden /> : <EyeOff aria-hidden />}
          {next ? t("publish.action") : t("unpublish.action")}
        </Button>
        <Button size="sm" onClick={() => setPublishingAll(true)}>
          <BookUp aria-hidden />
          {t("publication.action")}
        </Button>
      </div>
      {publishingAll ? <PublishCourseDialog course={course} onClose={() => setPublishingAll(false)} /> : null}
      {publish.isError && !confirming ? <Alert tone="error">{errorMessage(publish.error)}</Alert> : null}
      {editing && meta.data ? (
        <CourseFormDialog open onClose={() => setEditing(false)} course={meta.data} />
      ) : null}
      <ConfirmDialog
        open={confirming}
        onClose={() => {
          setConfirming(false);
          publish.reset();
        }}
        title={next ? t("publish.title") : t("unpublish.title")}
        body={next ? t("publish.body") : t("unpublish.body")}
        action={next ? t("publish.action") : t("unpublish.action")}
        danger={!next}
        pending={publish.isPending}
        onConfirm={() => publish.mutate(next, { onSuccess: () => setConfirming(false) })}
      />
      {confirming && publish.isError ? <Alert tone="error">{errorMessage(publish.error)}</Alert> : null}
    </div>
  );
}

function CourseOutline({ course }: { course: AdminCourse }) {
  const t = useTranslations("content.courses");
  const tPackages = useTranslations("content.packages");
  const errorMessage = useErrorMessage();
  const reorderChapters = useReorderChapters();
  const reorderLessons = useReorderLessons();
  const createChapter = useCreateChapter();
  const [newTitle, setNewTitle] = useState("");
  const newId = useId();
  const failed = [reorderChapters, reorderLessons, createChapter].find((m) => m.isError);
  const pending = reorderChapters.isPending || reorderLessons.isPending;

  return (
    <div className="flex flex-col gap-5" aria-busy={pending}>
      {failed ? <Alert tone="error">{errorMessage(failed.error)}</Alert> : null}
      {!course.is_published ? <Alert tone="info">{t("courseHidden")}</Alert> : null}
      {course.broken_count > 0 ? (
        <Alert tone="warning">
          {t("courseBroken", { count: course.broken_count })}{" "}
          <Link href={`/admin/lessons?course=${course.id}&broken=1`} className="font-medium underline underline-offset-4">
            {t("courseBrokenLink")}
          </Link>
        </Alert>
      ) : null}
      <ol className="flex flex-col gap-4">
        {course.chapters.map((chapter, ci) => (
          <li key={chapter.id} className="panel flex flex-col">
            <div className="flex flex-wrap items-center justify-between gap-3 border-b border-rule px-4 py-3 sm:px-5">
              <div className="flex min-w-0 flex-wrap items-center gap-2">
                <ChapterTitle chapterId={chapter.id} position={chapter.position} title={chapter.title} />
                {chapter.broken_count > 0 ? <BrokenChip count={chapter.broken_count} /> : null}
              </div>
              <div className="flex items-center gap-2">
                <a
                  href={chapterOverviewUrl(course.id, ci + 1)}
                  aria-label={tPackages("chapterOverviewOf", { number: ci + 1, title: chapter.title })}
                  className={buttonVariants({ variant: "ghost", size: "sm" })}
                >
                  <FileText aria-hidden />
                  {tPackages("chapterOverview")}
                </a>
                <RowControlsNoRemove
                  index={ci}
                  count={course.chapters.length}
                  label={chapter.title}
                  disabled={pending}
                  onMove={(to) =>
                    reorderChapters.mutate({
                      courseId: course.id,
                      ids: moveItem(
                        course.chapters.map((c) => c.id),
                        ci,
                        to,
                      ),
                    })
                  }
                />
              </div>
            </div>
            {chapter.lessons.length === 0 ? (
              <p className="px-5 py-4 text-sm">{t("emptyChapter")}</p>
            ) : (
              <ol>
                {chapter.lessons.map((lesson, li) => (
                  <li
                    key={lesson.id}
                    className="flex flex-wrap items-center justify-between gap-3 border-b border-rule px-4 py-2.5 last:border-b-0 sm:px-5"
                  >
                    <div className="flex min-w-0 items-center gap-3">
                      <span className="measured w-5 shrink-0 text-right text-xs text-muted">{li + 1}</span>
                      <Link
                        href={`/admin/lessons/${lesson.id}`}
                        className="truncate text-sm font-medium text-ink underline-offset-4 hover:underline"
                      >
                        {lesson.title}
                      </Link>
                      <LessonStatusBadge status={lesson.status} />
                      {lesson.has_unpublished_changes ? <UnpublishedChip /> : null}
                      {lesson.broken_count > 0 ? <BrokenChip count={lesson.broken_count} /> : null}
                    </div>
                    <RowControlsNoRemove
                      index={li}
                      count={chapter.lessons.length}
                      label={lesson.title}
                      disabled={pending}
                      onMove={(to) =>
                        reorderLessons.mutate({
                          chapterId: chapter.id,
                          ids: moveItem(
                            chapter.lessons.map((l) => l.id),
                            li,
                            to,
                          ),
                        })
                      }
                    />
                  </li>
                ))}
              </ol>
            )}
          </li>
        ))}
      </ol>
      <form
        className="flex flex-col gap-2 sm:flex-row sm:items-end"
        onSubmit={(e) => {
          e.preventDefault();
          if (!newTitle.trim()) return;
          createChapter.mutate({ courseId: course.id, title: newTitle.trim() }, { onSuccess: () => setNewTitle("") });
        }}
      >
        <div className="flex flex-1 flex-col gap-1.5">
          <label htmlFor={newId} className="text-sm font-medium text-ink">
            {t("newChapter")}
          </label>
          <input
            id={newId}
            value={newTitle}
            maxLength={160}
            onChange={(e) => setNewTitle(e.target.value)}
            className={controlClasses(false)}
          />
        </div>
        <Button type="submit" variant="secondary" loading={createChapter.isPending} disabled={!newTitle.trim()}>
          <Plus aria-hidden />
          {t("addChapter")}
        </Button>
      </form>
      <p className="text-sm text-muted">{t("reorderNote")}</p>
      <section aria-labelledby="course-map-heading" className="panel flex flex-col gap-4 p-4 sm:p-5">
        <div className="flex flex-col gap-1">
          <h2 id="course-map-heading" className="text-[length:var(--text-lg)]">
            {t("map.title")}
          </h2>
          <p className="max-w-[60ch] text-sm">{t("map.intro")}</p>
        </div>
        <CourseGraphPanel courseId={course.id} />
      </section>
    </div>
  );
}

/** Move up/down only: chapters and lessons are never deleted from here. Disabled while a move is saving. */
function RowControlsNoRemove({
  index,
  count,
  label,
  disabled,
  onMove,
}: {
  index: number;
  count: number;
  label: string;
  disabled: boolean;
  onMove: (to: number) => void;
}) {
  return (
    <fieldset disabled={disabled}>
      <RowControls index={index} count={count} label={label} onMove={onMove} />
    </fieldset>
  );
}

function ChapterTitle({ chapterId, position, title }: { chapterId: number; position: number; title: string }) {
  const t = useTranslations("content.courses");
  const rename = useRenameChapter();
  const errorMessage = useErrorMessage();
  const [editing, setEditing] = useState(false);
  const [value, setValue] = useState(title);
  const inputId = useId();

  if (!editing) {
    return (
      <div className="flex min-w-0 items-center gap-2">
        <h2 className="truncate text-base font-medium text-ink">
          <span className="measured mr-2 text-sm text-muted">{position}.</span>
          {title}
        </h2>
        <button
          type="button"
          onClick={() => {
            setValue(title);
            setEditing(true);
          }}
          aria-label={t("rename", { title })}
          className="inline-flex size-8 items-center justify-center rounded-control text-muted hover:bg-paper-3 hover:text-ink active:bg-paper-2 disabled:opacity-50 [&_svg]:size-4"
        >
          <Pencil aria-hidden />
        </button>
      </div>
    );
  }

  return (
    <form
      className="flex min-w-0 flex-1 flex-col gap-1"
      onSubmit={(e) => {
        e.preventDefault();
        rename.mutate({ chapterId, title: value.trim() }, { onSuccess: () => setEditing(false) });
      }}
    >
      <div className="flex items-center gap-2">
        <label htmlFor={inputId} className="sr-only">
          {t("chapterTitle")}
        </label>
        <input
          id={inputId}
          value={value}
          maxLength={160}
          autoFocus
          onChange={(e) => setValue(e.target.value)}
          className={controlClasses(rename.isError, "h-9")}
        />
        <Button
          type="submit"
          size="icon"
          variant="secondary"
          aria-label={t("saveTitle")}
          loading={rename.isPending}
          disabled={!value.trim()}
          className="size-9"
        >
          <Check aria-hidden />
        </Button>
        <Button
          size="icon"
          variant="ghost"
          aria-label={t("cancelRename")}
          onClick={() => setEditing(false)}
          className="size-9"
        >
          <X aria-hidden />
        </Button>
      </div>
      {rename.isError ? <p className="text-sm text-bad">{errorMessage(rename.error)}</p> : null}
    </form>
  );
}

/**
 * Content packages for a whole course (F6): what a chatbot reads first (the overview and the AI
 * guide), new lessons into its chapters, and every lesson out as a zip.
 */
function CoursePackages({ course, onApplied }: { course: AdminCourse; onApplied: () => void }) {
  const t = useTranslations("content.packages");
  const [open, setOpen] = useState<"import" | "export" | null>(null);
  return (
    <div className="flex flex-wrap items-center gap-2">
      <a href={courseOverviewUrl(course.id)} className={buttonVariants({ variant: "secondary", size: "sm" })}>
        <FileText aria-hidden />
        {t("exportOverview")}
      </a>
      <a
        href={courseOverviewUrl(course.id, "json")}
        className="text-sm text-muted underline underline-offset-4 hover:text-ink"
      >
        {t("overviewJson")}
      </a>
      <a href={aiGuideUrl()} className={buttonVariants({ variant: "secondary", size: "sm" })}>
        <BookOpen aria-hidden />
        {t("downloadGuide")}
      </a>
      <Button variant="secondary" size="sm" onClick={() => setOpen("import")}>
        <FileUp aria-hidden />
        {t("importLessons")}
      </Button>
      <Button variant="secondary" size="sm" onClick={() => setOpen("export")}>
        <FileDown aria-hidden />
        {t("exportCourse")}
      </Button>
      <ImportDialog open={open === "import"} onClose={() => setOpen(null)} onApplied={onApplied} />
      <ExportDialog
        open={open === "export"}
        onClose={() => setOpen(null)}
        subject={{ type: "course", id: course.id }}
      />
      <p className="w-full max-w-[44rem] text-sm text-muted">{t("overviewHint")}</p>
    </div>
  );
}
