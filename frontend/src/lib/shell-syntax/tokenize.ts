import { SUBCOMMAND_TOOLS } from "./subcommands";

/**
 * A small shell tokenizer (F15, D98). Pure, never throws, linear in the input, and lossless:
 * the token texts joined together are exactly the input. Anything it does not understand is
 * `text`. It guesses nothing it cannot read from the line: a short option's value is just the
 * next argument, and subcommands come only from the curated list in `subcommands.ts`.
 */
export type Role =
  | "prompt"
  | "command"
  | "subcommand"
  | "option"
  | "argument"
  | "path"
  | "string"
  | "variable"
  | "operator"
  | "comment"
  | "output"
  | "keyword"
  | "text";

export interface Token {
  readonly role: Role;
  readonly text: string;
}

/** The code schema's limit; longer input is returned as plain text. */
export const MAX_SHELL_INPUT = 10_000;

type Kind = "posix" | "console" | "powershell";
type Dialect = "posix" | "ps";

const LANGUAGES: ReadonlyMap<string, Kind> = new Map([
  ["bash", "posix"],
  ["sh", "posix"],
  ["shell", "posix"],
  ["zsh", "posix"],
  ["console", "console"],
  ["shell-session", "console"],
  ["shellsession", "console"],
  ["powershell", "powershell"],
  ["ps1", "powershell"],
  ["pwsh", "powershell"],
]);

export function isShellLanguage(language: string): boolean {
  return LANGUAGES.has(language.toLowerCase());
}

const KEYWORDS = new Set("for in do done if then fi while case esac function else elif until select".split(" "));
const PS_KEYWORDS = new Set("if elseif else foreach for while do switch function return try catch finally".split(" "));
const BODY_STARTERS = new Set("then do else elif if while until".split(" "));
const ASSIGN_COMMANDS = new Set(["export", "local", "readonly", "declare", "typeset"]);
const FIND_EXEC = new Set(["-exec", "-execdir", "-ok", "-okdir"]);
const PS_OPERATORS = new Set(
  "-eq -ne -gt -lt -ge -le -like -notlike -match -notmatch -contains -notcontains -in -notin -is -isnot -and -or -not -xor -replace -split -join -as -band -bor -bxor".split(
    " ",
  ),
);

/** Wrappers and the options of their own that take a value (`sudo -u USER`). */
const WRAPPERS: ReadonlyMap<string, ReadonlySet<string>> = new Map(
  Object.entries({
    sudo: "-u -g -h -p -C -D -R -T -U -r -t --user --group --host --prompt --close-from --chdir --chroot --command-timeout --other-user --role --type",
    env: "-u -C -S --unset --chdir --split-string",
    time: "-f -o --format --output",
    nohup: "",
    watch: "-n -w --interval",
    xargs: "-I -n -P -d -E -L -s -a --max-args --max-procs --delimiter --arg-file",
    exec: "-a",
  }).map(([name, opts]) => [name, new Set(opts.split(" ").filter(Boolean))]),
);

const PATH = /^(?:\/|\.{1,2}[\\/]|~(?:[\\/]|$)|[A-Za-z]:[\\/]|\\\\)/;
const ASSIGN = /^[A-Za-z_]\w*=/;

