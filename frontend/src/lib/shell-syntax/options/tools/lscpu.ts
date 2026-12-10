import { o, tool } from "../types";

// https://man7.org/linux/man-pages/man1/lscpu.1.html (util-linux, read 2026-12-09)
// -C, -e and -p take an optional list: the page says the option string, the equal sign and the
// list may not contain whitespace (-e=cpu,node or --extended=cpu,node).

export default tool("man lscpu", "https://man7.org/linux/man-pages/man1/lscpu.1.html", [
  o("-a --all", "Include lines for online and offline CPUs in the output (default for -e)"),
  o("-B --bytes", "Print sizes in bytes rather than in human-readable form"),
  o("-b --online", "Limit the output to online CPUs (default for -p)"),
  o("-C --caches", "Display details about CPU caches", "optional"),
  o("-c --offline", "Limit the output to offline CPUs"),
  o("-e --extended", "Display the CPU information in human-readable format", "optional"),
  o("-H --list-columns", "List the columns that can be specified with the --extended, --parse and --caches options"),
  o("--hierarchic", "Use subsections in summary output", "optional"),
  o("-J --json", "Use JSON output format for the default summary or extended output (see --extended)"),
  o("--output-all", "Output all available columns"),
  o("-p --parse", "Optimize the command output for easy parsing", "optional"),
  o("-r --raw", "Produce output in its raw format"),
  o(
    "-s --sysroot",
    "Gather CPU data for a Linux instance other than the instance from which the lscpu command is issued",
    "value",
  ),
  o("-x --hex", 'Use hexadecimal masks for CPU sets (for example "ff")'),
  o("-y --physical", "Display physical IDs for all columns with topology elements (core, socket, etc.)"),
  o("--arm-id", "Print a list of the known ARM core implementers and their human readable names", "optional"),
  o("--arm-model", "Print the name for this specific core model", "value"),
  o("--annotate", "Adds an annotation to each column header name", "optional"),
  o("-h --help", "Display help text and exit"),
  o("-V --version", "Display version and exit"),
]);
