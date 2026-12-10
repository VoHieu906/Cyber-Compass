import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/coreutils/ls.1.en.html (coreutils, read 2026-12-09)
export default tool("man ls", "https://manpages.debian.org/bookworm/coreutils/ls.1.en.html", [
  o("-a --all", "Do not ignore entries starting with ."),
  o("-A --almost-all", "Do not list implied . and .."),
  o("-l", "Use a long listing format."),
  o("-h --human-readable", "With -l and -s, print sizes like 1K 234M 2G etc."),
  o("-R --recursive", "List subdirectories recursively."),
  o("-t", "Sort by time, newest first; see --time."),
  o("-r --reverse", "Reverse order while sorting."),
  o("-S", "Sort by file size, largest first."),
  o("-1", "List one file per line."),
  o("-d --directory", "List directories themselves, not their contents."),
  o("-F --classify", "Append indicator (one of */=>@|) to entries WHEN."),
  o("-i --inode", "Print the index number of each file."),
  o("-s --size", "Print the allocated size of each file, in blocks."),
  o("-X", "Sort alphabetically by entry extension."),
  o("--color", "Color the output WHEN; more info below.", "optional"),
  o(
    "--group-directories-first",
    "Group directories before files; can be augmented with a --sort option, but any use of --sort=none (-U) disables grouping.",
  ),
]);