const PX_VAR = /\$(?:\{[^}\n]{0,200}\}|[A-Za-z_]\w*|[0-9?$!#@*-])/y;
const PS_VAR = /\$(?:\{[^}\n]{0,200}\}|\w+(?::\w+)?(?:\.\w+)*|[?$^])/y;
const PX_OP = /\d*(?:[<>]&\d*-?|>>|>\||>\(|>|<<<|<<-?|<\(|<)|&>>?|\|\||\|&|\||&&|&|;;&?|;|\(|\)/y;
const PS_OP = /\d*(?:[<>]&\d*-?|>>|>|<)|&>>?|\|\||\||&&|&|;|\(|\)|\{|\}/y;
const OP_START = /[|&;<>(){}\d]/;

interface Seg {
  readonly k: "plain" | "string" | "var";
  readonly text: string;
}

interface Pending {
  readonly delim: string;
  readonly strip: boolean;
}

interface State {
  expectCmd: boolean;
  wrap: { name: string; valueNext: boolean } | null;
  sub: { tool: string; level: 1 | 2; first?: string } | null;
  loop: 0 | 1 | 2 | 3;
  parens: number;
  backtick: boolean;
  redirect: boolean;
  hdNext: { strip: boolean } | null;
  pending: Pending[];
  assignArgs: boolean;
  trailing: boolean;
}

const fresh = (): State => ({
  expectCmd: true,
  wrap: null,
  sub: null,
  loop: 0,
  parens: 0,
  backtick: false,
  redirect: false,
  hdNext: null,
  pending: [],
  assignArgs: false,
  trailing: false,
});

const isWs = (c: string) => c === " " || c === "\t" || c === "\v" || c === "\f" || c === "\r";

function matchAt(re: RegExp, s: string, i: number): string | null {
  re.lastIndex = i;
  const m = re.exec(s);
  return m ? m[0] : null;
}

/** Scans one word starting at `i`: plain runs, quoted strings and variables. */
function scanWord(line: string, i: number, ps: boolean): { segs: Seg[]; end: number } {
  const n = line.length;
  const segs: Seg[] = [];
  const varRe = ps ? PS_VAR : PX_VAR;
  let plainFrom = i;
  let j = i;
  const flushPlain = (to: number) => {
    if (to > plainFrom) segs.push({ k: "plain", text: line.slice(plainFrom, to) });
  };
  while (j < n) {
    const c = line[j];
    if (isWs(c) || c === "|" || c === ";" || c === "<" || c === ">" || c === "(" || c === ")") break;
    if (c === "&") break;
    if (ps ? c === "{" || c === "}" : c === "`") break;
    if (!ps && c === "$") {
      if (line[j + 1] === "(") break;
      if (line[j + 1] === "'") {
        flushPlain(j);
        let e = j + 2;
        while (e < n && line[e] !== "'") e += line[e] === "\\" ? 2 : 1;
        e = Math.min(e + 1, n);
        segs.push({ k: "string", text: line.slice(j, e) });
        j = plainFrom = e;
        continue;
      }
    }
    if (c === "$") {
      const v = matchAt(varRe, line, j);
      if (v) {
        flushPlain(j);
        segs.push({ k: "var", text: v });
        j = plainFrom = j + v.length;
        continue;
      }
    }
    if (c === "'") {
      flushPlain(j);
      let e = j + 1;
      for (;;) {
        const q = line.indexOf("'", e);
        if (q < 0) {
          e = n;
          break;
        }
        if (ps && line[q + 1] === "'") {
          e = q + 2;
          continue;
        }
        e = q + 1;
        break;
      }
      segs.push({ k: "string", text: line.slice(j, e) });
      j = plainFrom = e;
      continue;
    }
    if (c === '"') {
      flushPlain(j);
      j = scanDouble(line, j, ps, segs);
      plainFrom = j;
      continue;
    }
    if ((!ps && c === "\\") || (ps && c === "`")) {
      if (j + 1 >= n) break;
      j += 2;
      continue;
    }
    j++;
  }
  flushPlain(j);
  return { segs, end: j };
}

/** A double-quoted string from `i` (at the quote): string pieces with variables between them. */
function scanDouble(line: string, i: number, ps: boolean, segs: Seg[]): number {
  const n = line.length;
  const varRe = ps ? PS_VAR : PX_VAR;
  let start = i;
  let j = i + 1;
  const flush = (to: number) => {
    if (to > start) segs.push({ k: "string", text: line.slice(start, to) });
  };
  while (j < n) {
    const c = line[j];
    if ((!ps && c === "\\") || (ps && c === "`")) {
      j += 2;
      continue;
    }
    if (c === '"') {
      if (ps && line[j + 1] === '"') {
        j += 2;
        continue;
      }
      flush(j + 1);
      return j + 1;
    }
    if (c === "$") {
      const v = matchAt(varRe, line, j);
      if (v) {
        flush(j);
        segs.push({ k: "var", text: v });
        j += v.length;
        start = j;
        continue;
      }
    }
    j++;
  }
  flush(n);
  return n;
}

function scanLine(line: string, dialect: Dialect, st: State, out: Token[]): void {
  const ps = dialect === "ps";
  const n = line.length;
  const emit = (role: Role, text: string) => {
    if (!text) return;
    out.push({ role, text });
    if (role !== "text") st.trailing = false;
  };
  const startCommand = () => {
    st.expectCmd = true;
    st.wrap = null;
    st.sub = null;
    st.loop = 0;
    st.assignArgs = false;
    st.redirect = false;
  };
  const emitPlain = (text: string, first: boolean, base: Role) => {
    if (base === "command") return emit("command", text);
    if (first && text.length > 1 && text[0] === "-") {
      const eq = text.startsWith("--") ? text.indexOf("=") + 1 : 0;
      if (eq > 0) {
        emit("option", text.slice(0, eq));
        const rest = text.slice(eq);
        if (rest) emit(PATH.test(rest) ? "path" : "argument", rest);
        return;
      }
      return emit("option", text);
    }
    emit(PATH.test(text) ? "path" : "argument", text);
  };
  const emitSegs = (segs: readonly Seg[], base: Role, optionsOk = true) =>
    segs.forEach((s, idx) => {
      if (s.k === "string") emit("string", s.text);
      else if (s.k === "var") emit("variable", s.text);
      else emitPlain(s.text, idx === 0 && optionsOk, base);
    });
  const isAssign = (segs: readonly Seg[]) => !ps && segs[0].k === "plain" && ASSIGN.test(segs[0].text);
  const emitAssign = (segs: readonly Seg[]) => {
    const t = segs[0].text;
    const eq = t.indexOf("=");
    emit("variable", t.slice(0, eq));
    emit("operator", "=");
    const rest = t.slice(eq + 1);
    emitSegs(rest ? [{ k: "plain", text: rest }, ...segs.slice(1)] : segs.slice(1), "argument", false);
  };

  const keyword = (word: string) => {
    emit("keyword", word);
    const w = ps ? word.toLowerCase() : word;
    if (w === "for" || w === "select") {
      st.expectCmd = false;
      st.loop = 1;
    } else if (w === "case") {
      st.expectCmd = false;
      st.loop = 3;
    } else st.expectCmd = ps || BODY_STARTERS.has(w);
  };

  const commandWord = (segs: readonly Seg[], bare: string | null) => {
    if (bare !== null) {
      if (ps ? PS_KEYWORDS.has(bare.toLowerCase()) : KEYWORDS.has(bare)) return keyword(bare);
      if (!ps && bare === "!") return emit("operator", "!");
      if (!ps && bare === "{") return emit("operator", "{");
      if (!ps && bare === "}") {
        emit("operator", "}");
        st.expectCmd = false;
        return;
      }
    }
    if (isAssign(segs)) return emitAssign(segs);
    emitSegs(segs, "command");
    st.expectCmd = false;
    st.wrap = null;
    st.sub = null;
    st.assignArgs = false;
    if (bare === null) return;
    if (WRAPPERS.has(bare)) st.wrap = { name: bare, valueNext: false };
    else if (SUBCOMMAND_TOOLS.has(bare)) st.sub = { tool: bare, level: 1 };
    if (ASSIGN_COMMANDS.has(bare)) st.assignArgs = true;
  };

  /** Returns true when `word` was taken as a subcommand. */
  const subWord = (bare: string | null): boolean => {
    const s = st.sub;
    if (!s) return false;
    const tool = SUBCOMMAND_TOOLS.get(s.tool)!;
    if (s.level === 2) {
      st.sub = null;
      return bare !== null && (tool.second?.get(s.first!)?.includes(bare) ?? false);
    }
    const listed = tool.first !== "any";
    if (bare === null || bare.startsWith("-")) {
      if (bare === null || !listed) st.sub = null;
      return false;
    }
    if (listed && !tool.first.includes(bare)) {
      st.sub = null;
      return false;
    }
    st.sub = tool.second?.has(bare) ? { tool: s.tool, level: 2, first: bare } : null;
    return true;
  };

  const handleWord = (segs: readonly Seg[]) => {
    const bare = segs.length === 1 && segs[0].k === "plain" ? segs[0].text : null;
    if (st.hdNext) {
      const raw = segs.map((s) => s.text).join("");
      const delim = raw.replace(/['"\\]/g, "");
      if (delim) st.pending.push({ delim, strip: st.hdNext.strip });
      st.hdNext = null;
      return emit("string", raw);
    }
    if (st.redirect) {
      st.redirect = false;
      return emitSegs(segs, "argument", false);
    }
    if (st.loop === 1 && bare !== null) {
      st.loop = 2;
      return emit("variable", bare);
    }
    if (st.loop === 3) {
      st.loop = 2;
      return emitSegs(segs, "argument", false);
    }
    if (st.loop === 2) {
      st.loop = 0;
      if (bare === "in") {
        st.expectCmd = false;
        return emit("keyword", "in");
      }
    }
    if (st.wrap) {
      if (st.wrap.valueNext) {
        st.wrap.valueNext = false;
        return emitSegs(segs, "argument", false);
      }
      if (bare !== null && bare.length > 1 && bare[0] === "-") {
        emit("option", bare);
        st.wrap.valueNext = !bare.includes("=") && (WRAPPERS.get(st.wrap.name)?.has(bare) ?? false);
        return;
      }
      if (isAssign(segs)) return emitAssign(segs);
      st.wrap = null;
      st.expectCmd = true;
    }
    if (st.expectCmd) return commandWord(segs, bare);

    if (st.sub) {
      const isSub = subWord(bare);
      if (isSub) return emit("subcommand", bare!);
    }
    if (bare !== null) {
      if (ps && (PS_OPERATORS.has(bare.toLowerCase()) || bare === "=" || bare === "+=")) return emit("operator", bare);
      if (ps && bare.toLowerCase() === "in") return emit("keyword", bare);
      if (!ps && FIND_EXEC.has(bare)) {
        emit("option", bare);
        startCommand();
        return;
      }
    }
    if (st.assignArgs && isAssign(segs)) return emitAssign(segs);
    emitSegs(segs, "argument");
  };

  let arithClose = -2; // lastIndexOf("))"), computed once and only when needed
  let i = 0;
  while (i < n) {
    const c = line[i];
    if (isWs(c)) {
      let j = i + 1;
      while (j < n && isWs(line[j])) j++;
      emit("text", line.slice(i, j));
      i = j;
      continue;
    }
    if (c === "#") {
      emit("comment", line.slice(i));
      return;
    }
    if (ps && c === "<" && line[i + 1] === "#") {
      const e = line.indexOf("#>", i + 2);
      const end = e < 0 ? n : e + 2;
      emit("comment", line.slice(i, end));
      i = end;
      continue;
    }
    if (ps && c === "@" && (line[i + 1] === '"' || line[i + 1] === "'") && i + 2 === n) {
      emit("string", line.slice(i));
      st.pending.push({ delim: `${line[i + 1]}@`, strip: false });
      return;
    }
    if (!ps && c === "\\") {
      if (i + 1 >= n) {
        emit("operator", "\\");
        st.trailing = true;
        i++;
        continue;
      }
      if (line[i + 1] === ";" && (i + 2 >= n || isWs(line[i + 2]))) {
        emit("operator", "\\;");
        i += 2;
        continue;
      }
    }
    if (c === "`") {
      if (!ps) {
        emit("operator", "`");
        st.expectCmd = !st.backtick;
        st.backtick = !st.backtick;
        i++;
        continue;
      }
      if (i + 1 >= n) {
        emit("operator", "`");
        st.trailing = true;
        i++;
        continue;
      }
    }
    if (c === "$" && line[i + 1] === "(") {
      if (!ps && line.startsWith("$((", i)) {
        if (arithClose === -2) arithClose = line.lastIndexOf("))");
        if (arithClose >= i + 3) {
          const e = line.indexOf("))", i + 3) + 2;
          emit("variable", line.slice(i, e));
          st.expectCmd = false;
          i = e;
          continue;
        }
      }
      emit("operator", "$(");
      st.parens++;
      startCommand();
      i += 2;
      continue;
    }
    if (OP_START.test(c)) {
      const op = matchAt(ps ? PS_OP : PX_OP, line, i);
      if (op) {
        emit("operator", op);
        i += op.length;
        const core = op.replace(/^\d+/, "");
        if (/^(?:\|\||\||&&|\|&|;;&?|;|&)$/.test(core)) {
          startCommand();
          st.trailing = core !== ";" && core !== "&" && !core.startsWith(";;");
        } else if (core === "(" || core === "<(" || core === ">(" || (ps && core === "{")) {
          if (core !== "{") st.parens++;
          startCommand();
        } else if (core === ")") {
          if (st.parens > 0) {
            st.parens--;
            st.expectCmd = false;
          } else st.expectCmd = !ps;
        } else if (ps && core === "}") st.expectCmd = false;
        else if (core === "<<" || core === "<<-") st.hdNext = ps ? null : { strip: core === "<<-" };
        else if (!/[\d-]$/.test(core)) st.redirect = true;
        continue;
      }
    }
    const { segs, end } = scanWord(line, i, ps);
    if (end === i) {
      emit("text", c);
      i++;
      continue;
    }
    handleWord(segs);
    i = end;
  }
}

const PROMPTS: readonly { re: RegExp; ps?: boolean; root?: boolean }[] = [
  { re: /^PS [^>\n]*> /, ps: true },
  { re: /^\$ / },
  { re: /^[\w.-]+@[\w.-]+:[^\s$#]*[$#] / },
  { re: /^\[[^\]\n]+\][$#] / },
  { re: /^# /, root: true },
];

function matchPrompt(text: string, root: boolean): { len: number; ps: boolean } | null {
  for (const p of PROMPTS) {
    if (p.root && !root) continue;
    const m = p.re.exec(text);
    if (m) return { len: m[0].length, ps: !!p.ps };
  }
  return null;
}

function splitLines(s: string): { text: string; eol: string }[] {
  const res: { text: string; eol: string }[] = [];
  let i = 0;
  while (i < s.length) {
    const j = s.indexOf("\n", i);
    if (j < 0) {
      res.push({ text: s.slice(i), eol: "" });
      break;
    }
    const crlf = j > i && s[j - 1] === "\r";
    res.push({ text: s.slice(i, crlf ? j - 1 : j), eol: crlf ? "\r\n" : "\n" });
    i = j + 1;
  }
  return res;
}

function tokenize(input: string, language: string): Token[] {
  const kind = LANGUAGES.get(language.toLowerCase());
  if (!kind || input.length > MAX_SHELL_INPUT) return input ? [{ role: "text", text: input }] : [];

  const lines = splitLines(input);
  const firstText = lines.find((l) => l.text.trim() !== "")?.text ?? "";
  const session =
    kind === "console" || (kind === "posix" && /^\$ /.test(firstText)) || (kind === "powershell" && /^PS [^>\n]*> /.test(firstText));
  const root = kind === "console";
  const out: Token[] = [];
  let st = fresh();
  let cont = false;
  let body = "";
  let lastDialect: Dialect = "posix";

  for (const { text, eol } of lines) {
    if (st.pending.length > 0) {
      const p = st.pending[0];
      body += text + eol;
      if ((p.strip ? text.replace(/^\t+/, "") : text) === p.delim) {
        st.pending.shift();
        out.push({ role: "string", text: body });
        body = "";
      }
      continue;
    }
    if (text.trim() === "") {
      cont = false;
      if (text) out.push({ role: "text", text });
      if (eol) out.push({ role: "text", text: eol });
      st = fresh();
      continue;
    }

    let rest = text;
    let dialect: Dialect = kind === "powershell" ? "ps" : "posix";
    if (!cont) st = fresh();
    if (session) {
      const p = cont ? (text.startsWith("> ") ? { len: 2, ps: dialect === "ps" } : null) : matchPrompt(text, root);
      if (!p && !cont) {
        out.push({ role: "output", text });
        if (eol) out.push({ role: "text", text: eol });
        continue;
      }
      if (p) {
        out.push({ role: "prompt", text: text.slice(0, p.len - 1) }, { role: "text", text: " " });
        rest = text.slice(p.len);
        if (!cont) dialect = p.ps ? "ps" : "posix";
      }
      if (cont && !p) dialect = lastDialect;
    }
    lastDialect = dialect;
    st.trailing = false;
    scanLine(rest, dialect, st, out);
    if (eol) out.push({ role: "text", text: eol });
    cont = st.trailing;
  }
  if (body) out.push({ role: "string", text: body });
  return out;
}
/** Tokens for `code` written in a shell language; plain text for any other language. Never throws. */
export function tokenizeShell(code: string, language: string): Token[] {
  try {
    return tokenize(code, language);
  } catch {
    return code ? [{ role: "text", text: code }] : [];
  }
}
