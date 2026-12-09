import type { ToolOptions } from "./types";

/**
 * The tools that have option explanations. One file per tool, loaded on demand (a page loads only the
 * tools its shell blocks run). To add a tool: write `tools/<name>.ts` and add a line here.
 */
export const TOOL_LOADERS: Readonly<Record<string, () => Promise<{ default: ToolOptions }>>> = {
  docker: () => import("./tools/docker"),
  find: () => import("./tools/find"),
  grep: () => import("./tools/grep"),
  ls: () => import("./tools/ls"),
  nmap: () => import("./tools/nmap"),
  ps: () => import("./tools/ps"),
  ssh: () => import("./tools/ssh"),
  tar: () => import("./tools/tar"),
};

const loaded = new Map<string, Promise<ToolOptions | undefined>>();

/** Loads the dictionaries of the named tools (those that have one) and returns a lookup over them. */
export async function loadToolOptions(names: readonly string[]): Promise<(tool: string) => ToolOptions | undefined> {
  const got = new Map<string, ToolOptions>();
  await Promise.all(
    names.map(async (n) => {
      const load = Object.hasOwn(TOOL_LOADERS, n) ? TOOL_LOADERS[n] : undefined;
      if (!load) return;
      let p = loaded.get(n);
      if (!p)
        loaded.set(
          n,
          (p = load().then(
            (m) => m.default,
            () => undefined,
          )),
        );
      const d = await p;
      if (d) got.set(n, d);
    }),
  );
  return (n) => got.get(n);
}
