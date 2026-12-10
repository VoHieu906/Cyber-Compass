import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/coreutils/chown.1.en.html (coreutils, read 2026-12-09)
export default tool("man chown", "https://manpages.debian.org/bookworm/coreutils/chown.1.en.html", [
  o("-c --changes", "Like verbose but report only when a change is made"),
  o("-f --silent --quiet", "Suppress most error messages"),
  o("-v --verbose", "Output a diagnostic for every file processed"),
  o("-R --recursive", "Operate on files and directories recursively"),
  o(
    "-h --no-dereference",
    "Affect symbolic links instead of any referenced file (useful only on systems that can change the ownership of a symlink)",
  ),
  o(
    "--dereference",
    "Affect the referent of each symbolic link (this is the default), rather than the symbolic link itself",
  ),
  o(
    "--from",
    "Change the owner and/or group of each file only if its current owner and/or group match those specified here",
    "value",
  ),
  o("--reference", "Use RFILE's owner and group rather than specifying OWNER:GROUP values", "value"),
  o("-H", "If a command line argument is a symbolic link to a directory, traverse it"),
  o("-L", "Traverse every symbolic link to a directory encountered"),
  o("-P", "Do not traverse any symbolic links (default)"),
  o("--no-preserve-root", "Do not treat '/' specially (the default)"),
  o("--preserve-root", "Fail to operate recursively on '/'"),
]);
