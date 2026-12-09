import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/less/less.1.en.html (less, read 2026-12-09)
// The page writes value options attached ("-bn", "-ppattern", "-jn") and also lists the long forms.
export default tool("man less", "https://manpages.debian.org/bookworm/less/less.1.en.html", [
  o("-e --quit-at-eof", "Causes less to automatically exit the second time it reaches end-of-file."),
  o("-E --QUIT-AT-EOF", "Causes less to automatically exit the first time it reaches end-of-file."),
  o(
    "-F --quit-if-one-screen",
    "Causes less to automatically exit if the entire file can be displayed on the first screen.",
  ),
  o("-g --hilite-search", "Normally, less will highlight ALL strings which match the last search command."),
  o("-G --HILITE-SEARCH", "The -G option suppresses all highlighting of strings found by search commands."),
  o("-i --ignore-case", "Causes searches to ignore case; that is, uppercase and lowercase are considered identical."),
  o("-I --IGNORE-CASE", "Like -i, but searches ignore case even if the pattern contains uppercase letters."),
  o("-J --status-column", "Displays a status column at the left edge of the screen."),
  o("-m --long-prompt", "Causes less to prompt verbosely (like more), with the percent into the file."),
  o("-M --LONG-PROMPT", "Causes less to prompt even more verbosely than more."),
  o("-n --line-numbers", "Suppresses line numbers."),
  o("-N --LINE-NUMBERS", "Causes a line number to be displayed at the beginning of each line in the display."),
  o(
    "-p --pattern",
    "The -p option on the command line is equivalent to specifying +/pattern; that is, it tells less to start at the first occurrence of pattern in the file.",
    "value",
  ),
  o(
    "-q --quiet --silent",
    'Causes moderately "quiet" operation: the terminal bell is not rung if an attempt is made to scroll past the end of the file or before the beginning of the file.',
  ),
  o("-Q --QUIET --SILENT", 'Causes totally "quiet" operation: the terminal bell is never rung.'),
  o("-r --raw-control-chars", 'Causes "raw" control characters to be displayed.'),
  o(
    "-R --RAW-CONTROL-CHARS",
    'Like -r, but only ANSI "color" escape sequences and OSC 8 hyperlink sequences are output in "raw" form.',
  ),
  o("-s --squeeze-blank-lines", "Causes consecutive blank lines to be squeezed into a single blank line."),
  o("-S --chop-long-lines", "Causes lines longer than the screen width to be chopped (truncated) rather than wrapped."),
  o("-X --no-init", "Disables sending the termcap initialization and deinitialization strings to the terminal."),
  o("-f --force", "Forces non-regular files to be opened."),
]);
