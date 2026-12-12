import { describe, expect, it } from "vitest";
import { isCodeLanguage, tokenizeCode } from "./code-syntax";

/** The coloured tokens only, as "role:text"; plain text is left out. */
const seq = (code: string, lang: string) =>
  tokenizeCode(code, lang)
    .filter((t) => t.role !== "text")
    .map((t) => `${t.role}:${t.text}`);
const joined = (code: string, lang: string) =>
  tokenizeCode(code, lang)
    .map((t) => t.text)
    .join("");

describe("python", () => {
  it("colours a comment, a string, a number and a keyword", () => {
    expect(seq('if x == 42:  # answer\n    s = "hi"', "python")).toEqual([
      "reserved:if",
      "number:42",
      "comment:# answer",
      'string:"hi"',
    ]);
  });

  it("a # inside a string is not a comment, and an apostrophe does not open a string in a comment", () => {
    expect(seq('print("a # b")  # it\'s fine', "python")).toEqual(['string:"a # b"', "comment:# it's fine"]);
  });

  it("a triple-quoted string spans lines and keeps its # and quotes", () => {
    const code = 'doc = """line one\n# not a comment\nit\'s "quoted"\n"""\nx = 1';
    expect(seq(code, "py")).toEqual(['string:"""line one\n# not a comment\nit\'s "quoted"\n"""', "number:1"]);
  });

  it("a prefixed string belongs to its prefix, an identifier ending in f does not", () => {
    expect(seq("f\"{a}\" + rb'x' + self", "python")).toEqual(['string:f"{a}"', "string:rb'x'"]);
    expect(seq("buf = 1", "python")).toEqual(["number:1"]);
  });

  it("an unterminated triple quote runs to the end, an unterminated one-line string to its line end", () => {
    expect(seq('a = """open\nstill', "python")).toEqual(['string:"""open\nstill']);
    expect(seq('a = "open\nb = 2', "python")).toEqual(['string:"open', "number:2"]);
  });

  it("colours the real lesson snippets", () => {
    const code =
      'with open("hosts.txt", encoding="utf-8") as f:\n    for line in f:\n        if host and not host.startswith("#"):\n            print(host)';
    expect(seq(code, "python")).toEqual([
      "reserved:with",
      'string:"hosts.txt"',
      'string:"utf-8"',
      "reserved:as",
      "reserved:for",
      "reserved:in",
      "reserved:if",
      "reserved:and",
      "reserved:not",
      'string:"#"',
    ]);
  });
});

describe("c and c++", () => {
  it("a #include is a directive and its <header> a string; # is not a comment", () => {
    expect(seq("#include <stdio.h>\n#define N 10\nint main(void) { return 0; } // done", "c")).toEqual([
      "reserved:#include",
      "string:<stdio.h>",
      "reserved:#define",
      "number:10",
      "reserved:int",
      "reserved:void",
      "reserved:return",
      "number:0",
      "comment:// done",
    ]);
  });

  it("a # that is not at the start of a line is plain", () => {
    expect(seq("x = a # b", "c")).toEqual([]);
  });

  it("a block comment spans lines and hides what looks like code", () => {
    expect(seq("/* int x = 1;\n   // still */ int y;", "c")).toEqual([
      "comment:/* int x = 1;\n   // still */",
      "reserved:int",
    ]);
  });

  it("an unterminated block comment runs to the end", () => {
    expect(seq("int a; /* never closed\nint b;", "cpp")).toEqual(["reserved:int", "comment:/* never closed\nint b;"]);
  });

  it("c++ adds its keywords and a char literal is a string", () => {
    expect(seq("class A { char c = 'x'; };", "c++")).toEqual(["reserved:class", "reserved:char", "string:'x'"]);
  });

  it("a // inside a string is not a comment", () => {
    expect(seq('char *u = "http://x"; // real', "c")).toEqual([
      "reserved:char",
      'string:"http://x"',
      "comment:// real",
    ]);
  });
});

describe("assembly", () => {
  const snippet = [
    "section .text",
    "global _start",
    "_start:",
    "    mov eax, 4          ; write",
    "    mov ebx, 0x1        # stdout",
    '    mov ecx, msg        ; "not a string" here',
    "    mov edx, 0FFh",
    "    int 0x80",
    '.msg: db "a;b # c", 10',
  ].join("\n");

  it("colours mnemonics, hex numbers and both comment styles", () => {
    const t = seq(snippet, "asm");
    expect(t).toContain("reserved:mov");
    expect(t).toContain("reserved:int");
    expect(t).toContain("number:4");
    expect(t).toContain("number:0x1");
    expect(t).toContain("number:0FFh");
    expect(t).toContain("number:0x80");
    expect(t).toContain("comment:; write");
    expect(t).toContain("comment:# stdout");
    expect(t).toContain('comment:; "not a string" here');
  });

  it("a ; or # inside a string is not a comment", () => {
    expect(seq('msg: db "a;b # c", 10', "nasm")).toEqual(["reserved:db", 'string:"a;b # c"', "number:10"]);
  });

  it("a directive at the start of a line is reserved; a dot elsewhere is not", () => {
    expect(seq(".text\n.globl main\nlea rax, [rbx+.x]", "asm")).toEqual([
      "reserved:.text",
      "reserved:.globl",
      "reserved:lea",
    ]);
  });

  it("at&t immediates and registers keep their sigils", () => {
    expect(seq("movl $5, %eax  # five", "asm")).toEqual(["reserved:movl", "number:5", "comment:# five"]);
  });
});

