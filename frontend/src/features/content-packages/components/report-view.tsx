"use client";

import { AlertTriangle, Check, Copy, Download } from "lucide-react";
import { useTranslations } from "next-intl";
import Link from "next/link";
import { useState } from "react";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { chatbotErrorText } from "../chatbot-text";
import type { BrokenBlockReport, CourseReport, PackageReport, ReportDocument, SectionChange } from "../types";

const CHANGE_STYLE: Record<Exclude<SectionChange["change"], "kept">, string> = {
  added: "border-[color-mix(in_oklab,var(--color-ok)_45%,var(--color-rule))] text-ok",
  replaced: "border-[color-mix(in_oklab,var(--color-attn)_45%,var(--color-rule))] text-attn",
  removed: "border-[color-mix(in_oklab,var(--color-bad)_45%,var(--color-rule))] text-bad",
};

/**
 * The preview of a package (D67): errors by place in the package (with the text to paste back to
 * the chatbot), warnings, and per document the sections it adds, replaces or removes.
 * `linked` makes each document a link to its editor (after it was applied).
 */
export function ReportView({ report, linked = false }: { report: PackageReport; linked?: boolean }) {
  const t = useTranslations("content.packages");
  const errorCount = report.issues.length + (report.more_issues ?? 0);

  return (
    <div className="flex flex-col gap-4 text-sm">
      {errorCount > 0 ? (
        <div className="flex flex-col gap-2">
          <Alert tone="error">{t("errors", { count: errorCount })}</Alert>
          <ul className="flex max-h-56 flex-col gap-1.5 overflow-y-auto rounded-control border border-rule bg-paper p-3">
            {report.issues.map((issue, i) => (
              <li key={`${issue.path}-${i}`} className="flex flex-col">
                <code className="measured text-xs text-muted">{issue.path}</code>
                <span className="text-ink">{issue.message}</span>
              </li>
            ))}
          </ul>
          {report.more_issues ? <p className="text-muted">{t("moreErrors", { count: report.more_issues })}</p> : null}
          <CopyErrors text={chatbotErrorText(report)} />
        </div>
      ) : null}

      {report.warnings.length > 0 ? (
        <details open={errorCount === 0} className="rounded-control border border-rule px-3 py-2">
          <summary className="cursor-pointer rounded-chip inline-flex items-center gap-1.5 font-medium text-[color-mix(in_oklab,var(--color-attn)_80%,var(--color-ink))] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus">
            <AlertTriangle aria-hidden className="size-4 shrink-0 text-attn" />
            {t("warnings", { count: report.warnings.length })}
          </summary>
          <ul className="mt-2 flex max-h-48 flex-col gap-1.5 overflow-y-auto">
            {report.warnings.map((w, i) => (
              <li key={i} className="flex flex-col">
                <code className="measured text-xs text-muted">{w.path}</code>
                <span className="text-ink">{w.message}</span>
              </li>
            ))}
          </ul>
        </details>
      ) : null}

      {report.broken_blocks?.length ? <BrokenBlocks blocks={report.broken_blocks} /> : null}

      {report.course && report.course.action !== "none" ? <CourseChanges course={report.course} /> : null}

      {report.documents.map((doc) => (
        <DocumentChanges key={`${doc.type}:${doc.slug}`} doc={doc} linked={linked} />
      ))}
    </div>
  );
}

/**
 * Blocks the import keeps as broken (D105): the package is still valid, learners see a placeholder
 * until an admin fixes each one in the editor. The list downloads as JSON for the chatbot or a ticket.
 */
function BrokenBlocks({ blocks }: { blocks: BrokenBlockReport[] }) {
  const t = useTranslations("content.packages");
  const download = () => {
    const url = URL.createObjectURL(new Blob([JSON.stringify({ broken_blocks: blocks }, null, 2)], { type: "application/json" }));
    const a = document.createElement("a");
    a.href = url;
    a.download = "broken-blocks.json";
    a.click();
    URL.revokeObjectURL(url);
  };
  return (
    <section
      aria-label={t("broken.title", { count: blocks.length })}
      className="flex flex-col gap-2 rounded-control border border-dashed border-attn bg-attn-soft p-3"
    >
      <p className="flex items-center gap-1.5 font-medium text-ink">
        <AlertTriangle aria-hidden className="size-4 shrink-0 text-attn" />
        {t("broken.title", { count: blocks.length })}
      </p>
      <p className="text-ink">{t("broken.hint")}</p>
      <ul className="flex max-h-56 flex-col gap-2 overflow-y-auto rounded-control border border-rule bg-paper p-3">
        {blocks.map((b) => (
          <li key={b.path} className="flex flex-col gap-0.5">
            <span className="text-ink">
              {t("broken.block", { document: b.document, index: b.index + 1, type: b.type })}
            </span>
            {b.issues.map((issue, i) => (
              <span key={i} className="flex flex-col pl-3">
                <code className="measured text-xs text-muted">{issue.path}</code>
                <span className="text-ink">{issue.message}</span>
              </span>
            ))}
          </li>
        ))}
      </ul>
      <div>
        <Button variant="secondary" size="sm" onClick={download}>
          <Download aria-hidden />
          {t("broken.download")}
        </Button>
      </div>
    </section>
  );
}

