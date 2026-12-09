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
    const [flag] = entry.globals?.flag ?? [];
    const [value] = entry.globals?.value ?? [];
    if (flag)
      expect(roles(`${tool} ${flag} ${first} x`)).toEqual([
        `command:${tool}`,
        `option:${flag}`,
        `subcommand:${first}`,
        "argument:x",
      ]);
    if (value) {
      expect(roles(`${tool} ${value} v ${first} x`)).toEqual([
        `command:${tool}`,
        `option:${value}`,
        "argument:v",
        `subcommand:${first}`,
        "argument:x",
      ]);
    }
    if (entry.first !== "any") {
      expect(roles(`${tool} zzz`)).toEqual([`command:${tool}`, "argument:zzz"]);
    }
  });

  it("skips global options and their values before the subcommand", () => {
    expect(roles("kubectl -n kube-system get pods -o wide")).toEqual([
      "command:kubectl",
      "option:-n",
      "argument:kube-system",
      "subcommand:get",
      "argument:pods",
      "option:-o",
      "argument:wide",
    ]);
    expect(roles("git -C ~/repo status")).toEqual(["command:git", "option:-C", "path:~/repo", "subcommand:status"]);
    expect(roles("git --no-pager log --oneline")).toEqual([
      "command:git",
      "option:--no-pager",
      "subcommand:log",
      "option:--oneline",
    ]);
    expect(roles("docker --context remote ps -a")).toEqual([
      "command:docker",
      "option:--context",
      "argument:remote",
      "subcommand:ps",
      "option:-a",
    ]);
    expect(roles("helm -n web upgrade app ./chart")).toEqual([
      "command:helm",
      "option:-n",
      "argument:web",
      "subcommand:upgrade",
      "argument:app",
      "path:./chart",
    ]);
    expect(roles("kubectl --namespace=web config view")).toEqual([
      "command:kubectl",
      "option:--namespace=",
      "argument:web",
      "subcommand:config",
      "subcommand:view",
    ]);
    expect(roles('kubectl -n "my ns" get pods').slice(1, 5)).toEqual([
      "option:-n",
      'string:"my ns"',
      "subcommand:get",
      "argument:pods",
    ]);
  });

  it("reads a cluster of global short flags the way getopt does (letters until one that takes a value)", () => {
    expect(roles("virsh -qr undefine vm1")).toEqual(["command:virsh", "option:-qr", "subcommand:undefine", "argument:vm1"]);
    expect(roles("virsh -c qemu:///system list --all")).toEqual([
      "command:virsh",
      "option:-c",
      "argument:qemu:///system",
      "subcommand:list",
      "option:--all",
    ]);
    // A value-taking letter last in the cluster takes the next word; in the middle, the rest of the word.
    expect(roles("virsh -qc uri list")).toEqual(["command:virsh", "option:-qc", "argument:uri", "subcommand:list"]);
    expect(roles("virsh -cqemu:///system list")).toEqual(["command:virsh", "option:-cqemu:///system", "subcommand:list"]);
    expect(roles("kubectl -nweb get pods")).toEqual(["command:kubectl", "option:-nweb", "subcommand:get", "argument:pods"]);
    expect(roles("git -c core.pager=cat log")).toEqual(["command:git", "option:-c", "argument:core.pager=cat", "subcommand:log"]);
    expect(roles("kubectl -n=web get pods")).toEqual(["command:kubectl", "option:-n=web", "subcommand:get", "argument:pods"]);
    // A letter that is not a global ends the search for an "any" tool (we cannot tell what it takes).
    expect(roles("virsh -qx list")).toEqual(["command:virsh", "option:-qx", "argument:list"]);
  });

  it("an option that is not global ends the search; a listed tool skips every option", () => {
    expect(roles("kubectl --all-namespaces get pods")).toEqual([
      "command:kubectl",
      "option:--all-namespaces",
      "argument:get",
      "argument:pods",
    ]);
    expect(roles("ip -s link show")).toEqual(["command:ip", "option:-s", "subcommand:link", "subcommand:show"]);
    expect(roles("terraform -chdir=infra plan")).toEqual([
      "command:terraform",
      "option:-chdir=infra",
      "subcommand:plan",
    ]);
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
