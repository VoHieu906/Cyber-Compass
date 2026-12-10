import { o } from "../../types";

const REBASE = [
  o("--continue", "Restart the rebasing process after having resolved a merge conflict."),
  o("--skip", "Restart the rebasing process by skipping the current patch."),
  o("--abort", "Abort the rebase operation and reset HEAD to the original branch."),
  o("--quit", "Abort the rebase operation but HEAD is not reset back to the original branch."),
  o("--edit-todo", "Edit the todo list during an interactive rebase."),
  o(
    "--show-current-patch",
    "Show the current patch in an interactive rebase or when rebase is stopped because of conflicts.",
  ),
  o("--onto", "Starting point at which to create the new commits.", "value"),
  o(
    "--keep-base",
    "Set the starting point at which to create the new commits to the merge base of <upstream> and <branch>.",
  ),
  o("--apply", "Use applying strategies to rebase (calling git-am internally)."),
  o(
    "--empty",
    "How to handle commits that become empty after rebasing: drop (the default) drops them, keep keeps them, and stop (or ask) halts the rebase so you can choose.",
    "value paraphrased",
  ),
  o(
    "--keep-empty --no-keep-empty",
    "Do not keep commits that start empty before the rebase (i.e. that do not change anything from its parent) in the result.",
  ),
  o(
    "--reapply-cherry-picks --no-reapply-cherry-picks",
    "Reapply all clean cherry-picks of any upstream commit instead of preemptively dropping them.",
  ),
  o("-m --merge", "Using merging strategies to rebase (default)."),
  o("-s --strategy", "Use the given merge strategy, instead of the default ort.", "value"),
  o("-X --strategy-option", "Pass the <strategy-option> through to the merge strategy.", "value"),
  o("-S --gpg-sign", "GPG-sign commits.", "optional"),
  o("--no-gpg-sign", "GPG-sign commits."),
  o("-q --quiet", "Be quiet."),
  o("-v --verbose", "Be verbose."),
  o("--stat", "Show a diffstat of what changed upstream since the last rebase."),
  o("-n --no-stat", "Do not show a diffstat as part of the rebase process."),
  o("--no-verify", "This option bypasses the pre-rebase hook."),
  o("--verify", "Allows the pre-rebase hook to run, which is the default."),
  o(
    "--no-ff -f --force-rebase",
    "Individually replay all rebased commits instead of fast-forwarding over the unchanged ones.",
  ),
  o(
    "--fork-point --no-fork-point",
    "Use reflog to find a better common ancestor between <upstream> and <branch> when calculating which commits have been introduced by <branch>.",
  ),
  o("--ignore-whitespace", "Ignore whitespace differences when trying to reconcile differences."),
  o(
    "--committer-date-is-author-date",
    "Instead of using the current time as the committer date, use the author date of the commit being rebased as the committer date.",
  ),
  o(
    "--reset-author-date --ignore-date",
    "Instead of using the author date of the original commit, use the current time as the author date of the rebased commit.",
  ),
  o("--signoff", "Add a Signed-off-by trailer to all the rebased commits."),
  o("-i --interactive", "Make a list of the commits which are about to be rebased."),
  o(
    "-r --rebase-merges",
    "By default, a rebase will simply drop merge commits from the todo list, and put the rebased commits into a single, linear branch.",
    "optional",
  ),
  o(
    "--no-rebase-merges",
    "By default, a rebase will simply drop merge commits from the todo list, and put the rebased commits into a single, linear branch.",
  ),
  o("-x --exec", 'Append "exec <cmd>" after each line creating a commit in the final history.', "value"),
  o("--root", "Rebase all commits reachable from <branch>, instead of limiting them with an <upstream>."),
  o(
    "--autosquash --no-autosquash",
    "Automatically squash commits with specially formatted messages into previous commits being rebased.",
  ),
  o(
    "--autostash --no-autostash",
    "Automatically create a temporary stash entry before the operation begins, and apply it after the operation ends.",
  ),
  o(
    "--update-refs --no-update-refs",
    "Automatically force-update any branches that point to commits that are being rebased.",
  ),
];

export default REBASE;
