"use client";

import { useTranslations } from "next-intl";
import { useId, useState } from "react";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { Checkbox, controlClasses } from "@/components/ui/input";
import { useErrorMessage } from "@/features/auth/use-error-message";
import { ApiError } from "@/lib/api/client";
import { useIssueText } from "@/lib/api/use-issue-text";
import { useAdminCourses, useCourseOptions, useCreateCourse, useUpdateCourse } from "../hooks";
import { slugify } from "../query-state";
import type { CourseInput, CourseMeta } from "../types";

const SLUG = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;

export type CourseFormValues = {
  slug: string;
  title: string;
  summary: string;
  description: string;
  domain: string;
  difficulty: number;
  /** One objective per line. */
  objectives: string;
  skills: string[];
  prerequisites: string[];
};

export const EMPTY_COURSE: CourseFormValues = {
  slug: "",
  title: "",
  summary: "",
  description: "",
  domain: "",
  difficulty: 1,
  objectives: "",
  skills: [],
  prerequisites: [],
};

export const courseValues = (c: CourseMeta): CourseFormValues => ({
  slug: c.slug,
  title: c.title,
  summary: c.summary,
  description: c.description,
  domain: c.domain,
  difficulty: c.difficulty,
  objectives: c.objectives.join("\n"),
  skills: c.skills,
  prerequisites: c.prerequisites,
});

/**
 * The checks the server also makes (the content schema's limits), so a plain mistake shows before
 * the request. Returns issue codes by field; `errors.issues.*` words them.
 */
export function validateCourseForm(v: CourseFormValues, creating: boolean): Record<string, string> {
  const out: Record<string, string> = {};
  if (creating && !v.slug.trim()) out.slug = "required";
  else if (creating && (v.slug.length > 120 || !SLUG.test(v.slug))) out.slug = "pattern";
  if (!v.title.trim()) out.title = "required";
  else if (v.title.length > 160) out.title = "max_length";
  if (!v.summary.trim()) out.summary = "required";
  else if (v.summary.length > 300) out.summary = "max_length";
  if (!v.description.trim()) out.description = "required";
  if (!v.domain) out.domain = "required";
  return out;
}

export const courseInput = (v: CourseFormValues, creating: boolean): CourseInput => ({
  ...(creating ? { slug: v.slug.trim() } : {}),
  title: v.title.trim(),
  summary: v.summary.trim(),
  description: v.description.trim(),
  domain: v.domain,
  difficulty: v.difficulty,
  objectives: v.objectives.split("\n").map((l) => l.trim()).filter(Boolean),
  skills: v.skills,
  prerequisites: v.prerequisites,
});

