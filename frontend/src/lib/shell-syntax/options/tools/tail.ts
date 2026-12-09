import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/coreutils/tail.1.en.html (coreutils, read 2026-12-09)
// The short -f takes no value (the page's =name|descriptor belongs to --follow=), so they are two rows.
export default tool("man tail", "https://manpages.debian.org/bookworm/coreutils/tail.1.en.html", [
  o("-c --bytes", "output the last NUM bytes; or use -c +NUM to output starting with byte NUM of each file", "value"),
  o("-f", "output appended data as the file grows; an absent option argument means 'descriptor'"),
  o("--follow", "output appended data as the file grows; an absent option argument means 'descriptor'", "optional"),
  o("-F", "same as --follow=name --retry"),
  o(
    "-n --lines",
    "output the last NUM lines, instead of the last 10; or use -n +NUM to output starting with line NUM",
    "value",
  ),
  o("--pid", "with -f, terminate after process ID, PID dies", "value"),
  o("-q --quiet --silent", "never output headers giving file names"),
  o("--retry", "keep trying to open a file if it is inaccessible"),
  o(
    "-s --sleep-interval",
    "with -f, sleep for approximately N seconds (default 1.0) between iterations; with inotify and --pid=P, check process P at least once every N seconds",
    "value",
  ),
  o("-v --verbose", "always output headers giving file names"),
  o("-z --zero-terminated", "line delimiter is NUL, not newline"),
]);
