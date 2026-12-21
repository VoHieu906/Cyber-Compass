"use client";

import { ChevronDown } from "lucide-react";
import { useTranslations } from "next-intl";
import { useEffect, useMemo, useRef, useState, type ReactNode, type RefObject } from "react";
import { flushSync } from "react-dom";
import { goTo, useCompassPageItems } from "@/features/compass/page-items";
import { useActiveSection } from "@/lib/use-active-section";
import { cn } from "@/lib/utils";
import { FoldingContext, useFolding } from "../folding";
import { buildOutline, type OutlineHeading } from "../outline";
import type { LessonSection } from "../types";
import { Section } from "./sections";

/**
 * The reading layout of a block document (a lesson or a blog post, D55): the sticky "On this page"
 * list with the section being read, the compass's page items, and the sections. Each document
 * type supplies its own header and footer. `enhanced` turns on the long-read additions (heading
 * links, heavy blocks mounted near the viewport), used by posts only for now.
 *
 * Headings have levels and fold (D113): the list is a tree whose branches fold on their own, and the
 * content folds by heading; the two are independent, except that following an item of the list
 * unfolds the content's headings above it.
 */
export function DocumentLayout({
  sections,
  header,
  footer,
  enhanced = false,
}: {
  sections: LessonSection[];
  header: ReactNode;
  footer?: ReactNode;
  enhanced?: boolean;
}) {
  const t = useTranslations("learn");
  const outline = useMemo(() => buildOutline(sections), [sections]);
  const headed = outline.headings;
  const fold = useFolding(outline);
  const reading = useActiveSection(headed.map((s) => s.id));
  // Show the target before the browser (or goTo) scrolls to it: flushSync commits the unfolding first.
  const follow = (id: string) => flushSync(() => fold.reveal(id));
  const list = useRef<HTMLOListElement>(null);
  // A long list scrolls on its own: keep the section being read in view inside it.
  useEffect(() => {
    const box = list.current;
    const item = box?.querySelector<HTMLElement>('[aria-current="location"]');
    if (!box || !item) return;
    if (item.offsetTop < box.scrollTop || item.offsetTop + item.offsetHeight > box.scrollTop + box.clientHeight) {
      box.scrollTop = item.offsetTop + item.offsetHeight / 2 - box.clientHeight / 2;
    }
  }, [reading]);
  // The first jump to "#section" (the document loads after the page) is in useFolding, after the saved folds.
  useCompassPageItems(
    headed.map((s) => ({
      id: s.id,
      label: s.heading,
      current: s.id === reading,
      run: () => {
        follow(s.id);
        goTo(document.getElementById(s.id));
      },
    })),
  );

  return (
    <div className="container-page grid gap-10 py-[var(--space-xl)] lg:grid-cols-[minmax(0,15rem)_minmax(0,1fr)] lg:gap-[var(--gap-columns)]">
      <aside className="max-lg:hidden">
        {/* A panel that fits the screen under the header; a long list scrolls inside it rather than running past the screen. */}
        <nav
          aria-label={t("onThisPage")}
          data-testid="on-this-page"
          className="sticky top-[calc(var(--header-height)+1.5rem)] flex max-h-[calc(100dvh-var(--header-height)-3rem)] flex-col gap-3 rounded-card border border-rule bg-paper-2 p-4"
        >
          <p className="text-sm font-title text-ink">{t("onThisPage")}</p>
          <OutlineList items={outline.tree} reading={reading} onFollow={follow} listRef={list} />
        </nav>
      </aside>

      <FoldingContext.Provider value={fold}>
        <article className="doc-flow flex max-w-[44rem] min-w-0 flex-col gap-10 text-[1.0625rem] leading-[1.7] text-ink-2">
          {header}
          {headed.length ? (
            <div className="-mb-6 flex justify-end print:hidden">
              <button
                type="button"
                onClick={() => fold.setAll(!fold.anyFolded)}
                data-testid="fold-all"
                className="inline-flex items-center gap-1 rounded-chip px-1.5 py-0.5 text-sm text-muted transition-[color] duration-[var(--dur-micro)] hover:text-ink"
              >
                <ChevronDown aria-hidden className={cn("size-4", fold.anyFolded && "-rotate-90")} />
                {fold.anyFolded ? t("expandAll") : t("collapseAll")}
              </button>
            </div>
          ) : null}
          {sections.map((section) => (
            <Section key={section.id} section={section} enhanced={enhanced} />
          ))}
          {footer}
        </article>
      </FoldingContext.Provider>
    </div>
  );
}

const INDENT = { 1: "pl-3", 2: "pl-6", 3: "pl-9" } as const;

/**
 * "On this page" as a tree (D113): each level indented, every link on the panel's one rule so the
 * current marker lines up. A heading with sub-headings folds them here, independently of the content.
 */
function OutlineList({
  items,
  reading,
  onFollow,
  listRef,
}: {
  items: OutlineHeading[];
  reading: string | null;
  onFollow: (id: string) => void;
  listRef?: RefObject<HTMLOListElement | null>;
}) {
  const t = useTranslations("learn");
  const [folded, setFolded] = useState<ReadonlySet<string>>(() => new Set());
  const toggle = (id: string) =>
    setFolded((f) => {
      const next = new Set(f);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });

  const render = (list: OutlineHeading[], top: boolean, id?: string, hidden?: boolean): ReactNode => (
    <ol
      ref={top ? listRef : undefined}
      id={id}
      hidden={hidden}
      className={cn(
        "flex flex-col gap-1",
        top && "relative min-h-0 overflow-y-auto overscroll-contain border-l border-rule",
        !top && "mt-1",
      )}
    >
      {list.map((h) => (
        <li key={h.id}>
          <div className="flex items-center gap-1">
            <a
              href={`#${h.id}`}
              onClick={() => onFollow(h.id)}
              aria-current={h.id === reading ? "location" : undefined}
              className={cn(
                "-ml-px block min-w-0 flex-1 border-l border-transparent py-1 text-sm text-muted transition-[color,border-color] duration-[var(--dur-micro)] hover:border-rule-2 hover:text-ink aria-[current=location]:border-accent aria-[current=location]:text-ink",
                INDENT[h.level],
              )}
            >
              {h.heading}
            </a>
            {h.children.length ? (
              <button
                type="button"
                onClick={() => toggle(h.id)}
                aria-expanded={!folded.has(h.id)}
                aria-controls={`toc-${h.id}`}
                aria-label={t("foldOutline", { heading: h.heading })}
                className="inline-flex size-6 shrink-0 items-center justify-center rounded-chip text-muted transition-[color] duration-[var(--dur-micro)] hover:text-ink"
              >
                <ChevronDown
                  aria-hidden
                  className={cn(
                    "size-4 motion-safe:transition-transform motion-safe:duration-[var(--dur-micro)]",
                    folded.has(h.id) && "-rotate-90",
                  )}
                />
              </button>
            ) : null}
          </div>
          {h.children.length ? render(h.children, false, `toc-${h.id}`, folded.has(h.id)) : null}
        </li>
      ))}
    </ol>
  );
  return render(items, true);
}
