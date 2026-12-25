"use client";

import { ChevronDown, Ellipsis } from "lucide-react";
import { useTranslations } from "next-intl";
import {
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type PointerEvent,
  type ReactNode,
  type RefObject,
} from "react";
import { flushSync } from "react-dom";
import { goTo, useCompassPageItems } from "@/features/compass/page-items";
import { useNavPrefs } from "@/features/shortcuts/prefs";
import { useActiveSection } from "@/lib/use-active-section";
import { cn } from "@/lib/utils";
import { FoldingContext, keepPlace, useFolding, useMarkedHeading, type Folding } from "../folding";
import { buildOutline, threadRails, type OutlineHeading } from "../outline";
import type { LessonSection } from "../types";
import { Section } from "./sections";

/**
 * The reading layout of a block document (a lesson or a blog post, D55): the sticky "On this page"
 * list with the section being read, the compass's page items, and the sections. Each document
 * type supplies its own header and footer. `enhanced` turns on the long-read additions (heading
 * links, heavy blocks mounted near the viewport), used by posts only for now.
 *
 * Headings have levels and fold (D113): the content folds by heading, and the list, a tree, draws
 * those same folds, or keeps its own when the learner turned the setting off. Following an item of
 * the list unfolds the content's headings above it. Every open heading draws a rail down to the end of its
 * part, like a comment thread; the rails of the heading being read, and the one pointed at, stand out.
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
  const { syncOutlineFolding } = useNavPrefs();
  const reading = useActiveSection(headed.map((s) => s.id));
  // Show the target before the browser (or goTo) scrolls to it: flushSync commits the unfolding first.
  const follow = (id: string) => flushSync(() => fold.reveal(id));
  const readingChain = reading ? [...(outline.above[reading] ?? []), reading] : [];
  // The rail is for the pointer only; the heading's button does the same for the keyboard and screen readers.
  const collapse = (id: string) => {
    flushSync(() => fold.toggle(id));
    // The rail is gone from under the pointer, so no event says the pointer left it.
    thread.current?.querySelector("[data-lit]")?.removeAttribute("data-lit");
    // Folded from far down its part, the heading may be above the screen: do not lose the reader.
    document.getElementById(id)?.scrollIntoView?.({ block: "nearest" });
  };
  const foldFromList = (id: string) =>
    keepPlace(
      sections.map((section) => section.id),
      id,
      () => flushSync(() => fold.toggle(id)),
    );
  const nearestShown = useMarkedHeading(outline, fold, reading);
  const marked = syncOutlineFolding ? nearestShown : reading;
  const thread = useRef<HTMLDivElement>(null);
  // A heading opened under the pointer is already lit: light the rail that has just appeared with it.
  useLayoutEffect(() => {
    const id = thread.current?.querySelector<HTMLElement>("[data-lit]")?.dataset.thread;
    if (id) markThread(thread.current!, id);
  }, [fold]);
  const list = useRef<HTMLOListElement>(null);
  // A long list scrolls on its own: keep the section being read in view inside it.
  useEffect(() => {
    const box = list.current;
    const item = box?.querySelector<HTMLElement>('[aria-current="location"]');
    if (!box || !item) return;
    if (item.offsetTop < box.scrollTop || item.offsetTop + item.offsetHeight > box.scrollTop + box.clientHeight) {
      box.scrollTop = item.offsetTop + item.offsetHeight / 2 - box.clientHeight / 2;
    }
  }, [marked]);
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
          <OutlineList
            items={outline.tree}
            marked={marked}
            onFollow={follow}
            listRef={list}
            content={syncOutlineFolding ? { fold, toggle: foldFromList } : null}
          />
        </nav>
      </aside>

      <FoldingContext.Provider value={fold}>
        <article className="reading-column flex max-w-reading min-w-0 flex-col gap-10 text-[1.0625rem] leading-[1.7] text-ink-2">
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
          {sections.length ? (
            <div ref={thread} className="doc-thread" onPointerOver={lightThread} onPointerLeave={lightThread}>
              {threadRails(sections, outline, fold).map((r) => (
                <div
                  key={r.id}
                  aria-hidden
                  data-testid="thread-rail"
                  data-thread={r.id}
                  data-level={r.level}
                  data-active={readingChain.includes(r.id) || undefined}
                  className="thread-rail"
                  style={{ gridRow: `${r.from} / ${r.to}`, "--depth": r.depth, "--rank": r.rank } as CSSProperties}
                >
                  <span onClick={() => collapse(r.id)} />
                </div>
              ))}
              {sections.map((section, i) => (
                <Section
                  key={section.id}
                  section={section}
                  enhanced={enhanced}
                  thread={{
                    row: i + 1,
                    depth: outline.above[section.id].length + (section.id in outline.owns ? 1 : 0),
                  }}
                />
              ))}
            </div>
          ) : null}
          {footer}
        </article>
      </FoldingContext.Provider>
    </div>
  );
}

/**
 * Marks the rail and the heading the mouse is on (`data-lit`). Set on the elements, not in state: a
 * mouse move must not render the whole document again. A finger does not hover.
 */
