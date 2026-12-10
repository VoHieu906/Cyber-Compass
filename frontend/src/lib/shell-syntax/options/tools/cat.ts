import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/coreutils/cat.1.en.html (coreutils, read 2026-12-09)
export default tool("man cat", "https://manpages.debian.org/bookworm/coreutils/cat.1.en.html", [
  o("-A --show-all", "Equivalent to -vET"),
  o("-b --number-nonblank", "Number nonempty output lines, overrides -n"),
  o("-e", "Equivalent to -vE"),
  o("-E --show-ends", "Display $ at end of each line"),
  o("-n --number", "Number all output lines"),
  o("-s --squeeze-blank", "Suppress repeated empty output lines"),
  o("-t", "Equivalent to -vT"),
  o("-T --show-tabs", "Display TAB characters as ^I"),
  o("-v --show-nonprinting", "Use ^ and M- notation, except for LFD and TAB"),
]);
