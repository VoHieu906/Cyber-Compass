import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/coreutils/mv.1.en.html (coreutils, read 2026-12-09)
export default tool("man mv", "https://manpages.debian.org/bookworm/coreutils/mv.1.en.html", [
  o("-b", "Like --backup but does not accept an argument"),
  o("-f --force", "Do not prompt before overwriting"),
  o("-i --interactive", "Prompt before overwrite"),
  o("-n --no-clobber", "Do not overwrite an existing file"),
  o("-t --target-directory", "Move all SOURCE arguments into DIRECTORY", "value"),
  o("-T --no-target-directory", "Treat DEST as a normal file"),
  o(
    "-u --update",
    "Move only when the SOURCE file is newer than the destination file or when the destination file is missing",
  ),
  o("-v --verbose", "Explain what is being done"),
  o("--strip-trailing-slashes", "Remove any trailing slashes from each SOURCE argument"),
]);
