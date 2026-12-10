import { o } from "../../types";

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

export default PUSH;
