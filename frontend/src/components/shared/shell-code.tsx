"use client";

import { useTranslations } from "next-intl";
import { useMemo, useState, type PointerEvent, type ReactNode } from "react";

import { isShellLanguage, tokenizeShell, type Role, type Token } from "@/lib/shell-syntax";
import { cn } from "@/lib/utils";

/** The legend lists roles in this order, and only the ones a block uses. */
const LEGEND_ORDER: readonly Role[] = [
  "prompt",
  "command",
  "subcommand",
  "option",
  "argument",
  "path",
  "string",
  "variable",
  "operator",
  "keyword",
  "comment",
  "output",
];

const cache = new Map<string, Token[]>();

/** Tokens for a shell block, or none for any other language. A few recent blocks are kept so a re-render costs nothing. */
function tokensOf(code: string, language: string | undefined): Token[] {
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
            t.role === "text" ? t.text : (
              <span key={i} data-tok={t.role}>
                {t.text}
              </span>
            ),
          )
        : code}
    </code>
  );
}

/**
 * A shell code block plus its colour legend. The legend names only the roles the block uses, each
 * written in its own style. Pointing at a token (or tapping it) highlights that role in the legend
 * and the other tokens of the role; there is no popup, and no token is a tab stop. The legend is
 * decoration for sighted readers (`aria-hidden`): everyone else has the plain code. Other
 * languages, and blocks with a single role, get no legend.
 */
export function ShellFrame({
  code,
  language,
  className,
  children,
}: {
  code: string;
  language?: string;
  className?: string;
  children: ReactNode;
}) {
  const t = useTranslations("learn.syntax");
  const [active, setActive] = useState<Role | null>(null);
  const roles = useMemo(() => {
    const present = new Set(tokensOf(code, language).map((x) => x.role));
    return LEGEND_ORDER.filter((r) => present.has(r));
  }, [code, language]);

  const roleOf = (e: PointerEvent<HTMLElement>) =>
    ((e.target as HTMLElement).closest?.("[data-tok]")?.getAttribute("data-tok") as Role | null) ?? null;

  if (roles.length < 2) return <div className={className}>{children}</div>;
  return (
    <div className={className} data-shell-frame data-active={active ?? undefined}>
      <div
        onPointerOver={(e) => e.pointerType !== "touch" && setActive(roleOf(e))}
        onPointerLeave={(e) => e.pointerType !== "touch" && setActive(null)}
        onPointerUp={(e) => e.pointerType === "touch" && setActive((a) => (roleOf(e) === a ? null : roleOf(e)))}
      >
        {children}
      </div>
      <p
        aria-hidden
        className="flex flex-wrap items-center gap-x-1 gap-y-0.5 border-t border-rule px-3 py-1.5 text-xs text-muted print:hidden"
      >
        <span>{t("legend")}:</span>
        {roles.map((r) => (
          <span key={r} data-legend={r} className="measured rounded-chip px-1.5 py-0.5">
            <span data-tok={r}>{t(r)}</span>
          </span>
        ))}
      </p>
    </div>
  );
}
