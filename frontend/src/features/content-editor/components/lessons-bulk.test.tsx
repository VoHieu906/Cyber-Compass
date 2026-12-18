import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/lib/api/client";
import { renderWithProviders } from "@/test/render";
import type { AdminLessonListItem } from "../types";
import { LessonsView } from "./lessons-view";

// The address bar is a tiny store, so a filter change re-renders the list the way the router would.
const nav = vi.hoisted(() => ({ params: new URLSearchParams(), listeners: new Set<() => void>() }));
vi.mock("next/navigation", async () => {
  const { useSyncExternalStore } = await import("react");
  return {
    useRouter: () => ({
      push: vi.fn(),
      replace: (url: string) => {
        nav.params = new URLSearchParams(url.split("?")[1] ?? "");
        nav.listeners.forEach((l) => l());
      },
    }),
    usePathname: () => "/admin/lessons",
    useSearchParams: () =>
      useSyncExternalStore(
        (cb) => {
          nav.listeners.add(cb);
          return () => nav.listeners.delete(cb);
        },
        () => nav.params,
        () => nav.params,
      ),
  };
});

const mocks = vi.hoisted(() => ({ fetchLessons: vi.fn(), fetchCourses: vi.fn(), bulk: vi.fn() }));
vi.mock("../api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../api")>();
  return {
    ...actual,
    fetchLessons: (...a: unknown[]) => mocks.fetchLessons(...a),
    fetchCourses: (...a: unknown[]) => mocks.fetchCourses(...a),
    bulkLessons: (...a: unknown[]) => mocks.bulk(...a),
  };
});

const row = (id: number, title: string, patch: Partial<AdminLessonListItem> = {}): AdminLessonListItem => ({
  id,
  slug: title.toLowerCase().replace(/\s/g, "-"),
  title,
  status: "draft",
  has_unpublished_changes: true,
  course: { id: 1, title: "Course" },
  chapter: { id: 1, title: "Chapter", position: 1 },
  position: id,
  section_count: 4,
  visual_count: 1,
  broken_count: 0,
  live: null,
  lock_version: 2,
  published_at: null,
  last_edited_at: null,
  last_edited_by: null,
  ...patch,
});
const LIVE = { status: "published", has_unpublished_changes: false, published_at: "2026-01-01T00:00:00Z" } as const;
const page = (...data: AdminLessonListItem[]) => ({ data, meta: { page: 1, last_page: 1, per_page: 20, total: data.length } });
const ALL = [row(1, "Alpha"), row(2, "Bravo"), row(3, "Charlie"), row(4, "Delta", LIVE)];

