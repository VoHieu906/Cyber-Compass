import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/coreutils/df.1.en.html (coreutils, read 2026-12-09)
export default tool("man df", "https://manpages.debian.org/bookworm/coreutils/df.1.en.html", [
  o("-a --all", "Include pseudo, duplicate, inaccessible file systems."),
  o(
    "-B --block-size",
    "Scale sizes by SIZE before printing them; e.g., '-BM' prints sizes in units of 1,048,576 bytes; see SIZE format below.",
    "value",
  ),
  o("-h --human-readable", "Print sizes in powers of 1024 (e.g., 1023M)."),
  o("-H --si", "Print sizes in powers of 1000 (e.g., 1.1G)."),
  o("-i --inodes", "List inode information instead of block usage."),
  o("-k", "Like --block-size=1K."),
  o("-l --local", "Limit listing to local file systems."),
  o("--no-sync", "Do not invoke sync before getting usage info (default)."),
  o(
    "--output",
    "Use the output format defined by FIELD_LIST, or print all fields if FIELD_LIST is omitted.",
    "optional",
  ),
  o("-P --portability", "Use the POSIX output format."),
  o("--sync", "Invoke sync before getting usage info."),
  o("--total", "Elide all entries insignificant to available space, and produce a grand total."),
  o("-t --type", "Limit listing to file systems of type TYPE.", "value"),
  o("-T --print-type", "Print file system type."),
  o("-x --exclude-type", "Limit listing to file systems not of type TYPE.", "value"),
]);
