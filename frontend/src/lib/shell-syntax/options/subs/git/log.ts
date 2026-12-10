import { o } from "../../types";

const LOG = [
  o("--follow", "Continue listing the history of a file beyond renames (works only for a single file)."),
  o("--decorate", "Print out the ref names of any commits that are shown.", "optional"),
  o("--no-decorate", "Print out the ref names of any commits that are shown."),
  o("--source", "Print out the ref name given on the command line by which each commit was reached."),
  o("-n --max-count", "Limit the output to the first <number> commits that would be shown.", "value"),
  o("--skip", "Skip <number> commits before starting to show the commit output.", "value"),
  o("--since --after", "Show commits more recent than <date>.", "value"),
  o("--until --before", "Show commits older than <date>.", "value"),
  o(
    "--author",
    "Limit the commits output to ones with author/committer header lines that match the <pattern> regular expression.",
    "value",
  ),
  o(
    "--committer",
    "Limit the commits output to ones with author/committer header lines that match the <pattern> regular expression.",
    "value",
  ),
  o(
    "--grep",
    "Limit the commits output to ones with a log message that matches the <pattern> regular expression.",
    "value",
  ),
  o(
    "--all-match",
    "Limit the commits output to ones that match all given --grep, instead of ones that match at least one.",
  ),
  o(
    "--invert-grep",
    "Limit the commits output to ones with a log message that do not match the <pattern> specified with --grep=<pattern>.",
  ),
  o("-i --regexp-ignore-case", "Match the regular expression limiting patterns without regard to letter case."),
  o(
    "-E --extended-regexp",
    "Consider the limiting patterns to be extended regular expressions instead of the default basic regular expressions.",
  ),
  o(
    "-F --fixed-strings",
    "Consider the limiting patterns to be fixed strings (don't interpret pattern as a regular expression).",
  ),
  o("-P --perl-regexp", "Consider the limiting patterns to be Perl-compatible regular expressions."),
  o("--merges", "Print only merge commits."),
  o("--no-merges", "Do not print commits with more than one parent."),
  o(
    "--first-parent",
    "When finding commits to include, follow only the first parent commit upon seeing a merge commit.",
  ),
  o(
    "--not",
    "Reverses the meaning of the ^ prefix (or lack thereof) for all following revision specifiers, up to the next --not.",
  ),
  o("--all", "Pretend as if all the refs in refs/, along with HEAD, are listed on the command line as <commit>."),
  o("--branches", "Pretend as if all the refs in refs/heads are listed on the command line as <commit>.", "optional"),
  o("--tags", "Pretend as if all the refs in refs/tags are listed on the command line as <commit>.", "optional"),
  o("--remotes", "Pretend as if all the refs in refs/remotes are listed on the command line as <commit>.", "optional"),
  o(
    "-g --walk-reflogs",
    "Instead of walking the commit ancestry chain, walk reflog entries from the most recent one to older ones.",
  ),
  o("--boundary", "Output excluded boundary commits."),
  o(
    "--date-order",
    "Show no parents before all of its children are shown, but otherwise show commits in the commit timestamp order.",
  ),
  o(
    "--author-date-order",
    "Show no parents before all of its children are shown, but otherwise show commits in the author timestamp order.",
  ),
  o(
    "--topo-order",
    "Show no parents before all of its children are shown, and avoid showing commits on multiple lines of history intermixed.",
  ),
  o("--reverse", "Output the commits chosen to be shown (see Commit Limiting section above) in reverse order."),
  o(
    "--pretty",
    "Pretty-print the contents of the commit logs in a given format, where <format> can be one of oneline, short, medium, full, fuller, reference, email, raw, format:<string> and tformat:<string>.",
    "optional",
  ),
  o(
    "--format",
    "Pretty-print the contents of the commit logs in a given format, where <format> can be one of oneline, short, medium, full, fuller, reference, email, raw, format:<string> and tformat:<string>.",
    "value",
  ),
  o(
    "--abbrev-commit",
    "Instead of showing the full 40-byte hexadecimal commit object name, show a prefix that names the object uniquely.",
  ),
  o("--no-abbrev-commit", "Show the full 40-byte hexadecimal commit object name."),
  o("--oneline", "This is a shorthand for --pretty=oneline --abbrev-commit used together."),
  o(
    "--show-signature",
    "Check the validity of a signed commit object by passing the signature to gpg --verify and show the output.",
  ),
  o("--relative-date", "Synonym for --date=relative."),
  o("--date", "Only takes effect for dates shown in human-readable format, such as when using --pretty.", "value"),
  o("--left-right", "Mark which side of a symmetric difference a commit is reachable from."),
  o("--graph", "Draw a text-based graphical representation of the commit history on the left hand side of the output."),
  o("-p -u --patch", "Generate patch (see Generating patch text with -p)."),
  o("-s --no-patch", "Suppress all output from the diff machinery."),
  o("--stat", "Generate a diffstat.", "optional"),
  o(
    "--shortstat",
    "Output only the last line of the --stat format containing total number of modified files, as well as number of added and deleted lines.",
  ),
  o(
    "--numstat",
    "Similar to --stat, but shows number of added and deleted lines in decimal notation and pathname without abbreviation, to make it more machine friendly.",
  ),
  o(
    "--summary",
    "Output a condensed summary of extended header information such as creations, renames and mode changes.",
  ),
  o("--name-only", "Show only the name of each changed file in the post-image tree."),
  o("--name-status", "Show only the name(s) and status of each changed file."),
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
  o("-w --ignore-all-space", "Ignore whitespace when comparing lines."),
  o("--color", "Show colored diff.", "optional"),
  o("--no-color", "Turn off colored diff."),
];

export default LOG;
