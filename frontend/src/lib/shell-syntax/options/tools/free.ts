import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/procps/free.1.en.html (procps, read 2026-12-09)
export default tool("man free", "https://manpages.debian.org/bookworm/procps/free.1.en.html", [
  o("-b --bytes", "Display the amount of memory in bytes."),
  o("-k --kibi", "Display the amount of memory in kibibytes."),
  o("-m --mebi", "Display the amount of memory in mebibytes."),
  o("-g --gibi", "Display the amount of memory in gibibytes."),
  o("--tebi", "Display the amount of memory in tebibytes."),
  o("--pebi", "Display the amount of memory in pebibytes."),
  o("--kilo", "Display the amount of memory in kilobytes."),
  o("--mega", "Display the amount of memory in megabytes."),
  o("--giga", "Display the amount of memory in gigabytes."),
  o("--tera", "Display the amount of memory in terabytes."),
  o("--peta", "Display the amount of memory in petabytes."),
  o(
    "-h --human",
    "Show all output fields automatically scaled to shortest three digit unit and display the units of print out.",
  ),
  o("-w --wide", "Switch to the wide mode."),
  o("-c --count", "Display the result count times.", "value"),
  o("-l --lohi", "Show detailed low and high memory statistics."),
  o("-s --seconds", "Continuously display the result delay seconds apart.", "value"),
  o("--si", "Use kilo, mega, giga etc (power of 1000) instead of kibi, mebi, gibi (power of 1024)."),
  o("-t --total", "Display a line showing the column totals."),
  o("-v --committed", "Display a line showing the memory commit limit and amount of committed/uncommitted memory."),
]);
