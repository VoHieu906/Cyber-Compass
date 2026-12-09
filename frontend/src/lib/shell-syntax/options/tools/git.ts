import { o, tool } from "../types";

// https://git-scm.com/docs/git (global options) and one page per subcommand, https://git-scm.com/docs/git-<subcommand>
// (read 2026-12-09, the pages show no version). Options live per subcommand under `sub`; only the principal ones are listed.
// Quirk: a few options take an optional commit as a separate word (`branch --contains [<commit>]`); they are marked as
// taking a value. Where the page's first sentence for an option only says which commands it is valid for (`stash`),
// the next sentence of the page is used.

const GLOBAL = [
  o("--version", "Prints the Git suite version that the git program came from."),
  o("-h --help", "Prints the synopsis and a list of the most commonly used commands."),
  o("-C", "Run as if git was started in <path> instead of the current working directory.", "value"),
  o("-c", "Pass a configuration parameter to the command.", "value"),
  o(
    "--config-env",
    "Like -c <name>=<value>, give configuration variable <name> a value, where <envvar> is the name of an environment variable from which to retrieve the value.",
    "value",
  ),
  o("--exec-path", "Path to wherever your core Git programs are installed.", "optional"),
  o("--html-path", "Print the path, without trailing slash, where Git's HTML documentation is installed and exit."),
  o("--man-path", "Print the manpath (see man(1)) for the man pages for this version of Git and exit."),
  o("--info-path", "Print the path where the Info files documenting this version of Git are installed and exit."),
  o("-p --paginate", "Pipe all output into less (or if set, $PAGER) if standard output is a terminal."),
  o("-P --no-pager", "Do not pipe Git output into a pager."),
  o("--git-dir", 'Set the path to the repository (".git" directory).', "value"),
  o("--work-tree", "Set the path to the working tree.", "value"),
  o("--namespace", "Set the Git namespace.", "value"),
  o("--bare", "Treat the repository as a bare repository."),
  o("--no-replace-objects", "Do not use replacement refs to replace Git objects."),
  o("--no-optional-locks", "Do not perform optional operations that require locks."),
  o("--literal-pathspecs", "Treat pathspecs literally (i.e. no globbing, no pathspec magic)."),
];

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

