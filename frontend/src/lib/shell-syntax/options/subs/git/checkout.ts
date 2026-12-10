import { o } from "../../types";

const CHECKOUT = [
  o("-q --quiet", "Quiet, suppress feedback messages."),
  o(
    "--progress --no-progress",
    "Progress status is reported on the standard error stream by default when it is attached to a terminal, unless --quiet is specified.",
  ),
  o(
    "-f --force",
    "When switching branches, proceed even if the index or the working tree differs from HEAD, and even if there are untracked files in the way.",
  ),
  o(
    "--ours --theirs",
    "When checking out paths from the index, check out stage #2 (ours) or #3 (theirs) for unmerged paths.",
  ),
  o(
    "-b",
    "Create a new branch named <new-branch>, start it at <start-point>, and check the resulting branch out; see git-branch[1] for details.",
    "value",
  ),
  o(
    "-B",
    "The same as -b, except that if the branch already exists it resets <branch> to the start point instead of failing.",
    "value",
  ),
  o("-t --track", 'When creating a new branch, set up "upstream" configuration.', "optional"),
  o(
    "--no-track",
    'Do not set up "upstream" configuration, even if the branch.autoSetupMerge configuration variable is true.',
  ),
  o(
    "--guess --no-guess",
    "If <branch> is not found but a tracking branch exists in exactly one remote (call it <remote>) with a matching name, treat it as equivalent to git switch -c <branch> --track <remote>/<branch>.",
    "paraphrased",
  ),
  o("-l", "Create the new branch's reflog; see git-branch[1] for details."),
  o(
    "-d --detach",
    "Rather than checking out a branch to work on it, check out a commit for inspection and discardable experiments.",
  ),
  o(
    "--orphan",
    "Create a new unborn branch, named <new-branch>, started from <start-point> and switch to it.",
    "value",
  ),
  o(
    "-m --merge",
    "When switching branches, if you have local modifications to one or more files that are different between the current branch and the branch to which you are switching, the command refuses to switch branches in order to preserve your modifications in context.",
  ),
  o(
    "--conflict",
    "The same as --merge option above, but changes the way the conflicting hunks are presented, overriding the merge.conflictStyle configuration variable.",
    "value",
  ),
  o(
    "-p --patch",
    "Interactively select hunks in the difference between the <tree-ish> (or the index, if unspecified) and the working tree.",
  ),
  o(
    "--ignore-other-worktrees",
    "git checkout refuses when the wanted branch is already checked out or otherwise in use by another worktree.",
  ),
  o(
    "--recurse-submodules --no-recurse-submodules",
    "Using --recurse-submodules will update the content of all active submodules according to the commit recorded in the superproject.",
  ),
  o(
    "--overlay --no-overlay",
    "In the default overlay mode, git checkout never removes files from the index or the working tree.",
  ),
  o("--pathspec-from-file", "Pathspec is passed in <file> instead of commandline args.", "value"),
];

export default CHECKOUT;
