import { o } from "../../types";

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

export default BRANCH;
