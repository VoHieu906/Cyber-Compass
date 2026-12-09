import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/coreutils/du.1.en.html (coreutils, read 2026-12-09)
export default tool("man du", "https://manpages.debian.org/bookworm/coreutils/du.1.en.html", [
  o("-0 --null", "End each output line with NUL, not newline."),
  o("-a --all", "Write counts for all files, not just directories."),
  o(
    "--apparent-size",
    "Print apparent sizes rather than device usage; although the apparent size is usually smaller, it may be larger due to holes in ('sparse') files, internal fragmentation, indirect blocks, and the like.",
  ),
  o(
    "-B --block-size",
    "Scale sizes by SIZE before printing them; e.g., '-BM' prints sizes in units of 1,048,576 bytes; see SIZE format below.",
    "value",
  ),
  o("-b --bytes", "Equivalent to '--apparent-size --block-size=1'."),
  o("-c --total", "Produce a grand total."),
  o("-D --dereference-args", "Dereference only symlinks that are listed on the command line."),
  o(
    "-d --max-depth",
    "Print the total for a directory (or file, with --all) only if it is N or fewer levels below the command line argument; --max-depth=0 is the same as --summarize.",
    "value",
  ),
  o(
    "--files0-from",
    "Summarize device usage of the NUL-terminated file names specified in file F; if F is -, then read names from standard input.",
    "value",
  ),
  o("-H", "Equivalent to --dereference-args (-D)."),
  o("-h --human-readable", "Print sizes in human readable format (e.g., 1K 234M 2G)."),
  o("--inodes", "List inode usage information instead of block usage."),
  o("-k", "Like --block-size=1K."),
  o("-L --dereference", "Dereference all symbolic links."),
  o("-l --count-links", "Count sizes many times if hard linked."),
  o("-m", "Like --block-size=1M."),
  o("-P --no-dereference", "Don't follow any symbolic links (this is the default)."),
  o("-S --separate-dirs", "For directories do not include size of subdirectories."),
  o("--si", "Like -h, but use powers of 1000 not 1024."),
  o("-s --summarize", "Display only a total for each argument."),
  o(
    "-t --threshold",
    "Exclude entries smaller than SIZE if positive, or entries greater than SIZE if negative.",
    "value",
  ),
  o(
    "--time",
    "Show time of the last modification of any file in the directory, or any of its subdirectories.",
    "optional",
  ),
  o(
    "--time-style",
    "Show times using STYLE, which can be: full-iso, long-iso, iso, or +FORMAT; FORMAT is interpreted like in 'date'.",
    "value",
  ),
  o("-X --exclude-from", "Exclude files that match any pattern in FILE.", "value"),
  o("--exclude", "Exclude files that match PATTERN.", "value"),
  o("-x --one-file-system", "Skip directories on different file systems."),
]);
