"use client";

import { useMemo } from "react";

import { isShellLanguage, tokenizeShell } from "@/lib/shell-syntax";
import { cn } from "@/lib/utils";

/**
 * The text of a code block. For a shell language each token is a span with `data-tok` (colour comes
 * from globals.css); any other language renders exactly the plain text. The spans add no roles and
 * no text: the code reads, copies and wraps as before.
 */
export function ShellCode({ code, language, className }: { code: string; language?: string; className?: string }) {
  const shell = language !== undefined && isShellLanguage(language);
  const tokens = useMemo(() => (shell ? tokenizeShell(code, language) : []), [shell, code, language]);
  return (
    <code className={cn("measured text-ink", className)}>
      {shell
        ? tokens.map((t, i) =>
            t.role === "text" ? (
              t.text
            ) : (
              <span key={i} data-tok={t.role}>
                {t.text}
              </span>
            ),
          )
        : code}
    </code>
  );
}
