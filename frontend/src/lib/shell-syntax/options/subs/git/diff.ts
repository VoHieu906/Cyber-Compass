import { o } from "../../types";

const DIFF = [
  o("-p -u --patch", "Generate patch (see Generating patch text with -p)."),
  o("-s --no-patch", "Suppress all output from the diff machinery."),
  o("-U --unified", "Generate diffs with <n> lines of context.", "value"),
  o("--output", "Output to a specific file instead of stdout.", "value"),
  o("--raw", "Generate the diff in raw format."),
  o("--minimal", "Spend extra time to make sure the smallest possible diff is produced."),
  o("--patience", 'Generate a diff using the "patience diff" algorithm.'),
  o("--histogram", 'Generate a diff using the "histogram diff" algorithm.'),
  o("--stat", "Generate a diffstat.", "optional"),
  o(
    "--compact-summary",
    'Output a condensed summary of extended header information such as file creations or deletions ("new" or "gone", optionally +l if it\'s a symlink) and mode changes (+x or -x for adding or removing executable bit respectively) in diffstat.',
  ),
  o(
    "--numstat",
    "Similar to --stat, but shows number of added and deleted lines in decimal notation and pathname without abbreviation, to make it more machine friendly.",
  ),
  o(
    "--shortstat",
    "Output only the last line of the --stat format containing total number of modified files, as well as number of added and deleted lines.",
  ),
  o(
    "--summary",
    "Output a condensed summary of extended header information such as creations, renames and mode changes.",
  ),
  o("--name-only", "Show only the name of each changed file in the post-image tree."),
  o("--name-status", "Show only the name(s) and status of each changed file."),
  o(
    "-z",
    "When --raw, --numstat, --name-only or --name-status has been given, do not munge pathnames and use NULs as output field terminators.",
  ),
  o("--color", "Show colored diff.", "optional"),
  o("--no-color", "Turn off colored diff."),
  o("--word-diff", "By default, words are delimited by whitespace; see --word-diff-regex below.", "optional"),
  o(
    "--color-words",
    "Equivalent to --word-diff=color plus (if a regex was specified) --word-diff-regex=<regex>.",
    "optional",
  ),
  o("--check", "Warn if changes introduce conflict markers or whitespace errors."),
  o(
    "--full-index",
    'Instead of the first handful of characters, show the full pre- and post-image blob object names on the "index" line when generating patch format output.',
  ),
  o("--binary", "In addition to --full-index, output a binary diff that can be applied with git-apply."),
  o(
    "--abbrev",
    "Instead of showing the full 40-byte hexadecimal object name in diff-raw format output and diff-tree header lines, show the shortest prefix that is at least <n> hexdigits long that uniquely refers the object.",
    "optional",
  ),
  o("-M --find-renames", "Detect renames.", "optional"),
  o("-C --find-copies", "Detect copies as well as renames.", "optional"),
  o(
    "--diff-filter",
    "Select only files that are Added (A), Copied (C), Deleted (D), Modified (M), Renamed (R), have their type changed (T), are Unmerged (U), are Unknown (X), or have had their pairing Broken (B).",
    "value paraphrased",
  ),
  o(
    "-S",
    "Look for differences that change the number of occurrences of the specified <string> (i.e. addition/deletion) in a file.",
    "value",
  ),
  o("-G", "Look for differences whose patch text contains added/removed lines that match <regex>.", "value"),
  o("-O", "Control the order in which files appear in the output.", "value"),
  o("-R", "Swap two inputs; that is, show differences from index or on-disk file to tree contents."),
  o("-a --text", "Treat all files as text."),
  o("--ignore-cr-at-eol", "Ignore carriage-return at the end of line when doing a comparison."),
  o("--ignore-space-at-eol", "Ignore changes in whitespace at EOL."),
  o("-b --ignore-space-change", "Ignore changes in amount of whitespace."),
  o("-w --ignore-all-space", "Ignore whitespace when comparing lines."),
  o("--ignore-blank-lines", "Ignore changes whose lines are all blank."),
  o("--exit-code", "Make the program exit with codes similar to diff(1)."),
  o("--quiet", "Disable all output of the program."),
  o("--ext-diff", "Allow an external diff helper to be executed."),
  o("--no-ext-diff", "Disallow external diff drivers."),
  o(
    "--cached --staged",
    "This form is to view the changes you staged for the next commit relative to the named <commit>.",
  ),
];

export default DIFF;