const LOG = [
  o("--follow", "Continue listing the history of a file beyond renames (works only for a single file)."),
  o("--decorate", "Print out the ref names of any commits that are shown.", "optional"),
  o("--no-decorate", "Print out the ref names of any commits that are shown."),
  o("--source", "Print out the ref name given on the command line by which each commit was reached."),
  o("-n --max-count", "Limit the output to the first <number> commits that would be shown.", "value"),
  o("--skip", "Skip <number> commits before starting to show the commit output.", "value"),
  o("--since --after", "Show commits more recent than <date>.", "value"),
  o("--until --before", "Show commits older than <date>.", "value"),
  o(
    "--author",
    "Limit the commits output to ones with author/committer header lines that match the <pattern> regular expression.",
    "value",
  ),
  o(
    "--committer",
    "Limit the commits output to ones with author/committer header lines that match the <pattern> regular expression.",
    "value",
  ),
  o(
    "--grep",
    "Limit the commits output to ones with a log message that matches the <pattern> regular expression.",
    "value",
  ),
  o(
    "--all-match",
    "Limit the commits output to ones that match all given --grep, instead of ones that match at least one.",
  ),
  o(
    "--invert-grep",
    "Limit the commits output to ones with a log message that do not match the <pattern> specified with --grep=<pattern>.",
  ),
  o("-i --regexp-ignore-case", "Match the regular expression limiting patterns without regard to letter case."),
  o(
    "-E --extended-regexp",
    "Consider the limiting patterns to be extended regular expressions instead of the default basic regular expressions.",
  ),
  o(
    "-F --fixed-strings",
    "Consider the limiting patterns to be fixed strings (don't interpret pattern as a regular expression).",
  ),
  o("-P --perl-regexp", "Consider the limiting patterns to be Perl-compatible regular expressions."),
  o("--merges", "Print only merge commits."),
  o("--no-merges", "Do not print commits with more than one parent."),
  o(
    "--first-parent",
    "When finding commits to include, follow only the first parent commit upon seeing a merge commit.",
  ),
  o(
    "--not",
    "Reverses the meaning of the ^ prefix (or lack thereof) for all following revision specifiers, up to the next --not.",
  ),
  o("--all", "Pretend as if all the refs in refs/, along with HEAD, are listed on the command line as <commit>."),
  o("--branches", "Pretend as if all the refs in refs/heads are listed on the command line as <commit>.", "optional"),
  o("--tags", "Pretend as if all the refs in refs/tags are listed on the command line as <commit>.", "optional"),
  o("--remotes", "Pretend as if all the refs in refs/remotes are listed on the command line as <commit>.", "optional"),
  o(
    "-g --walk-reflogs",
    "Instead of walking the commit ancestry chain, walk reflog entries from the most recent one to older ones.",
  ),
  o("--boundary", "Output excluded boundary commits."),
  o(
    "--date-order",
    "Show no parents before all of its children are shown, but otherwise show commits in the commit timestamp order.",
  ),
  o(
    "--author-date-order",
    "Show no parents before all of its children are shown, but otherwise show commits in the author timestamp order.",
  ),
  o(
    "--topo-order",
    "Show no parents before all of its children are shown, and avoid showing commits on multiple lines of history intermixed.",
  ),
  o("--reverse", "Output the commits chosen to be shown (see Commit Limiting section above) in reverse order."),
  o(
    "--pretty",
    "Pretty-print the contents of the commit logs in a given format, where <format> can be one of oneline, short, medium, full, fuller, reference, email, raw, format:<string> and tformat:<string>.",
    "optional",
  ),
  o(
    "--format",
    "Pretty-print the contents of the commit logs in a given format, where <format> can be one of oneline, short, medium, full, fuller, reference, email, raw, format:<string> and tformat:<string>.",
    "value",
  ),
  o(
    "--abbrev-commit",
    "Instead of showing the full 40-byte hexadecimal commit object name, show a prefix that names the object uniquely.",
  ),
  o("--no-abbrev-commit", "Show the full 40-byte hexadecimal commit object name."),
  o("--oneline", "This is a shorthand for --pretty=oneline --abbrev-commit used together."),
  o(
    "--show-signature",
    "Check the validity of a signed commit object by passing the signature to gpg --verify and show the output.",
  ),
  o("--relative-date", "Synonym for --date=relative."),
  o("--date", "Only takes effect for dates shown in human-readable format, such as when using --pretty.", "value"),
  o("--left-right", "Mark which side of a symmetric difference a commit is reachable from."),
  o("--graph", "Draw a text-based graphical representation of the commit history on the left hand side of the output."),
  o("-p -u --patch", "Generate patch (see Generating patch text with -p)."),
  o("-s --no-patch", "Suppress all output from the diff machinery."),
  o("--stat", "Generate a diffstat.", "optional"),
  o(
    "--shortstat",
    "Output only the last line of the --stat format containing total number of modified files, as well as number of added and deleted lines.",
  ),
  o(
    "--numstat",
    "Similar to --stat, but shows number of added and deleted lines in decimal notation and pathname without abbreviation, to make it more machine friendly.",
  ),
  o(
    "--summary",
    "Output a condensed summary of extended header information such as creations, renames and mode changes.",
  ),
  o("--name-only", "Show only the name of each changed file in the post-image tree."),
  o("--name-status", "Show only the name(s) and status of each changed file."),
  o(
    "--diff-filter",
    "Select only files that are Added (A), Copied (C), Deleted (D), Modified (M), Renamed (R), have their type changed (T), are Unmerged (U), are Unknown (X), or have had their pairing Broken (B).",
    "value paraphrased",
  ),
  o(
    "-S",
    "Look for differences that change the number of occurrences of the specified <string> (i.e. addition/deletion) in a file.",
    "value",
  ),
  o("-G", "Look for differences whose patch text contains added/removed lines that match <regex>.", "value"),
  o("-w --ignore-all-space", "Ignore whitespace when comparing lines."),
  o("--color", "Show colored diff.", "optional"),
  o("--no-color", "Turn off colored diff."),
];

