"use client";

import {
  createContext,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type RefObject,
} from "react";
import type { Outline } from "./outline";

/**
 * Folding by heading (D113). A folded heading hides its own body and every section it owns; the
 * hidden parts get `hidden="until-found"` so the browser's find-in-page and fragment links can
 * still reach them (they fire `beforematch`, which unfolds every heading above the match). Default:
 * nothing folded. The folded headings of a page are kept in localStorage; a #link wins over them.
 * Printing shows everything.
 */
export type Folding = {
  /** The heading's own body is hidden. */
  isFolded: (id: string) => boolean;
  /** The whole section is hidden: a heading above it is folded. */
  isHidden: (id: string) => boolean;
  toggle: (id: string) => void;
  /** Unfolds every heading above the section, and the section itself when it is a heading. */
  reveal: (id: string) => void;
  /** Reveals the section, then scrolls to it once the page shows it. */
  revealAndScroll: (id: string) => void;
  setAll: (folded: boolean) => void;
  anyFolded: boolean;
  /** The ids a heading's toggle controls: its body and the sections it owns. */
  controls: (id: string) => string;
};

export const FoldingContext = createContext<Folding | null>(null);

export const bodyId = (sectionId: string) => `${sectionId}-body`;

const storageKey = (path: string) => `cc:folded:${path}`;

function readSaved(path: string): string[] {
  try {
    const raw = window.localStorage.getItem(storageKey(path));
    const list: unknown = raw ? JSON.parse(raw) : [];
    return Array.isArray(list) ? list.filter((x): x is string => typeof x === "string") : [];
  } catch {
    return []; // storage blocked or the value is not ours: start unfolded
  }
}

function save(path: string, ids: string[]) {
  try {
    if (ids.length) window.localStorage.setItem(storageKey(path), JSON.stringify(ids));
    else window.localStorage.removeItem(storageKey(path));
  } catch {
    // Storage blocked or full: folding still works for this visit.
  }
}

export function useFolding(outline: Outline): Folding {
  const [folded, setFolded] = useState<ReadonlySet<string>>(() => new Set());
  const [printing, setPrinting] = useState(false);
  const loaded = useRef(false);
  const pendingScroll = useRef<string | null>(null);
  const headingIds = useMemo(() => new Set(outline.headings.map((h) => h.id)), [outline]);

  const without = useCallback(
    (set: ReadonlySet<string>, id: string) => {
      const next = new Set(set);
      for (const h of outline.above[id] ?? []) next.delete(h);
      next.delete(id);
      return next;
    },
    [outline],
  );

  // Saved state first, then the #link of the address: it must show, whatever was folded last time.
  useEffect(() => {
    let next: ReadonlySet<string> = new Set(readSaved(window.location.pathname).filter((id) => headingIds.has(id)));
    const hash = hashTarget(outline);
    // A document loads after the page, so the browser's own jump to "#section" (course map links, F3) found nothing.
    if (hash) {
      next = without(next, hash);
      pendingScroll.current = hash;
    }
    loaded.current = true;
    // Read after hydration: posts are server-rendered, and the server knows neither the address's #link nor storage.
    // eslint-disable-next-line react-hooks/set-state-in-effect -- syncing once from localStorage and the address
    setFolded(next);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once per page
  }, []);

  useEffect(() => {
    if (loaded.current) save(window.location.pathname, [...folded]);
  }, [folded]);

  useEffect(() => {
    const id = pendingScroll.current;
    if (!id) return;
    pendingScroll.current = null;
    document.getElementById(id)?.scrollIntoView?.({ block: "start" });
  }, [folded]);

  // A #link followed later (the address bar, a link elsewhere on the page) shows its target too.
  useEffect(() => {
    const onHash = () => {
      const id = hashTarget(outline);
      if (!id) return;
      pendingScroll.current = id;
      setFolded((f) => without(f, id));
    };
    window.addEventListener("hashchange", onHash);
    return () => window.removeEventListener("hashchange", onHash);
  }, [outline, without]);

  // Browsers without hidden="until-found" hide folded parts completely: unfold for printing.
  useEffect(() => {
    const before = () => setPrinting(true);
    const after = () => setPrinting(false);
    window.addEventListener("beforeprint", before);
    window.addEventListener("afterprint", after);
    return () => {
      window.removeEventListener("beforeprint", before);
      window.removeEventListener("afterprint", after);
    };
  }, []);

  return useMemo<Folding>(() => {
    const isFolded = (id: string) => !printing && folded.has(id);
    return {
      isFolded,
      isHidden: (id) => !printing && (outline.above[id] ?? []).some((h) => folded.has(h)),
      toggle: (id) =>
        setFolded((f) => {
          const next = new Set(f);
          if (next.has(id)) next.delete(id);
          else next.add(id);
          return next;
        }),
      reveal: (id) => setFolded((f) => without(f, id)),
      revealAndScroll: (id) => {
        pendingScroll.current = id;
        setFolded((f) => without(f, id));
      },
      setAll: (fold) => setFolded(fold ? new Set(headingIds) : new Set()),
      anyFolded: folded.size > 0,
      controls: (id) => [bodyId(id), ...(outline.owns[id] ?? [])].join(" "),
    };
  }, [folded, printing, outline, headingIds, without]);
}