/** Creates a course (unpublished, no lessons yet) or edits one's details; `course` set means edit. */
export function CourseFormDialog({
  open,
  onClose,
  course,
  onSaved,
}: {
  open: boolean;
  onClose: () => void;
  course?: CourseMeta;
  onSaved?: (course: CourseMeta) => void;
}) {
  const t = useTranslations("content.courses.form");
  const tCommon = useTranslations("common");
  const tIssues = useTranslations("errors.issues");
  const errorMessage = useErrorMessage();
  const issueText = useIssueText();
  const creating = !course;
  const options = useCourseOptions(open);
  const courses = useAdminCourses();
  const create = useCreateCourse();
  const update = useUpdateCourse(course?.id ?? 0);
  const mutation = creating ? create : update;
  const [values, setValues] = useState<CourseFormValues>(course ? courseValues(course) : EMPTY_COURSE);
  const [slugTouched, setSlugTouched] = useState(false);
  const [local, setLocal] = useState<Record<string, string>>({});
  const ids = {
    title: useId(),
    slug: useId(),
    summary: useId(),
    description: useId(),
    domain: useId(),
    difficulty: useId(),
    objectives: useId(),
  };

  const server = mutation.error instanceof ApiError ? issueText.fieldErrors(mutation.error) : {};
  const errorOf = (field: string): string | undefined => {
    if (local[field]) return tIssues(local[field], { min: 1, max: field === "title" ? 160 : 300 });
    return server[field]?.[0];
  };
  const set = <K extends keyof CourseFormValues>(key: K, value: CourseFormValues[K]) => {
    setValues((v) => ({ ...v, [key]: value }));
    setLocal((l) => ({ ...l, [key]: "" }));
  };
  const toggle = (key: "skills" | "prerequisites", slug: string) =>
    set(key, values[key].includes(slug) ? values[key].filter((s) => s !== slug) : [...values[key], slug]);

  function close() {
    mutation.reset();
    setLocal({});
    onClose();
  }

  function submit() {
    const problems = validateCourseForm(values, creating);
    setLocal(problems);
    if (Object.keys(problems).length > 0) return;
    mutation.mutate(courseInput(values, creating), {
      onSuccess: (saved) => {
        onSaved?.(saved as CourseMeta);
        close();
      },
    });
  }

  const skillsByDomain = new Map<string, { slug: string; name: string }[]>();
  for (const s of options.data?.skills ?? []) skillsByDomain.set(s.domain, [...(skillsByDomain.get(s.domain) ?? []), s]);
  const prerequisites = (courses.data ?? []).filter((c) => c.slug !== course?.slug);

  return (
    <Dialog
      open={open}
      onClose={close}
      title={creating ? t("createTitle") : t("editTitle")}
      description={creating ? t("createBody") : t("editBody")}
      closeLabel={tCommon("close")}
    >
      <form
        className="flex max-h-[70vh] flex-col gap-4 overflow-y-auto pr-1"
        noValidate
        onSubmit={(e) => {
          e.preventDefault();
          submit();
        }}
      >
        <TextRow id={ids.title} label={t("title")} error={errorOf("title")}>
          <input
            id={ids.title}
            value={values.title}
            maxLength={160}
            onChange={(e) => {
              set("title", e.target.value);
              if (creating && !slugTouched) set("slug", slugify(e.target.value));
            }}
            className={controlClasses(Boolean(errorOf("title")))}
          />
        </TextRow>
        <TextRow
          id={ids.slug}
          label={t("slug")}
          error={errorOf("slug")}
          hint={creating ? t("slugHint", { slug: values.slug || "…" }) : t("slugFixed")}
        >
          <input
            id={ids.slug}
            value={values.slug}
            maxLength={120}
            readOnly={!creating}
            onChange={(e) => {
              setSlugTouched(true);
              set("slug", e.target.value);
            }}
            className={controlClasses(Boolean(errorOf("slug")), "measured text-sm")}
          />
        </TextRow>
        <TextRow id={ids.summary} label={t("summary")} error={errorOf("summary")} hint={t("summaryHint")}>
          <textarea
            id={ids.summary}
            rows={2}
            maxLength={300}
            value={values.summary}
            onChange={(e) => set("summary", e.target.value)}
            className={controlClasses(Boolean(errorOf("summary")), "h-auto py-2")}
          />
        </TextRow>
        <TextRow id={ids.description} label={t("description")} error={errorOf("description")}>
          <textarea
            id={ids.description}
            rows={4}
            value={values.description}
            onChange={(e) => set("description", e.target.value)}
            className={controlClasses(Boolean(errorOf("description")), "h-auto py-2")}
          />
        </TextRow>
        <div className="grid gap-4 sm:grid-cols-2">
          <TextRow id={ids.domain} label={t("domain")} error={errorOf("domain")}>
            <select
              id={ids.domain}
              value={values.domain}
              onChange={(e) => set("domain", e.target.value)}
              className={controlClasses(Boolean(errorOf("domain")))}
            >
              <option value="">{t("domainPlaceholder")}</option>
              {options.data?.domains.map((d) => (
                <option key={d.slug} value={d.slug}>
                  {d.name}
                </option>
              ))}
            </select>
          </TextRow>
          <TextRow id={ids.difficulty} label={t("difficulty")} error={errorOf("difficulty")}>
            <select
              id={ids.difficulty}
              value={values.difficulty}
              onChange={(e) => set("difficulty", Number(e.target.value))}
              className={controlClasses(Boolean(errorOf("difficulty")))}
            >
              {[1, 2, 3].map((n) => (
                <option key={n} value={n}>
                  {t(`difficulties.${n}`)}
                </option>
              ))}
            </select>
          </TextRow>
        </div>
        <TextRow id={ids.objectives} label={t("objectives")} error={errorOf("objectives")} hint={t("objectivesHint")}>
          <textarea
            id={ids.objectives}
            rows={3}
            value={values.objectives}
            onChange={(e) => set("objectives", e.target.value)}
            className={controlClasses(Boolean(errorOf("objectives")), "h-auto py-2")}
          />
        </TextRow>
        <fieldset className="flex flex-col gap-2">
          <legend className="text-sm font-medium text-ink">{t("skills")}</legend>
          {[...skillsByDomain].map(([domain, skills]) => (
            <div key={domain} className="flex flex-col gap-1">
              <p className="text-xs text-muted">{options.data?.domains.find((d) => d.slug === domain)?.name ?? domain}</p>
              <div className="flex flex-wrap gap-x-4 gap-y-1">
                {skills.map((s) => (
                  <Checkbox
                    key={s.slug}
                    label={s.name}
                    checked={values.skills.includes(s.slug)}
                    onChange={() => toggle("skills", s.slug)}
                  />
                ))}
              </div>
            </div>
          ))}
          {errorOf("skills") ? <p className="text-sm text-bad">{errorOf("skills")}</p> : null}
        </fieldset>
        <fieldset className="flex flex-col gap-2">
          <legend className="text-sm font-medium text-ink">{t("prerequisites")}</legend>
          {prerequisites.length === 0 ? <p className="text-sm text-muted">{t("noOtherCourses")}</p> : null}
          <div className="flex flex-wrap gap-x-4 gap-y-1">
            {prerequisites.map((c) => (
              <Checkbox
                key={c.slug}
                label={c.title}
                checked={values.prerequisites.includes(c.slug)}
                onChange={() => toggle("prerequisites", c.slug)}
              />
            ))}
          </div>
          {errorOf("prerequisites") ? <p className="text-sm text-bad">{errorOf("prerequisites")}</p> : null}
        </fieldset>
        {mutation.isError && !(mutation.error instanceof ApiError && mutation.error.isValidation) ? (
          <Alert tone="error">{errorMessage(mutation.error)}</Alert>
        ) : null}
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="ghost" onClick={close}>
            {tCommon("cancel")}
          </Button>
          <Button type="submit" loading={mutation.isPending}>
            {creating ? t("create") : t("save")}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

function TextRow({
  id,
  label,
  error,
  hint,
  children,
}: {
  id: string;
  label: string;
  error?: string;
  hint?: string;
  children: React.ReactNode;
}) {
  return (
    <div className="flex flex-col gap-1.5">
      <label htmlFor={id} className="text-sm font-medium text-ink">
        {label}
      </label>
      {children}
      {error ? (
        <p className="text-sm text-bad">{error}</p>
      ) : hint ? (
        <p className="text-sm text-muted">{hint}</p>
      ) : null}
    </div>
  );
}
