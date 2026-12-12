import { MAX_SHELL_INPUT, type Token } from "./tokenize";

/**
 * A small table-driven scanner for source code that is not shell (F17 Part D, D101). It sorts text into
 * five lexical roles only: `comment`, `string`, `number`, `reserved` (a keyword) and plain text. Like the
 * shell tokenizer (D98) it is pure, never throws, makes one left-to-right pass and is lossless: the token
 * texts joined together are exactly the input. Each language is one entry of `LANGS` (its comment and string
 * delimiters and its keyword list); the scanner holds no per-language logic beyond four small switches
 * (`boundary`, `directive`, `prefixes`, `hexH`). It guesses nothing it cannot read from the characters.
 *
 * Known limits, by design: no nesting (a nested Rust block comment ends at the first closer), no template
 * interpolation (a JS template literal is one string), a lone `'` in a language where it is not a quote is
 * plain, and an unterminated block comment or multi-line string runs to the end of the input (an unterminated
 * one-line string ends at its line).
 */

interface StringRule {
  open: string;
  close?: string;
  /** A backslash skips the next character. */
  escape?: boolean;
  /** May run over lines; otherwise it ends at the end of its line. */
  multiline?: boolean;
  /** `''` inside a `'` string is a quote (SQL, YAML). */
  doubled?: boolean;
}

interface Lang {
  /** Comment openers that run to the end of the line. */
  line?: string[];
  /** The same, but only at the start of a line or after a space (`#` in YAML, `;` in INI). */
  lineSpaced?: string[];
  block?: [string, string][];
  strings: StringRule[];
  words: string;
  nocase?: boolean;
  /** Keywords count only as the first word of a line (Dockerfile). */
  wordsAtLineStart?: boolean;
  /** Strings and numbers start only after a space or one of `:[{,=(` (config files, where `don't` is text). */
  boundary?: boolean;
  /** `c`: a `#word` at the start of a line is a directive and `<x>` after include is a string. `asm`: `.word` at line start. */
  directive?: "c" | "asm";
  /** `r"…"`, `b'…'`, `f"…"` (Python): a short letter prefix belongs to the string. */
  prefixes?: boolean;
  /** `0FFh` is a number (assembly). */
  hexH?: boolean;
  /** `#fff` is a number (CSS). */
  hashColour?: boolean;
}

const dq: StringRule = { open: '"', close: '"', escape: true };
const sq: StringRule = { open: "'", close: "'", escape: true };
const slashes = { line: ["//"], block: [["/*", "*/"]] as [string, string][] };

const C_WORDS =
  "auto break case char const continue default do double else enum extern float for goto if inline int long register restrict return short signed sizeof static struct switch typedef union unsigned void volatile while bool true false NULL";
const JS_WORDS =
  "async await break case catch class const continue debugger default delete do else export extends finally for function if import in instanceof let new of return super switch this throw try typeof var void while with yield true false null undefined";

