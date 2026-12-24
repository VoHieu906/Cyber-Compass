import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/lib/api/client";
import { renderWithProviders } from "@/test/render";
import type { AdminCourse, Publication, PublicationRun } from "../types";
import { PublishCourseDialog } from "./publish-course-dialog";

const mocks = vi.hoisted(() => ({ fetchPublication: vi.fn(), publishWithLessons: vi.fn() }));
vi.mock("../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../api")>()),
  fetchPublication: (...args: unknown[]) => mocks.fetchPublication(...args),
  publishWithLessons: (...args: unknown[]) => mocks.publishWithLessons(...args),
}));

beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function () {
    this.setAttribute("open", "");
  };
  HTMLDialogElement.prototype.close = function () {
    this.removeAttribute("open");
  };
});
beforeEach(() => vi.resetAllMocks());

const course: AdminCourse = { id: 7, slug: "web", title: "Web basics", is_published: false, chapters: [], broken_count: 0 };
type PendingLesson = Publication["lessons"][number];
const lesson = (id: number, rest: Partial<PendingLesson> = {}): PendingLesson => ({
  id,
  title: `Lesson ${id}`,
  chapter: "One",
  state: "new",
  lock_version: 2,
  content_hash: `hash-${id}`,
  broken_count: 0,
  ...rest,
});
const notReady = lesson(3, {
  error: {
    status: 422,
    code: "validation_failed",
    message: "",
    issues: [
      { path: "summary", code: "required", message: "", params: {} },
      { path: "sections.1.payload.text", code: "required", message: "", params: {} },
      { path: "key_takeaways.0", code: "required", message: "", params: {} },
    ],
  },
});
const plan = (lessons: PendingLesson[], rest: Partial<Publication> = {}): Publication => ({
  is_published: false,
  lessons,
  up_to_date: 0,
  archived: 0,
  waiting: 0,
  to_announce: 0,
  ...rest,
});
const run = (rest: Partial<PublicationRun>): PublicationRun => ({
  results: [],
  published: 0,
  failed: 0,
  not_attempted: 0,
  finished: true,
  is_published: true,
  announced: 0,
  waiting: 0,
  ...rest,
});
const open = (onClose = vi.fn()) => {
  renderWithProviders(<PublishCourseDialog course={course} onClose={onClose} />);
  return onClose;
};

