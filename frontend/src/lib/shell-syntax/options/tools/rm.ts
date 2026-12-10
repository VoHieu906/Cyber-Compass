import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/coreutils/rm.1.en.html (coreutils, read 2026-12-09)
export default tool("man rm", "https://manpages.debian.org/bookworm/coreutils/rm.1.en.html", [
  o("-f --force", "Ignore nonexistent files and arguments, never prompt"),
  o("-i", "Prompt before every removal"),
  o(
    "-I",
    "Prompt once before removing more than three files, or when removing recursively; less intrusive than -i, while still giving protection against most mistakes",
  ),
  o("-r -R --recursive", "Remove directories and their contents recursively"),
  o("-d --dir", "Remove empty directories"),
  o("-v --verbose", "Explain what is being done"),
  o(
    "--one-file-system",
    "When removing a hierarchy recursively, skip any directory that is on a file system different from that of the corresponding command line argument",
  ),
  o("--no-preserve-root", "Do not treat '/' specially"),
]);
