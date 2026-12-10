import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/render";
import { LessonsView } from "./lessons-view";
import { PostsView } from "./posts-view";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
  usePathname: () => "/admin",
  useSearchParams: () => new URLSearchParams(),
}));

// The dialog itself is covered by import-dialog.test.tsx; here it only reports being open and applied.
vi.mock("@/features/content-packages/components/import-dialog", () => ({
  ImportDialog: ({ open, onApplied }: { open: boolean; onApplied?: () => void }) =>
    open ? <button onClick={onApplied}>mock-dialog-applied</button> : null,
}));

const mocks = vi.hoisted(() => ({ fetchLessons: vi.fn(), fetchPosts: vi.fn() }));
vi.mock("../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../api")>()),
  fetchLessons: (...a: unknown[]) => mocks.fetchLessons(...a),
  fetchPosts: (...a: unknown[]) => mocks.fetchPosts(...a),
  fetchCourses: async () => [],
}));

const empty = { data: [], meta: { page: 1, last_page: 1, per_page: 20, total: 0 } };

describe.each([
  ["posts", PostsView, "fetchPosts"],
  ["lessons", LessonsView, "fetchLessons"],
] as const)("%s list: Import package", (_name, View, fetchName) => {
  beforeEach(() => {
    mocks.fetchLessons.mockReset().mockResolvedValue(empty);
    mocks.fetchPosts.mockReset().mockResolvedValue(empty);
  });

  it("opens the import dialog and refetches the list once a package is applied", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<View />);
    await waitFor(() => expect(mocks[fetchName]).toHaveBeenCalledTimes(1));

    expect(screen.queryByText("mock-dialog-applied")).toBeNull();
    await user.click(screen.getByRole("button", { name: "Import package" }));
    await user.click(await screen.findByText("mock-dialog-applied"));

    await waitFor(() => expect(mocks[fetchName]).toHaveBeenCalledTimes(2));
  });
});
