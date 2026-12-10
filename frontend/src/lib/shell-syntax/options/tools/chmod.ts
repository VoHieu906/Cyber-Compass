import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/coreutils/chmod.1.en.html (coreutils, read 2026-12-09)
// A mode such as -x or -w (remove permission) is a mode, not an option; see the parser notes in the report.
export default tool(
  "man chmod",
  "https://manpages.debian.org/bookworm/coreutils/chmod.1.en.html",
  [
    o("-c --changes", "Like verbose but report only when a change is made"),
    o("-f --silent --quiet", "Suppress most error messages"),
    o("-v --verbose", "Output a diagnostic for every file processed"),
    o("-R --recursive", "Change files and directories recursively"),
    o("--reference", "Use RFILE's mode instead of MODE values", "value"),
    o("--no-preserve-root", "Do not treat '/' specially (the default)"),
    o("--preserve-root", "Fail to operate recursively on '/'"),
  ],
  {
    // `chmod -x file` and `chmod -w,go-r file` use dashes for a mode, not an option.
    looksLikeArgument: "^-[ugoarwxXst,+=-]+$",
  },
);
