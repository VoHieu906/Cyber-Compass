import { o } from "../../types";

const COMMIT = [
  o(
    "-a --all",
    "Automatically stage files that have been modified and deleted, but new files you have not told Git about are not affected.",
  ),
  o("-p --patch", "Use the interactive patch selection interface to choose which changes to commit."),
  o(
    "-C --reuse-message",
    "Take an existing <commit> object, and reuse the log message and the authorship information (including the timestamp) when creating the commit.",
    "value",
  ),
  o(
    "-c --reedit-message",
    "Like -C, but with -c the editor is invoked, so that the user can further edit the commit message.",
    "value",
  ),
  o("--fixup", 'Create a new commit which "fixes up" <commit> when applied with git rebase --autosquash.', "value"),
  o("--squash", "Construct a commit message for use with git rebase --autosquash.", "value"),
  o(
    "--reset-author",
    "When used with -C/-c/--amend options, or when committing after a conflicting cherry-pick, declare that the authorship of the resulting commit now belongs to the committer.",
  ),
  o("--short", "When doing a dry-run, give the output in the short-format."),
  o("--branch", "Show the branch and tracking info even in short-format."),
  o("--porcelain", "When doing a dry-run, give the output in a porcelain-ready format."),
  o("--long", "When doing a dry-run, give the output in the long-format."),
  o(
    "-z --null",
    "When showing short or porcelain git-status[1] output, print the filename verbatim and terminate the entries with NUL, instead of LF.",
  ),
  o("-F --file", "Take the commit message from <file>.", "value"),
  o("--author", "Override the commit author.", "value"),
  o("--date", "Override the author date used in the commit.", "value"),
  o("-m --message", "Use <msg> as the commit message.", "value"),
  o("-t --template", "When editing the commit message, start the editor with the contents in <file>.", "value"),
  o("-s --signoff", "Add a Signed-off-by trailer by the committer at the end of the commit log message."),
  o("--trailer", "Specify a (<token>, <value>) pair that should be applied as a trailer.", "value"),
  o("-n --no-verify", "Bypass the pre-commit and commit-msg hooks."),
  o(
    "--allow-empty",
    "Usually recording a commit that has the exact same tree as its sole parent commit is a mistake, and the command prevents you from making such a commit.",
  ),
  o(
    "--allow-empty-message",
    "Create a commit with an empty commit message without using plumbing commands like git-commit-tree[1].",
  ),
  o("--cleanup", "Determine how the supplied commit message should be cleaned up before committing.", "value"),
  o(
    "-e --edit",
    "Let the user further edit the message taken from <file> with -F <file>, command line with -m <message>, and from <commit> with -C <commit>.",
  ),
  o("--no-edit", "Use the selected commit message without launching an editor."),
  o("--amend", "Replace the tip of the current branch by creating a new commit."),
  o(
    "-i --include",
    "Before making a commit out of staged contents so far, stage the contents of paths given on the command line as well.",
  ),
  o(
    "-o --only",
    "Make a commit by taking the updated working tree contents of the paths specified on the command line, disregarding any contents that have been staged for other paths.",
  ),
  o("--pathspec-from-file", "Pass pathspec in <file> instead of commandline args.", "value"),
  o("-u --untracked-files", "Show untracked files.", "optional"),
  o(
    "-v --verbose",
    "Show unified diff between the HEAD commit and what would be committed at the bottom of the commit message template to help the user describe the commit by reminding what changes the commit has.",
  ),
  o("-q --quiet", "Suppress commit summary message."),
  o(
    "--dry-run",
    "Do not create a commit, but show a list of paths that are to be committed, paths with local changes that will be left uncommitted and paths that are untracked.",
  ),
  o("-S --gpg-sign", "GPG-sign commits.", "optional"),
  o("--no-gpg-sign", "GPG-sign commits."),
];

export default COMMIT;