describe("assembly: RISC-V, labels and ARM immediates", () => {
  // gcc 13.3 output, RV32I.
  const riscv = [
    "sum:",
    "        ble     a1, zero, .L4    # if n <= 0, skip the loop",
    "        mv      a5, a0           # a5 = pointer to a[0]",
    ".L3:",
    "        lw      a4, 0(a5)        # load a[i] from memory into a4",
    "        bne     a5, a3, .L3      # not at the end yet? go round again",
    "        ret",
  ].join("\n");

  it("colours every RISC-V mnemonic, the 0 offset and each comment; labels and operands stay plain", () => {
    expect(seq(riscv, "riscv")).toEqual([
      "reserved:ble",
      "comment:# if n <= 0, skip the loop",
      "reserved:mv",
      "comment:# a5 = pointer to a[0]",
      "reserved:lw",
      "number:0",
      "comment:# load a[i] from memory into a4",
      "reserved:bne",
      "comment:# not at the end yet? go round again",
      "reserved:ret",
    ]);
    expect(joined(riscv, "rv32")).toBe(riscv);
  });

  it("knows the base instructions and pseudo-instructions", () => {
    const names =
      "lui auipc jal jalr beq bne blt bge bltu bgeu lb lh lw ld lbu lhu lwu sb sh sw sd addi slti sltiu xori ori andi slli srli srai sll srl sra slt sltu addw addiw subw ecall ebreak fence li la mv j jr ret nop not neg seqz snez beqz bnez blez bgez bltz bgtz bgt ble bgtu bleu call tail".split(
        " ",
      );
    for (const name of names) expect(seq(name, "rv64"), name).toEqual([`reserved:${name}`]);
  });

  it("a .name: at the start of a line is a label, not a directive; a directive still is one", () => {
    expect(seq(".L3:\n.text\n.globl main\n.Lend :", "asm")).toEqual(["reserved:.text", "reserved:.globl"]);
  });

  it("an ARM immediate is a number; a # followed by a space is still a comment", () => {
    expect(seq("mov r0, #1  @ one", "asm")).toEqual(["reserved:mov", "number:#1"]);
    expect(seq("add r0, r0, #-4", "asm")).toEqual(["reserved:add", "number:#-4"]);
    expect(seq("ldr r1, =0x10 \n mov r2, #0x1F", "asm")).toEqual([
      "reserved:ldr",
      "number:0x10",
      "reserved:mov",
      "number:#0x1F",
    ]);
    expect(seq("mov r0, r1  # 1 is a comment", "asm")).toEqual(["reserved:mov", "comment:# 1 is a comment"]);
    expect(seq("addi a0, a0, 1 #note", "asm")).toEqual(["reserved:addi", "number:1", "comment:#note"]);
  });

  it("stays lossless for all of them", () => {
    for (const s of [riscv, "mov r0, #1  @ one", "add r0, r0, #-4", ".L3:\n.Lend :", "#", "#-", "#0x", ".L:"])
      for (const lang of ["asm", "riscv"]) expect(joined(s, lang)).toBe(s);
  });
});

