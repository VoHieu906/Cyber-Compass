import type { Token } from "../tokenize";
import type { Opt, ToolOptions } from "./types";

export interface ExplainedPart {
  /** What the learner sees for this part: `-r`, `--color`, or a bare letter (`a` in `ps aux`). */
  readonly text: string;
  /** Absent when the option is not in our list. */
  readonly opt?: Opt;
}

export interface Explained {
  /** Index of the option's token in the token list. */
  readonly index: number;
  readonly word: string;
  readonly tool: string;
  readonly sub?: string;
  readonly parts: readonly ExplainedPart[];
  /** An attached value (`-p2222`, `--user=root`, `-p-`), or undefined. */
  readonly value?: string;
  readonly label: string;
  readonly url: string;
}

const baseName = (s: string) => s.slice(s.lastIndexOf("/") + 1);

/** The tools a block runs, by base name, once each, in order of appearance: what a page must load. */
export function toolsIn(tokens: readonly Token[]): string[] {
  const seen = new Set<string>();
  for (const t of tokens) if (t.role === "command") seen.add(baseName(t.text));
  return [...seen];
}

/** Per tool, every subcommand path a block uses (`compose`, `compose up`): what a split dictionary must load. */
export function subsIn(tokens: readonly Token[]): Record<string, string[]> {
  const out: Record<string, Set<string>> = {};
  let name = "";
  let words: string[] = [];
  for (const t of tokens) {
    if (t.role === "operator") name = "";
    else if (t.role === "command") {
      name = baseName(t.text);
      words = [];
    } else if (t.role === "subcommand" && name) {
      words.push(t.text);
      (out[name] ??= new Set()).add(words.join(" "));
    }
  }
  return Object.fromEntries(Object.entries(out).map(([k, v]) => [k, [...v]]));
}

/** A record lookup that ignores inherited names: a subcommand called `constructor` is not `Object`'s. */
function ownKey<T>(rec: Readonly<Record<string, T>> | undefined, key: string): T | undefined {
  return rec && Object.hasOwn(rec, key) ? rec[key] : undefined;
}

function find(opts: readonly Opt[] | undefined, name: string): Opt | undefined {
  return opts?.find((x) => x.names.includes(name));
}

/**
 * Reads the options of every command in a block, the way getopt does: letters of a combined flag
 * left to right; a letter that takes a value takes the rest of the word (`-p2222`), or the next
 * word. Every known letter is explained, an unknown one is kept as a part with no `opt`. Words
 * the tool does not document (no dictionary) are left alone.
 */