const LANGS: Record<string, Lang> = {
  python: {
    line: ["#"],
    strings: [
      { open: '"""', close: '"""', escape: true, multiline: true },
      { open: "'''", close: "'''", escape: true, multiline: true },
      dq,
      sq,
    ],
    prefixes: true,
    words:
      "False None True and as assert async await break class continue def del elif else except finally for from global if import in is lambda nonlocal not or pass raise return try while with yield",
  },
  c: { ...slashes, strings: [dq, sq], directive: "c", words: C_WORDS },
  cpp: {
    ...slashes,
    strings: [dq, sq],
    directive: "c",
    words: `${C_WORDS} class namespace template typename public private protected virtual override new delete try catch throw using nullptr this operator constexpr noexcept static_cast dynamic_cast reinterpret_cast const_cast explicit friend mutable final`,
  },
  go: {
    ...slashes,
    strings: [dq, { open: "`", close: "`", multiline: true }, sq],
    words:
      "break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var true false nil iota",
  },
  javascript: {
    ...slashes,
    strings: [dq, sq, { open: "`", close: "`", escape: true, multiline: true }],
    words: JS_WORDS,
  },
  typescript: {
    ...slashes,
    strings: [dq, sq, { open: "`", close: "`", escape: true, multiline: true }],
    words: `${JS_WORDS} interface type enum implements namespace declare abstract readonly private protected public keyof unknown never any satisfies`,
  },
  java: {
    ...slashes,
    strings: [dq, sq],
    words:
      "abstract assert boolean break byte case catch char class const continue default do double else enum extends final finally float for goto if implements import instanceof int interface long native new package private protected public return short static strictfp super switch synchronized this throw throws transient try void volatile while var record true false null",
  },
  rust: {
    ...slashes,
    // No `'` rule: a lifetime (`'a`) is not a quote.
    strings: [{ open: '"', close: '"', escape: true, multiline: true }],
    words:
      "as async await break const continue crate dyn else enum extern false fn for if impl in let loop match mod move mut pub ref return self Self static struct super trait true type unsafe use where while",
  },
  php: {
    line: ["//", "#"],
    block: [["/*", "*/"]],
    strings: [dq, sq],
    nocase: true,
    words:
      "abstract and array as break case catch class clone const continue declare default do echo else elseif empty extends final finally fn for foreach function global if implements include include_once instanceof interface isset list namespace new or print private protected public require require_once return static switch throw trait try unset use var while xor yield true false null",
  },
  sql: {
    line: ["--"],
    block: [["/*", "*/"]],
    strings: [
      { open: "'", close: "'", doubled: true, multiline: true },
      { open: '"', close: '"', doubled: true },
      { open: "`", close: "`" },
    ],
    nocase: true,
    words:
      "select from where and or not in is null like between join inner left right outer full cross on group by order having limit offset insert into values update set delete create table drop alter add column primary key foreign references index unique distinct as union all case when then else end exists asc desc count sum avg min max with grant revoke truncate view default check constraint",
  },
  yaml: {
    lineSpaced: ["#"],
    strings: [dq, { open: "'", close: "'", doubled: true }],
    boundary: true,
    words: "true false null",
  },
  json: { strings: [dq], words: "true false null" },
  toml: {
    lineSpaced: ["#"],
    strings: [
      { open: '"""', close: '"""', escape: true, multiline: true },
      { open: "'''", close: "'''", multiline: true },
      dq,
      { open: "'", close: "'" },
    ],
    boundary: true,
    words: "true false",
  },
  ini: {
    lineSpaced: [";", "#"],
    strings: [dq, { open: "'", close: "'" }],
    boundary: true,
    nocase: true,
    words: "true false yes no on off",
  },
  css: {
    block: [["/*", "*/"]],
    strings: [dq, sq],
    hashColour: true,
    words: "",
  },
  dockerfile: {
    lineSpaced: ["#"],
    strings: [dq, sq],
    boundary: true,
    nocase: true,
    wordsAtLineStart: true,
    words:
      "from run cmd label maintainer expose env add copy entrypoint volume user workdir arg onbuild stopsignal healthcheck shell",
  },
  asm: {
    line: [";", "#"],
    strings: [dq, sq],
    directive: "asm",
    nocase: true,
    hexH: true,
    words:
      "mov movl movq movb movw movzx movsx movabs lea push pop pushad popad call ret retn jmp je jne jz jnz jg jge jl jle ja jae jb jbe js jns jo jc jcxz jecxz jrcxz cmp test add sub adc sbb imul mul idiv div inc dec neg not and or xor shl shr sar sal rol ror nop int syscall sysenter leave hlt cld std rep repe repne movs stos lods scas cmps xchg cdq cqo cwd bswap loop endbr64 sete setne setg setl cmove cmovne ldr str bl bx svc section segment global extern db dw dd dq resb resw resd resq equ times bits org lui auipc jal jalr beq bne blt bge bltu bgeu lb lh lw ld lbu lhu lwu sb sh sw sd addi slti sltiu xori ori andi slli srli srai sll srl sra slt sltu addw addiw subw ecall ebreak fence li la mv j jr ret nop not neg seqz snez beqz bnez blez bgez bltz bgtz bgt ble bgtu bleu call tail",
  },
};

