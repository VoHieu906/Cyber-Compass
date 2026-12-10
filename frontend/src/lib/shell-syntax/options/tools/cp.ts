import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/coreutils/cp.1.en.html (coreutils, read 2026-12-09)
export default tool("man cp", "https://manpages.debian.org/bookworm/coreutils/cp.1.en.html", [
  o("-a --archive", "Same as -dR --preserve=all"),
  o("-b", "Like --backup but does not accept an argument"),
  o("-d", "Same as --no-dereference --preserve=links"),
  o(
    "-f --force",
    "If an existing destination file cannot be opened, remove it and try again (this option is ignored when the -n option is also used)",
  ),
  o("-i --interactive", "Prompt before overwrite (overrides a previous -n option)"),
  o("-H", "Follow command-line symbolic links in SOURCE"),
  o("-l --link", "Hard link files instead of copying"),
  o("-L --dereference", "Always follow symbolic links in SOURCE"),
  o("-n --no-clobber", "Do not overwrite an existing file (overrides a previous -i option)"),
  o("-P --no-dereference", "Never follow symbolic links in SOURCE"),
  o("-p", "Same as --preserve=mode,ownership,timestamps"),
  o("-R -r --recursive", "Copy directories recursively"),
  o("-s --symbolic-link", "Make symbolic links instead of copying"),
  o("-t --target-directory", "Copy all SOURCE arguments into DIRECTORY", "value"),
  o("-T --no-target-directory", "Treat DEST as a normal file"),
  o(
    "-u --update",
    "Copy only when the SOURCE file is newer than the destination file or when the destination file is missing",
  ),
  o("-v --verbose", "Explain what is being done"),
  o("-x --one-file-system", "Stay on this file system"),
  o("--parents", "Use full source file name under DIRECTORY"),
  o(
    "--remove-destination",
    "Remove each existing destination file before attempting to open it (contrast with --force)",
  ),
  o("--strip-trailing-slashes", "Remove any trailing slashes from each SOURCE argument"),
]);
