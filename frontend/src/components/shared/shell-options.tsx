"use client";

import { ExternalLink } from "lucide-react";
import { useLocale, useTranslations } from "next-intl";
import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type PointerEvent,
  type ReactNode,
} from "react";

import { loadFor, TOOL_LOADERS } from "@/lib/shell-syntax/options";
import { explainOptions, toolsIn, type Explained } from "@/lib/shell-syntax/options/explain";
import { tokensOf } from "./shell-code";

type T = ReturnType<typeof useTranslations<"learn.options">>;

/** One option word: its role, each letter's sentence (English when the entry has no sentence in the locale) and its source. */
function OptionDetail({ e, t, locale, popover }: { e: Explained; t: T; locale: string; popover?: boolean }) {
  return (
    <div className="space-y-1">
      <p className="flex items-baseline gap-2">
        <code data-tok="option" className="measured">
          {e.word}
        </code>
        <span className="text-xs text-muted">{t("role")}</span>
      </p>
      <ul className="space-y-0.5">
        {e.parts.map((p, i) => (
          <li key={i} className="flex gap-2">
            <code className="measured shrink-0 text-ink">{p.text}</code>
            <span className={p.opt ? "text-ink-2" : "text-muted"}>
              {p.opt ? ((locale === "vi" ? p.opt.text.vi : undefined) ?? p.opt.text.en) : t("notListed")}
            </span>
          </li>
        ))}
      </ul>
      {e.value !== undefined ? (
        <p className="text-xs text-muted">{t("attached", { value: e.value })}</p>
      ) : e.parts.some((p) => p.opt?.value === "required") ? (
        <p className="text-xs text-muted">{t("value")}</p>
      ) : null}
      <a
        href={e.url}
        target="_blank"
        rel="noopener noreferrer"
        {...(popover ? { tabIndex: -1 } : {})}
        className="inline-flex items-center gap-1 text-xs text-muted underline decoration-rule-2 underline-offset-2 hover:text-ink"
      >
        {t("from", { label: e.label })}
        <ExternalLink aria-hidden className="size-3" />
      </a>
    </div>
  );
}

