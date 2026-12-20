"use client";

import { createContext, useContext, useMemo } from "react";

import { isCodeLanguage, isShellLanguage, tokenizeCode, tokenizeShell, type Token } from "@/lib/shell-syntax";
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

const codeCache = new Map<string, Token[]>();

/** Tokens for a block in a programming language that is not shell (D101), or none for any other language. */
export function codeTokensOf(code: string, language: string | undefined): Token[] {
  if (language === undefined || !isCodeLanguage(language)) return [];
  const key = `${language}\0${code}`;
  let tokens = codeCache.get(key);
  if (!tokens) {
    tokens = tokenizeCode(code, language);
    if (codeCache.size >= 24) codeCache.delete(codeCache.keys().next().value!);
    codeCache.set(key, tokens);
  }
  return tokens;
}

/**
 * Set by `ShellOptions` around a block whose options it explains (D110): the id of the hidden sentence for each
 * explained option token, by token index, or `null` while the dictionaries load (every option is a tab stop then).
 */
export const OptionTargets = createContext<{ ids: Map<number, string> | null } | undefined>(undefined);

/**
 * The text of a code block. For a shell language or a code language (D98, D101) each token is a span with
 * `data-tok` (colour comes from globals.css); any other language renders exactly the plain text. The spans add no roles and
 * no text: the code reads, copies and wraps as before. Inside `ShellOptions` an explained option is a tab stop.
 */
export function ShellCode({ code, language, className }: { code: string; language?: string; className?: string }) {
  const tokens = useMemo(
    () =>
      language !== undefined && isShellLanguage(language) ? tokensOf(code, language) : codeTokensOf(code, language),
    [code, language],
  );
  const coloured = tokens.length > 0;
  const targets = useContext(OptionTargets);
  const focusable = (i: number) => !!targets && (targets.ids === null || targets.ids.has(i));
  return (
    <code className={cn("measured text-ink", className)}>
      {coloured
        ? tokens.map((t, i) =>
            t.role === "text" ? (
              t.text
            ) : (
              <span
                key={i}
                data-tok={t.role}
                data-i={i}
                {...(t.role === "option" && focusable(i)
                  ? { tabIndex: 0, role: "button", "aria-describedby": targets!.ids?.get(i) }
                  : {})}
              >
                {t.text}
              </span>
            ),
          )
        : code}
    </code>
  );
}
