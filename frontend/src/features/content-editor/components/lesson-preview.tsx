"use client";

import { CircleCheck, Target } from "lucide-react";
import { useTranslations } from "next-intl";
import { Alert } from "@/components/ui/alert";
import { renderInline } from "@/features/learning/components/prose";
import { Section } from "@/features/learning/components/sections";
import type { ReactNode } from "react";
import type { LessonSection } from "@/features/learning/types";
import type { AdminLesson } from "../types";

/**
 * The lesson as learners will see it: the learner's own Section renderer fed with
 * `preview_sections`, which the API serializes exactly like the reader endpoint. It shows
 * the last saved working copy, so what you preview is what Publish will make live.
 */
export function LessonPreview({ lesson, dirty }: { lesson: AdminLesson; dirty: boolean }) {
  const t = useTranslations();
  const copy = lesson.working_copy;

  return (
    <DocumentPreview
      dirty={dirty}
      frameLabel={t("content.editor.previewFrame")}
      title={copy.title}
      summary={copy.summary}
      sections={lesson.preview_sections}
      before={
        copy.objectives.length > 0 ? (
          <section className="flex flex-col gap-3 rounded-card border border-rule p-5">
            <h2 className="flex items-center gap-2 text-base font-medium text-ink">
              <Target aria-hidden className="size-4 text-accent" />
              {t("learn.objectives")}
            </h2>
            <ul className="flex max-w-measure list-disc flex-col gap-1.5 pl-5 text-base">
              {copy.objectives.map((o, i) => (
                <li key={i}>{renderInline(o)}</li>
              ))}
            </ul>
          </section>
        ) : null
      }
      after={
        copy.key_takeaways.length > 0 ? (
          <section className="flex flex-col gap-3 border-t border-rule pt-8">
            <h2 className="text-[length:var(--text-title)]">{t("learn.takeaways")}</h2>
            <ul className="flex max-w-measure flex-col gap-2">
              {copy.key_takeaways.map((k, i) => (
                <li key={i} className="flex gap-2.5">
                  <CircleCheck aria-hidden className="mt-1.5 size-4 shrink-0 text-ok" />
                  <span>{renderInline(k)}</span>
                </li>
              ))}
            </ul>
          </section>
        ) : null
      }
    />
  );
}

/**
 * The frame every editor preview uses: the reader's own Section renderer fed with
 * `preview_sections`, between the document type's own header and footer parts.
 */
export function DocumentPreview({
  dirty,
  frameLabel,
  title,
  summary,
  sections,
  before,
  after,
}: {
  dirty: boolean;
  frameLabel: string;
  title: string;
  summary: string;
  sections: LessonSection[];
  before?: ReactNode;
  after?: ReactNode;
}) {
  const t = useTranslations();
  return (
    <div className="flex flex-col gap-6">
      {dirty ? <Alert tone="info">{t("content.editor.previewStale")}</Alert> : null}
      {/* clip, not hidden: it rounds the corners the same but is no scroll container, so sticky step arrows work inside. */}
      <div className="panel overflow-clip">
        <p className="border-b border-rule bg-paper-3 px-5 py-2 text-xs text-muted">{frameLabel}</p>
        <article className="reading-column mx-auto flex max-w-reading min-w-0 flex-col gap-10 px-5 py-8 text-[1.0625rem] leading-[1.7] text-ink-2 sm:px-8">
          <header className="flex flex-col gap-4">
            <h1 className="text-[length:var(--text-display-s)]">{title}</h1>
            {summary ? <p className="text-[length:var(--text-lead)] text-ink-2">{summary}</p> : null}
          </header>
          {before}
          {sections.map((section) => (
            <Section key={section.id} section={section} />
          ))}
          {after}
        </article>
      </div>
    </div>
  );
}