function Explainer({ code, language, children }: { code: string; language: string; children: ReactNode }) {
  const t = useTranslations("learn.options");
  const locale = useLocale();
  const tokens = useMemo(() => tokensOf(code, language), [code, language]);
  const [explained, setExplained] = useState<Explained[] | null>(null);
  const [active, setActive] = useState<number | null>(null);
  const started = useRef(false);
  const wrap = useRef<HTMLDivElement>(null);
  const pop = useRef<HTMLDivElement>(null);
  const closing = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(() => () => clearTimeout(closing.current), []);

  /** Loads the dictionaries of this block's tools, once, the first time someone points at or opens the block. */
  const ensure = useCallback(() => {
    if (started.current) return;
    started.current = true;
    void loadFor(tokens).then((get) => setExplained(explainOptions(tokens, get)));
  }, [tokens]);

  // The list prints even when closed (globals.css), so load it as printing starts.
  useEffect(() => {
    window.addEventListener("beforeprint", ensure);
    return () => window.removeEventListener("beforeprint", ensure);
  }, [ensure]);

  const optionAt = (e: PointerEvent<HTMLElement>): number | null => {
    const hit = (e.target as HTMLElement).closest?.('[data-tok="option"]');
    return hit ? Number(hit.getAttribute("data-i")) : null;
  };
  const inPopover = (e: PointerEvent<HTMLElement>) => !!(e.target as HTMLElement).closest?.("[data-option-popover]");

  // Escape or a press outside closes it.
  useEffect(() => {
    if (active === null) return;
    const key = (e: KeyboardEvent) => e.key === "Escape" && setActive(null);
    const press = (e: Event) => !wrap.current?.contains(e.target as Node) && setActive(null);
    document.addEventListener("keydown", key);
    document.addEventListener("pointerdown", press);
    return () => {
      document.removeEventListener("keydown", key);
      document.removeEventListener("pointerdown", press);
    };
  }, [active]);

  const current = active === null ? undefined : explained?.find((x) => x.index === active);

  // Above the option when there is room, else below; kept inside the block's width.
  useLayoutEffect(() => {
    const box = wrap.current;
    const p = pop.current;
    const target = box?.querySelector(`[data-i="${active}"]`);
    if (!box || !p || !target) return;
    const w = box.getBoundingClientRect();
    const s = target.getBoundingClientRect();
    const h = p.offsetHeight;
    p.style.left = `${Math.max(0, Math.min(s.left - w.left, w.width - p.offsetWidth))}px`;
    p.style.top = `${s.top - h - 6 >= 0 ? s.top - w.top - h - 6 : s.bottom - w.top + 6}px`;
  }, [current, active]);

  /** The same word twice (`-v` in two commands of one tool) is listed once. */
  const list = useMemo(() => {
    const seen = new Set<string>();
    return (explained ?? []).filter((e) => {
      const key = `${e.tool} ${e.sub ?? ""} ${e.word}`;
      return !seen.has(key) && !!seen.add(key);
    });
  }, [explained]);

  return (
    <div
      ref={wrap}
      className="relative"
      onPointerEnter={(e) => e.pointerType !== "touch" && ensure()}
      onPointerOver={(e) => {
        if (e.pointerType === "touch") return;
        clearTimeout(closing.current);
        if (inPopover(e)) return;
        const at = optionAt(e);
        // Leaving an option for the gap before its popover must not close it: wait a moment.
        if (at === null) closing.current = setTimeout(() => setActive(null), 250);
        else setActive(at);
      }}
      onPointerLeave={(e) => {
        clearTimeout(closing.current);
        if (e.pointerType !== "touch") setActive(null);
      }}
      onPointerUp={(e) => {
        if (e.pointerType !== "touch" || inPopover(e)) return;
        ensure();
        const i = optionAt(e);
        setActive((a) => (i === null || i === a ? null : i));
      }}
    >
      {children}
      {current ? (
        <div
          ref={pop}
          data-option-popover
          data-testid="option-popover"
          aria-hidden
          className="absolute z-[var(--z-dropdown)] w-max max-w-[min(24rem,100%)] rounded-card border border-rule bg-paper-2 p-3 text-sm shadow-[var(--shadow-overlay)] print:hidden"
        >
          <OptionDetail e={current} t={t} locale={locale} popover />
        </div>
      ) : null}
      <details
        data-shell-options
        className="mt-2 text-sm"
        onToggle={(e) => (e.currentTarget as HTMLDetailsElement).open && ensure()}
      >
        <summary className="w-fit text-muted hover:text-ink">{t("title")}</summary>
        <div className="mt-2 space-y-3">
          {explained === null ? (
            <p className="text-muted">{t("loading")}</p>
          ) : list.length === 0 ? (
            <p className="text-muted">{t("none")}</p>
          ) : (
            <ul className="space-y-3">
              {list.map((e) => (
                <li key={`${e.tool} ${e.sub ?? ""} ${e.index}`}>
                  <OptionDetail e={e} t={t} locale={locale} />
                </li>
              ))}
            </ul>
          )}
        </div>
      </details>
    </div>
  );
}

/**
 * Explanations for the options of a shell block (F16, D99): hover (mouse) or tap (touch) an option for a
 * popover with one sentence per option and a link to its source, and a collapsed "Options in this command"
 * list under the block for keyboard, screen-reader and print users. Tokens stay out of the tab order. The
 * tool dictionaries load per tool the first time someone points at the block or opens the list. A block
 * with no option of a documented tool, or in another language, renders its children unchanged.
 */
export function ShellOptions({ code, language, children }: { code: string; language?: string; children: ReactNode }) {
  const tokens = useMemo(() => tokensOf(code, language), [code, language]);
  const documented =
    tokens.some((t) => t.role === "option") && toolsIn(tokens).some((n) => Object.hasOwn(TOOL_LOADERS, n));
  if (!documented || language === undefined) return <>{children}</>;
  return (
    <Explainer key={`${language}\0${code}`} code={code} language={language}>
      {children}
    </Explainer>
  );
}
