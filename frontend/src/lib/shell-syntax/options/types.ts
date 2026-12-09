/**
 * Explanations of command-line options (F16). A tool is one file in `tools/`; to add one, write the
 * file, add its name to `index.ts`, and `tools.test.ts` checks its structure.
 *
 * Content accuracy is not testable: each sentence is taken from the tool's own page (`source`) and
 * reviewed by a person. The tests only check shape (option syntax, value flag, non-empty sentence,
 * URL present).
 */

/** A sentence per language. Only `en` is written for now; a locale without its own falls back to `en`. */
export interface Text {
  readonly en: string;
  readonly vi?: string;
}

export interface Opt {
  /** Every spelling: `-a`, `--all`, a single-dash word (`-name`, `-sS`) or a long option. */
  readonly names: readonly string[];
  /** `required`: a value follows (attached to a short option, or the next word). `optional`: only attached (`--color=auto`). */
  readonly value?: "required" | "optional";
  readonly text: Text;
}

export interface ToolOptions {
  readonly label: string;
  readonly url: string;
  /** Other pages this file draws from (a tool whose options are spread over several pages). */
  readonly also?: readonly string[];
  readonly options: readonly Opt[];
  /** Options of one subcommand, keyed by its words (`run`, `compose up`). Looked up before `options`. */
  readonly sub?: Readonly<Record<string, readonly Opt[]>>;
  /** A subcommand's own source page, when it differs from `url` (`docker run`). */
  readonly subUrl?: Readonly<Record<string, string>>;
  /**
   * The first argument may be a cluster of letters without a dash (`tar xzf`, `ps aux`): `"same"`
   * means the short options of `options`; a list means options of their own (BSD `ps`).
   */
  readonly bare?: "same" | readonly Opt[];
  /**
   * Subcommands whose own options end at the first positional argument: what follows belongs to the
   * program they run (`docker run IMAGE cmd -v`, `docker exec CONTAINER nginx -v`). `"*"` means every
   * command line of the tool, subcommand or not (`strace -f ls -la`).
   */
  readonly stopAtArg?: readonly string[];
  /**
   * A regular expression (source text): a dashed word that matches it and is not made only of known
   * options is an argument, not an option (`chmod -x file`, where `-x` is a mode).
   */
  readonly looksLikeArgument?: string;
  /** `words`: single-dash options are whole words (`find -name`), never split into letters. */
  readonly style?: "words";
}

/** `o("-a --all", "sentence")`, or with `"value"` / `"optional"` for options that take a value. */
export function o(names: string, en: string, value?: "value" | "optional"): Opt {
  return {
    names: names.split(" "),
    ...(value ? { value: value === "value" ? ("required" as const) : ("optional" as const) } : {}),
    text: { en },
  };
}

export function tool(
  label: string,
  url: string,
  options: readonly Opt[],
  extra: Pick<ToolOptions, "sub" | "subUrl" | "bare" | "style" | "also" | "stopAtArg" | "looksLikeArgument"> = {},
): ToolOptions {
  return { label, url, options, ...extra };
}