/** What a course package does to the course itself: its details, chapters and map (never published). */
function CourseChanges({ course }: { course: CourseReport }) {
  const t = useTranslations("content.packages");
  const created = course.chapters.filter((c) => c.action === "create");
  return (
    <section className="flex flex-col gap-2 rounded-control border border-rule p-3" aria-label={t("course.title")}>
      <p className="flex flex-wrap items-baseline gap-x-2">
        <span className="font-medium text-ink">{course.slug}</span>
        <span className="text-muted">{t(`course.action.${course.action}`)}</span>
      </p>
      {course.fields.length > 0 ? (
        <p>
          {t("course.fields")} <span className="text-ink">{course.fields.join(", ")}</span>
        </p>
      ) : null}
      {created.length > 0 ? (
        <p>
          {t("course.newChapters", { count: created.length })}{" "}
          <span className="text-ink">{created.map((c) => c.title).join(", ")}</span>
        </p>
      ) : null}
      {course.map.action !== "none" ? <p>{t(`course.map.${course.map.action}`)}</p> : null}
    </section>
  );
}

function DocumentChanges({ doc, linked }: { doc: ReportDocument; linked: boolean }) {
  const t = useTranslations("content.packages");
  const changed = doc.changes.filter((c) => c.change !== "kept");
  const kept = doc.changes.length - changed.length;
  const href = doc.id
    ? { lesson: `/admin/lessons/${doc.id}`, post: `/admin/posts/${doc.id}`, lab: `/admin/labs/${doc.id}` }[doc.type]
    : null;
  const lab = doc.type === "lab";
  const name = doc.title || doc.slug;

  return (
    <section className="flex flex-col gap-2 rounded-control border border-rule p-3" aria-label={name}>
      <p className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
        {linked && href ? (
          <Link href={href} className="font-medium text-ink underline underline-offset-4">
            {name}
          </Link>
        ) : (
          <span className="font-medium text-ink">{name}</span>
        )}
        <span className="text-muted">
          {doc.is_new ? t(`newDocument.${doc.type}`) : t(`existingDocument.${doc.type}`)}
          {doc.chapter ? ` · ${doc.chapter.title}` : ""}
        </span>
      </p>
      {lab ? <LabFields doc={doc} /> : null}
      {!lab && changed.length === 0 ? <p>{t("noChanges")}</p> : null}
      <ul className="flex flex-col gap-1">
        {changed.map((c) => (
          <li key={`${c.change}-${c.uuid}`} className="flex flex-wrap items-baseline gap-2">
            <span
              className={cn(
                "rounded-chip border px-1.5 text-xs font-medium",
                CHANGE_STYLE[c.change as keyof typeof CHANGE_STYLE],
              )}
            >
              {t(`changes.${c.change}`)}
            </span>
            <span className="text-ink">{c.heading ?? c.type}</span>
            <code className="measured text-xs text-muted">{c.key}</code>
          </li>
        ))}
      </ul>
      {kept > 0 ? <p className="text-muted">{t("kept", { count: kept })}</p> : null}
    </section>
  );
}

/**
 * What a lab package sets or changes, by field name: the scenario and the solutions hold answers, so
 * their contents are never printed. A change that would restart attempts says so (D75).
 */
function LabFields({ doc }: { doc: ReportDocument }) {
  const t = useTranslations("content.packages");
  const fields = doc.fields ?? [];
  return (
    <>
      {fields.length === 0 ? <p>{t("noChanges")}</p> : null}
      <ul className="flex flex-col gap-1">
        {fields.map((f) => (
          <li key={f.field} className="flex flex-wrap items-baseline gap-2">
            <span
              className={cn(
                "rounded-chip border px-1.5 text-xs font-medium",
                f.change === "added" ? CHANGE_STYLE.added : CHANGE_STYLE.replaced,
              )}
            >
              {t(`fieldChange.${f.change}`)}
            </span>
            <span className="text-ink">{t(`labFields.${f.field}`)}</span>
          </li>
        ))}
      </ul>
      {doc.breaking ? <Alert tone="info">{t("labBreaking")}</Alert> : null}
      <p className="text-muted">{t("labDraftOnly")}</p>
    </>
  );
}

/** Copies the errors as plain text for the chatbot that wrote the package. */
function CopyErrors({ text }: { text: string }) {
  const t = useTranslations("content.packages");
  const [copied, setCopied] = useState(false);
  return (
    <div className="flex items-center gap-3">
      <Button
        variant="secondary"
        size="sm"
        onClick={async () => {
          await navigator.clipboard.writeText(text);
          setCopied(true);
        }}
      >
        {copied ? <Check aria-hidden /> : <Copy aria-hidden />}
        {t("copyErrors")}
      </Button>
      <span className="text-muted" aria-live="polite">
        {copied ? t("copied") : ""}
      </span>
    </div>
  );
}
