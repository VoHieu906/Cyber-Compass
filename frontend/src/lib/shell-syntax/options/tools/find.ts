import { o, tool } from "../types";

// https://man7.org/linux/man-pages/man1/find.1.html (GNU findutils, read 2026-12-09). Every option is a whole word after one dash.
export default tool(
  "man find",
  "https://man7.org/linux/man-pages/man1/find.1.html",
  [
    o(
      "-name",
      "Base of file name (the path with the leading directories removed) matches shell pattern pattern.",
      "value",
    ),
    o("-iname", "Like -name, but the match is case insensitive.", "value"),
    o(
      "-type",
      "File is of the given type: a letter such as f for a regular file or d for a directory.",
      "value paraphrased",
    ),
    o(
      "-perm",
      "File's permission bits are exactly mode (octal or symbolic); with a leading - (-perm -mode) all of the bits in mode must be set, with a leading / (-perm /mode) any of them.",
      "value paraphrased",
    ),
    o("-mmin", "File's data was last modified less than, more than or exactly n minutes ago.", "value"),
    o("-mtime", "File's data was last modified less than, more than or exactly n*24 hours ago.", "value"),
    o("-size", "File uses less than, more than or exactly n units of space, rounding up.", "value"),
    o("-user", "File is owned by user uname (numeric user ID allowed).", "value"),
    o("-group", "File belongs to group gname (numeric group ID allowed).", "value"),
    o(
      "-maxdepth",
      "Descend at most levels (a non-negative integer) levels of directories below the starting-points.",
      "value",
    ),
    o("-mindepth", "Do not apply any tests or actions at levels less than levels (a non-negative integer).", "value"),
    o(
      "-newer",
      "Succeeds if the time of the last data modification of the current file is more recent than that of the last data modification of the reference file.",
      "value",
    ),
    o("-regex", "File name matches regular expression pattern.", "value"),
    o("-path", "File name matches shell pattern pattern.", "value"),
    o("-exec", "Execute command; true if 0 status is returned."),
    o("-print", "Print the full file name on the standard output, followed by a newline."),
    o("-delete", "Delete files or directories; true if removal succeeded."),
    o("-empty", "File is empty and is either a regular file or a directory."),
    o("-not", "Same as ! expr, but not POSIX compliant."),
  ],
  { style: "words" },
);
