import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/procps/vmstat.8.en.html (procps-ng 4.0.2, read 2026-12-09)
// Usage: vmstat [options] [delay [count]]; delay and count are plain arguments.
export default tool("man vmstat", "https://manpages.debian.org/bookworm/procps/vmstat.8.en.html", [
  o("-a --active", "Display active and inactive memory, given a 2.5.41 kernel or better."),
  o("-f --forks", "The -f switch displays the number of forks since boot."),
  o("-m --slabs", "Displays slabinfo."),
  o("-n --one-header", "Display the header only once rather than periodically."),
  o("-s --stats", "Displays a table of various event counters and memory statistics."),
  o("-d --disk", "Report disk statistics (2.5.70 or above required)."),
  o("-D --disk-sum", "Report some summary statistics about disk activity."),
  o("-p --partition", "Detailed statistics about partition (2.5.70 or above required).", "value"),
  o("-S --unit", "Switches outputs between 1000 (k), 1024 (K), 1000000 (m), or 1048576 (M) bytes.", "value"),
  o("-t --timestamp", "Append timestamp to each line"),
  o(
    "-w --wide",
    "Wide output mode (useful for systems with higher amount of memory, where the default output mode suffers from unwanted column breakage).",
  ),
  o("-y --no-first", "Omits first report with statistics since system boot."),
  o("-V --version", "Display version information and exit."),
  o("-h --help", "Display help and exit."),
]);
