import { o } from "../../types";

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

export default CLONE;
