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
  /** The sentence is a rewrite of the page's wording (the page's own sentence is cut or unfinished): the review table marks it for a human check. */
  readonly paraphrased?: true;
}

export interface ToolOptions {
  readonly label: string;
  readonly url: string;
  /** Other pages this file draws from (a tool whose options are spread over several pages). */
  readonly also?: readonly string[];
  readonly options: readonly Opt[];
  /** Options of one subcommand, keyed by its words (`run`, `compose up`). Looked up before `options`. */
  readonly sub?: Readonly<Record<string, readonly Opt[]>>;
  /**
   * Like `sub`, but each command's options are a module of their own, loaded when a block uses
   * that command (`git commit -a` loads the common part of git plus commit). `loadToolOptions` fills `sub` from it.
   */
  readonly subFiles?: Readonly<Record<string, () => Promise<{ readonly default: readonly Opt[] }>>>;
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

/**
 * `o("-a --all", "sentence")`. Flags (a space-separated string): `value` (takes an argument), `optional`
 * (only attached, `--color=auto`), `paraphrased` (the sentence is not the page's own words).
 */
export function o(names: string, en: string, flags = ""): Opt {
  const f = flags.split(" ");
  return {
    names: names.split(" "),
    ...(f.includes("value")
      ? { value: "required" as const }
      : f.includes("optional")
        ? { value: "optional" as const }
        : {}),
    text: { en },
    ...(f.includes("paraphrased") ? { paraphrased: true as const } : {}),
  };
}

export function tool(
  label: string,
  url: string,
  options: readonly Opt[],
  extra: Pick<
    ToolOptions,
    "sub" | "subFiles" | "subUrl" | "bare" | "style" | "also" | "stopAtArg" | "looksLikeArgument"
  > = {},
): ToolOptions {
  return { label, url, options, ...extra };
}