describe("other languages", () => {
  it("go: raw strings span lines, // comments", () => {
    expect(seq("func main() {\n\ts := `a\n// b`\n\t// c\n}", "go")).toEqual([
      "reserved:func",
      "string:`a\n// b`",
      "comment:// c",
    ]);
  });

  it("javascript: template literals, comments, numbers", () => {
    expect(seq("const a = `x ${1}`; // c\nlet b = 3.5e2;", "js")).toEqual([
      "reserved:const",
      "string:`x ${1}`",
      "comment:// c",
      "reserved:let",
      "number:3.5e2",
    ]);
  });

  it("typescript adds its keywords", () => {
    expect(seq("interface A { readonly x: number }", "ts")).toEqual(["reserved:interface", "reserved:readonly"]);
  });

  it("java", () => {
    expect(seq("public static void main(String[] a) { /* x */ int n = 1; }", "java")).toEqual([
      "reserved:public",
      "reserved:static",
      "reserved:void",
      "comment:/* x */",
      "reserved:int",
      "number:1",
    ]);
  });

  it("sql: case does not matter, -- comments, doubled quotes stay in the string", () => {
    expect(seq("Select name FROM users -- all\nWHERE n = 'it''s' AND id > 7", "sql")).toEqual([
      "reserved:Select",
      "reserved:FROM",
      "comment:-- all",
      "reserved:WHERE",
      "string:'it''s'",
      "reserved:AND",
      "number:7",
    ]);
  });

  it("yaml: a # starts a comment only after a space, a quote only where a value starts", () => {
    const code = 'name: web-01  # host\nurl: http://a/b#frag\nmsg: don\'t\nport: 8080\non: true\nlist:\n  - "x"';
    expect(seq(code, "yaml")).toEqual(["comment:# host", "number:8080", "reserved:true", 'string:"x"']);
  });

  it("json: strings, numbers and the three words", () => {
    expect(seq('{"a": [1, -2.5, true, null], "b": "x\\"y"}', "json")).toEqual([
      'string:"a"',
      "number:1",
      "number:2.5",
      "reserved:true",
      "reserved:null",
      'string:"b"',
      'string:"x\\"y"',
    ]);
  });

  it("toml, ini and dockerfile", () => {
    expect(seq('title = "x" # t\nport = 5', "toml")).toEqual(['string:"x"', "comment:# t", "number:5"]);
    expect(seq("; c\nkey = on\n# d", "ini")).toEqual(["comment:; c", "reserved:on", "comment:# d"]);
    expect(seq("FROM node:20 AS build\nRUN echo from\n# note", "dockerfile")).toEqual([
      "reserved:FROM",
      "number:20",
      "reserved:RUN",
      "comment:# note",
    ]);
  });

  it("rust: a lifetime is not a quote", () => {
    expect(seq("fn f<'a>(x: &'a str) -> &'a str { x } // ok", "rust")).toEqual(["reserved:fn", "comment:// ok"]);
  });

  it("php and css", () => {
    expect(seq("<?php echo 'a'; # c", "php")).toEqual(["reserved:echo", "string:'a'", "comment:# c"]);
    expect(seq("a { color: #1a2b3c; margin: 4px } /* c */", "css")).toEqual([
      "number:#1a2b3c",
      "number:4",
      "comment:/* c */",
    ]);
  });
});

describe("plain languages and limits", () => {
  it("text, markdown, html, http and unknown languages are returned as one plain token", () => {
    for (const lang of ["text", "txt", "markdown", "html", "http", "log", "nonsense", ""]) {
      expect(isCodeLanguage(lang)).toBe(false);
      expect(tokenizeCode("# not a comment 'x' 12", lang)).toEqual([{ role: "text", text: "# not a comment 'x' 12" }]);
    }
  });

  it("the language name is case-insensitive and an alias works", () => {
    expect(seq("x = 1", "Python")).toEqual(["number:1"]);
    expect(isCodeLanguage("YML")).toBe(true);
    expect(isCodeLanguage("constructor")).toBe(false);
    expect(isCodeLanguage("__proto__")).toBe(false);
  });

  it("input above the 10,000 character limit is plain text", () => {
    const code = "x = 1\n".repeat(2000);
    expect(tokenizeCode(code, "python")).toEqual([{ role: "text", text: code }]);
  });

  it("empty input gives no tokens", () => {
    expect(tokenizeCode("", "python")).toEqual([]);
  });
});

describe("lossless and linear", () => {
  const samples = [
    'if x:\n  s = """a\n',
    "/* open",
    "'unterminated",
    "a\r\nb # c\r\n",
    "é # ñ 12 'x\n\t\t",
    "#include <a\n#include",
    ".",
    "0x",
    "\u0000\uFFFF 𝒳 'x'",
  ];
  const langs = [
    "python",
    "c",
    "cpp",
    "go",
    "js",
    "ts",
    "java",
    "sql",
    "yaml",
    "json",
    "toml",
    "ini",
    "rust",
    "php",
    "css",
    "dockerfile",
    "asm",
  ];

  it("the token texts join back to the input, for every language and any input", () => {
    for (const lang of langs) for (const s of samples) expect(joined(s, lang), `${lang}: ${JSON.stringify(s)}`).toBe(s);
  });

  it("random text never throws and always joins back", () => {
    let seed = 12345;
    const rnd = () => (seed = (seed * 1103515245 + 12345) & 0x7fffffff) / 0x7fffffff;
    const alphabet = ["#", ";", "/", "*", '"', "'", "`", "\\", "\n", " ", "a", "9", "-", "<", ">", ".", "é", "x", "0x"];
    for (let k = 0; k < 200; k++) {
      let s = "";
      for (let i = 0, len = 1 + Math.floor(rnd() * 80); i < len; i++)
        s += alphabet[Math.floor(rnd() * alphabet.length)];
      for (const lang of langs) expect(joined(s, lang)).toBe(s);
    }
  });

  it("a worst case of 10,000 characters is scanned quickly (linear)", () => {
    for (const code of ["'".repeat(10_000), "/*".repeat(5_000), '"""'.repeat(3_333), '"a\n'.repeat(3_333)]) {
      const start = performance.now();
      for (const lang of ["python", "c", "sql", "yaml"]) tokenizeCode(code, lang);
      expect(performance.now() - start).toBeLessThan(400);
    }
  });
});
