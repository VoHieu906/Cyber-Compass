import { describe, expect, it } from "vitest";

import { tokenizeShell } from "../tokenize";
import { explainOptions, toolsIn } from "./explain";
import { o, tool } from "./types";
import type { ToolOptions } from "./types";

const dict: Record<string, ToolOptions> = {
  ls: tool("man ls", "https://example.test/ls", [o("-a --all", "all"), o("-l", "long"), o("-h", "human")]),
  tar: tool(
    "man tar",
    "https://example.test/tar",
    [
      o("-x", "extract"),
      o("-z", "gzip"),
      o("-v", "verbose"),
      o("-f", "file", "value"),
      o("-C", "dir", "value"),
      o("-c", "create"),
    ],
    { bare: "same" },
  ),
  ssh: tool("man ssh", "https://example.test/ssh", [
    o("-p", "port", "value"),
    o("-i", "identity", "value"),
    o("-N", "no cmd"),
  ]),
  grep: tool("man grep", "https://example.test/grep", [
    o("-r", "recursive"),
    o("-n", "line"),
    o("-I", "no binary"),
    o("--color", "colour", "optional"),
  ]),
  nmap: tool("man nmap", "https://example.test/nmap", [
    o("-sS", "syn"),
    o("-p", "ports", "value"),
    o("-oN", "normal out", "value"),
    o("-T", "timing", "value"),
  ]),
  ps: tool("man ps", "https://example.test/ps", [o("-e -A", "all"), o("-f", "full")], {
    bare: [o("a", "all with tty"), o("u", "user format"), o("x", "no tty")],
  }),
  find: tool(
    "man find",
    "https://example.test/find",
    [o("-name", "name", "value"), o("-mmin", "minutes", "value"), o("-type", "type", "value")],
    {
      style: "words",
    },
  ),
  docker: tool("docs docker", "https://example.test/docker", [], {
    stopAtArg: ["run"],
    sub: {
      run: [o("-p --publish", "publish", "value"), o("-d --detach", "background"), o("-i", "stdin"), o("-t", "tty")],
    },
  }),
  strace: tool("man strace", "https://example.test/strace", [o("-f", "follow"), o("-e", "expr", "value")], {
    stopAtArg: ["*"],
  }),
  chmod: tool("man chmod", "https://example.test/chmod", [o("-R", "recursive"), o("-c", "changes")], {
    looksLikeArgument: "^-[ugoarwxXst,+=-]+$",
  }),
  gcc: tool(
    "gcc manual",
    "https://example.test/gcc",
    [
      o("-c", "compile"),
      o("-o", "output", "value"),
      o("-Wall", "warnings"),
      o("-std=", "standard"),
      o("-I", "include dir", "value"),
      o("-Wl,", "linker option"),
    ],
    { style: "words" },
  ),
  sudo: tool("man sudo", "https://example.test/sudo", [o("-u --user", "user", "value")]),
};
const lookup = (n: string) => dict[n];
const explain = (code: string) =>
  explainOptions(tokenizeShell(code, "bash"), lookup).map((e) => ({
    word: e.word,
    parts: e.parts.map((p) => (p.opt ? p.text : `?${p.text}`)),
    value: e.value,
  }));

