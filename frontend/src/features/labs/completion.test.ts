import { describe, expect, it } from "vitest";
import { complete, completions } from "./completion";
import type { ShellScenario, ShellState } from "./types";

const tool = (name: string, usage: string[], flags: string[] = []) => ({
  tool: name,
  usage,
  goal: "",
  about: "",
  parts: [],
  flags: flags.map((flag) => ({ names: [flag], value: "", means: "" })),
  root: false,
});
const scenario: ShellScenario = {
  hostname: "h",
  user: "u",
  sudo: true,
  commands: ["cat", "cd", "kubectl"],
  toolbox: [
    tool("kubectl", ["kubectl get pods|pod", "kubectl get services"], ["--namespace", "-o"]),
    tool("kubectl", ["kubectl rollout undo <target>"]),
  ],
};
const state: ShellState = {
  cwd: "/",
  prompt: "$",
  history: [{ command: "kubectl get pods", output: "orders-7d9f4  Running\nhosts", error: false }],
};
const of = (line: string) => completions(line, scenario, state);

describe("Tab completion", () => {
  it("offers commands, the next word of a command, its options and names already on screen", () => {
    expect(of("c")).toEqual(["cat", "cd"]);
    expect(of("sudo k")).toEqual(["kubectl"]);
    expect(of("cat x | k")).toEqual(["kubectl"]);
    expect(of("kubectl get ")).toEqual(["pods", "pod", "services"]);
    expect(of("kubectl --")).toEqual(["--namespace"]);
    expect(of("kubectl rollout undo ord")).toEqual(["orders-7d9f4"]);
  });

  it("offers nothing the learner has not seen", () => {
    expect(of("cat /etc/n")).toEqual([]);
    expect(of("")).toEqual([]);
    expect(of("kubectl rollout undo ")).toEqual([]);
  });

  it("completes as far as the candidates agree", () => {
    expect(complete("kubectl get s", ["services"])).toBe("kubectl get services ");
    expect(complete("kubectl get po", ["pods", "pod"])).toBe("kubectl get pod");
    expect(complete("c", ["cat", "cd"])).toBe("c");
    expect(complete("cat /et", ["/etc/"])).toBe("cat /etc/");
  });
});
