import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/render";
import type { Checkpoint, LabAction, LabActionResult, LabDetail } from "../types";
import { LabPlayground, type LabTransport } from "./lab-view";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn() }), usePathname: () => "/labs" }));

const task = (id: string, title: string, over: Partial<Checkpoint> = {}): Checkpoint => ({
  id,
  title,
  kind: "answer",
  hint: null,
  passed: false,
  starts_true: false,
  ...over,
});

const base: Checkpoint[] = [
  task("look", "Read the ticket.", { phase: "find", type: "investigate", kind: "read" }),
  task("address", "Which address is set?", { phase: "find", type: "investigate", after: ["look"] }),
  task("route", "Which route is missing?", { phase: "find", type: "investigate", after: ["look"], optional: true }),
  task("repair", "Make the network work.", { phase: "fix", type: "fix", kind: "state", after: ["address"] }),
];

const labWith = (checkpoints: Checkpoint[], over: Partial<LabDetail["attempt"]> = {}): LabDetail => ({
  slug: "x",
  title: "X",
  summary: "",
  engine: "linux-shell",
  difficulty: 1,
  estimated_minutes: 10,
  domain: { slug: "linux", name: "Linux" },
  lesson: null,
  progress: { started: true, completed: false, passed: 0, total: 3, holds: 0 },
  briefing: "",
  scenario: { hostname: "pc", user: "ana", commands: ["cat"] },
  phases: [
    { id: "find", title: "Find the cause" },
    { id: "fix", title: "Fix it" },
  ],
  checkpoints,
  attempt: {
    id: 1,
    version: 1,
    state: { cwd: "/", prompt: "$", history: [] },
    completed_at: null,
    restarted: false,
    debrief: null,
    ...over,
  },
});

/** Plays the server: every action passes the tasks `passes` names for it. */
function Harness({
  passes,
  breaks = () => [],
  completes = false,
}: {
  passes: (action: LabAction) => string[];
  breaks?: (action: LabAction) => string[];
  completes?: boolean;
}) {
  const [lab, setLab] = useState(() => labWith(base));
  const transport: LabTransport = {
    act: async (version, action) => {
      const newly = passes(action);
      const broken = breaks(action);
      const checkpoints = lab.checkpoints.map((old) =>
        newly.includes(old.id)
          ? { ...old, passed: true, broken: false }
          : broken.includes(old.id)
            ? { ...old, passed: false, broken: true }
            : old,
      );
      const review = [{ checkpoint: "look", how: { by: "command" as const, text: "cat ticket.txt" }, why: "It says what changed." }];
      const next = labWith(checkpoints, {
        version: version + 1,
        completed_at: completes ? "2026-12-24T10:00:00Z" : null,
        debrief: completes ? { conclusions: [], review } : null,
      });
      setLab(next);
      return {
        output: { correct: newly.length > 0 },
        newly_passed: newly,
        checkpoints,
        attempt: next.attempt!,
      } satisfies LabActionResult;
    },
    acting: false,
    reset: async () => setLab(labWith(base)),
    resetting: false,
  };
  return <LabPlayground lab={lab} transport={transport} />;
}

const map = () => screen.getByRole("navigation", { name: "Task map" });
const current = () => within(map()).getByRole("button", { current: "step" });
const command = () => screen.getByRole("textbox", { name: /Command/ });

