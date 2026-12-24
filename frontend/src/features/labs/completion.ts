import type { ShellScenario, ShellState } from "./types";

/**
 * Tab completion (D120). It offers what the learner could know: this lab's commands and options, and
 * names that already appeared on the screen. It never asks the server, so it cannot give away a file
 * or a machine nobody has seen yet.
 */
export function completions(line: string, scenario: ShellScenario, state: ShellState): string[] {
  const stage = line.slice(line.lastIndexOf("|") + 1).trimStart();
  const typed = stage.split(/\s+/);
  const words = scenario.sudo && typed[0] === "sudo" && typed.length > 1 ? typed.slice(1) : typed;
  const current = words.at(-1) ?? "";
  const before = words.slice(0, -1);
  const fits = (candidate: string) => candidate.startsWith(current) && candidate !== current;

  if (!before.length) {
    if (!current) return [];
    return unique([...scenario.commands, ...(scenario.sudo ? ["sudo"] : [])].filter(fits)).sort();
  }

  const tools = (scenario.toolbox ?? []).filter((tool) => tool.tool === before[0]);
  if (current.startsWith("-"))
    return unique(tools.flatMap((tool) => tool.flags.flatMap((flag) => flag.names)).filter(fits)).sort();

  const given = before.filter((word) => !word.startsWith("-"));
  const next = tools.flatMap((tool) =>
    tool.usage.flatMap((usage) => {
      const form = usage.split(" ");
      const follows = given.every((word, index) => form[index]?.startsWith("<") || form[index]?.split("|").includes(word));
      const word = follows ? form[given.length] : undefined;
      return word && !word.startsWith("<") ? word.split("|") : [];
    }),
  );
  // An empty word would list the whole screen: names are offered once their first letter is there.
  const seen = current ? seenWords(state) : [];
  return unique([...next, ...seen].filter(fits)).slice(0, 30);
}

function seenWords(state: ShellState): string[] {
  const text = [...state.history].reverse().flatMap((entry) => [entry.command, entry.output]);
  return text
    .flatMap((part) => part.split(/[\s"'`,;()[\]{}<>=]+/))
    .map((word) => word.replace(/[.:]+$/, ""))
    .filter((word) => word.length > 3 && /[a-z0-9]/i.test(word) && /[-./_0-9]/.test(word) && !word.startsWith("-"));
}

const unique = (words: string[]) => [...new Set(words)];

/** The line with its last word completed as far as every candidate agrees; a single one also gets a space. */
export function complete(line: string, candidates: string[]): string {
  const start = /\S*$/.exec(line)!.index;
  let shared = candidates[0] ?? "";
  for (const candidate of candidates) while (!candidate.startsWith(shared)) shared = shared.slice(0, -1);
  const word = line.slice(start);
  if (shared.length <= word.length && candidates.length !== 1) return line;
  return line.slice(0, start) + shared + (candidates.length === 1 && !shared.endsWith("/") ? " " : "");
}