const ALIASES: Record<string, string> = {};
for (const [name, aliases] of Object.entries({
  python: "py python3",
  c: "h",
  cpp: "c++ cc cxx hpp hh hxx",
  go: "golang",
  javascript: "js jsx mjs cjs",
  typescript: "ts tsx",
  rust: "rs",
  sql: "mysql postgresql psql sqlite",
  yaml: "yml",
  ini: "conf cfg properties",
  dockerfile: "docker",
  asm: "nasm x86 x86asm masm assembly s riscv rv32 rv64",
})) {
  ALIASES[name] = name;
  for (const a of aliases.split(" ")) ALIASES[a] = name;
}
for (const name of Object.keys(LANGS)) ALIASES[name] = name;

const WORDSETS = new Map<string, ReadonlySet<string>>();
const wordsOf = (key: string, lang: Lang) => {
  let set = WORDSETS.get(key);
  if (!set) {
    set = new Set(lang.words.split(" ").filter(Boolean));
    WORDSETS.set(key, set);
  }
  return set;
};

/** True for a language this scanner colours; `text`, `markdown`, `html`, `http` and anything unknown stay plain. */
export function isCodeLanguage(language: string): boolean {
  return Object.hasOwn(ALIASES, language.toLowerCase());
}

const IDENT = /[\p{L}_][\p{L}\p{N}_]*/uy;
const NUMBER = /(?:0[xX][0-9a-fA-F_]+|0[bB][01_]+|0[oO][0-7_]+|\d[\d_]*(?:\.\d+)?(?:[eE][+-]?\d+)?)[uUlLfF]*/y;
const NUMBER_H = /(?:[0-9][0-9a-fA-F]*[hH](?![\p{L}\p{N}_])|0[xX][0-9a-fA-F_]+|0[bB][01_]+|\d[\d_]*(?:\.\d+)?)/uy;
const HASH_COLOUR = /#[0-9a-fA-F]{3,8}(?![\p{L}\p{N}_])/uy;
const C_DIRECTIVE = /#[ \t]*[A-Za-z_]+/y;
const ASM_DIRECTIVE = /\.[A-Za-z_][\w.]*/y;
/** `.L3:` is a label, not a directive. */
const ASM_LABEL = /\.[A-Za-z_][\w.]*[ \t]*:/y;
/** `#1`, `#-4`, `#0x10`: an ARM immediate, not a comment (`# 1` with a space is a comment). */
const ASM_IMMEDIATE = /#-?(?:0[xX][0-9a-fA-F_]+|\d[\d_]*(?:\.\d+)?)/y;
const INCLUDE_PATH = /[ \t]*(<[^>\n]*>)/y;

/** Prefix letters that may sit directly before a Python quote. */
const PY_PREFIX = /^[rRbBuUfF]{1,2}$/;

function plain(code: string): Token[] {
  return code ? [{ role: "text", text: code }] : [];
}

/** Colours `code` in `language`, or returns it as one plain token (unknown language, or over the code limit). */
export function tokenizeCode(code: string, language: string): Token[] {
  try {
    const key = ALIASES[language.toLowerCase()];
    if (!key || !Object.hasOwn(LANGS, key) || code.length > MAX_SHELL_INPUT) return plain(code);
    return scan(code, LANGS[key], key);
  } catch {
    return plain(code);
  }
}

