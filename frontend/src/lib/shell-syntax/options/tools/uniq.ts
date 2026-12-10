import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/coreutils/uniq.1.en.html (GNU coreutils 9.1, read 2026-12-09)

export default tool("man uniq", "https://manpages.debian.org/bookworm/coreutils/uniq.1.en.html", [
  o("-c --count", "prefix lines by the number of occurrences"),
  o("-d --repeated", "only print duplicate lines, one for each group"),
  o("-D", "print all duplicate lines"),
  o(
    "--all-repeated",
    "like -D, but allow separating groups with an empty line; METHOD={none(default),prepend,separate}",
    "optional",
  ),
  o("-f --skip-fields", "avoid comparing the first N fields", "value"),
  o(
    "--group",
    "show all items, separating groups with an empty line; METHOD={separate(default),prepend,append,both}",
    "optional",
  ),
  o("-i --ignore-case", "ignore differences in case when comparing"),
  o("-s --skip-chars", "avoid comparing the first N characters", "value"),
  o("-u --unique", "only print unique lines"),
  o("-z --zero-terminated", "line delimiter is NUL, not newline"),
  o("-w --check-chars", "compare no more than N characters in lines", "value"),
  o("--help", "display this help and exit"),
  o("--version", "output version information and exit"),
]);