const ADD = [
  o("-n --dry-run", "Don't actually add the file(s), just show if they exist and/or will be ignored."),
  o("-v --verbose", "Be verbose."),
  o("-f --force", "Allow adding otherwise ignored files."),
  o("--sparse", "Allow updating index entries outside of the sparse-checkout cone."),
  o("-i --interactive", "Add modified contents in the working tree interactively to the index."),
  o("-p --patch", "Interactively choose hunks of patch between the index and the work tree and add them to the index."),
  o("-e --edit", "Open the diff vs. the index in an editor and let the user edit it."),
  o("-u --update", "Update the index just where it already has an entry matching <pathspec>."),
  o(
    "-A --all --no-ignore-removal",
    "Update the index not only where the working tree has a file matching <pathspec> but also where the index already has an entry.",
  ),
  o(
    "--no-all --ignore-removal",
    "Update the index by adding new files that are unknown to the index and files modified in the working tree, but ignore files that have been removed from the working tree.",
  ),
  o("-N --intent-to-add", "Record only the fact that the path will be added later."),
  o("--refresh", "Don't add the file(s), but only refresh their stat() information in the index."),
  o(
    "--ignore-errors",
    "If some files could not be added because of errors indexing them, do not abort the operation, but continue adding the others.",
  ),
  o("--ignore-missing", "This option can only be used together with --dry-run."),
  o("--renormalize", 'Apply the "clean" process freshly to all tracked files to forcibly add them again to the index.'),
  o("--chmod", "Override the executable bit of the added files.", "value"),
  o("--pathspec-from-file", "Pathspec is passed in <file> instead of commandline args.", "value"),
];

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

