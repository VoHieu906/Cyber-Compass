"use client";

import { useCallback, useEffect, useLayoutEffect, useRef, useState, type PointerEvent } from "react";
import { clampPan, fitView, overflows, zoomAt, ZOOM, type Size, type View } from "./pan-zoom";

/**
 * Pan and zoom on a viewport element (F20 review 3, D106). Mouse: drag pans; Ctrl/⌘ + wheel zooms (trackpad pinch
 * arrives as that too); a plain wheel is never taken, so the page scrolls. Touch: two fingers pinch; one finger pans
 * only while the drawing is larger than the viewport (`touch-action` lets the page scroll otherwise). A drag never
 * becomes a click on what it started on.
 */
export function usePanZoom({
  world,
  viewport,
  floor,
  cap,
  pad = 0,
}: {
  world: Size;
  viewport: Size;
  floor: number;
  cap: number;
  pad?: number;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const fit = useCallback(() => fitView(world, viewport, floor, cap, pad), [world, viewport, floor, cap, pad]);
  const [view, setView] = useState<View>(fit);
  const [fitted, setFitted] = useState(true);
  const viewRef = useRef(view);
  const fittedRef = useRef(fitted);
  useLayoutEffect(() => {
    viewRef.current = view;
    fittedRef.current = fitted;
  });

  // A new drawing or a new viewport size starts again from Fit if the learner was at Fit; otherwise it stays in view.
  useLayoutEffect(() => {
    setView((v) => (fittedRef.current ? fit() : clampPan(v, world, viewport, pad)));
  }, [fit, world, viewport, pad]);

  const apply = useCallback(
    (v: View, isFit = false) => {
      const next = clampPan(v, world, viewport, pad);
      // Set at once: several wheel events in one frame each build on the last.
      viewRef.current = next;
      setView(next);
      setFitted(isFit);
    },
    [world, viewport, pad],
  );
  const zoomBy = useCallback(
    (factor: number, at?: { x: number; y: number }) =>
      apply(zoomAt(viewRef.current, factor, at?.x ?? viewport.w / 2, at?.y ?? viewport.h / 2)),
    [apply, viewport],
  );
  const toFit = useCallback(() => {
    const next = fit();
    viewRef.current = next;
    setView(next);
    setFitted(true);
  }, [fit]);
  const toActual = useCallback(() => zoomBy(1 / viewRef.current.s), [zoomBy]);

  // Ctrl/⌘ + wheel zooms at the cursor; nothing else on the wheel is ours.
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const onWheel = (e: WheelEvent) => {
      if (!e.ctrlKey && !e.metaKey) return;
      e.preventDefault();
      const r = el.getBoundingClientRect();
      zoomBy(Math.exp(-e.deltaY * 0.0025), { x: e.clientX - r.left, y: e.clientY - r.top });
    };
    el.addEventListener("wheel", onWheel, { passive: false });
    return () => el.removeEventListener("wheel", onWheel);
  }, [zoomBy]);

  const pointers = useRef(new Map<number, { x: number; y: number }>());
  const gesture = useRef<
    | { kind: "drag"; x: number; y: number; v: View; moved: boolean; id: number }
    | { kind: "pinch"; d: number; mid: { x: number; y: number }; v: View }
    | null
  >(null);
  const dragged = useRef(false);
  const over = overflows(view, world, viewport);

  const local = (e: { clientX: number; clientY: number }) => {
    const r = ref.current!.getBoundingClientRect();
    return { x: e.clientX - r.left, y: e.clientY - r.top };
  };
  const onPointerDown = (e: PointerEvent<HTMLDivElement>) => {
    if (e.pointerType === "mouse" && e.button !== 0) return;
    if (pointers.current.size === 0) dragged.current = false;
    pointers.current.set(e.pointerId, local(e));
    if (pointers.current.size === 2) {
      const [a, b] = [...pointers.current.values()];
      gesture.current = {
        kind: "pinch",
        d: Math.hypot(a.x - b.x, a.y - b.y),
        mid: { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 },
        v: viewRef.current,
      };
      return;
    }
    // One finger on a drawing that fits leaves the page to scroll.
    if (e.pointerType === "touch" && !over) return;
    const p = local(e);
    gesture.current = { kind: "drag", x: p.x, y: p.y, v: viewRef.current, moved: false, id: e.pointerId };
  };
  const onPointerMove = (e: PointerEvent<HTMLDivElement>) => {
    if (!pointers.current.has(e.pointerId)) return;
    pointers.current.set(e.pointerId, local(e));
    const g = gesture.current;
    if (!g) return;
    if (g.kind === "pinch") {
      const [a, b] = [...pointers.current.values()];
      if (!a || !b) return;
      const mid = { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 };
      const z = zoomAt(g.v, Math.hypot(a.x - b.x, a.y - b.y) / Math.max(1, g.d), g.mid.x, g.mid.y);
      apply({ s: z.s, x: z.x + mid.x - g.mid.x, y: z.y + mid.y - g.mid.y });
      dragged.current = true;
      return;
    }
    const p = local(e);
    if (!g.moved && Math.hypot(p.x - g.x, p.y - g.y) < 4) return;
    if (!g.moved) {
      g.moved = true;
      dragged.current = true;
      ref.current?.setPointerCapture?.(g.id);
    }
    apply({ s: g.v.s, x: g.v.x + p.x - g.x, y: g.v.y + p.y - g.y });
  };
  const onPointerEnd = (e: PointerEvent<HTMLDivElement>) => {
    pointers.current.delete(e.pointerId);
    if (pointers.current.size > 0) return;
    gesture.current = null;
    // The click that ends a drag comes right after; a pinch has none, so the next tap must not be swallowed.
    setTimeout(() => (dragged.current = false), 0);
  };
  // Swallows the click that ends a drag, before it reaches a chip.
  const onClickCapture = (e: React.MouseEvent) => {
    if (!dragged.current) return;
    dragged.current = false;
    e.stopPropagation();
    e.preventDefault();
  };

  return {
    ref,
    view,
    fitted,
    overflowing: over,
    apply,
    zoomIn: () => zoomBy(ZOOM.step),
    zoomOut: () => zoomBy(1 / ZOOM.step),
    fit: toFit,
    actual: toActual,
    handlers: {
      onPointerDown,
      onPointerMove,
      onPointerUp: onPointerEnd,
      onPointerCancel: onPointerEnd,
      onClickCapture,
    },
  };
}
