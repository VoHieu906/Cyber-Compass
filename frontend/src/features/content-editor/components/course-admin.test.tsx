import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/lib/api/client";
import { renderWithProviders } from "@/test/render";
import { CourseFormDialog, courseInput, validateCourseForm, EMPTY_COURSE } from "./course-form";
import { CourseStructureView } from "./course-structure-view";
import type { CourseMeta } from "../types";

const replace = vi.fn();
vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn(), replace }),
  usePathname: () => "/admin/courses",
  useSearchParams: () => new URLSearchParams(),
}));

vi.mock("@/features/content-packages/components/import-dialog", () => ({
  ImportDialog: ({ open, onApplied }: { open: boolean; onApplied?: () => void }) =>
    open ? <button onClick={onApplied}>mock-dialog-applied</button> : null,
}));

const mocks = vi.hoisted(() => ({
  fetchCourses: vi.fn(),
  fetchCourseMeta: vi.fn(),
  createCourse: vi.fn(),
  updateCourse: vi.fn(),
  setCoursePublished: vi.fn(),
}));
vi.mock("../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../api")>()),
  fetchCourses: (...a: unknown[]) => mocks.fetchCourses(...a),
  fetchCourseMeta: (...a: unknown[]) => mocks.fetchCourseMeta(...a),
  fetchCourseOptions: async () => ({
    domains: [{ slug: "networking", name: "Networking" }],
    skills: [{ slug: "tcp", name: "TCP", domain: "networking" }],
  }),
  createCourse: (...a: unknown[]) => mocks.createCourse(...a),
  updateCourse: (...a: unknown[]) => mocks.updateCourse(...a),
  setCoursePublished: (...a: unknown[]) => mocks.setCoursePublished(...a),
}));

const meta: CourseMeta = {
  id: 7,
  slug: "web-basics",
  title: "Web basics",
  summary: "How the web works.",
  description: "A longer description.",
  domain: "networking",
  difficulty: 2,
  objectives: ["Explain HTTP"],
  skills: ["tcp"],
  prerequisites: [],
  is_published: false,
  owned_by_admin: true,
  published_lessons: 0,
};
const listed = { id: 7, slug: "web-basics", title: "Web basics", is_published: false, chapters: [] };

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
  Object.values(mocks).forEach((m) => m.mockReset());
  replace.mockReset();
  mocks.fetchCourses.mockResolvedValue([listed]);
  mocks.fetchCourseMeta.mockResolvedValue(meta);
});

describe("validateCourseForm", () => {
  it("asks for the required fields and a slug in the expected shape", () => {
    expect(validateCourseForm(EMPTY_COURSE, true)).toEqual({
      slug: "required",
      title: "required",
      summary: "required",
      description: "required",
      domain: "required",
    });
    const filled = { ...EMPTY_COURSE, slug: "Bad Slug", title: "T", summary: "S", description: "D", domain: "networking" };
    expect(validateCourseForm(filled, true)).toEqual({ slug: "pattern" });
    expect(validateCourseForm({ ...filled, slug: "" }, false)).toEqual({});
  });

  it("sends one trimmed objective per line, and the slug only when creating", () => {
    const v = { ...EMPTY_COURSE, slug: "a-b", title: " T ", objectives: "one\n\n two \n" };
    expect(courseInput(v, true)).toMatchObject({ slug: "a-b", title: "T", objectives: ["one", "two"] });
    expect(courseInput(v, false)).not.toHaveProperty("slug");
  });
});

