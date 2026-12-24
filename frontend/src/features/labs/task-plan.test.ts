import { describe, expect, it } from "vitest";
import { nextOpenTask, taskGroups, taskState } from "./task-plan";
import type { Checkpoint } from "./types";

const task = (id: string, over: Partial<Checkpoint> = {}): Checkpoint => ({
  id,
  title: id,
  kind: "answer",
  hint: null,
  passed: false,
  starts_true: false,
  ...over,
});
const ids = (groups: ReturnType<typeof taskGroups>) => groups.map((group) => group.rows.map((row) => row.map((t) => t.id)));

describe("the task map", () => {
  it("keeps a lab without phases or order as one plain line", () => {
    expect(ids(taskGroups([], [task("a"), task("b"), task("c")]))).toEqual([[["a"], ["b"], ["c"]]]);
  });

  it("groups by phase and puts tasks of any order side by side", () => {
    const phases = [
      { id: "find", title: "Find" },
      { id: "fix", title: "Fix" },
    ];
    const tasks = [
      task("start", { phase: "find" }),
      task("left", { phase: "find", after: ["start"] }),
      task("right", { phase: "find", after: ["start"] }),
      task("join", { phase: "find", after: ["left", "right"] }),
      task("repair", { phase: "fix", after: ["join"] }),
    ];
    expect(ids(taskGroups(phases, tasks))).toEqual([[["start"], ["left", "right"], ["join"]], [["repair"]]]);
  });

  it("names the state of a task", () => {
    const first = task("first");
    const second = task("second", { after: ["first"] });
    expect(taskState(first, [first, second])).toBe("open");
    expect(taskState(second, [first, second])).toBe("later");
    expect(taskState(second, [{ ...first, passed: true }, second])).toBe("open");
    // Solved early still counts.
    expect(taskState({ ...second, passed: true }, [first, second])).toBe("done");
    expect(taskState(task("keep", { starts_true: true, passed: true }), [])).toBe("holding");
    expect(taskState(task("keep", { starts_true: true }), [])).toBe("broken");
    expect(taskState(task("solved", { broken: true }), [])).toBe("broken");
  });

  it("finds the next open task, ready ones first, round the end of the list", () => {
    const tasks = [task("a"), task("b", { passed: true }), task("c", { after: ["a"] }), task("d")];
    expect(nextOpenTask(tasks, "a")?.id).toBe("d");
    expect(nextOpenTask(tasks, "d")?.id).toBe("a");
    expect(nextOpenTask([tasks[0], tasks[1], tasks[2]], "a")?.id).toBe("c");
    expect(nextOpenTask([task("only")], "only")).toBeNull();
    expect(nextOpenTask(tasks, null)?.id).toBe("a");
  });
});
