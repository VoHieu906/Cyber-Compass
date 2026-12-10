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

// One file per command in subs/git/, loaded when a block uses that command.
const COMMIT = () => import("../subs/git/commit");
const LOG = () => import("../subs/git/log");
const ADD = () => import("../subs/git/add");
const STATUS = () => import("../subs/git/status");
const DIFF = () => import("../subs/git/diff");
const CLONE = () => import("../subs/git/clone");
const PUSH = () => import("../subs/git/push");
const PULL = () => import("../subs/git/pull");
const BRANCH = () => import("../subs/git/branch");
const CHECKOUT = () => import("../subs/git/checkout");
const SWITCH = () => import("../subs/git/switch");
const RESTORE = () => import("../subs/git/restore");
const RESET = () => import("../subs/git/reset");
const STASH = () => import("../subs/git/stash");
const MERGE = () => import("../subs/git/merge");
const REBASE = () => import("../subs/git/rebase");
const TAG = () => import("../subs/git/tag");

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
  subFiles: {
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