describe("the task map", () => {
  it("groups tasks by phase and shows one task, with state, type and importance in words", () => {
    renderWithProviders(<Harness passes={() => []} />);

    expect(within(map()).getByRole("heading", { name: "Find the cause" })).toBeInTheDocument();
    expect(within(map()).getAllByText("In any order")).toHaveLength(1);
    expect(current()).toHaveAccessibleName(/Task 1:\s*Read the ticket\..*Open.*Current.*Investigate.*Required/);
    expect(within(map()).getByRole("button", { name: /Which route is missing/ })).toHaveAccessibleName(
      /Better later.*Optional/,
    );
    expect(screen.getByText("0 of 3 tasks done")).toBeInTheDocument();
    expect(screen.getByText("0 of 1 optional")).toBeInTheDocument();
    expect(within(screen.getByRole("region", { name: "Selected task" })).getByText("Read the ticket.")).toBeVisible();
  });

  it("goes on to the next open task when the selected one is done", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness passes={(action) => (action.type === "command" ? ["look"] : [])} />);
    await user.type(command(), "cat ticket.txt{Enter}");
    expect(current()).toHaveAccessibleName(/Which address is set/);
    expect(screen.getByText("Task done: Read the ticket. Next task: Which address is set?")).toBeInTheDocument();
    // The terminal keeps the focus.
    expect(command()).toHaveFocus();
  });

  it("stays on the task while the learner is typing, and keeps a half-written answer", async () => {
    const user = userEvent.setup({ delay: null });
    let finish = () => {};
    const slow = new Promise<void>((resolve) => (finish = resolve));
    const Slow = () => {
      const [lab, setLab] = useState(() => labWith(base));
      return (
        <LabPlayground
          lab={lab}
          transport={{
            act: async (version) => {
              await slow;
              const checkpoints = base.map((old) => (old.id === "look" ? { ...old, passed: true } : old));
              const next = labWith(checkpoints, { version: version + 1 });
              setLab(next);
              return { output: {}, newly_passed: ["look"], checkpoints, attempt: next.attempt! };
            },
            acting: false,
            reset: async () => undefined,
            resetting: false,
          }}
        />
      );
    };
    renderWithProviders(<Slow />);
    await user.type(command(), "cat ticket.txt{Enter}");
    await user.type(command(), "ip a");
    finish();
    expect(await screen.findByText("Task done: Read the ticket.")).toBeInTheDocument();
    expect(current()).toHaveAccessibleName(/Read the ticket/);

    await user.click(screen.getByRole("button", { name: "Next open task" }));
    await user.type(screen.getByRole("textbox", { name: "Your answer" }), "192.0.2.");
    await user.click(screen.getByRole("button", { name: "Next task" }));
    await user.click(screen.getByRole("button", { name: "Previous task" }));
    expect(screen.getByRole("textbox", { name: "Your answer" })).toHaveValue("192.0.2.");
  });

  it("says when a later change undid a task", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(
      <Harness
        passes={(action) => (action.type === "command" && action.command === "fix" ? ["repair"] : [])}
        breaks={(action) => (action.type === "command" && action.command === "break" ? ["repair"] : [])}
      />,
    );
    await user.type(command(), "fix{Enter}");
    // Solved before its turn: it counts.
    expect(within(map()).getByRole("button", { name: /Make the network work.*Done/ })).toBeInTheDocument();
    await user.type(command(), "break{Enter}");
    expect(within(map()).getByRole("button", { name: /Make the network work.*No longer true/ })).toBeInTheDocument();
    expect(screen.getByText("No longer true: Make the network work.")).toBeInTheDocument();
  });

  it("becomes a review once the lab is complete", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness passes={() => ["look", "address", "repair"]} completes />);
    expect(screen.queryByText("Why it mattered")).not.toBeInTheDocument();
    await user.type(command(), "go{Enter}");
    expect(screen.getByRole("heading", { name: "Review" })).toBeInTheDocument();
    expect(current()).toHaveAccessibleName(/Read the ticket/);
    const details = within(screen.getByRole("region", { name: "Selected task" }));
    expect(details.getByText("cat ticket.txt")).toBeInTheDocument();
    expect(details.getByText("It says what changed.")).toBeInTheDocument();
    // Nothing beyond the review to read, so no empty debrief.
    expect(screen.queryByRole("region", { name: "Debrief" })).not.toBeInTheDocument();
  });

  it("leads from the opened map to the chosen task, and says which one it is", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness passes={() => []} />);
    await user.click(screen.getByRole("button", { name: /Open the map/, expanded: false }));
    await user.click(within(map()).getByRole("button", { name: /Which route is missing/ }));
    await vi.waitFor(() => expect(document.getElementById("task-title")).toHaveFocus());
    expect(screen.getByText(/^Task 3 of 4: Which route is missing\?$/)).toBeInTheDocument();
  });

  it("starts over with one task panel and one empty console", async () => {
    HTMLDialogElement.prototype.showModal = function () {
      this.open = true;
    };
    HTMLDialogElement.prototype.close = function () {
      this.open = false;
    };
    renderWithProviders(<Harness passes={() => []} />);
    await userEvent.type(command(), "half a command");
    await userEvent.click(screen.getByRole("button", { name: "Start over" }));
    await userEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Start over" }));
    expect(screen.getAllByRole("complementary", { name: "Tasks" })).toHaveLength(1);
    expect(command()).toHaveValue("");
  });

  it("announces the end again after a reset, although the first completion is kept", async () => {
    const user = userEvent.setup({ delay: null });
    const Again = () => {
      const [lab, setLab] = useState(() => labWith(base, { completed_at: "2026-12-24T10:00:00Z" }));
      return (
        <LabPlayground
          lab={lab}
          transport={{
            act: async (version) => {
              const checkpoints = base.map((old) => (old.optional ? old : { ...old, passed: true }));
              const next = labWith(checkpoints, { version: version + 1, completed_at: lab.attempt!.completed_at, debrief: { conclusions: [], review: [] } });
              setLab(next);
              return { output: {}, newly_passed: ["look", "address", "repair"], checkpoints, attempt: next.attempt! };
            },
            acting: false,
            reset: async () => undefined,
            resetting: false,
          }}
        />
      );
    };
    renderWithProviders(<Again />);
    await user.type(command(), "go{Enter}");
    expect(screen.getByText(/Task done: Read the ticket\..*Lab complete/)).toBeInTheDocument();
    expect(current()).toHaveAccessibleName(/Read the ticket/);
  });
});
