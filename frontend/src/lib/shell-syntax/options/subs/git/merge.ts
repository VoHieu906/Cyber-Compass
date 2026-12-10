import { o } from "../../types";

const MERGE = [
  o("--commit --no-commit", "Perform the merge and commit the result."),
  o(
    "-e --edit --no-edit",
    "Invoke an editor before committing successful mechanical merge to further edit the auto-generated merge message, so that the user can explain and justify the merge.",
  ),
  o("--cleanup", "This option determines how the merge message will be cleaned up before committing.", "value"),
  o(
    "--ff --no-ff --ff-only",
    "Specifies how a merge is handled when the merged-in history is already a descendant of the current history.",
  ),
  o("-S --gpg-sign", "GPG-sign the resulting merge commit.", "optional"),
  o("--no-gpg-sign", "GPG-sign the resulting merge commit."),
  o(
    "--log",
    "In addition to branch names, populate the log message with one-line descriptions from at most <n> actual commits that are being merged.",
    "optional",
  ),
  o(
    "--no-log",
    "In addition to branch names, populate the log message with one-line descriptions from at most <n> actual commits that are being merged.",
  ),
  o("--signoff --no-signoff", "Add a Signed-off-by trailer by the committer at the end of the commit log message."),
  o("--stat", "Show a diffstat at the end of the merge."),
  o("-n --no-stat", "Show a diffstat at the end of the merge."),
  o(
    "--squash --no-squash",
    "Produce the working tree and index state as if a real merge happened (except for the merge information), but do not actually make a commit, move the HEAD, or record $GIT_DIR/MERGE_HEAD (to cause the next git commit command to create a merge commit).",
  ),
  o("--verify --no-verify", "By default, the pre-merge and commit-msg hooks are run."),
  o(
    "-s --strategy",
    "Use the given merge strategy; can be supplied more than once to specify them in the order they should be tried.",
    "value",
  ),
  o("-X --strategy-option", "Pass merge strategy specific option through to the merge strategy.", "value"),
  o(
    "--verify-signatures --no-verify-signatures",
    "Verify that the tip commit of the side branch being merged is signed with a valid key, i.e. a key that has a valid uid: in the default trust model, this means the signing key has been signed by a trusted key.",
  ),
  o("-q --quiet", "Operate quietly."),
  o("-v --verbose", "Be verbose."),
  o("--progress --no-progress", "Turn progress on/off explicitly."),
  o(
    "--autostash --no-autostash",
    "Automatically create a temporary stash entry before the operation begins, record it in the ref MERGE_AUTOSTASH and apply it after the operation ends.",
  ),
  o(
    "--allow-unrelated-histories",
    "By default, git merge command refuses to merge histories that do not share a common ancestor.",
  ),
  o("-m", "Set the commit message to be used for the merge commit (in case one is created).", "value"),
  o(
    "--into-name",
    "Prepare the default merge message as if merging to the branch <branch>, instead of the name of the real branch to which the merge is made.",
    "value",
  ),
  o("-F --file", "Read the commit message to be used for the merge commit (in case one is created).", "value"),
  o("--abort", "Abort the current conflict resolution process, and try to reconstruct the pre-merge state."),
  o("--quit", "Forget about the current merge in progress."),
  o(
    "--continue",
    'After a git merge stops due to conflicts you can conclude the merge by running git merge --continue (see "HOW TO RESOLVE CONFLICTS" section below).',
  ),
];

export default MERGE;
