import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/grep/grep.1.en.html (GNU grep 3.8, read 2026-12-09)
export default tool("man grep", "https://manpages.debian.org/bookworm/grep/grep.1.en.html", [
  o(
    "-i --ignore-case",
    "Ignore case distinctions in patterns and input data, so that characters that differ only in case match each other.",
  ),
  o("-v --invert-match", "Invert the sense of matching, to select non-matching lines."),
  o("-c --count", "Suppress normal output; instead print a count of matching lines for each input file."),
  o("-n --line-number", "Prefix each line of output with the 1-based line number within its input file."),
  o(
    "-r --recursive",
    "Read all files under each directory, recursively, following symbolic links only if they are on the command line.",
  ),
  o(
    "-R --dereference-recursive",
    "Read all files under each directory, recursively. Follow all symbolic links, unlike -r.",
  ),
  o(
    "-l --files-with-matches",
    "Suppress normal output; instead print the name of each input file from which output would normally have been printed.",
  ),
  o(
    "-L --files-without-match",
    "Suppress normal output; instead print the name of each input file from which no output would normally have been printed.",
  ),
  o(
    "-o --only-matching",
    "Print only the matched (non-empty) parts of a matching line, with each such part on a separate output line.",
  ),
  o("-w --word-regexp", "Select only those lines containing matches that form whole words."),
  o("-x --line-regexp", "Select only those matches that exactly match the whole line."),
  o("-E --extended-regexp", "Interpret PATTERNS as extended regular expressions (EREs, see below)."),
  o("-F --fixed-strings", "Interpret PATTERNS as fixed strings, not regular expressions."),
  o("-P --perl-regexp", "Interpret PATTERNS as Perl-compatible regular expressions (PCREs)."),
  o("-e --regexp", "Use PATTERNS as the patterns.", "value"),
  o("-f --file", "Obtain patterns from FILE, one per line.", "value"),
  o("-q --quiet --silent", "Quiet; do not write anything to standard output."),
  o("-s --no-messages", "Suppress error messages about nonexistent or unreadable files."),
  o(
    "-I",
    "Process a binary file as if it did not contain matching data; this is equivalent to the --binary-files=without-match option.",
  ),
  o("-a --text", "Process a binary file as if it were text; this is equivalent to the --binary-files=text option."),
  o("-H --with-filename", "Print the file name for each match."),
  o("-h --no-filename", "Suppress the prefixing of file names on output."),
  o("-A --after-context", "Print NUM lines of trailing context after matching lines.", "value"),
  o("-B --before-context", "Print NUM lines of leading context before matching lines.", "value"),
  o("-C --context", "Print NUM lines of output context.", "value"),
  o("-m --max-count", "Stop reading a file after NUM matching lines.", "value"),
  o(
    "--include",
    "Search only files whose base name matches GLOB (using wildcard matching as described under --exclude).",
    "value",
  ),
  o(
    "--exclude",
    "Skip any command-line file with a name suffix that matches the pattern GLOB, using wildcard matching; a name suffix is either the whole name, or a trailing part that starts with a non-slash character immediately after a slash (/) in the name.",
    "value",
  ),
  o(
    "--color --colour",
    "Surround the matched (non-empty) strings, matching lines, context lines, file names, line numbers, byte offsets, and separators (for fields and groups of context lines) with escape sequences to display them in color on the terminal.",
    "optional",
  ),
]);
