import { o } from "../../types";

const SWITCH = [
  o(
    "-c --create",
    "Create a new branch named <new-branch> starting at <start-point> before switching to the branch.",
    "value",
  ),
  o(
    "-C --force-create",
    "Similar to --create except that if <new-branch> already exists, it will be reset to <start-point>.",
    "value",
  ),
  o("-d --detach", "Switch to a commit for inspection and discardable experiments."),
  o(
    "--guess --no-guess",
    "If <branch> is not found but a tracking branch exists in exactly one remote (call it <remote>) with a matching name, treat it as equivalent to git switch -c <branch> --track <remote>/<branch>.",
    "paraphrased",
  ),
  o("-f --force", "An alias for --discard-changes."),
  o("--discard-changes", "Proceed even if the index or the working tree differs from HEAD."),
  o(
    "-m --merge",
    "If you have local modifications to one or more files that are different between the current branch and the branch to which you are switching, the command refuses to switch branches in order to preserve your modifications in context.",
  ),
  o(
    "--conflict",
    "The same as --merge option above, but changes the way the conflicting hunks are presented, overriding the merge.conflictStyle configuration variable.",
    "value",
  ),
  o("-q --quiet", "Quiet, suppress feedback messages."),
  o(
    "--progress --no-progress",
    "Progress status is reported on the standard error stream by default when it is attached to a terminal, unless --quiet is specified.",
  ),
  o("-t --track", 'When creating a new branch, set up "upstream" configuration.', "optional"),
  o(
    "--no-track",
    'Do not set up "upstream" configuration, even if the branch.autoSetupMerge configuration variable is true.',
  ),
  o("--orphan", "Create a new unborn branch, named <new-branch>.", "value"),
  o("--ignore-other-worktrees", "git switch refuses when the wanted ref is already checked out by another worktree."),
  o(
    "--recurse-submodules --no-recurse-submodules",
    "Using --recurse-submodules will update the content of all active submodules according to the commit recorded in the superproject.",
  ),
];

export default SWITCH;
