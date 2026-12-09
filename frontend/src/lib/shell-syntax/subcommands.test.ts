import { describe, expect, it } from "vitest";

import { SUBCOMMAND_TOOLS } from "./subcommands";
import { tokenizeShell } from "./tokenize";

const roles = (src: string) =>
  tokenizeShell(src, "bash")
    .filter((t) => t.role !== "text")
    .map((t) => `${t.role}:${t.text}`);

describe("subcommand tools", () => {
  it.each([...SUBCOMMAND_TOOLS.entries()])("%s", (tool, entry) => {
    const first = entry.first === "any" ? "frobnicate" : entry.first[0];
    expect(roles(`${tool} ${first} x`)).toEqual([`command:${tool}`, `subcommand:${first}`, "argument:x"]);

    for (const [one, words] of entry.second ?? []) {
      expect(roles(`${tool} ${one} ${words[0]} x`)).toEqual([
        `command:${tool}`,
        `subcommand:${one}`,
        `subcommand:${words[0]}`,
        "argument:x",
      ]);
      // A word outside the second-level list is an argument, never a guess.
      expect(roles(`${tool} ${one} zzz`)).toEqual([`command:${tool}`, `subcommand:${one}`, "argument:zzz"]);
    }
    if (entry.first !== "any") {
      expect(roles(`${tool} zzz`)).toEqual([`command:${tool}`, "argument:zzz"]);
    }
  });

  it("an 'any' tool marks nothing after an option; a listed tool skips options", () => {
    expect(roles("git -C dir status")).toEqual(["command:git", "option:-C", "argument:dir", "argument:status"]);
    expect(roles("ip -s link show")).toEqual(["command:ip", "option:-s", "subcommand:link", "subcommand:show"]);
  });

  it("works behind a wrapper and leaves tools off the list alone", () => {
    expect(roles("sudo docker compose up -d")).toEqual([
      "command:sudo",
      "command:docker",
      "subcommand:compose",
      "subcommand:up",
      "option:-d",
    ]);
    for (const tool of ["journalctl", "ss", "iptables"]) expect(SUBCOMMAND_TOOLS.has(tool)).toBe(false);
  });
});
