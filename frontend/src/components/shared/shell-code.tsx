"use client";

import { useMemo } from "react";

import { isShellLanguage, tokenizeShell, type Token } from "@/lib/shell-syntax";
import { cn } from "@/lib/utils";

const cache = new Map<string, Token[]>();

/** Tokens for a shell block, or none for any other language. A few recent blocks are kept so a re-render costs nothing. */
export function tokensOf(code: string, language: string | undefined): Token[] {
  if (language === undefined || !isShellLanguage(language)) return [];
  const key = `${language}\0${code}`;
  let tokens = cache.get(key);
  if (!tokens) {
    tokens = tokenizeShell(code, language);
    if (cache.size >= 24) cache.delete(cache.keys().next().value!);
    cache.set(key, tokens);
  }
  return tokens;
}

/**
 * The text of a code block. For a shell language each token is a span with `data-tok` (colour comes
 * from globals.css); any other language renders exactly the plain text. The spans add no roles and
 * no text: the code reads, copies and wraps as before.
 */
export function ShellCode({ code, language, className }: { code: string; language?: string; className?: string }) {
  const tokens = useMemo(() => tokensOf(code, language), [code, language]);
  const shell = language !== undefined && isShellLanguage(language);
  return (
    <code className={cn("measured text-ink", className)}>
      {shell
        ? tokens.map((t, i) =>
            t.role === "text" ? (
              t.text
            ) : (
              <span key={i} data-tok={t.role} data-i={i}>
                {t.text}
              </span>
            ),
          )
        : code}
    </code>
  );
}
