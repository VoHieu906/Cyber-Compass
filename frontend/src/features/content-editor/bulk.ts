import type { Issue } from "@/lib/api/client";
import type { AdminLessonListItem } from "./types";

/**
 * Bulk actions on the lessons list (F18 Part A, D103): the selection, which rows an action
 * applies to, and the chunked run. Pure: the server stays the authority on every item, and a
 * row this file skips is never sent.
 */

export const BULK_ACTIONS = ["publish", "archive", "discard_draft", "delete"] as const;
export type BulkAction = (typeof BULK_ACTIONS)[number];

/** The most items one request may carry (D103); larger selections go in chunks. */
export const BULK_MAX = 50;

/** What a selected row remembers, so dialogs can name lessons the current filters hide. */
export type RowSnap = Pick<
  AdminLessonListItem,
  "id" | "title" | "status" | "has_unpublished_changes" | "published_at" | "lock_version"
>;
export const snap = (l: AdminLessonListItem): RowSnap => ({
  id: l.id,
  title: l.title,
  status: l.status,
  has_unpublished_changes: l.has_unpublished_changes,
  published_at: l.published_at,
  lock_version: l.lock_version,
});

// ---- selection ----

export type Selection = { rows: ReadonlyMap<number, RowSnap>; anchor: number | null };
export const EMPTY_SELECTION: Selection = { rows: new Map(), anchor: null };

export const isSelected = (s: Selection, id: number) => s.rows.has(id);
export const selectedRows = (s: Selection): RowSnap[] => [...s.rows.values()];

export function toggle(s: Selection, row: RowSnap): Selection {
  const rows = new Map(s.rows);
  if (rows.has(row.id)) rows.delete(row.id);
  else rows.set(row.id, row);
  return { rows, anchor: row.id };
}

/** Shift-click: every visible row between the anchor and `to` joins the selection (either direction). */
export function selectRange(s: Selection, visible: readonly RowSnap[], to: number): Selection {
  const end = visible.findIndex((r) => r.id === to);
  const start = s.anchor === null ? -1 : visible.findIndex((r) => r.id === s.anchor);
  if (end < 0 || start < 0) {
    const row = visible[end];
    return row ? toggle(s, row) : s;
  }
  const rows = new Map(s.rows);
  for (const r of visible.slice(Math.min(start, end), Math.max(start, end) + 1)) rows.set(r.id, r);
  return { rows, anchor: to };
}

export type HeaderState = "none" | "some" | "all";
/** The header checkbox is about the rows shown, never the hidden selection. */
export function headerState(s: Selection, visible: readonly RowSnap[]): HeaderState {
  const n = visible.filter((r) => s.rows.has(r.id)).length;
  return n === 0 ? "none" : n === visible.length ? "all" : "some";
}

export function setVisible(s: Selection, visible: readonly RowSnap[], on: boolean): Selection {
  const rows = new Map(s.rows);
  for (const r of visible) {
    if (on) rows.set(r.id, r);
    else rows.delete(r.id);
  }
  return { rows, anchor: s.anchor };
}

/** A refetch replaces the snapshots of the rows shown (fresh lock_version, status); others keep theirs. Same object when nothing changed. */
export function refresh(s: Selection, visible: readonly RowSnap[]): Selection {
  let rows: Map<number, RowSnap> | null = null;
  for (const r of visible) {
    const old = s.rows.get(r.id);
    if (old && JSON.stringify(old) !== JSON.stringify(r)) (rows ??= new Map(s.rows)).set(r.id, r);
  }
  return rows ? { rows, anchor: s.anchor } : s;
}

export function without(s: Selection, ids: Iterable<number>): Selection {
  const rows = new Map(s.rows);
  for (const id of ids) rows.delete(id);
  return { rows, anchor: s.anchor !== null && rows.has(s.anchor) ? s.anchor : null };
}

/** How many selected lessons the current filters do not show. */
export const hiddenCount = (s: Selection, visible: readonly RowSnap[]) =>
  s.rows.size - visible.filter((r) => s.rows.has(r.id)).length;

// ---- which rows an action applies to ----

export type SkipReason = "nothingToPublish" | "notPublished" | "nothingToDiscard" | "wasPublished";