export function explainOptions(
  tokens: readonly Token[],
  lookup: (tool: string) => ToolOptions | undefined,
): Explained[] {
  const out: Explained[] = [];
  let name = "";
  let dict: ToolOptions | undefined;
  let sub = "";
  let pending = 0; // words still to be taken as values
  let firstArg = true;
  let ended = false; // past the first positional argument of a `stopAtArg` subcommand

  const optsFor = (n: string): Opt | undefined => {
    if (!dict) return undefined;
    const words = sub.split(" ");
    for (let k = words.length; k > 0; k--) {
      const hit = find(ownKey(dict.sub, words.slice(0, k).join(" ")), n);
      if (hit) return hit;
    }
    return find(dict.options, n);
  };
  const push = (index: number, word: string, parts: ExplainedPart[], value?: string) => {
    const words = sub.split(" ");
    const own = sub
      ? words.map((_, k) => ownKey(dict!.subUrl, words.slice(0, words.length - k).join(" "))).find(Boolean)
      : undefined;
    out.push({
      index,
      word,
      tool: name,
      ...(sub ? { sub } : {}),
      parts,
      value,
      label: dict!.label,
      url: own ?? dict!.url,
    });
  };

  /** Whole-word options whose value is attached: names ending in "=" or ",", or a two-letter name that takes a value. */
  const prefixOption = (w: string): { name: string; opt: Opt } | undefined => {
    const groups = [
      ...(dict?.sub
        ? Object.entries(dict.sub)
            .filter(([k]) => k === sub)
            .map(([, v]) => v)
        : []),
      dict?.options ?? [],
    ];
    let best: { name: string; opt: Opt } | undefined;
    for (const opts of groups)
      for (const opt of opts)
        for (const n of opt.names) {
          const attached = /[=,]$/.test(n) || (n.length === 2 && opt.value === "required");
          if (attached && w.length > n.length && w.startsWith(n) && (!best || n.length > best.name.length))
            best = { name: n, opt };
        }
    return best;
  };

  tokens.forEach((t, index) => {
    if (t.role === "text") return;
    if (t.role === "operator") {
      name = "";
      dict = undefined;
      sub = "";
      pending = 0;
      ended = false;
      return;
    }
    if (t.role === "command") {
      name = baseName(t.text);
      dict = lookup(name);
      sub = "";
      pending = 0;
      firstArg = true;
      ended = false;
      return;
    }
    if (!dict) return;
    if (t.role === "subcommand") {
      sub = sub ? `${sub} ${t.text}` : t.text;
      return;
    }
    if (pending > 0) {
      pending--;
      return;
    }
    if (ended) return;
    const w = t.text;

    if (t.role === "argument" && firstArg) {
      firstArg = false;
      const bare = dict.bare;
      const letter = (c: string) => (bare === "same" ? optsFor("-" + c) : find(bare, c));
      if (bare && /^[A-Za-z]+$/.test(w) && [...w].every((c) => letter(c))) {
        const parts = [...w].map((c) => {
          const opt = letter(c);
          if (opt?.value === "required") pending++;
          return { text: c, opt };
        });
        push(index, w, parts);
      }
      return;
    }
    if (t.role !== "option") {
      firstArg = false;
      if (dict.stopAtArg?.includes(sub) || dict.stopAtArg?.includes("*")) ended = true;
      return;
    }
    firstArg = false;

    if (w === "--") {
      ended = true; // end of options: what follows is arguments, even when it starts with a dash
      return;
    }
    if (w.startsWith("--")) {
      const eq = w.indexOf("=");
      const key = eq < 0 ? w : w.slice(0, eq);
      const opt = optsFor(key);
      if (opt?.value === "required" && eq < 0) pending++;
      push(index, w, [{ text: key, opt }], eq < 0 ? undefined : w.slice(eq + 1));
      return;
    }
    if (!w.startsWith("-") || w === "-") return;
    if (/^-\d+$/.test(w) && !optsFor(w) && !optsFor("-" + w[1])) return; // `head -5`, `git log -2`: a count, not a letter

    const whole = optsFor(w);
    if (whole && (w.length > 2 || dict.style === "words")) {
      if (whole.value === "required") pending++;
      push(index, w, [{ text: w, opt: whole }]);
      return;
    }
    if (dict.style === "words") {
      // A value attached to a whole-word option: `-std=c11` and `-Wl,-s` (the name ends in "=" or ","), `-I/usr/include` and `-lm`.
      const hit = prefixOption(w);
      if (hit) push(index, w, [{ text: hit.name, opt: hit.opt }], w.slice(hit.name.length));
      else push(index, w, [{ text: w }]);
      return;
    }
    const parts: ExplainedPart[] = [];
    let value: string | undefined;
    const body = w.slice(1);
    for (let i = 0; i < body.length; i++) {
      const opt = optsFor("-" + body[i]);
      parts.push({ text: "-" + body[i], opt });
      if (opt?.value) {
        const rest = body.slice(i + 1);
        // `-p=cpu` for an optional value: the "=" is not part of the value.
        if (rest) value = opt.value === "optional" && rest.startsWith("=") ? rest.slice(1) : rest;
        else if (opt.value === "required") pending++;
        break;
      }
    }
    if (dict.looksLikeArgument && new RegExp(dict.looksLikeArgument).test(w) && parts.some((p) => !p.opt)) return;
    push(index, w, parts, value);
  });
  return out;
}
