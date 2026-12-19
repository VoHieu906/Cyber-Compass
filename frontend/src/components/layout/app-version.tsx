"use client";

import { useId, useState } from "react";
import { useTranslations } from "next-intl";
import { APP_BUILD } from "@/lib/app-version";

/**
 * The footer's version: a muted `v1.1.0` that names its commit and build date on hover or keyboard
 * focus (Escape hides it). The tooltip is its description, so screen readers hear it too.
 */
export function AppVersion() {
  const t = useTranslations("footer");
  const [open, setOpen] = useState(false);
  const id = useId();
  const { version, sha, builtAt } = APP_BUILD;
  return (
    <span className="relative inline-flex" onMouseEnter={() => setOpen(true)} onMouseLeave={() => setOpen(false)}>
      <span
        tabIndex={0}
        aria-describedby={id}
        data-testid="app-version"
        className="measured rounded-control text-xs text-muted"
        onFocus={() => setOpen(true)}
        onBlur={() => setOpen(false)}
        onKeyDown={(e) => e.key === "Escape" && setOpen(false)}
      >
        v{version}
      </span>
      <span
        id={id}
        role="tooltip"
        hidden={!open}
        className="absolute right-0 bottom-full z-[var(--z-tooltip)] mb-2 rounded-control border border-rule-2 bg-paper-2 px-2 py-1 text-xs whitespace-nowrap text-ink shadow-[var(--shadow-overlay)]"
      >
        {t("build", { sha, date: builtAt.slice(0, 10) })}
      </span>
    </span>
  );
}