const DIFF = [
  o("-p -u --patch", "Generate patch (see Generating patch text with -p)."),
  o("-s --no-patch", "Suppress all output from the diff machinery."),
  o("-U --unified", "Generate diffs with <n> lines of context.", "value"),
  o("--output", "Output to a specific file instead of stdout.", "value"),
  o("--raw", "Generate the diff in raw format."),
  o("--minimal", "Spend extra time to make sure the smallest possible diff is produced."),
  o("--patience", 'Generate a diff using the "patience diff" algorithm.'),
  o("--histogram", 'Generate a diff using the "histogram diff" algorithm.'),
  o("--stat", "Generate a diffstat.", "optional"),
  o(
    "--compact-summary",
    'Output a condensed summary of extended header information such as file creations or deletions ("new" or "gone", optionally +l if it\'s a symlink) and mode changes (+x or -x for adding or removing executable bit respectively) in diffstat.',
  ),
  o(
    "--numstat",
    "Similar to --stat, but shows number of added and deleted lines in decimal notation and pathname without abbreviation, to make it more machine friendly.",
  ),
  o(
    "--shortstat",
    "Output only the last line of the --stat format containing total number of modified files, as well as number of added and deleted lines.",
  ),
  o(
    "--summary",
    "Output a condensed summary of extended header information such as creations, renames and mode changes.",
  ),
  o("--name-only", "Show only the name of each changed file in the post-image tree."),
  o("--name-status", "Show only the name(s) and status of each changed file."),
  o(
    "-z",
    "When --raw, --numstat, --name-only or --name-status has been given, do not munge pathnames and use NULs as output field terminators.",
  ),
  o("--color", "Show colored diff.", "optional"),
  o("--no-color", "Turn off colored diff."),
  o("--word-diff", "By default, words are delimited by whitespace; see --word-diff-regex below.", "optional"),
  o(
    "--color-words",
    "Equivalent to --word-diff=color plus (if a regex was specified) --word-diff-regex=<regex>.",
    "optional",
  ),
  o("--check", "Warn if changes introduce conflict markers or whitespace errors."),
  o(
    "--full-index",
    'Instead of the first handful of characters, show the full pre- and post-image blob object names on the "index" line when generating patch format output.',
  ),
  o("--binary", "In addition to --full-index, output a binary diff that can be applied with git-apply."),
  o(
    "--abbrev",
    "Instead of showing the full 40-byte hexadecimal object name in diff-raw format output and diff-tree header lines, show the shortest prefix that is at least <n> hexdigits long that uniquely refers the object.",
    "optional",
  ),
  o("-M --find-renames", "Detect renames.", "optional"),
  o("-C --find-copies", "Detect copies as well as renames.", "optional"),
  o(
    "--diff-filter",
    "Select only files that are Added (A), Copied (C), Deleted (D), Modified (M), Renamed (R), have their type changed (T), are Unmerged (U), are Unknown (X), or have had their pairing Broken (B).",
    "value paraphrased",
  ),
  o(
    "-S",
    "Look for differences that change the number of occurrences of the specified <string> (i.e. addition/deletion) in a file.",
    "value",
  ),
  o("-G", "Look for differences whose patch text contains added/removed lines that match <regex>.", "value"),
  o("-O", "Control the order in which files appear in the output.", "value"),
  o("-R", "Swap two inputs; that is, show differences from index or on-disk file to tree contents."),
  o("-a --text", "Treat all files as text."),
  o("--ignore-cr-at-eol", "Ignore carriage-return at the end of line when doing a comparison."),
  o("--ignore-space-at-eol", "Ignore changes in whitespace at EOL."),
  o("-b --ignore-space-change", "Ignore changes in amount of whitespace."),
  o("-w --ignore-all-space", "Ignore whitespace when comparing lines."),
  o("--ignore-blank-lines", "Ignore changes whose lines are all blank."),
  o("--exit-code", "Make the program exit with codes similar to diff(1)."),
  o("--quiet", "Disable all output of the program."),
  o("--ext-diff", "Allow an external diff helper to be executed."),
  o("--no-ext-diff", "Disallow external diff drivers."),
  o(
    "--cached --staged",
    "This form is to view the changes you staged for the next commit relative to the named <commit>.",
  ),
];

