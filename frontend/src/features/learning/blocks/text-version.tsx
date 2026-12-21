"use client";

import { useTranslations } from "next-intl";
import type { ReactNode } from "react";

/**
 * The collapsed "Text version" of a visual block: the same content as a plain list, for screen readers and printing.
 * With `print`, a block whose details open only on screen (a popover, D111) prints the list in full instead: a closed
 * `<details>` prints nothing. The print copy repeats the children (`aria-hidden`, hidden on screen): give them no ids,
 * and scope a locator to one copy.
 */
export function TextVersion({ children, testId, print }: { children: ReactNode; testId?: string; print?: boolean }) {
  const t = useTranslations("learn.blocks");
  const box = "mt-2 rounded-control border border-rule bg-paper-2 p-4";
  return (
    <>
      {print ? (
        <div
          aria-hidden
          data-testid={testId ? `${testId}-print` : "text-version-print"}
          className={`hidden text-sm print:block ${box}`}
        >
          {children}
        </div>
      ) : null}
      <details suppressHydrationWarning className={`group text-sm ${print ? "print:hidden" : ""}`}>
        <summary className="cursor-pointer rounded-control text-muted hover:text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus">
          {t("textVersion")}
        </summary>
        <div data-testid={testId} className={box}>
          {children}
        </div>
      </details>
    </>
  );
}
