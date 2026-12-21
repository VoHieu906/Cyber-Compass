"use client";

import { X } from "lucide-react";
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { cn } from "@/lib/utils";
import { placePopover, type Box, type Placement } from "@/lib/view/popover";

/**
 * A non-modal details popover anchored to an element (F20 review 3, D106). Fixed to the viewport, so it never changes
 * the layout or adds a scrollbar; placed right, left, top or bottom of the anchor (the first that fits without
 * covering the anchor or `avoid`), with an arrow at the anchor. Below 640 px it is a bottom sheet. It follows the
 * anchor whenever `version` changes (pan, zoom) and on scroll or resize, and closes when the anchor leaves `within`.
 * Escape and a click outside close it (`onClose`); focus inside it then returns to the anchor. It never prints: the
 * block's text version and print list carry the same details.
 */
export function AnchoredPopover({
  anchor,
  avoid,
  within,
  version,
  scope,
  closeWithoutAnchor,
  label,
  closeLabel,
  onClose,
  testId,
  children,
}: {
  /** Getters, read only in effects and handlers: the anchor and the area it must stay in. */
  anchor: () => HTMLElement | SVGElement | null | undefined;
  /** Elements the popover must not cover (the anchor's own labels). */
  avoid?: () => (Element | null | undefined)[];
  /** The visible area of the anchor (a pan-and-zoom stage): leaving it closes the popover. */
  within?: () => HTMLElement | null | undefined;
  version?: unknown;
  /** Where a click on something that selects (`data-selects`) moves the popover rather than closing it; anywhere when absent. */
  scope?: () => HTMLElement | null | undefined;
  /** Close when the anchor is gone (its drawing changed layout), instead of staying where it was. */
  closeWithoutAnchor?: boolean;
  label: string;
  closeLabel: string;
  onClose: () => void;
  testId?: string;
  children: ReactNode;
}) {
  const ref = useRef<HTMLDivElement>(null);
  // Focus goes back to what opened the popover (a chip, or a list button when the anchor cannot take focus).
  const opener = useRef<HTMLElement | SVGElement | null>(null);
  useEffect(() => {
    const active = document.activeElement;
    opener.current = active instanceof HTMLElement || active instanceof SVGElement ? active : null;
  }, []);
  const [place, setPlace] = useState<(Placement & { sheet: false }) | { sheet: true } | null>(null);
  const close = useCallback(() => {
    if (ref.current?.contains(document.activeElement)) {
      const back = opener.current?.isConnected && opener.current !== document.body ? opener.current : anchor();
      back?.focus({ preventScroll: true });
    }
    onClose();
  }, [anchor, onClose]);

  const update = useCallback(() => {
    const el = ref.current;
    const at = anchor();
    if (el && !at && closeWithoutAnchor) return onClose();
    if (!el || !at) return;
    const a = at.getBoundingClientRect();
    const area = within?.();
    if (area) {
      const w = area.getBoundingClientRect();
      if (a.right < w.left || a.left > w.right || a.bottom < w.top || a.top > w.bottom) return close();
    }
    if (window.innerWidth < 640) return setPlace({ sheet: true });
    const box = (r: DOMRect): Box => ({ x: r.left, y: r.top, w: r.width, h: r.height });
    const p = placePopover(
      box(a),
      { w: el.offsetWidth, h: el.offsetHeight },
      { x: 0, y: 0, w: document.documentElement.clientWidth, h: window.innerHeight },
      (avoid?.() ?? []).filter((x): x is Element => !!x).map((x) => box(x.getBoundingClientRect())),
    );
    setPlace({ ...p, sheet: false });
  }, [anchor, avoid, within, close, closeWithoutAnchor, onClose]);

  // Placed on the next frame (it stays invisible until then), so a pan never sets state inside the effect itself.
  useLayoutEffect(() => {
    const id = requestAnimationFrame(update);
    return () => cancelAnimationFrame(id);
  }, [update, version]);
  useEffect(() => {
    window.addEventListener("scroll", update, true);
    window.addEventListener("resize", update);
    return () => {
      window.removeEventListener("scroll", update, true);
      window.removeEventListener("resize", update);
    };
  }, [update]);
  useEffect(() => {
    // A click anywhere but the popover or something that selects (a chip, a header, a badge, a label, a list
    // button) closes it; a drag on the stage is not a click.
    const onClick = (e: MouseEvent) => {
      const t = e.target as Element | null;
      const selects = t?.closest("[data-selects]");
      if (!t || ref.current?.contains(t) || (selects && (!scope || scope()?.contains(selects)))) return;
      close();
    };
    // Escape closes it wherever focus is (a list button outside the stage too), unless something else took the key.
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !e.defaultPrevented) close();
    };
    document.addEventListener("click", onClick);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("click", onClick);
      document.removeEventListener("keydown", onKey);
    };
  }, [close, scope]);

  const sheet = place?.sheet === true;
  const p = place && !place.sheet ? place : null;
  const arrow = p
    ? p.side === "right"
      ? { left: -7, top: p.arrow - 7, borderRight: 0, borderTop: 0 }
      : p.side === "left"
        ? { right: -7, top: p.arrow - 7, borderLeft: 0, borderBottom: 0 }
        : p.side === "top"
          ? { bottom: -7, left: p.arrow - 7, borderLeft: 0, borderTop: 0 }
          : { top: -7, left: p.arrow - 7, borderRight: 0, borderBottom: 0 }
    : null;
  return (
    <div
      ref={ref}
      role="dialog"
      aria-label={label}
      data-testid={testId}
      data-side={sheet ? "sheet" : p?.side}
      onKeyDown={(e) => {
        if (e.key !== "Escape") return;
        e.preventDefault();
        e.stopPropagation();
        close();
      }}
      className={cn(
        "fixed z-50 border border-rule-2 bg-paper-2 text-ink shadow-[var(--shadow-overlay)] print:hidden",
        sheet ? "inset-x-0 bottom-0 rounded-t-card" : "w-[min(20rem,calc(100vw-1rem))] rounded-card",
        !place && "invisible",
      )}
      style={p ? { left: p.x, top: p.y } : undefined}
    >
      {arrow ? (
        <span aria-hidden className="absolute size-3.5 rotate-45 border border-rule-2 bg-paper-2" style={arrow} />
      ) : null}
      {/* The arrow sits outside the box, so only this inner part scrolls. */}
      <div
        className={cn(
          "relative flex flex-col gap-3 overflow-y-auto",
          sheet ? "max-h-[50vh] p-5 pt-3 pb-16" : "max-h-[min(28rem,calc(100vh-1rem))] p-4 pr-9",
        )}
      >
        {sheet ? <span aria-hidden className="mx-auto h-1 w-10 shrink-0 rounded-full bg-rule-2" /> : null}
        {children}
      </div>
      <button
        type="button"
        aria-label={closeLabel}
        onClick={close}
        className="absolute top-2 right-2 rounded-control p-1 text-muted hover:text-ink focus-visible:outline-2 focus-visible:outline-focus"
      >
        <X aria-hidden className="size-4" />
      </button>
    </div>
  );
}