const CLONE = [
  o(
    "-l --local",
    'When the repository to clone from is on a local machine, this flag bypasses the normal "Git aware" transport mechanism and clones the repository by making a copy of HEAD and everything under objects and refs directories.',
  ),
  o(
    "--no-hardlinks",
    "Force the cloning process from a repository on a local filesystem to copy the files under the .git/objects directory instead of using hardlinks.",
  ),
  o(
    "-s --shared",
    "When the repository to clone is on the local machine, instead of using hard links, automatically setup .git/objects/info/alternates to share the objects with the source repository.",
  ),
  o(
    "--reference --reference-if-able",
    "If the reference <repository> is on the local machine, automatically setup .git/objects/info/alternates to obtain objects from the reference <repository>.",
    "value",
  ),
  o(
    "--dissociate",
    "Borrow the objects from reference repositories specified with the --reference options only to reduce network transfer, and stop borrowing from them after a clone is made by making necessary local copies of borrowed objects.",
  ),
  o("-q --quiet", "Operate quietly."),
  o("-v --verbose", "Run verbosely."),
  o(
    "--progress",
    "Report progress status on the standard error stream by default when attached to a terminal, unless --quiet is specified.",
  ),
  o("-n --no-checkout", "Do not checkout HEAD after the clone is complete."),
  o("--bare", "Make a bare Git repository."),
  o("--sparse", "Employ a sparse-checkout, with only files in the toplevel directory initially being present."),
  o(
    "--filter",
    "Use the partial clone feature and request that the server sends a subset of reachable objects according to a given object filter.",
    "value",
  ),
  o("--mirror", "Set up a mirror of the source repository."),
  o(
    "-o --origin",
    "Instead of using the remote name origin to keep track of the upstream repository, use <name>.",
    "value",
  ),
  o(
    "-b --branch",
    "Point the newly created HEAD to <name> branch instead of the branch pointed to by the cloned repository's HEAD.",
    "value",
  ),
  o(
    "-u --upload-pack",
    "Specify a non-default path for the command run on the other end when the repository to clone from is accessed via ssh.",
    "value",
  ),
  o(
    "--template",
    'Specify the directory from which templates will be used; (See the "TEMPLATE DIRECTORY" section of git-init[1].)',
    "value",
  ),
  o(
    "-c --config",
    "Set a configuration variable in the newly-created repository; this takes effect immediately after the repository is initialized, but before the remote history is fetched or any files checked out.",
    "value",
  ),
  o("--depth", "Create a shallow clone with a history truncated to the specified number of commits.", "value"),
  o("--shallow-since", "Create a shallow clone with a history after the specified time.", "value"),
  o(
    "--shallow-exclude",
    "Create a shallow clone with a history, excluding commits reachable from a specified remote branch or tag.",
    "value",
  ),
  o(
    "--single-branch",
    "Clone only the history leading to the tip of a single branch, either specified by the --branch option or the primary branch remote's HEAD points at.",
  ),
  o(
    "--no-single-branch",
    "Clone only the history leading to the tip of a single branch, either specified by the --branch option or the primary branch remote's HEAD points at.",
  ),
  o("--no-tags", "Control whether or not tags will be cloned."),
  o(
    "--recurse-submodules",
    "After the clone is created, initialize and clone submodules within based on the provided <pathspec>.",
    "optional",
  ),
  o("--shallow-submodules", "All submodules which are cloned will be shallow with a depth of 1."),
  o(
    "--remote-submodules",
    "All submodules which are cloned will use the status of the submodule's remote-tracking branch to update the submodule, rather than the superproject's recorded SHA-1.",
  ),
  o(
    "--separate-git-dir",
    "Instead of placing the cloned repository where it is supposed to be, place the cloned repository at the specified directory, then make a filesystem-agnostic Git symbolic link to there.",
    "value",
  ),
  o("-j --jobs", "The number of submodules fetched at the same time.", "value"),
];

const PUSH = [
  o("--all --branches", "Push all branches (i.e. refs under refs/heads/); cannot be used with other <refspec>."),
  o("--prune", "Remove remote branches that don't have a local counterpart."),
  o(
    "--mirror",
    "Instead of naming each ref to push, specifies that all refs under refs/ (which includes but is not limited to refs/heads/, refs/remotes/, and refs/tags/) be mirrored to the remote repository.",
  ),
  o("-n --dry-run", "Do everything except actually send the updates."),
  o("--porcelain", "Produce machine-readable output."),
  o("-d --delete", "All listed refs are deleted from the remote repository."),
  o("--tags", "All refs under refs/tags are pushed, in addition to refspecs explicitly listed on the command line."),
  o(
    "--follow-tags",
    "Push all the refs that would be pushed without this option, and also push annotated tags in refs/tags that are missing from the remote but are pointing at commit-ish that are reachable from the refs being pushed.",
  ),
  o(
    "--signed --no-signed",
    "GPG-sign the push request to update refs on the receiving side, to allow it to be checked by the hooks and/or be logged.",
    "optional",
  ),
  o("--atomic --no-atomic", "Use an atomic transaction on the remote side if available."),
  o(
    "-o --push-option",
    "Transmit the given string to the server, which passes them to the pre-receive as well as the post-receive hook.",
    "value",
  ),
  o("--receive-pack --exec", "Path to the git-receive-pack program on the remote end.", "value"),
  o(
    "--force-with-lease",
    "Usually, git push refuses to update a remote ref that is not an ancestor of the local ref used to overwrite it.",
    "optional",
  ),
  o(
    "--no-force-with-lease",
    "Usually, git push refuses to update a remote ref that is not an ancestor of the local ref used to overwrite it.",
  ),
  o(
    "-f --force",
    "Usually, git push will refuse to update a branch that is not an ancestor of the commit being pushed.",
  ),
  o(
    "--force-if-includes --no-force-if-includes",
    "Force an update only if the tip of the remote-tracking ref has been integrated locally.",
  ),
  o("--repo", "This option is equivalent to the <repository> argument.", "value"),
  o(
    "-u --set-upstream",
    "For every branch that is up to date or successfully pushed, add upstream (tracking) reference, used by argument-less git-pull[1] and other commands.",
  ),
  o("--thin --no-thin", "These options are passed to git-send-pack[1]."),
  o("-q --quiet", "Suppress all output, including the listing of updated refs, unless an error occurs."),
  o("-v --verbose", "Run verbosely."),
  o(
    "--progress",
    "Progress status is reported on the standard error stream by default when it is attached to a terminal, unless -q is specified.",
  ),
  o(
    "--recurse-submodules",
    "May be used to make sure all submodule commits used by the revisions to be pushed are available on a remote-tracking branch.",
    "value",
  ),
  o(
    "--no-recurse-submodules",
    "May be used to make sure all submodule commits used by the revisions to be pushed are available on a remote-tracking branch.",
  ),
  o("--verify --no-verify", "Toggle the pre-push hook (see githooks[5])."),
  o("-4 --ipv4", "Use IPv4 addresses only, ignoring IPv6 addresses."),
  o("-6 --ipv6", "Use IPv6 addresses only, ignoring IPv4 addresses."),
];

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