describe("lessons list: bulk select and actions", () => {
  beforeAll(() => {
    // jsdom has no ResizeObserver; the bar uses one to keep focus clear of itself.
    globalThis.ResizeObserver ??= class {
      observe() {}
      unobserve() {}
      disconnect() {}
    };
    HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
      this.setAttribute("open", "");
    };
    HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
      this.removeAttribute("open");
      this.dispatchEvent(new Event("close"));
    };
  });
  beforeEach(() => {
    nav.params = new URLSearchParams();
    mocks.fetchCourses.mockReset().mockResolvedValue([]);
    mocks.bulk.mockReset();
    mocks.fetchLessons.mockReset().mockImplementation(async (q: { q: string }) => page(...ALL.filter((r) => r.title.toLowerCase().includes(q.q.toLowerCase()))));
  });

  const open = async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<LessonsView />);
    await screen.findByRole("checkbox", { name: "Select Alpha" });
    return user;
  };

  it("marks a lesson with broken blocks and filters on them (D105)", async () => {
    mocks.fetchLessons.mockResolvedValue(page(row(1, "Alpha", { broken_count: 2 }), row(2, "Bravo")));
    const user = await open();
    expect(screen.getAllByText("2 broken blocks")).toHaveLength(1);
    await user.click(screen.getByRole("checkbox", { name: "Only lessons with broken blocks" }));
    await waitFor(() => expect(nav.params.get("broken")).toBe("1"));
    await waitFor(() => expect(mocks.fetchLessons).toHaveBeenLastCalledWith(expect.objectContaining({ broken: true }), expect.anything()));
  });

  it("labels each row checkbox with the lesson title and the header with the count", async () => {
    await open();
    for (const t of ["Alpha", "Bravo", "Charlie", "Delta"]) expect(screen.getByRole("checkbox", { name: `Select ${t}` })).not.toBeChecked();
    expect(screen.getAllByRole("checkbox", { name: /Select all 4 lessons shown/ }).length).toBeGreaterThan(0);
    expect(screen.queryByRole("region", { name: "Bulk actions" })).toBeNull();
  });

  it("the header is tri-state and selects the rows shown", async () => {
    const user = await open();
    const header = screen.getAllByRole("checkbox", { name: /Select all 4 lessons shown/ })[0] as HTMLInputElement;
    await user.click(screen.getByRole("checkbox", { name: "Select Alpha" }));
    expect(header.indeterminate).toBe(true);
    await user.click(header);
    expect(header.indeterminate).toBe(false);
    expect(header).toBeChecked();
    expect(screen.getByText("4 lessons selected")).toBeInTheDocument();
    await user.click(header);
    expect(screen.queryByRole("region", { name: "Bulk actions" })).toBeNull();
  });

  it("shift-click selects the range", async () => {
    const user = await open();
    await user.click(screen.getByRole("checkbox", { name: "Select Alpha" }));
    await user.keyboard("{Shift>}");
    await user.click(screen.getByRole("checkbox", { name: "Select Charlie" }));
    await user.keyboard("{/Shift}");
    expect(screen.getByRole("checkbox", { name: "Select Bravo" })).toBeChecked();
    expect(screen.getByText("3 lessons selected")).toBeInTheDocument();
  });

  it("keeps the selection when a filter hides rows and says how many are hidden, in the bar and in the dialog", async () => {
    const user = await open();
    await user.click(screen.getAllByRole("checkbox", { name: /Select all 4/ })[0]);
    nav.params = new URLSearchParams("q=alpha");
    nav.listeners.forEach((l) => l());
    await waitFor(() => expect(screen.queryByRole("checkbox", { name: "Select Bravo" })).toBeNull());
    const bar = screen.getByRole("region", { name: "Bulk actions" });
    expect(within(bar).getByText(/4 lessons selected/)).toBeInTheDocument();
    expect(within(bar).getByText(/3 not shown by the current filters/)).toBeInTheDocument();

    await user.click(within(bar).getByRole("button", { name: "Archive" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("3 of these are not shown by the current filters.")).toBeInTheDocument();
    // Every selected lesson that the action applies to is named, shown or not; the rest is skipped with its reason.
    expect(within(dialog).getByText("Delta")).toBeInTheDocument();
    expect(within(dialog).getByText("Alpha: not published")).toBeInTheDocument();
    expect(within(dialog).getByText("3 lessons will be skipped:")).toBeInTheDocument();
  });

  it("disables an action, with its reason, only when it applies to none of the selected rows", async () => {
    const user = await open();
    await user.click(screen.getByRole("checkbox", { name: "Select Alpha" }));
    const bar = screen.getByRole("region", { name: "Bulk actions" });
    const archive = within(bar).getByRole("button", { name: "Archive" });
    expect(archive).toBeDisabled();
    expect(archive).toHaveAttribute("title", "None of the selected lessons is published.");
    expect(within(bar).getByRole("button", { name: "Delete" })).toBeEnabled();
    await user.click(screen.getByRole("checkbox", { name: "Select Delta" }));
    expect(within(bar).getByRole("button", { name: "Archive" })).toBeEnabled();
    expect(within(bar).getByRole("button", { name: "Delete" })).toBeEnabled();
    await user.click(screen.getByRole("checkbox", { name: "Select Alpha" }));
    expect(within(bar).getByRole("button", { name: "Delete" })).toBeDisabled();
  });

  it("publishes one lesson without asking, and several after a confirmation that lists them", async () => {
    mocks.bulk.mockImplementation(async (_a: string, items: { id: number }[]) => ({ results: items.map((i) => ({ id: i.id, ok: true })) }));
    const user = await open();
    await user.click(screen.getByRole("checkbox", { name: "Select Alpha" }));
    await user.click(within(screen.getByRole("region", { name: "Bulk actions" })).getByRole("button", { name: "Publish" }));
    await waitFor(() => expect(mocks.bulk).toHaveBeenCalledWith("publish", [{ id: 1, lock_version: 2 }]));
    expect(screen.queryByRole("dialog")).toBeNull();
    await screen.findByText("1 published");

    await user.click(screen.getByRole("checkbox", { name: "Select Bravo" }));
    await user.click(screen.getByRole("checkbox", { name: "Select Charlie" }));
    await user.click(within(screen.getByRole("region", { name: "Bulk actions" })).getByRole("button", { name: "Publish" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("Publish 2 lessons?")).toBeInTheDocument();
    expect(within(dialog).getByText("Bravo")).toBeInTheDocument();
    expect(within(dialog).getByText("Charlie")).toBeInTheDocument();
    expect(mocks.bulk).toHaveBeenCalledTimes(1);
  });

  it("says that archived lessons become visible again when they are published", async () => {
    mocks.fetchLessons.mockResolvedValue(page(row(1, "Alpha"), row(5, "Echo", { status: "archived", has_unpublished_changes: false, published_at: "2026-01-01T00:00:00Z" })));
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<LessonsView />);
    await user.click((await screen.findAllByRole("checkbox", { name: /Select all 2 lessons shown/ }))[0]);
    await user.click(within(screen.getByRole("region", { name: "Bulk actions" })).getByRole("button", { name: "Publish" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("1 of these is archived and becomes visible to learners again.")).toBeInTheDocument();
    expect(within(dialog).getByText("Echo")).toBeInTheDocument();
  });

  it("delete and discard always ask first and use the destructive button", async () => {
    const user = await open();
    await user.click(screen.getByRole("checkbox", { name: "Select Alpha" }));
    await user.click(within(screen.getByRole("region", { name: "Bulk actions" })).getByRole("button", { name: "Delete" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("Delete 1 lesson?")).toBeInTheDocument();
    expect(mocks.bulk).not.toHaveBeenCalled();
    expect(within(dialog).getByRole("button", { name: "Delete 1 lesson" }).className).toMatch(/text-bad/);
  });

  it("reports partial failure, wording a stale lock, and keeps the failed row selected for a retry", async () => {
    mocks.bulk.mockImplementation(async (_a: string, items: { id: number }[]) => ({
      results: items.map((i) =>
        i.id === 2 ? { id: 2, ok: false, error: { status: 409, code: "conflict", message: "Someone else changed this lesson" } } : { id: i.id, ok: true },
      ),
    }));
    const user = await open();
    for (const t of ["Alpha", "Bravo", "Charlie"]) await user.click(screen.getByRole("checkbox", { name: `Select ${t}` }));
    await user.click(within(screen.getByRole("region", { name: "Bulk actions" })).getByRole("button", { name: "Publish" }));
    await user.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Publish 3 lessons" }));

    const result = await screen.findByRole("status", { name: "Bulk action result" });
    expect(within(result).getByText("2 published, 1 failed")).toBeInTheDocument();
    expect(within(result).getByText("Bravo: changed since the list loaded, reload and retry")).toBeInTheDocument();
    await waitFor(() => expect(screen.getByRole("checkbox", { name: "Select Bravo" })).toBeChecked());
    expect(screen.getByRole("checkbox", { name: "Select Alpha" })).not.toBeChecked();
    expect(screen.getByText("1 lesson selected")).toBeInTheDocument();
  });

  it("stops at a 429 and names what was not attempted, still selected", async () => {
    mocks.bulk.mockRejectedValue(new ApiError(429, { code: "too_many_requests" }));
    const user = await open();
    await user.click(screen.getByRole("checkbox", { name: "Select Alpha" }));
    await user.click(within(screen.getByRole("region", { name: "Bulk actions" })).getByRole("button", { name: "Publish" }));
    const result = await screen.findByRole("status", { name: "Bulk action result" });
    expect(within(result).getByText("Stopped: too many requests, wait a minute and retry.")).toBeInTheDocument();
    expect(within(result).getByText("Alpha")).toBeInTheDocument();
    expect(screen.getByRole("checkbox", { name: "Select Alpha" })).toBeChecked();
  });
});
