import { o } from "../../types";

const STATUS = [
  o("-s --short", "Give the output in the short-format."),
  o("-b --branch", "Show the branch and tracking info even in short-format."),
  o("--show-stash", "Show the number of entries currently stashed away."),
  o("--porcelain", "Give the output in an easy-to-parse format for scripts.", "optional"),
  o("--long", "Give the output in the long-format."),
  o(
    "-v --verbose",
    "In addition to the names of files that have been changed, also show the textual changes that are staged to be committed (i.e., like the output of git diff --cached).",
  ),
  o("-u --untracked-files", "Show untracked files.", "optional"),
  o("--ignore-submodules", "Ignore changes to submodules when looking for changes.", "optional"),
  o("--ignored", "Show ignored files as well.", "optional"),
  o("-z", "Terminate entries with NUL, instead of LF."),
  o("--column", "Display untracked files in columns.", "optional"),
  o("--no-column", "Display untracked files in columns."),
  o(
    "--ahead-behind",
    "Display or do not display detailed ahead/behind counts for the branch relative to its upstream branch.",
  ),
  o(
    "--no-ahead-behind",
    "Display or do not display detailed ahead/behind counts for the branch relative to its upstream branch.",
  ),
  o("--renames --no-renames", "Turn on/off rename detection regardless of user configuration."),
  o("--find-renames", "Turn on rename detection, optionally setting the similarity threshold.", "optional"),
];

export default STATUS;
