import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/coreutils/echo.1.en.html (GNU coreutils 9.1, read 2026-12-09)
// This is the coreutils program /bin/echo. Most shells have their own builtin echo, which usually
// supersedes it (the page says so); bash's builtin also accepts -n, -e and -E.

export default tool("man echo", "https://manpages.debian.org/bookworm/coreutils/echo.1.en.html", [
  o("-n", "do not output the trailing newline"),
  o("-e", "enable interpretation of backslash escapes"),
  o("-E", "disable interpretation of backslash escapes (default)"),
  o("--help", "display this help and exit"),
  o("--version", "output version information and exit"),
]);
