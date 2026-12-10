import { o, tool } from "../types";

// https://man7.org/linux/man-pages/man1/ldd.1.html (man-pages 6.19, read 2026-12-09)
// The Debian bookworm page for ldd does not exist (404), so man7.org is the source.
export default tool("man ldd", "https://man7.org/linux/man-pages/man1/ldd.1.html", [
  o("--version", "Print the version number of ldd."),
  o("-v --verbose", "Print all information, including, for example, symbol versioning information."),
  o("-u --unused", "Print unused direct dependencies."),
  o("-d --data-relocs", "Perform relocations and report any missing objects (ELF only)."),
  o(
    "-r --function-relocs",
    "Perform relocations for both data objects and functions, and report any missing objects or functions (ELF only).",
  ),
  o("--help", "Usage information."),
]);
