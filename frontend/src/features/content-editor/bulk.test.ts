import { describe, expect, it } from "vitest";
import { ApiError } from "@/lib/api/client";
import {
  BULK_MAX,
  EMPTY_SELECTION,
  chunks,
  disabledReason,
  headerState,
  hiddenCount,
  needsConfirm,
  plan,
  refresh,
  runBulk,
  selectRange,
  selectedRows,
  setVisible,
  toggle,
  without,
  type ItemResult,
  type RowSnap,
  type Send,
} from "./bulk";

const row = (id: number, patch: Partial<RowSnap> = {}): RowSnap => ({
  id,
  title: `Lesson ${id}`,
  status: "draft",
  has_unpublished_changes: true,
  published_at: null,
  lock_version: 1,
  ...patch,
});
const rows = (n: number, from = 1) => Array.from({ length: n }, (_, i) => row(from + i));
const ids = (s: ReturnType<typeof toggle>) => selectedRows(s).map((r) => r.id).sort((a, b) => a - b);

describe("selection", () => {
  it("toggles one row on and off", () => {
    const on = toggle(EMPTY_SELECTION, row(3));
    expect(ids(on)).toEqual([3]);
    expect(ids(toggle(on, row(3)))).toEqual([]);
  });

  it("selects a range from the anchor, in either direction, and keeps what was selected", () => {
    const visible = rows(6);
    let s = toggle(EMPTY_SELECTION, visible[1]);
    s = selectRange(s, visible, 4);
    expect(ids(s)).toEqual([2, 3, 4]);
    s = selectRange(s, visible, 1); // anchor is 4 now, back up to 1
    expect(ids(s)).toEqual([1, 2, 3, 4]);
    expect(ids(selectRange(toggle(EMPTY_SELECTION, row(1)), visible, 3))).toEqual([1, 2, 3]);
  });

  it("a shift-click with no anchor in view selects just that row", () => {
    expect(ids(selectRange(EMPTY_SELECTION, rows(4), 3))).toEqual([3]);
    const hiddenAnchor = toggle(EMPTY_SELECTION, row(99));
    expect(ids(selectRange(hiddenAnchor, rows(4), 2))).toEqual([2, 99]);
  });

  it("the header is none, some or all of the rows shown, whatever else is selected", () => {
    const visible = rows(3);
    expect(headerState(EMPTY_SELECTION, visible)).toBe("none");
    expect(headerState(toggle(EMPTY_SELECTION, visible[0]), visible)).toBe("some");
    expect(headerState(setVisible(EMPTY_SELECTION, visible, true), visible)).toBe("all");
    expect(headerState(toggle(EMPTY_SELECTION, row(50)), visible)).toBe("none");
    expect(ids(setVisible(setVisible(toggle(EMPTY_SELECTION, row(50)), visible, true), visible, false))).toEqual([50]);
  });

  it("keeps the selection when the rows shown change and counts the hidden ones", () => {
    const page1 = rows(3);
    const s = setVisible(EMPTY_SELECTION, page1, true);
    const filtered = [page1[0]];
    expect(ids(s)).toEqual([1, 2, 3]);
    expect(hiddenCount(s, filtered)).toBe(2);
    expect(hiddenCount(s, page1)).toBe(0);
  });

  it("a refetch refreshes the lock of rows shown and leaves the others", () => {
    const s = setVisible(EMPTY_SELECTION, rows(3), true);
    const next = refresh(s, [row(2, { lock_version: 9 })]);
    expect(next.rows.get(2)?.lock_version).toBe(9);
    expect(next.rows.get(1)?.lock_version).toBe(1);
    expect(refresh(s, rows(3))).toBe(s);
  });

  it("removes the lessons that succeeded and keeps the failed ones", () => {
    const s = setVisible(EMPTY_SELECTION, rows(4), true);
    expect(ids(without(s, [1, 3]))).toEqual([2, 4]);
  });
});

