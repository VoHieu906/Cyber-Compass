"use client";

import { useTranslations } from "next-intl";
import { ApiError } from "@/lib/api/client";
import { useIssueText } from "@/lib/api/use-issue-text";

/**
 * A user-facing message for a failed request: the first validation issue worded in the UI language
 * (errors.issues.*), a rate-limit notice, or a network/generic fallback. Server error text is never
 * shown: the API's English titles are not UI copy.
 */
export function useErrorMessage() {
  const t = useTranslations("auth");
  const issues = useIssueText();
  return (error: unknown): string => {
    if (!(error instanceof ApiError)) return t("genericError");
    if (error.status === 0) return t("networkError");
    const first = error.issues[0];
    if (first) return issues.text(first);
    if (error.status === 429) return t("tooManyRequests");
    return t("genericError");
  };
}