/** From the row the list already has. `published_at` is set once a lesson was ever published (archived ones too). */
export function skipReason(action: BulkAction, r: RowSnap): SkipReason | null {
  switch (action) {
    case "publish":
      return r.status === "published" && !r.has_unpublished_changes ? "nothingToPublish" : null;
    case "archive":
      return r.status === "published" ? null : "notPublished";
    case "discard_draft":
      return r.published_at !== null && r.has_unpublished_changes ? null : "nothingToDiscard";
    case "delete":
      return r.published_at === null ? null : "wasPublished";
  }
}

export type Plan = { run: RowSnap[]; skipped: { row: RowSnap; reason: SkipReason }[] };
export function plan(action: BulkAction, rows: readonly RowSnap[]): Plan {
  const out: Plan = { run: [], skipped: [] };
  for (const row of rows) {
    const reason = skipReason(action, row);
    if (reason) out.skipped.push({ row, reason });
    else out.run.push(row);
  }
  return out;
}

/** An action is offered only when it applies to at least one selected row. */
export const disabledReason = (action: BulkAction, rows: readonly RowSnap[]): SkipReason | null => {
  const p = plan(action, rows);
  return p.run.length === 0 && p.skipped.length > 0 ? p.skipped[0].reason : null;
};

/** Archive, discard and delete always ask; publish asks only when it would publish more than one. */
export const needsConfirm = (action: BulkAction, count: number) => action !== "publish" || count > 1;

// ---- the run ----

export type ItemError = { status: number; code: string; message: string; issues?: Issue[] };
export type ItemResult = { id: number; ok: boolean; error?: ItemError };
export type Send = (action: BulkAction, items: { id: number; lock_version?: number }[]) => Promise<{ results: ItemResult[] }>;

export type BulkOutcome = {
  action: BulkAction;
  succeeded: RowSnap[];
  failed: { row: RowSnap; error: ItemError }[];
  /** Lessons whose request was never sent, or got no answer; they may or may not have changed. */
  notAttempted: RowSnap[];
  stoppedBy: { status: number; code: string } | null;
};

export function chunks<T>(list: readonly T[], size = BULK_MAX): T[][] {
  const out: T[][] = [];
  for (let i = 0; i < list.length; i += size) out.push(list.slice(i, i + size));
  return out;
}

/**
 * Sends the rows in chunks of 50, one after the other, and merges every answer into one outcome.
 * A request that fails as a whole (no network, 429, 401, 5xx) stops the run: the lessons of that
 * chunk and the rest are `notAttempted`.
 */
export async function runBulk(
  action: BulkAction,
  rows: readonly RowSnap[],
  send: Send,
  onProgress?: (done: number, total: number) => void,
): Promise<BulkOutcome> {
  const out: BulkOutcome = { action, succeeded: [], failed: [], notAttempted: [], stoppedBy: null };
  const parts = chunks(rows);
  let done = 0;
  onProgress?.(0, rows.length);
  for (const [i, part] of parts.entries()) {
    try {
      const { results } = await send(
        action,
        part.map((r) => (action === "publish" ? { id: r.id, lock_version: r.lock_version } : { id: r.id })),
      );
      const byId = new Map(results.map((r) => [r.id, r]));
      for (const row of part) {
        const r = byId.get(row.id);
        if (r?.ok) out.succeeded.push(row);
        else if (r?.error?.code === "not_attempted") {
          // The server's deadline for the whole batch: nothing of this lesson was applied.
          out.notAttempted.push(row);
        } else out.failed.push({ row, error: r?.error ?? { status: 500, code: "server_error", message: "" } });
      }
    } catch (e) {
      const status = typeof (e as { status?: unknown }).status === "number" ? (e as { status: number }).status : 0;
      out.stoppedBy = { status, code: (e as { code?: string }).code ?? "network_error" };
      out.notAttempted = parts.slice(i).flat();
      return out;
    }
    if (out.notAttempted.length > 0) {
      out.stoppedBy = { status: 503, code: "not_attempted" };
      out.notAttempted.push(...parts.slice(i + 1).flat());
      return out;
    }
    done += part.length;
    onProgress?.(done, rows.length);
  }
  return out;
}
