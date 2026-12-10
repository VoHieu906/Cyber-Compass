import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/coreutils/mkdir.1.en.html (coreutils, read 2026-12-09)
export default tool("man mkdir", "https://manpages.debian.org/bookworm/coreutils/mkdir.1.en.html", [
  o("-m --mode", "Set file mode (as in chmod), not a=rwx - umask", "value"),
  o(
    "-p --parents",
    "No error if existing, make parent directories as needed, with their file modes unaffected by any -m option.",
  ),
  o("-v --verbose", "Print a message for each created directory"),
]);