describe("New course form", () => {
  it("shows what is missing and sends nothing", async () => {
    const user = userEvent.setup();
    renderWithProviders(<CourseFormDialog open onClose={vi.fn()} />);
    await user.click(screen.getByRole("button", { name: "Create course" }));
    expect(screen.getAllByText("This field is required.").length).toBeGreaterThanOrEqual(4);
    expect(mocks.createCourse).not.toHaveBeenCalled();
  });

  it("creates the course from the typed details and reports it saved", async () => {
    const user = userEvent.setup();
    const onSaved = vi.fn();
    mocks.createCourse.mockResolvedValue({ ...meta, id: 9, slug: "new-course" });
    renderWithProviders(<CourseFormDialog open onClose={vi.fn()} onSaved={onSaved} />);

    await user.type(screen.getByLabelText("Title"), "New course");
    expect(screen.getByLabelText("Slug")).toHaveValue("new-course");
    await user.type(screen.getByLabelText("Summary"), "Short.");
    await user.type(screen.getByLabelText("Description"), "Long.");
    await user.selectOptions(await screen.findByLabelText("Domain"), "networking");
    await user.type(screen.getByLabelText("Objectives"), "Explain TCP");
    await user.click(await screen.findByLabelText("TCP"));
    await user.click(screen.getByRole("button", { name: "Create course" }));

    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    expect(mocks.createCourse).toHaveBeenCalledWith({
      slug: "new-course",
      title: "New course",
      summary: "Short.",
      description: "Long.",
      domain: "networking",
      difficulty: 1,
      objectives: ["Explain TCP"],
      skills: ["tcp"],
      prerequisites: [],
    });
  });

  it("words a server problem under its field", async () => {
    const user = userEvent.setup();
    mocks.createCourse.mockRejectedValue(
      new ApiError(422, { title: "Invalid", issues: [{ path: "slug", code: "taken", message: "taken", params: {} }] }),
    );
    renderWithProviders(<CourseFormDialog open onClose={vi.fn()} />);
    await user.type(screen.getByLabelText("Title"), "Dup");
    await user.type(screen.getByLabelText("Summary"), "S");
    await user.type(screen.getByLabelText("Description"), "D");
    await user.selectOptions(await screen.findByLabelText("Domain"), "networking");
    await user.click(screen.getByRole("button", { name: "Create course" }));
    expect(await screen.findByText("This email is already registered.")).toBeInTheDocument();
  });
});

describe("Edit course form", () => {
  it("starts from the saved details, keeps the slug fixed and saves a patch without it", async () => {
    const user = userEvent.setup();
    mocks.updateCourse.mockResolvedValue(meta);
    renderWithProviders(<CourseFormDialog open onClose={vi.fn()} course={meta} />);

    expect(screen.getByLabelText("Title")).toHaveValue("Web basics");
    expect(screen.getByLabelText("Slug")).toHaveAttribute("readonly");
    await user.clear(screen.getByLabelText("Title"));
    await user.type(screen.getByLabelText("Title"), "Web basics 2");
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    await waitFor(() => expect(mocks.updateCourse).toHaveBeenCalled());
    const [id, body] = mocks.updateCourse.mock.calls[0];
    expect(id).toBe(7);
    expect(body).toMatchObject({ title: "Web basics 2", domain: "networking", skills: ["tcp"] });
    expect(body).not.toHaveProperty("slug");
  });
});

describe("Courses page", () => {
  it("offers New course and Import package even when there are no courses", async () => {
    const user = userEvent.setup();
    mocks.fetchCourses.mockResolvedValue([]);
    renderWithProviders(<CourseStructureView />);

    expect(await screen.findByRole("button", { name: "New course" })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Import package" }));
    await user.click(await screen.findByText("mock-dialog-applied"));
    await waitFor(() => expect(mocks.fetchCourses).toHaveBeenCalledTimes(2));
  });

  it("asks before publishing and shows the server's reason when it refuses", async () => {
    const user = userEvent.setup();
    mocks.setCoursePublished.mockRejectedValue(
      new ApiError(422, {
        title: "Invalid",
        issues: [{ path: "published", code: "no_published_lessons", message: "none", params: {} }],
      }),
    );
    renderWithProviders(<CourseStructureView />);

    await user.click(await screen.findByRole("button", { name: "Publish course" }));
    expect(mocks.setCoursePublished).not.toHaveBeenCalled();
    await user.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Publish course" }));
    expect(await screen.findByText(/Publish at least one lesson/)).toBeInTheDocument();
    expect(mocks.setCoursePublished).toHaveBeenCalledWith(7, true);
  });
});
