import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/coreutils/sort.1.en.html (GNU coreutils 9.1, read 2026-12-09)
// Long options are written in the page with "=": --sort=WORD, --key=KEYDEF, --output=FILE.

export default tool("man sort", "https://manpages.debian.org/bookworm/coreutils/sort.1.en.html", [
  o("-b --ignore-leading-blanks", "ignore leading blanks"),
  o("-d --dictionary-order", "consider only blanks and alphanumeric characters"),
  o("-f --ignore-case", "fold lower case to upper case characters"),
  o("-g --general-numeric-sort", "compare according to general numerical value"),
  o("-i --ignore-nonprinting", "consider only printable characters"),
  o("-M --month-sort", "compare (unknown) < 'JAN' < ... < 'DEC'"),
  o("-h --human-numeric-sort", "compare human readable numbers (e.g., 2K 1G)"),
  o("-n --numeric-sort", "compare according to string numerical value"),
  o("-R --random-sort", "shuffle, but group identical keys"),
  o("--random-source", "get random bytes from FILE", "value"),
  o("-r --reverse", "reverse the result of comparisons"),
  o(
    "--sort",
    "sort according to WORD: general-numeric -g, human-numeric -h, month -M, numeric -n, random -R, version -V",
    "value",
  ),
  o("-V --version-sort", "natural sort of (version) numbers within text"),
  o("--batch-size", "merge at most NMERGE inputs at once; for more use temp files", "value"),
  o("-c", "check for sorted input; do not sort"),
  o("--check", "check for sorted input; do not sort", "optional"),
  o("-C", "like -c, but do not report first bad line"),
  o("--compress-program", "compress temporaries with PROG; decompress them with PROG -d", "value"),
  o("--debug", "annotate the part of the line used to sort, and warn about questionable usage to stderr"),
  o(
    "--files0-from",
    "read input from the files specified by NUL-terminated names in file F; If F is - then read names from standard input",
    "value",
  ),
  o("-k --key", "sort via a key; KEYDEF gives location and type", "value"),
  o("-m --merge", "merge already sorted files; do not sort"),
  o("-o --output", "write result to FILE instead of standard output", "value"),
  o("-s --stable", "stabilize sort by disabling last-resort comparison"),
  o("-S --buffer-size", "use SIZE for main memory buffer", "value"),
  o("-t --field-separator", "use SEP instead of non-blank to blank transition", "value"),
  o(
    "-T --temporary-directory",
    "use DIR for temporaries, not $TMPDIR or /tmp; multiple options specify multiple directories",
    "value",
  ),
  o("--parallel", "change the number of sorts run concurrently to N", "value"),
  o("-u --unique", "with -c, check for strict ordering; without -c, output only the first of an equal run"),
  o("-z --zero-terminated", "line delimiter is NUL, not newline"),
]);