describe("explainOptions", () => {
  it("explains each letter of a combined flag: ls -la", () => {
    expect(explain("ls -la")).toEqual([{ word: "-la", parts: ["-l", "-a"], value: undefined }]);
  });

  it("a value-taking letter takes the rest of the word, or the next word: tar -xzvf a.tar.gz", () => {
    expect(explain("tar -xzvf a.tar.gz")).toEqual([
      { word: "-xzvf", parts: ["-x", "-z", "-v", "-f"], value: undefined },
    ]);
  });

  it("tar -xzf a.tar.gz -C /tmp: the value of -C is not an option", () => {
    expect(explain("tar -xzf a.tar.gz -C /tmp").map((e) => e.word)).toEqual(["-xzf", "-C"]);
  });

  it("ssh -p2222 host: the attached value", () => {
    expect(explain("ssh -p2222 host")).toEqual([{ word: "-p2222", parts: ["-p"], value: "2222" }]);
  });

  it("ssh -i key.pem -p 22 host: separate values", () => {
    expect(explain("ssh -i key.pem -p 22 host").map((e) => e.word)).toEqual(["-i", "-p"]);
  });

  it("grep -rnI pattern .: three letters", () => {
    expect(explain("grep -rnI pattern .")).toEqual([{ word: "-rnI", parts: ["-r", "-n", "-I"], value: undefined }]);
  });

  it("an unknown letter is marked and the others are still explained", () => {
    expect(explain("grep -rXn x")[0]!.parts).toEqual(["-r", "?-X", "-n"]);
  });

  it("nmap models -sS as one option, -p- as -p with a value, -oN with its file", () => {
    expect(explain("nmap -sS -p- 10.0.0.1")).toEqual([
      { word: "-sS", parts: ["-sS"], value: undefined },
      { word: "-p-", parts: ["-p"], value: "-" },
    ]);
    expect(explain("nmap -T4 -oN out.txt x").map((e) => e.word)).toEqual(["-T4", "-oN"]);
  });

  it("ps aux: BSD letters without a dash are explained; ps 1234 is not", () => {
    expect(explain("ps aux")).toEqual([{ word: "aux", parts: ["a", "u", "x"], value: undefined }]);
    expect(explain("ps 1234")).toEqual([]);
    expect(explain("ps -ef")).toEqual([{ word: "-ef", parts: ["-e", "-f"], value: undefined }]);
  });

  it("tar xzf a.tar.gz (traditional style) explains the cluster and skips the file", () => {
    expect(explain("tar xzf a.tar.gz")).toEqual([{ word: "xzf", parts: ["x", "z", "f"], value: undefined }]);
  });

  it("find uses whole words: -mmin -60 does not explain -60", () => {
    expect(explain("find . -mmin -60 -name x -foo").map((e) => e.word)).toEqual(["-mmin", "-name", "-foo"]);
    expect(explain("find . -foo")[0]!.parts).toEqual(["?-foo"]);
  });

  it("a long option, with = or a separate value, and an optional value", () => {
    expect(explain("sudo --user=root ls -a")).toEqual([
      { word: "--user=root", parts: ["--user"], value: "root" },
      { word: "-a", parts: ["-a"], value: undefined },
    ]);
    expect(explain("sudo --user root ls").map((e) => e.word)).toEqual(["--user"]);
    expect(explain("grep --color x")).toEqual([{ word: "--color", parts: ["--color"], value: undefined }]);
  });

  it("an optional value after a short option drops the =: -p=list", () => {
    const t = tool("man x", "https://example.test/x", [o("-p", "parse", "optional")]);
    const e = explainOptions(tokenizeShell("x -p=cpu", "bash"), (n) => (n === "x" ? t : undefined));
    expect(e.map((x) => x.value)).toEqual(["cpu"]);
  });

  it("subcommand options: docker run -it -p 80:80 comes from the run list", () => {
    expect(explain("docker run -it -p 80:80 nginx")).toEqual([
      { word: "-it", parts: ["-i", "-t"], value: undefined },
      { word: "-p", parts: ["-p"], value: undefined },
    ]);
    expect(explain("docker ps -a")[0]!.parts).toEqual(["?-a"]);
  });

  it("options after the first positional argument of docker run belong to the program it runs", () => {
    expect(explain("docker run -d nginx nginx -t -d").map((e) => e.word)).toEqual(["-d"]);
  });

  it('stopAtArg "*": strace -f ls -la explains only strace\'s own options', () => {
    expect(explain("strace -f -e trace=open ls -la").map((e) => e.word)).toEqual(["-f", "-e"]);
  });

  it("chmod -x file: a dashed mode is an argument, known options still explained", () => {
    expect(explain("chmod -R -x dir").map((e) => e.word)).toEqual(["-R"]);
    expect(explain("chmod -Rc dir").map((e) => e.word)).toEqual(["-Rc"]);
  });

  it("words style: two-letter options, attached values, and = or , prefixes (gcc)", () => {
    expect(explain("gcc -c -o hello -Wall -std=c11 -I/usr/include -Wl,-s -lm x.c")).toEqual([
      { word: "-c", parts: ["-c"], value: undefined },
      { word: "-o", parts: ["-o"], value: undefined },
      { word: "-Wall", parts: ["-Wall"], value: undefined },
      { word: "-std=c11", parts: ["-std="], value: "c11" },
      { word: "-I/usr/include", parts: ["-I"], value: "/usr/include" },
      { word: "-Wl,-s", parts: ["-Wl,"], value: "-s" },
      { word: "-lm", parts: ["?-lm"], value: undefined },
    ]);
  });

  it("a wrapper's options belong to the wrapper, the next command to itself", () => {
    expect(explain("sudo -u root ls -la").map((e) => e.word)).toEqual(["-u", "-la"]);
  });

  it("a pipe starts a new command; unknown tools explain nothing", () => {
    expect(explain("ls -a | grep -n x | unknowntool -z").map((e) => e.word)).toEqual(["-a", "-n"]);
  });

  it("an option's tokens keep their index in the token list", () => {
    const tokens = tokenizeShell("ls -la", "bash");
    const [e] = explainOptions(tokens, lookup);
    expect(tokens[e!.index]!.text).toBe("-la");
  });

  it("toolsIn names the tools a block uses, once each, by basename", () => {
    expect(toolsIn(tokenizeShell("sudo /usr/bin/ls -a | grep x && ls", "bash"))).toEqual(["sudo", "ls", "grep"]);
  });
});