function lightThread(e: PointerEvent<HTMLElement>) {
  const over = e.type === "pointerleave" || e.pointerType === "touch" ? null : (e.target as Element);
  markThread(e.currentTarget, over?.closest<HTMLElement>("[data-thread]")?.dataset.thread);
}

function markThread(root: HTMLElement, id: string | undefined) {
  for (const el of root.querySelectorAll<HTMLElement>("[data-thread]"))
    el.toggleAttribute("data-lit", el.dataset.thread === id);
}

const INDENT = { 1: "pl-3", 2: "pl-6", 3: "pl-9" } as const;

/**
 * "On this page" as a tree (D113): each level indented, every link on the panel's one rule so the
 * current marker lines up. A heading with sub-headings folds them here: with the content when `content`
 * is given, else on its own (those folds are kept while the setting is on, for when it is turned off).
 */
function OutlineList({
  items,
  marked,
  onFollow,
  listRef,
  content,
}: {
  items: OutlineHeading[];
  marked: string | null;
  onFollow: (id: string) => void;
  listRef?: RefObject<HTMLOListElement | null>;
  content: { fold: Folding; toggle: (id: string) => void } | null;
}) {
  const t = useTranslations("learn");
  const [ownFolds, setOwnFolds] = useState<ReadonlySet<string>>(() => new Set());
  const toggleOwn = (id: string) =>
    setOwnFolds((f) => {
      const next = new Set(f);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  const toggle = content?.toggle ?? toggleOwn;
  const isFolded = (id: string) => (content ? content.fold.isFolded(id) : ownFolds.has(id));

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
              aria-current={h.id === marked ? "location" : undefined}
              className={cn(
                "-ml-px block min-w-0 flex-1 border-l border-transparent py-1 text-sm text-muted transition-[color,border-color] duration-[var(--dur-micro)] hover:border-rule-2 hover:text-ink aria-[current=location]:border-accent aria-[current=location]:text-ink",
                INDENT[h.level],
              )}
            >
              {h.heading}
              {content && !h.children.length && isFolded(h.id) ? (
                <>
                  {" "}
                  <Ellipsis aria-hidden className="ml-0.5 inline size-3.5 align-middle" />
                  <span className="sr-only">({t("outlineFolded")})</span>
                </>
              ) : null}
            </a>
            {h.children.length ? (
              <button
                type="button"
                onClick={() => toggle(h.id)}
                aria-expanded={!isFolded(h.id)}
                aria-controls={content ? `toc-${h.id} ${content.fold.controls(h.id)}` : `toc-${h.id}`}
                aria-label={t("foldOutline", { heading: h.heading })}
                className="inline-flex size-6 shrink-0 items-center justify-center rounded-chip text-muted transition-[color] duration-[var(--dur-micro)] hover:text-ink"
              >
                <ChevronDown
                  aria-hidden
                  className={cn(
                    "size-4 motion-safe:transition-transform motion-safe:duration-[var(--dur-micro)]",
                    isFolded(h.id) && "-rotate-90",
                  )}
                />
              </button>
            ) : null}
          </div>
          {h.children.length ? render(h.children, false, `toc-${h.id}`, isFolded(h.id)) : null}
        </li>
      ))}
    </ol>
  );
  return render(items, true);
}
