import type { Checkpoint } from "./types";

/**
 * The task map (ARCHITECTURE §7.3, D118) as data: which tasks stand side by side, what state each is
 * in, and which one to go to next. Drawing it is components/task-map.tsx.
 */
export type TaskState = "done" | "open" | "later" | "broken" | "holding";
export type TaskGroup = { phase: { id: string; title: string } | null; rows: Checkpoint[][] };

export function taskState(task: Checkpoint, tasks: Checkpoint[]): TaskState {
  if (task.passed) return task.starts_true ? "holding" : "done";
  if (task.broken || task.starts_true) return "broken";
  const waiting = unfinishedBefore(task, tasks).length > 0;
  return waiting ? "later" : "open";
}

/** The tasks best done first that are still open. They guide and never lock. */
export function unfinishedBefore(task: Checkpoint, tasks: Checkpoint[]): Checkpoint[] {
  return tasks.filter((other) => !other.passed && task.after?.includes(other.id));
}

/**
 * Tasks grouped by phase, each phase in rows. A row holds tasks that can be done in any order: they
 * come after the same number of steps inside their phase. A lab without phases and without `after`
 * says nothing about order, so its tasks stay one plain line.
 */
export function taskGroups(phases: { id: string; title: string }[], tasks: Checkpoint[]): TaskGroup[] {
  if (!phases.length && !tasks.some((task) => task.after?.length)) return [{ phase: null, rows: tasks.map((task) => [task]) }];

  const byId = new Map(tasks.map((task) => [task.id, task]));
  const step = (task: Checkpoint, seen: string[] = []): number => {
    const before = (task.after ?? []).flatMap((id) => byId.get(id) ?? []);
    const inPhase = before.filter((other) => other.phase === task.phase && !seen.includes(other.id));
    return inPhase.length ? 1 + Math.max(...inPhase.map((other) => step(other, [...seen, task.id]))) : 0;
  };
  const rowsOf = (members: Checkpoint[]) => {
    const rows: Checkpoint[][] = [];
    for (const task of members) (rows[step(task)] ??= []).push(task);
    return rows.filter(Boolean);
  };

  const groups: TaskGroup[] = phases.map((phase) => ({ phase, rows: rowsOf(tasks.filter((task) => task.phase === phase.id)) }));
  const loose = tasks.filter((task) => !phases.some((phase) => phase.id === task.phase));
  if (loose.length) groups.push({ phase: null, rows: rowsOf(loose) });
  return groups.filter((group) => group.rows.length);
}

/** The next task that is not done, looking on from `from` and round again: one that is ready, else one better done later. */
export function nextOpenTask(ordered: Checkpoint[], from: string | null): Checkpoint | null {
  const start = ordered.findIndex((task) => task.id === from) + 1;
  const others = [...ordered.slice(start), ...ordered.slice(0, start)].filter((task) => !task.passed && task.id !== from);
  return others.find((task) => taskState(task, ordered) !== "later") ?? others[0] ?? null;
}