const BRANCH = [
  o("-d --delete", "Delete a branch."),
  o("-D", "Shortcut for --delete --force."),
  o("--create-reflog", "Create the branch's reflog."),
  o("-f --force", "Reset <branch-name> to <start-point>, even if <branch-name> exists already."),
  o("-m --move", "Move/rename a branch, together with its config and reflog."),
  o("-M", "Shortcut for --move --force."),
  o("-c --copy", "Copy a branch, together with its config and reflog."),
  o("-C", "Shortcut for --copy --force."),
  o("--color", "Color branches to highlight current, local, and remote-tracking branches.", "optional"),
  o("--no-color", "Turn off branch colors, even when the configuration file gives the default to color output."),
  o("-i --ignore-case", "Sorting and filtering branches are case insensitive."),
  o("--omit-empty", "Do not print a newline after formatted refs where the format expands to the empty string."),
  o("--column", "Display branch listing in columns.", "optional"),
  o("--no-column", "Display branch listing in columns."),
  o("--sort", "Sort based on <key>.", "value"),
  o("-r --remotes", "List or delete (if used with -d) the remote-tracking branches."),
  o("-a --all", "List both remote-tracking branches and local branches."),
  o("-l --list", "List branches."),
  o("--show-current", "Print the name of the current branch."),
  o(
    "-v --verbose",
    "When in list mode, show sha1 and commit subject line for each head, along with relationship to upstream branch (if any).",
  ),
  o("-q --quiet", "Be more quiet when creating or deleting a branch, suppressing non-error messages."),
  o(
    "--abbrev",
    "In the verbose listing that show the commit object name, show the shortest prefix that is at least <n> hexdigits long that uniquely refers the object.",
    "value",
  ),
  o("--no-abbrev", "Display the full sha1s in the output listing rather than abbreviating them."),
  o(
    "-t --track",
    'When creating a new branch, set up branch.<name>.remote and branch.<name>.merge configuration entries to set "upstream" tracking configuration for the new branch.',
    "optional",
  ),
  o(
    "--no-track",
    'Do not set up "upstream" configuration, even if the branch.autoSetupMerge configuration variable is set.',
  ),
  o(
    "-u --set-upstream-to",
    "Set up <branch-name>'s tracking information so <upstream> is considered <branch-name>'s upstream branch.",
    "value",
  ),
  o("--unset-upstream", "Remove the upstream information for <branch-name>."),
  o(
    "--edit-description",
    "Open an editor and edit the text to explain what the branch is for, to be used by various other commands (e.g. format-patch, request-pull, and merge (if enabled)).",
  ),
  o("--contains", "Only list branches which contain <commit> (HEAD if not specified).", "value"),
  o("--no-contains", "Only list branches which don't contain <commit> (HEAD if not specified).", "value"),
  o("--merged", "Only list branches whose tips are reachable from <commit> (HEAD if not specified).", "value"),
  o("--no-merged", "Only list branches whose tips are not reachable from <commit> (HEAD if not specified).", "value"),
  o("--points-at", "Only list branches of <object>.", "value"),
  o(
    "--format",
    "A string that interpolates %(fieldname) from a branch ref being shown and the object it points at.",
    "value",
  ),
];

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

