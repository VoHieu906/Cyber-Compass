import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/lib/api/client";
import { renderWithProviders } from "@/test/render";
import type { AdminPostListItem } from "../types";
import { canDeletePost, PostsView } from "./posts-view";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
  usePathname: () => "/admin",
}));

const mocks = vi.hoisted(() => ({ fetchPosts: vi.fn(), remove: vi.fn() }));
vi.mock("../api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../api")>();
  return {
    ...actual,
    fetchPosts: (...a: unknown[]) => mocks.fetchPosts(...a),
    postApi: { ...actual.postApi, remove: (id: number) => mocks.remove(id) },
  };
});

const row = (id: number, title: string, published_at: string | null): AdminPostListItem => ({
  id,
  slug: title.toLowerCase(),
  title,
  status: published_at ? "published" : "draft",
  has_unpublished_changes: false,
  tags: [],
  broken_count: 0,
  section_count: 1,
  live: null,
  published_at,
  last_edited_at: null,
  last_edited_by: "Ada",
});
const list = (...data: AdminPostListItem[]) => ({
  data,
  meta: { page: 1, last_page: 1, per_page: 20, total: data.length },
});

describe("canDeletePost", () => {
  it("is true only for a post that was never published", () => {
    expect(canDeletePost({ published_at: null })).toBe(true);
    expect(canDeletePost({ published_at: "2026-01-01T00:00:00Z" })).toBe(false);
  });
});

describe("posts list: Delete", () => {
  beforeAll(() => {
    // jsdom has no <dialog> behaviour; open and close it the way the browser would.
    HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
      this.setAttribute("open", "");
    };
    HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
      this.removeAttribute("open");
      this.dispatchEvent(new Event("close"));
    };
  });

  beforeEach(() => {
    mocks.remove.mockReset().mockResolvedValue(undefined);
    mocks.fetchPosts
      .mockReset()
      .mockResolvedValue(list(row(1, "Draft", null), row(2, "Live", "2026-01-01T00:00:00Z")));
  });

  it("shows Delete only on the never-published row", async () => {
    renderWithProviders(<PostsView />);
    await screen.findByText("Live");
    expect(screen.getAllByRole("button", { name: /^Delete post/ })).toHaveLength(1);
    expect(screen.getByRole("button", { name: "Delete post: Draft" })).toBeInTheDocument();
  });

  it("confirms, deletes, refetches and shows a dismissible success alert", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<PostsView />);
    await user.click(await screen.findByRole("button", { name: "Delete post: Draft" }));

    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("Delete this post?")).toBeInTheDocument();
    expect(mocks.remove).not.toHaveBeenCalled();
    const calls = mocks.fetchPosts.mock.calls.length;
    await user.click(within(dialog).getByRole("button", { name: "Delete post" }));

    await waitFor(() => expect(mocks.remove).toHaveBeenCalledWith(1));
    await screen.findByText("Deleted “Draft”.");
    await waitFor(() => expect(mocks.fetchPosts.mock.calls.length).toBeGreaterThan(calls));

    await user.click(screen.getByRole("button", { name: "Close" }));
    expect(screen.queryByText("Deleted “Draft”.")).toBeNull();
  });

  it("shows the error and keeps the list when the server answers 409", async () => {
    mocks.remove.mockRejectedValue(new ApiError(409, { code: "conflict", title: "Conflict" }));
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<PostsView />);
    await user.click(await screen.findByRole("button", { name: "Delete post: Draft" }));
    await user.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Delete post" }));

    await waitFor(() => expect(mocks.remove).toHaveBeenCalledWith(1));
    expect(await screen.findByRole("alert")).toBeInTheDocument();
    expect(screen.queryByText("Deleted “Draft”.")).toBeNull();
  });
});
