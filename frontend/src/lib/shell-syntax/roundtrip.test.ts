import { describe, expect, it } from "vitest";

import { MAX_SHELL_INPUT, tokenizeShell } from "./tokenize";

const PIECES = [
  "ls",
  " ",
  "  ",
  "\t",
  "\n",
  "\r\n",
  "\r",
  "'",
  '"',
  "`",
  "$",
  "${",
  "$(",
  "$((",
  "))",
  ")",
  "(",
  "\\",
  "\\\n",
  "<<EOF",
  "<<-X",
  "EOF",
  "X",
  "#",
  "#!",
  "$ ",
  "# ",
  "PS C:\\> ",
  '@"',
  '"@',
  "<#",
  "#>",
  "2>&1",
  "|",
  "||",
  "&&",
  "&",
  ";",
  ">",
  ">>",
  "<",
  "{",
  "}",
  "-x",
  "--long=v",
  "é",
  "😀",
  "\u00a0",
  "\u0000",
  "sudo",
  "git",
  "commit",
  "for",
  "in",
  "do",
  "done",
  "$HOME",
  "$_.CPU",
  "$?",
  "~/a",
  "C:\\x",
  "=",
  "a=b",
  "[",
  "]",
  "*",
  "/",
  ".",
];

function rng(seed: number) {
  let s = seed >>> 0;
  return () => {
    s = (Math.imul(s, 1664525) + 1013904223) >>> 0;
    return s / 2 ** 32;
  };
}

describe("round trip", () => {
  it("joins back to the input and never throws, on random input", () => {
    const rand = rng(42);
    for (const lang of ["bash", "console", "powershell"]) {
      for (let n = 0; n < 3000; n++) {
        let src = "";
        const len = Math.floor(rand() * 40);
        for (let k = 0; k < len; k++) src += PIECES[Math.floor(rand() * PIECES.length)];
        const tokens = tokenizeShell(src, lang);
        expect(tokens.map((t) => t.text).join("")).toBe(src);
        for (const t of tokens) expect(t.text).not.toBe("");
      }
    }
  });

  it("keeps whitespace, tabs, CRLF and unicode exactly", () => {
    const src = "\tls  -la\t/tmp  \r\n  echo 'héllo 😀'  \r\n\r\n$ x";
    for (const lang of ["bash", "console", "powershell"]) {
      expect(
        tokenizeShell(src, lang)
          .map((t) => t.text)
          .join(""),
      ).toBe(src);
    }
  });
});

describe("linear time", () => {
  const nasty: [string, string][] = [
    ["quotes", "'".repeat(MAX_SHELL_INPUT)],
    ["double quotes", '"$'.repeat(MAX_SHELL_INPUT / 2)],
    ["arithmetic", "$((".repeat(MAX_SHELL_INPUT / 3)],
    ["digits", "1".repeat(MAX_SHELL_INPUT)],
    ["heredocs", "cat <<A <<B <<C\n".repeat(MAX_SHELL_INPUT / 16)],
    ["backslashes", "\\".repeat(MAX_SHELL_INPUT)],
    ["variables", "${".repeat(MAX_SHELL_INPUT / 2)],
    ["operators", "|&;<>".repeat(MAX_SHELL_INPUT / 5)],
    ["lines", "$ ls \\\n".repeat(MAX_SHELL_INPUT / 7)],
    ["unclosed quotes, one per line", "echo 'a\necho \"b\n".repeat(MAX_SHELL_INPUT / 16)],
    ["quotes that close far away", "echo '\n".repeat(MAX_SHELL_INPUT / 7) + "'"],
    ["block comments", "<# x\n".repeat(MAX_SHELL_INPUT / 5)],
    ["escaped quotes", 'echo "\\"\n'.repeat(MAX_SHELL_INPUT / 9)],
  ];
  it.each(nasty)("%s", (_name, src) => {
    for (const lang of ["bash", "console", "powershell"]) {
      const t0 = performance.now();
      const tokens = tokenizeShell(src, lang);
      expect(performance.now() - t0).toBeLessThan(500);
      expect(tokens.map((t) => t.text).join("")).toBe(src);
    }
  });
});
