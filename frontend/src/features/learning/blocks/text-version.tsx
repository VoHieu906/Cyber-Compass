"use client";

import { useTranslations } from "next-intl";
import type { ReactNode } from "react";

/** The collapsed "Text version" of a visual block: the same content as a plain list, for screen readers and printing. */
export function TextVersion({ children, testId }: { children: ReactNode; testId?: string }) {
  const t = useTranslations("learn.blocks");
  return (
    <details suppressHydrationWarning className="group text-sm">
      <summary className="cursor-pointer rounded-control text-muted hover:text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus">
        {t("textVersion")}
      </summary>
      <div data-testid={testId} className="mt-2 rounded-control border border-rule bg-paper-2 p-4">
        {children}
      </div>
    </details>
  );
}
