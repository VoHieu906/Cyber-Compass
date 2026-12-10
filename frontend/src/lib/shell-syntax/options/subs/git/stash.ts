import { o } from "../../types";

const STASH = [
  o("-a --all", "All ignored and untracked files are also stashed and then cleaned up with git clean."),
  o(
    "-u --include-untracked --no-include-untracked",
    "When used with the push and save commands, all untracked files are also stashed and then cleaned up with git clean.",
  ),
  o("--only-untracked", "Show only the untracked files in the stash entry as part of the diff."),
  o("--index", "Tries to reinstate not only the working tree's changes, but also the index's ones."),
  o("-k --keep-index --no-keep-index", "All changes already added to the index are left intact."),
  o("-p --patch", "Interactively select hunks from the diff between HEAD and the working tree to be stashed."),
  o("-S --staged", "Stash only the changes that are currently staged."),
  o("-q --quiet", "This option is only valid for apply, drop, pop, push, save, store commands."),
];

export default STASH;
