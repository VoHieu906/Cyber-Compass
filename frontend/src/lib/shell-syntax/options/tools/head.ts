import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/coreutils/head.1.en.html (coreutils, read 2026-12-09)
export default tool("man head", "https://manpages.debian.org/bookworm/coreutils/head.1.en.html", [
  o(
    "-c --bytes",
    "print the first NUM bytes of each file; with the leading '-', print all but the last NUM bytes of each file",
    "value",
  ),
  o(
    "-n --lines",
    "print the first NUM lines instead of the first 10; with the leading '-', print all but the last NUM lines of each file",
    "value",
  ),
  o("-q --quiet --silent", "never print headers giving file names"),
  o("-v --verbose", "always print headers giving file names"),
  o("-z --zero-terminated", "line delimiter is NUL, not newline"),
]);