describe("which rows an action applies to", () => {
  const draft = row(1);
  const live = row(2, { status: "published", has_unpublished_changes: false, published_at: "2026-01-01" });
  const liveEdited = row(3, { status: "published", has_unpublished_changes: true, published_at: "2026-01-01" });
  const archived = row(4, { status: "archived", has_unpublished_changes: false, published_at: "2026-01-01" });
  const all = [draft, live, liveEdited, archived];

  it("publish skips a live lesson with no changes", () => {
    const p = plan("publish", all);
    expect(p.run.map((r) => r.id)).toEqual([1, 3, 4]);
    expect(p.skipped).toEqual([{ row: live, reason: "nothingToPublish" }]);
  });
  it("archive takes only published lessons", () => {
    expect(plan("archive", all).run.map((r) => r.id)).toEqual([2, 3]);
  });
  it("discard takes a once-published lesson with unpublished changes", () => {
    expect(plan("discard_draft", all).run.map((r) => r.id)).toEqual([3]);
  });
  it("delete takes only a lesson that never reached learners", () => {
    const p = plan("delete", all);
    expect(p.run.map((r) => r.id)).toEqual([1]);
    expect(p.skipped.every((s) => s.reason === "wasPublished")).toBe(true);
  });
  it("an action is disabled, with its reason, only when it applies to none", () => {
    expect(disabledReason("archive", [draft])).toBe("notPublished");
    expect(disabledReason("archive", [draft, live])).toBeNull();
    expect(disabledReason("delete", [live, archived])).toBe("wasPublished");
    expect(disabledReason("publish", [])).toBeNull();
  });
  it("asks before archive, discard and delete, and before publishing more than one", () => {
    expect(needsConfirm("delete", 1)).toBe(true);
    expect(needsConfirm("archive", 1)).toBe(true);
    expect(needsConfirm("discard_draft", 1)).toBe(true);
    expect(needsConfirm("publish", 1)).toBe(false);
    expect(needsConfirm("publish", 2)).toBe(true);
  });
});

const ok = (id: number): ItemResult => ({ id, ok: true });
const fail = (id: number, status: number, code: string): ItemResult => ({ id, ok: false, error: { status, code, message: code } });

describe("the run", () => {
  it("chunks by 50", () => {
    expect(chunks(rows(120)).map((c) => c.length)).toEqual([50, 50, 20]);
    expect(BULK_MAX).toBe(50);
  });

  it("merges partial failure into one outcome and sends lock_version only for publish", async () => {
    const sent: unknown[] = [];
    const send: Send = async (_a, items) => {
      sent.push(items);
      return { results: items.map((i) => (i.id === 2 ? fail(2, 409, "conflict") : ok(i.id))) };
    };
    const out = await runBulk("publish", rows(3), send);
    expect(out.succeeded.map((r) => r.id)).toEqual([1, 3]);
    expect(out.failed.map((f) => [f.row.id, f.error.code])).toEqual([[2, "conflict"]]);
    expect(out.notAttempted).toEqual([]);
    expect(sent).toEqual([[{ id: 1, lock_version: 1 }, { id: 2, lock_version: 1 }, { id: 3, lock_version: 1 }]]);
    await runBulk("archive", rows(1), async (_a, items) => {
      sent.push(items);
      return { results: [ok(1)] };
    });
    expect(sent[1]).toEqual([{ id: 1 }]);
  });

  it("runs chunks one after the other, reports progress and merges them", async () => {
    const calls: number[] = [];
    const progress: string[] = [];
    const send: Send = async (_a, items) => {
      calls.push(items.length);
      return { results: items.map((i) => ok(i.id)) };
    };
    const out = await runBulk("delete", rows(120), send, (d, t) => progress.push(`${d}/${t}`));
    expect(calls).toEqual([50, 50, 20]);
    expect(progress).toEqual(["0/120", "50/120", "100/120", "120/120"]);
    expect(out.succeeded).toHaveLength(120);
  });

  it("stops at a 429 and names the lessons not attempted, keeping what was done", async () => {
    let n = 0;
    const send: Send = async (_a, items) => {
      if (++n === 2) throw new ApiError(429, { code: "too_many_requests" });
      return { results: items.map((i) => ok(i.id)) };
    };
    const out = await runBulk("archive", rows(120), send);
    expect(out.succeeded).toHaveLength(50);
    expect(out.notAttempted.map((r) => r.id)).toEqual(rows(70, 51).map((r) => r.id));
    expect(out.stoppedBy).toEqual({ status: 429, code: "too_many_requests" });
  });

  it("the server's batch deadline leaves the lessons not reached as not attempted and stops the run", async () => {
    let n = 0;
    const send: Send = async (_a, items) => {
      n++;
      return { results: items.map((i) => (i.id > 45 ? fail(i.id, 503, "not_attempted") : ok(i.id))) };
    };
    const out = await runBulk("delete", rows(120), send);
    expect(n).toBe(1);
    expect(out.succeeded).toHaveLength(45);
    expect(out.failed).toHaveLength(0);
    expect(out.notAttempted.map((r) => r.id)).toEqual(rows(75, 46).map((r) => r.id));
    expect(out.stoppedBy).toEqual({ status: 503, code: "not_attempted" });
  });

  it("a network error stops the run the same way", async () => {
    const out = await runBulk("delete", rows(2), async () => {
      throw new ApiError(0, {});
    });
    expect(out.stoppedBy?.code).toBe("network_error");
    expect(out.notAttempted).toHaveLength(2);
  });

  it("a lesson missing from the answer counts as failed, never as done", async () => {
    const out = await runBulk("delete", rows(2), async () => ({ results: [ok(1)] }));
    expect(out.succeeded.map((r) => r.id)).toEqual([1]);
    expect(out.failed.map((f) => f.row.id)).toEqual([2]);
  });
});
