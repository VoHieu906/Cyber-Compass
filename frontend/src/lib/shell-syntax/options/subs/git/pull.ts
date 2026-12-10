import { o } from "../../types";

const PULL = [
  o(
    "-q --quiet",
    "This is passed to both underlying git-fetch to squelch reporting of during transfer, and underlying git-merge to squelch output during merging.",
  ),
  o("-v --verbose", "Pass --verbose to git-fetch and git-merge."),
  o(
    "--recurse-submodules",
    "This option controls if new commits of populated submodules should be fetched, and if the working trees of active submodules should be updated, too (see git-fetch[1], git-config[1] and gitmodules[5]).",
    "optional",
  ),
  o(
    "--no-recurse-submodules",
    "This option controls if new commits of populated submodules should be fetched, and if the working trees of active submodules should be updated, too (see git-fetch[1], git-config[1] and gitmodules[5]).",
  ),
  o("--commit --no-commit", "Perform the merge and commit the result."),
  o(
    "-e --edit --no-edit",
    "Invoke an editor before committing successful mechanical merge to further edit the auto-generated merge message, so that the user can explain and justify the merge.",
  ),
  o("--cleanup", "This option determines how the merge message will be cleaned up before committing.", "value"),
  o("--ff-only", "Only update to the new history if there is no divergent local history."),
  o(
    "--ff --no-ff",
    "When merging rather than rebasing, specifies how a merge is handled when the merged-in history is already a descendant of the current history.",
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
  o(
    "--autostash --no-autostash",
    "Automatically create a temporary stash entry before the operation begins, record it in the ref MERGE_AUTOSTASH and apply it after the operation ends.",
  ),
  o(
    "--allow-unrelated-histories",
    "By default, git merge command refuses to merge histories that do not share a common ancestor.",
  ),
  o("-r --rebase", "Rebase the current branch on top of the upstream branch after fetching.", "optional"),
  o("--no-rebase", "This is shorthand for --rebase=false."),
  o(
    "--all --no-all",
    "Fetch all remotes, except for the ones that have the remote.<name>.skipFetchAll configuration variable set.",
  ),
  o("-a --append", "Append ref names and object names of fetched refs to the existing contents of .git/FETCH_HEAD."),
  o("--atomic", "Use an atomic transaction to update local refs."),
  o(
    "--depth",
    "Limit fetching to the specified number of commits from the tip of each remote branch history.",
    "value",
  ),
  o(
    "--deepen",
    "Similar to --depth, except it specifies the number of commits from the current shallow boundary instead of from the tip of each remote branch history.",
    "value",
  ),
  o(
    "--unshallow",
    "If the source repository is complete, convert a shallow repository to a complete one, removing all the limitations imposed by shallow repositories.",
  ),
  o("--dry-run", "Show what would be done, without making any changes."),
  o(
    "-f --force",
    "When git fetch is used with <src>:<dst> refspec, it may refuse to update the local branch as discussed in the <refspec> part of the git-fetch[1] documentation.",
  ),
  o("-k --keep", "Keep downloaded pack."),
  o("-p --prune", "Before fetching, remove any remote-tracking references that no longer exist on the remote."),
  o(
    "--no-tags",
    "By default, tags that point at objects that are downloaded from the remote repository are fetched and stored locally.",
  ),
  o(
    "-t --tags",
    "Fetch all tags from the remote (i.e., fetch remote tags refs/tags/* into local tags with the same name), in addition to whatever else would otherwise be fetched.",
  ),
  o("-j --jobs", "Parallelize all forms of fetching up to <n> jobs at a time.", "value"),
  o(
    "--set-upstream",
    "If the remote is fetched successfully, add upstream (tracking) reference, used by argument-less git-pull[1] and other commands.",
  ),
  o("-4 --ipv4", "Use IPv4 addresses only, ignoring IPv6 addresses."),
  o("-6 --ipv6", "Use IPv6 addresses only, ignoring IPv4 addresses."),
];

export default PULL;
