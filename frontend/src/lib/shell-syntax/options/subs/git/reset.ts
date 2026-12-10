import { o } from "../../types";

const RESET = [
  o("--mixed", "Leave your working directory unchanged."),
  o("--soft", "Leave your working tree files and the index unchanged."),
  o("--hard", "Overwrite all files and directories with the version from <commit>, and may overwrite untracked files."),
  o(
    "--merge",
    "Reset the index and update the files in the working tree that are different between <commit> and HEAD, but keep those which are different between the index and working tree (i.e. which have changes which have not been added).",
  ),
  o(
    "--keep",
    "Resets index entries and updates files in the working tree that are different between <commit> and HEAD.",
  ),
  o(
    "--recurse-submodules --no-recurse-submodules",
    "When the working tree is updated, using --recurse-submodules will also recursively reset the working tree of all active submodules according to the commit recorded in the superproject, also setting the submodules' HEAD to be detached at that commit.",
  ),
  o("-q --quiet", "Be quiet, only report errors."),
  o("--refresh --no-refresh", "Refresh the index after a mixed reset."),
  o("--pathspec-from-file", "Pathspec is passed in <file> instead of commandline args.", "value"),
];

export default RESET;
