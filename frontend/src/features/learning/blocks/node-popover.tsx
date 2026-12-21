"use client";

import { useTranslations } from "next-intl";
import { useCallback, useEffect, useRef, type ReactNode } from "react";
import { AnchoredPopover } from "@/components/shared/anchored-popover";

type Anchor = () => HTMLElement | SVGElement | null | undefined;

const FOCUSABLE = "a[href], button, [tabindex]:not([tabindex='-1'])";

/**
 * A node's details beside the node (D111): the layer stack's `AnchoredPopover` (D106) for the diagram blocks that
 * used to show them in a panel under the drawing (tree, flow and its loop, topology, cluster). Keep it rendered: the
 * visually hidden live region names the selection, and the popover shows while `title` is set. A diagram's nodes
 * are tab stops of their own, so Tab on the open node moves into the popover and Shift+Tab from its first stop goes
 * back to the node; Escape, a click outside and the close button close it and return focus to the node. The node and
 * anything else that selects carries `data-selects`, so a click on it moves the popover instead of closing it.
 */
export function NodePopover({
  id,
  title,
  anchor,
  within,
  scope,
  announce,
  onClose,
  children,
}: {
  /** The selected node, or null when nothing is selected: a new id opens a new popover. */
  id: string | null;
  title: string;
  anchor: Anchor;
  /** The diagram's scrolling box: the popover closes when the node scrolls out of it. */
  within?: () => HTMLElement | null | undefined;
  /** The block: a click on another of its nodes moves the popover; a node in another block closes it. */
  scope: () => HTMLElement | null | undefined;
  /** What the live region says on a selection (the dialog is not focused): the name and the detail by default. */
  announce?: string;
  onClose: () => void;
  children?: ReactNode;
}) {
  const t = useTranslations("common");
  const body = useRef<HTMLDivElement>(null);
  const stops = useCallback(() => {
    const dialog = body.current?.closest<HTMLElement>("[role=dialog]");
    return dialog ? [...dialog.querySelectorAll<HTMLElement>(FOCUSABLE)] : [];
  }, []);

  useEffect(() => {
    if (id === null) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Tab") return;
      const at = anchor();
      const first = stops()[0];
      if (!e.shiftKey && at && document.activeElement === at && first) {
        e.preventDefault();
        first.focus();
      } else if (e.shiftKey && first && document.activeElement === first && at) {
        e.preventDefault();
        (at as HTMLElement).focus();
      }
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [id, anchor, stops]);

  return (
    <>
      <p className="sr-only" aria-live="polite">
        {id === null ? "" : (announce ?? title)}
      </p>
      {id !== null ? (
        <AnchoredPopover
          key={id}
          anchor={anchor}
          within={within}
          scope={scope}
          closeWithoutAnchor
          label={title}
          closeLabel={t("close")}
          onClose={onClose}
          testId="node-popover"
        >
          <div ref={body} className="flex flex-col gap-2 text-sm">
            <p className="font-title text-ink">{title}</p>
            {children}
          </div>
        </AnchoredPopover>
      ) : null}
    </>
  );
}

/** The one line under a diagram that says its marked nodes open details (print shows the text version instead). */
export function SelectHint({ children }: { children: ReactNode }) {
  return <p className="text-sm text-muted print:hidden">{children}</p>;
}

/**
 * For a drawing whose nodes carry `data-node-id` inside a `data-graph-scroll` box: `box` goes on the block's root,
 * `anchor` finds the selected node and `within` the scrolling box.
 */
export function useNodeAnchor(selected: string | null | undefined) {
  const box = useRef<HTMLDivElement>(null);
  const anchor = useCallback(
    () =>
      selected
        ? box.current?.querySelector<SVGGElement | HTMLElement>(`[data-node-id="${CSS.escape(selected)}"]`)
        : null,
    [selected],
  );
  const within = useCallback(() => box.current?.querySelector<HTMLElement>("[data-graph-scroll]"), []);
  const scope = useCallback(() => box.current, []);
  return { box, anchor, within, scope };
}
