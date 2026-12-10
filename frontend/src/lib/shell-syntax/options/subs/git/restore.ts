import { o } from "../../types";

const RESTORE = [
  o("-s --source", "Restore the working tree files with the content from the given tree.", "value"),
  o("-p --patch", "Interactively select hunks in the difference between the restore source and the restore location."),
  o("-W --worktree -S --staged", "Specify the restore location."),
  o("-q --quiet", "Quiet, suppress feedback messages."),
  o(
    "--progress --no-progress",
    "Progress status is reported on the standard error stream by default when it is attached to a terminal, unless --quiet is specified.",
  ),
  o(
    "--ours --theirs",
    "When restoring files in the working tree from the index, use stage #2 (ours) or #3 (theirs) for unmerged paths.",
  ),
  o(
    "-m --merge",
    "When restoring files on the working tree from the index, recreate the conflicted merge in the unmerged paths.",
  ),
  o(
    "--conflict",
    "The same as --merge option above, but changes the way the conflicting hunks are presented, overriding the merge.conflictStyle configuration variable.",
    "value",
  ),
  o(
    "--ignore-unmerged",
    "When restoring files on the working tree from the index, do not abort the operation if there are unmerged entries and neither --ours, --theirs, --merge or --conflict is specified.",
  ),
  o(
    "--recurse-submodules --no-recurse-submodules",
    "If <pathspec> names an active submodule and the restore location includes the working tree, the submodule will only be updated if this option is given, in which case its working tree will be restored to the commit recorded in the superproject, and any local modifications overwritten.",
  ),
  o("--overlay --no-overlay", "In overlay mode, never remove files when restoring."),
  o("--pathspec-from-file", "Pathspec is passed in <file> instead of commandline args.", "value"),
];

export default RESTORE;