/** How far the reader scrolls, in pixels, before the mark of "On this page" follows them again. */
const SCROLLED_ON = 40;

/**
 * The heading "On this page" marks while it folds with the content (D113). Folding the section being
 * read moves another heading to the reading line; the reader is still at the part they folded, so its
 * nearest heading still shown keeps the mark until they scroll on.
 */
export function useMarkedHeading(outline: Outline, fold: Folding, reading: string | null): string | null {
  const [seen, setSeen] = useState(fold);
  const [held, setHeld] = useState<string | null>(null);
  const gone = (id: string) => fold.isHidden(id) || fold.isFolded(id);
  if (seen !== fold) {
    setSeen(fold);
    const place = held ?? reading;
    setHeld(place && gone(place) ? place : null);
  }
  useEffect(() => {
    if (!held) return;
    let start: number | null = null; // the first scroll is the page keeping the reader's place
    const onScroll = () => {
      start ??= window.scrollY;
      if (Math.abs(window.scrollY - start) > SCROLLED_ON) setHeld(null);
    };
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, [held]);
  const place = held ?? reading;
  return (place && (outline.above[place] ?? []).find((id) => fold.isFolded(id))) || place;
}

/**
 * Folds or opens a heading from outside the text and keeps the reader's place (D113): the first
 * section on the screen that is still shown stays where it was. A heading that was folded while its
 * text ran over the top of the screen cannot hold the place; when nothing else can, the folded
 * heading (or the one it is folded into) comes to the top.
 */
export function keepPlace(sectionIds: string[], toggled: string, change: () => void) {
  const sections = sectionIds.map((id) => document.getElementById(id)).filter((el): el is HTMLElement => el !== null);
  // The sections' scroll margin is the space the sticky header takes.
  const top = parseFloat(getComputedStyle(sections[0] ?? document.body).scrollMarginTop) || 0;
  const onScreen = sections
    .filter((el) => !el.hasAttribute("hidden"))
    .map((el) => ({ el, before: el.getBoundingClientRect() }))
    .filter(({ before }) => before.bottom > top && before.top < window.innerHeight);
  const heading = document.getElementById(toggled);
  const wasOpen = !document.getElementById(bodyId(toggled))?.hasAttribute("hidden");
  change();
  const anchor = onScreen.find(
    ({ el, before }) => !el.hasAttribute("hidden") && !(wasOpen && el === heading && before.top < top),
  );
  if (anchor) {
    const moved = anchor.el.getBoundingClientRect().top - anchor.before.top;
    if (moved) window.scrollBy({ top: moved, behavior: "instant" });
  } else if (onScreen.length) heading?.scrollIntoView?.({ block: "start", behavior: "instant" });
}

// Feature check once: without support the value falls back to a plain `hidden` (hidden from find-in-page too).
const untilFound = () => typeof document !== "undefined" && "onbeforematch" in document.body;

/**
 * Hides an element with `hidden="until-found"` (plain `hidden` where the browser lacks it) and
 * calls onReveal when the browser reveals it for find-in-page or a fragment. React 19 renders
 * `hidden` only as a boolean, so the attribute is set here and React never writes it.
 */
export function useHiddenUntilFound(ref: RefObject<HTMLElement | null>, hidden: boolean, onReveal: () => void) {
  const reveal = useRef(onReveal);
  useEffect(() => {
    reveal.current = onReveal;
  });
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    if (hidden) el.setAttribute("hidden", untilFound() ? "until-found" : "");
    else el.removeAttribute("hidden");
  }, [ref, hidden]);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const on = () => reveal.current();
    el.addEventListener("beforematch", on);
    return () => el.removeEventListener("beforematch", on);
  }, [ref]);
}

/** The heading the address's #link names, or null: a malformed escape or a key that is not a heading is ignored. */
function hashTarget(outline: Outline): string | null {
  try {
    const id = decodeURIComponent(window.location.hash.slice(1));
    return id && Object.hasOwn(outline.above, id) ? id : null;
  } catch {
    return null;
  }
}