describe("Publish course and lessons", () => {
  it("shows what would be published and confirms exactly that", async () => {
    const user = userEvent.setup();
    const shown = [lesson(1), lesson(2, { state: "changed" })];
    mocks.fetchPublication.mockResolvedValue(plan(shown, { up_to_date: 4, archived: 1 }));
    mocks.publishWithLessons.mockResolvedValue(run({ published: 2, announced: 1 }));
    open();
    await user.click(await screen.findByRole("button", { name: "Publish course and 2 lessons" }));
    expect(mocks.publishWithLessons).toHaveBeenCalledWith(7, shown, false);
    const result = await screen.findByRole("region", { name: "Publishing result" });
    expect(result).toHaveTextContent("2 lessons published, the course is live");
    expect(result).toHaveTextContent("Learners are notified about the new lesson.");
    expect(result).toHaveFocus();
  });

  it("names each lesson that is not ready, with a link and every reason, and never publishes by default", async () => {
    const user = userEvent.setup();
    mocks.fetchPublication.mockResolvedValue(plan([lesson(1), notReady]));
    mocks.publishWithLessons.mockResolvedValue(run({ published: 1 }));
    open();
    const alert = await screen.findByRole("alert");
    expect(within(alert).getByRole("link", { name: "Lesson 3" })).toHaveAttribute("href", "/admin/lessons/3");
    expect(alert).toHaveTextContent("Summary: This field is required.");
    expect(alert).toHaveTextContent("Block 2: This field is required.");
    expect(alert).toHaveTextContent("Key takeaways: This field is required.");
    expect(screen.queryByRole("button", { name: /Publish course/ })).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Publish only the 1 ready lesson" }));
    expect(mocks.publishWithLessons).toHaveBeenCalledWith(7, [lesson(1), notReady], true);
  });

  it("warns about broken blocks without stopping the action", async () => {
    mocks.fetchPublication.mockResolvedValue(plan([lesson(1, { broken_count: 2 })]));
    open();
    expect(await screen.findByText(/1 lesson contains broken blocks/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Publish course and 1 lesson" })).toBeEnabled();
  });

  it("shows the fresh list after the server refuses an out-of-date confirmation", async () => {
    const user = userEvent.setup();
    mocks.fetchPublication.mockResolvedValueOnce(plan([lesson(1)])).mockResolvedValueOnce(plan([lesson(1), lesson(2)]));
    mocks.publishWithLessons.mockRejectedValue(new ApiError(409, { code: "course_changed", title: "" }));
    open();
    await user.click(await screen.findByRole("button", { name: "Publish course and 1 lesson" }));
    expect(await screen.findByRole("button", { name: "Publish course and 2 lessons" })).toBeInTheDocument();
    expect(screen.getByText(/A lesson changed after this list was made/)).toBeInTheDocument();
  });

  it("continues an interrupted run with the same confirmation and counts both parts", async () => {
    const user = userEvent.setup();
    const shown = [lesson(1), lesson(2)];
    mocks.fetchPublication.mockResolvedValue(plan(shown, { is_published: true }));
    mocks.publishWithLessons
      .mockResolvedValueOnce(
        run({
          results: [
            { id: 1, ok: true },
            { id: 2, ok: false, error: { status: 503, code: "not_attempted", message: "" } },
          ],
          published: 1,
          not_attempted: 1,
          finished: false,
          waiting: 1,
        }),
      )
      .mockResolvedValueOnce(run({ published: 1, announced: 2 }));
    open();
    await user.click(await screen.findByRole("button", { name: "Publish 2 lessons" }));
    const result = await screen.findByRole("region", { name: "Publishing result" });
    expect(result).toHaveTextContent("Not finished: 1 of 2 lessons published");
    expect(result).toHaveTextContent("learners have not been notified about it");
    expect(result).toHaveTextContent("Lesson 2");
    await user.click(screen.getByRole("button", { name: "Continue" }));
    await waitFor(() => expect(result).toHaveTextContent("2 lessons published, the course is live"));
    expect(mocks.publishWithLessons).toHaveBeenLastCalledWith(7, shown, false);
  });

  it("asks to check again when no clear answer came back", async () => {
    const user = userEvent.setup();
    mocks.fetchPublication.mockResolvedValue(plan([lesson(1)]));
    mocks.publishWithLessons.mockRejectedValue(new ApiError(0, {}));
    open();
    await user.click(await screen.findByRole("button", { name: "Publish course and 1 lesson" }));
    expect(await screen.findByText(/Some lessons may have been published/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Check again" }));
    await waitFor(() => expect(mocks.fetchPublication).toHaveBeenCalledTimes(2));
  });

  it("stays open until the answer of a running publish arrives", async () => {
    const user = userEvent.setup();
    let answer: (value: PublicationRun) => void = () => {};
    mocks.fetchPublication.mockResolvedValue(plan([lesson(1)]));
    mocks.publishWithLessons.mockReturnValue(new Promise((resolve) => (answer = resolve)));
    const onClose = open();
    await user.click(await screen.findByRole("button", { name: "Publish course and 1 lesson" }));
    const dialog = screen.getByRole<HTMLDialogElement>("dialog");
    expect(fireEvent(dialog, new Event("cancel", { cancelable: true }))).toBe(false);
    dialog.close();
    fireEvent(dialog, new Event("close"));
    expect(dialog.open).toBe(true);
    await user.click(within(dialog).getAllByRole("button", { name: "Close" })[0]);
    expect(onClose).not.toHaveBeenCalled();
    answer(run({ published: 1 }));
    expect(await screen.findByText(/1 lesson published, the course is live/)).toBeInTheDocument();
  });

  it("says how many lessons are announced, also ones published while the course was hidden", async () => {
    mocks.fetchPublication.mockResolvedValue(plan([lesson(1)], { up_to_date: 10, to_announce: 11 }));
    open();
    expect(await screen.findByText(/get one notification for all 11 new lessons/)).toBeInTheDocument();
  });

  it("keeps the focus in the dialog while it checks again", async () => {
    const user = userEvent.setup();
    mocks.fetchPublication.mockResolvedValue(plan([notReady]));
    open();
    await user.click(await screen.findByRole("button", { name: "Check again" }));
    expect(document.body).not.toHaveFocus();
    expect(screen.getByRole("dialog")).toContainElement(document.activeElement as HTMLElement);
  });

  it("does not call a live course without lessons up to date", async () => {
    mocks.fetchPublication.mockResolvedValue(plan([], { is_published: true, archived: 1 }));
    open();
    expect(await screen.findByText(/no lesson that can be published yet/)).toBeInTheDocument();
    expect(screen.queryByText(/There is nothing to publish/)).not.toBeInTheDocument();
  });

  it("offers nothing to publish when everything is up to date", async () => {
    mocks.fetchPublication.mockResolvedValue(plan([], { is_published: true, up_to_date: 3 }));
    open();
    expect(await screen.findByText(/There is nothing to publish/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Publish/ })).not.toBeInTheDocument();
  });
});