function scan(code: string, lang: Lang, key: string): Token[] {
  const out: Token[] = [];
  const words = wordsOf(key, lang);
  const number = lang.hexH ? NUMBER_H : NUMBER;
  const n = code.length;
  let plainFrom = 0;
  let i = 0;
  let lineStart = true; // only blanks since the last newline

  const push = (role: Token["role"], from: number, to: number) => {
    if (plainFrom < from) out.push({ role: "text", text: code.slice(plainFrom, from) });
    out.push({ role, text: code.slice(from, to) });
    plainFrom = to;
  };

  /** The end of a string whose opening quote ends at `at` (just after it). Unterminated: the line end, or the input end if it spans lines. */
  const stringEnd = (rule: StringRule, at: number): number => {
    const close = rule.close ?? rule.open;
    let j = at;
    while (j < n) {
      const ch = code[j];
      if (ch === "\n" && !rule.multiline) return j;
      if (rule.escape && ch === "\\") {
        j += 2;
        continue;
      }
      if (code.startsWith(close, j)) {
        if (rule.doubled && code.startsWith(close, j + close.length)) {
          j += close.length * 2;
          continue;
        }
        return j + close.length;
      }
      j++;
    }
    return n;
  };

  const spaceBefore = (at: number) => at === 0 || /\s/.test(code[at - 1]);
  const boundaryBefore = (at: number) => at === 0 || /[\s:[{,=(]/.test(code[at - 1]);

  while (i < n) {
    const c = code[i];
    if (c === "\n") {
      lineStart = true;
      i++;
      continue;
    }
    if (c === " " || c === "\t" || c === "\r") {
      i++;
      continue;
    }
    const wasLineStart = lineStart;
    lineStart = false;

    if (lang.directive === "asm" && c === "#") {
      ASM_IMMEDIATE.lastIndex = i;
      const m = ASM_IMMEDIATE.exec(code);
      if (m) {
        push("number", i, i + m[0].length);
        i += m[0].length;
        continue;
      }
    }
    const block = lang.block?.find(([open]) => code.startsWith(open, i));
    if (block) {
      const close = code.indexOf(block[1], i + block[0].length);
      const end = close < 0 ? n : close + block[1].length;
      push("comment", i, end);
      i = end;
      continue;
    }
    if (
      lang.line?.some((o) => code.startsWith(o, i)) ||
      (lang.lineSpaced?.some((o) => code.startsWith(o, i)) && spaceBefore(i))
    ) {
      const nl = code.indexOf("\n", i);
      const end = nl < 0 ? n : nl;
      push("comment", i, end);
      i = end;
      continue;
    }
    if (wasLineStart && lang.directive === "c" && c === "#") {
      C_DIRECTIVE.lastIndex = i;
      const m = C_DIRECTIVE.exec(code);
      if (m) {
        push("reserved", i, i + m[0].length);
        i += m[0].length;
        if (/include|import/.test(m[0])) {
          INCLUDE_PATH.lastIndex = i;
          const p = INCLUDE_PATH.exec(code);
          if (p) {
            const from = i + p[0].length - p[1].length;
            push("string", from, from + p[1].length);
            i = from + p[1].length;
          }
        }
        continue;
      }
    }
    if (wasLineStart && lang.directive === "asm" && c === ".") {
      ASM_LABEL.lastIndex = i;
      const label = ASM_LABEL.exec(code);
      if (label) {
        i += label[0].length; // a label stays plain
        continue;
      }
      ASM_DIRECTIVE.lastIndex = i;
      const m = ASM_DIRECTIVE.exec(code);
      if (m) {
        push("reserved", i, i + m[0].length);
        i += m[0].length;
        continue;
      }
    }
    if (lang.hashColour && c === "#") {
      HASH_COLOUR.lastIndex = i;
      const m = HASH_COLOUR.exec(code);
      if (m) {
        push("number", i, i + m[0].length);
        i += m[0].length;
        continue;
      }
    }
    const rule = lang.strings.find((r) => code.startsWith(r.open, i));
    if (rule && (!lang.boundary || boundaryBefore(i))) {
      const end = stringEnd(rule, i + rule.open.length);
      push("string", i, end);
      i = end;
      continue;
    }
    if (c >= "0" && c <= "9" && (!lang.boundary || boundaryBefore(i))) {
      number.lastIndex = i;
      const m = number.exec(code);
      if (m) {
        push("number", i, i + m[0].length);
        i += m[0].length;
        continue;
      }
    }
    IDENT.lastIndex = i;
    const word = IDENT.exec(code);
    if (word) {
      const end = i + word[0].length;
      const next = code[end];
      if (lang.prefixes && PY_PREFIX.test(word[0]) && (next === '"' || next === "'")) {
        const prefixed = lang.strings.find((r) => code.startsWith(r.open, end))!;
        const stop = stringEnd(prefixed, end + prefixed.open.length);
        push("string", i, stop);
        i = stop;
        continue;
      }
      const w = lang.nocase ? word[0].toLowerCase() : word[0];
      if (words.has(w) && (!lang.wordsAtLineStart || wasLineStart)) push("reserved", i, end);
      i = end;
      continue;
    }
    i++;
  }
  if (plainFrom < n) out.push({ role: "text", text: code.slice(plainFrom) });
  return out;
}
