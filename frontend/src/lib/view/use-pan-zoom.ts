"use client";

import { useCallback, useEffect, useLayoutEffect, useRef, useState, type PointerEvent } from "react";
import { centreView, clampPan, fitView, overflows, zoomAt, ZOOM, type Size, type View } from "./pan-zoom";

/**
 * Pan and zoom on a viewport element (F20 review 3 and 4, D106). Mouse and pen: a drag pans at every zoom; Ctrl/⌘ +
 * wheel zooms (trackpad pinch arrives as that too); a plain wheel is never taken, so the page scrolls. Touch: two
 * fingers pinch and pan; one finger pans only when `touchPan` is on (the caller's expanded or armed stage), otherwise
 * the page scrolls (`touch-action`), and a tap that did not move calls `onTouchTap`. A drag of more than 4 px never
 * becomes a click on what it started on. Soft bounds (`clampPan`) keep part of the drawing in view.
 */
export function usePanZoom({
  world,
  viewport,
  floor,
  cap,
  pad = 0,
  touchPan = false,
  onTouchTap,
}: {
  world: Size;
  viewport: Size;
  floor: number;
  cap: number;
  pad?: number;
  touchPan?: boolean;
  onTouchTap?: () => void;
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
    setView((v) => (fittedRef.current ? fit() : clampPan(v, world, viewport)));
  }, [fit, world, viewport]);

  const apply = useCallback(
    (v: View, isFit = false) => {
      const next = clampPan(v, world, viewport);
      // Set at once: several wheel events in one frame each build on the last.
      viewRef.current = next;
      setView(next);
      setFitted(isFit);
    },
    [world, viewport],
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
  const centre = useCallback(() => apply(centreView(viewRef.current, world, viewport)), [apply, world, viewport]);
  const panBy = useCallback(
    (dx: number, dy: number) => {
      const v = viewRef.current;
      apply({ ...v, x: v.x + dx, y: v.y + dy });
    },
    [apply],
  );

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
    | { kind: "drag"; x: number; y: number; v: View; moved: boolean; id: number; touch: boolean }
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
    const p = local(e);
    const touch = e.pointerType === "touch";
    gesture.current = { kind: "drag", x: p.x, y: p.y, v: viewRef.current, moved: false, id: e.pointerId, touch };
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
    // One finger on an unarmed inline stage belongs to the page: no pan, and no tap either.
    if (g.touch && !touchPan) {
      g.moved = true;
      return;
    }
    if (!g.moved) {
      g.moved = true;
      dragged.current = true;
      ref.current?.setPointerCapture?.(g.id);
    }
    apply({ s: g.v.s, x: g.v.x + p.x - g.x, y: g.v.y + p.y - g.y });
  };
  const onPointerEnd = (e: PointerEvent<HTMLDivElement>) => {
    const g = gesture.current;
    if (e.type === "pointerup" && g?.kind === "drag" && g.touch && !g.moved && pointers.current.size === 1)
      onTouchTap?.();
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
    centre,
    panBy,
    handlers: {
      onPointerDown,
      onPointerMove,
      onPointerUp: onPointerEnd,
      onPointerCancel: onPointerEnd,
      onClickCapture,
    },
  };
}
