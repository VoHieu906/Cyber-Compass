"use client";

import { useTranslations } from "next-intl";
import type { ApiError, Issue } from "@/lib/api/client";

type Params = Record<string, string | number>;

/** Issue params as ICU values: lists (the allowed values of an enum) become "a, b, c". */
function toValues(params: Issue["params"]): Params {
  const out: Params = {};
  for (const [key, value] of Object.entries(params ?? {})) {
    out[key] = Array.isArray(value) ? value.join(", ") : typeof value === "number" ? value : String(value);
  }
  return out;
}

/**
 * Words API issues in the UI language (go-migration-plan D.4, E3): the app's own text for the
 * issue code (errors.issues.*), or the server's English message for a code it does not know.
 */
export function useIssueText() {
  const t = useTranslations("errors.issues");
  const text = (issue: Issue): string => (t.has(issue.code) ? t(issue.code, toValues(issue.params)) : issue.message);
  return {
    text,
    /** Worded messages by dotted path, the shape forms and editors read field errors in. */
    fieldErrors: (error: ApiError): Record<string, string[]> => {
      const out: Record<string, string[]> = {};
      for (const issue of error.issues) (out[issue.path] ??= []).push(text(issue));
      return out;
    },
  };
}
