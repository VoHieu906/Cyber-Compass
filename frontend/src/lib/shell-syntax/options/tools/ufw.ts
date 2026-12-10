import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/ufw/ufw.8.en.html (ufw 0.36.2, read 2026-12-09).
// The page lists dashed options only globally (OPTIONS and USAGE); allow, deny, status and the other
// subcommands take words (PORT/PROTOCOL, "from", "to", "comment"), not options, so nothing is under `sub`.
// --force has no entry of its own: its sentence is the one in the "reset" paragraph (it also applies to "delete NUM" in USAGE).
export default tool("man ufw", "https://manpages.debian.org/bookworm/ufw/ufw.8.en.html", [
  o("--version", "show program's version number and exit"),
  o("-h --help", "show help message and exit"),
  o("--dry-run", "don't modify anything, just show the changes"),
  o("--force", "Can also give the --force option to perform the reset without confirmation"),
]);
