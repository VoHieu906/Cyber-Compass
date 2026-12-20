"use client";

import { ExternalLink } from "lucide-react";
import { useLocale, useTranslations } from "next-intl";
import {
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type PointerEvent,
  type ReactNode,
} from "react";

import { loadFor, TOOL_LOADERS } from "@/lib/shell-syntax/options";
import { explainOptions, toolsIn, type Explained } from "@/lib/shell-syntax/options/explain";
import { OptionTargets, tokensOf } from "./shell-code";

type T = ReturnType<typeof useTranslations<"learn.options">>;

/** A part's sentence in the locale, English when the entry has none in it. */
const sentence = (p: Explained["parts"][number], t: T, locale: string) =>
  p.opt ? ((locale === "vi" ? p.opt.text.vi : undefined) ?? p.opt.text.en) : t("notListed");

/** The note under the meaning: the value written onto the option, or that it takes one. */
const valueNote = (e: Explained, t: T) =>
  e.value !== undefined
    ? t("attached", { value: e.value })
    : e.parts.some((p) => p.opt?.value === "required")
      ? t("value")
      : null;

/** What a screen reader hears on an option (aria-describedby): the same words as the popover. */
const describe = (e: Explained, t: T, locale: string) =>
  [
    ...e.parts.map((p) => (e.parts.length > 1 ? `${p.text}: ${sentence(p, t, locale)}` : sentence(p, t, locale))),
    valueNote(e, t),
    t("from", { label: e.label }),
  ]
    .filter(Boolean)
    .join(". ");

/** The popover body: the meaning itself (one line per letter of a combined option), the value note, the source. */
function OptionDetail({ e, t, locale }: { e: Explained; t: T; locale: string }) {
  const note = valueNote(e, t);
  return (
    <div className="space-y-1">
      {e.parts.length === 1 ? (
        <p className={e.parts[0].opt ? "text-ink-2" : "text-muted"}>{sentence(e.parts[0], t, locale)}</p>
      ) : (
        <ul className="space-y-0.5">
          {e.parts.map((p, i) => (
            <li key={i} className="flex gap-2">
              <code className="measured shrink-0 text-ink">{p.text}</code>
              <span className={p.opt ? "text-ink-2" : "text-muted"}>{sentence(p, t, locale)}</span>
            </li>
          ))}
        </ul>
      )}
      {note ? <p className="text-xs text-muted">{note}</p> : null}
      <a
        href={e.url}
        target="_blank"
        rel="noopener noreferrer"
        tabIndex={-1}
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
  const base = useId();
  const tokens = useMemo(() => tokensOf(code, language), [code, language]);
  const [explained, setExplained] = useState<Explained[] | null>(null);
  const [active, setActive] = useState<number | null>(null);
  const started = useRef(false);
  const pressing = useRef(false);
  const wrap = useRef<HTMLDivElement>(null);
  const pop = useRef<HTMLDivElement>(null);
  const closing = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(() => () => clearTimeout(closing.current), []);

  /** Loads the dictionaries of this block's tools, once: as the block nears the screen, or on the first point or focus. */
  const ensure = useCallback(() => {
    if (started.current) return;
    started.current = true;
    void loadFor(tokens).then((get) => setExplained(explainOptions(tokens, get)));
  }, [tokens]);

  // Loaded before a keyboard user reaches an option, so its description is there on focus.
  useEffect(() => {
    const box = wrap.current;
    if (!box || typeof IntersectionObserver === "undefined") return;
    const observer = new IntersectionObserver((e) => e.some((x) => x.isIntersecting) && ensure(), {
      rootMargin: "400px 0px",
    });
    observer.observe(box);
    return () => observer.disconnect();
  }, [ensure]);

  // A press anywhere ends `pressing`, even one released outside the block or cancelled by a scroll.
  useEffect(() => {
    const end = () => (pressing.current = false);
    document.addEventListener("pointerup", end, true);
    document.addEventListener("pointercancel", end, true);
    return () => {
      document.removeEventListener("pointerup", end, true);
      document.removeEventListener("pointercancel", end, true);
    };
  }, []);

  const optionAt = (target: EventTarget | null): number | null => {
    const hit = (target as HTMLElement | null)?.closest?.('[data-tok="option"]');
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

  const targets = useMemo(
    () => ({ ids: explained && new Map(explained.map((e) => [e.index, `${base}-${e.index}`])) }),
    [explained, base],
  );

  return (
    <OptionTargets.Provider value={targets}>
      <div
        ref={wrap}
        className="relative"
        onPointerEnter={(e) => e.pointerType !== "touch" && ensure()}
        onPointerOver={(e) => {
          if (e.pointerType === "touch") return;
          clearTimeout(closing.current);
          if (inPopover(e)) return;
          const at = optionAt(e.target);
          // Leaving an option for the gap before its popover must not close it: wait a moment.
          if (at === null) closing.current = setTimeout(() => setActive(null), 250);
          else setActive(at);
        }}
        onPointerLeave={(e) => {
          clearTimeout(closing.current);
          if (e.pointerType !== "touch") setActive(null);
        }}
        onPointerDown={() => (pressing.current = true)}
        onPointerUp={(e) => {
          if (e.pointerType !== "touch" || inPopover(e)) return;
          ensure();
          const i = optionAt(e.target);
          setActive((a) => (i === null || i === a ? null : i));
        }}
        // Keyboard: an option opens on focus and closes on blur. Focus from a press is left to the pointer handlers.
        onFocus={(e) => {
          const i = optionAt(e.target);
          if (i === null || pressing.current) return;
          ensure();
          setActive(i);
        }}
        // A press inside the block (on the popover's source link too) leaves the closing to the pointer handlers.
        onBlur={(e) => {
          const i = optionAt(e.target);
          const next = wrap.current?.contains(e.relatedTarget as Node | null) ? optionAt(e.relatedTarget) : null;
          if (i !== null && next === null && !pressing.current) setActive((a) => (a === i ? null : a));
        }}
        // Enter or Space toggles the focused option's popover, as a tap does.
        onKeyDown={(e) => {
          const i = optionAt(e.target);
          if (i === null || (e.key !== "Enter" && e.key !== " ")) return;
          e.preventDefault();
          ensure();
          setActive((a) => (a === i ? null : i));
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
            <OptionDetail e={current} t={t} locale={locale} />
          </div>
        ) : null}
        {explained?.map((e) => (
          <span key={e.index} id={`${base}-${e.index}`} hidden>
            {describe(e, t, locale)}
          </span>
        ))}
      </div>
    </OptionTargets.Provider>
  );
}

/**
 * Explanations for the options of a shell block (F16, D99, D110): hover (mouse), tap (touch) or focus (Tab) an
 * option for a popover with its meaning and a link to its source; Escape closes it. Each explained option is a tab
 * stop described (aria-describedby) by the same words. The tool dictionaries load per tool as the block nears the
 * screen, or the first time someone points at or focuses it. A block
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