const TAG = [
  o("-a --annotate", "Make an unsigned, annotated tag object"),
  o("-s --sign", "Make a cryptographically signed tag, using the default signing key."),
  o("--no-sign", "Override tag.gpgSign configuration variable that is set to force each and every tag to be signed."),
  o("-u --local-user", "Make a cryptographically signed tag using the given key.", "value"),
  o("-f --force", "Replace an existing tag with the given name (instead of failing)"),
  o("-d --delete", "Delete existing tags with the given names."),
  o("-v --verify", "Verify the cryptographic signature of the given tags."),
  o("-n", "<num> specifies how many lines from the annotation, if any, are printed when using -l.", "value"),
  o("-l --list", "List tags."),
  o("--sort", "Sort based on the key given.", "value"),
  o("--color", "Respect any colors specified in the --format option.", "optional"),
  o("-i --ignore-case", "Sorting and filtering tags are case insensitive."),
  o("--omit-empty", "Do not print a newline after formatted refs where the format expands to the empty string."),
  o("--column", "Display tag listing in columns.", "optional"),
  o("--no-column", "Display tag listing in columns."),
  o("--contains", "Only list tags which contain <commit> (HEAD if not specified).", "value"),
  o("--no-contains", "Only list tags which don't contain <commit> (HEAD if not specified).", "value"),
  o("--merged", "Only list tags whose commits are reachable from <commit> (HEAD if not specified).", "value"),
  o("--no-merged", "Only list tags whose commits are not reachable from <commit> (HEAD if not specified).", "value"),
  o("--points-at", "Only list tags of <object> (HEAD if not specified).", "value"),
  o("-m --message", "Use <msg> (instead of prompting).", "value"),
  o("-F --file", "Take the tag message from <file>.", "value"),
  o("--trailer", "Specify a (<token>, <value>) pair that should be applied as a trailer.", "value"),
  o("-e --edit", "Let further edit the message taken from file with -F and command line with -m."),
  o("--cleanup", "Set how the tag message is cleaned up.", "value"),
  o("--create-reflog", "Create a reflog for the tag."),
  o(
    "--format",
    "A string that interpolates %(fieldname) from a tag ref being shown and the object it points at.",
    "value",
  ),
];

const base = "https://git-scm.com/docs/git-";
const names = [
  "commit",
  "log",
  "add",
  "status",
  "diff",
  "clone",
  "push",
  "pull",
  "branch",
  "checkout",
  "switch",
  "restore",
  "reset",
  "stash",
  "merge",
  "rebase",
  "tag",
];

export default tool("git", "https://git-scm.com/docs/git", GLOBAL, {
  sub: {
    commit: COMMIT,
    log: LOG,
    add: ADD,
    status: STATUS,
    diff: DIFF,
    clone: CLONE,
    push: PUSH,
    pull: PULL,
    branch: BRANCH,
    checkout: CHECKOUT,
    switch: SWITCH,
    restore: RESTORE,
    reset: RESET,
    stash: STASH,
    "stash push": STASH,
    "stash pop": STASH,
    "stash apply": STASH,
    "stash show": STASH,
    merge: MERGE,
    rebase: REBASE,
    tag: TAG,
  },
  subUrl: Object.fromEntries(
    names.flatMap((n) =>
      n === "stash"
        ? ["stash", "stash push", "stash pop", "stash apply", "stash show"].map((k) => [k, base + "stash"])
        : [[n, base + n]],
    ),
  ),
});
