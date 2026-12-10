import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/mount/mount.8.en.html (util-linux, read 2026-12-09)
// Only the COMMAND-LINE OPTIONS section; the -o mount options are not listed.
export default tool("man mount", "https://manpages.debian.org/bookworm/mount/mount.8.en.html", [
  o(
    "-a --all",
    "Mount all filesystems (of the given types) mentioned in fstab (except for those whose line contains the noauto keyword).",
  ),
  o("-B --bind", "Remount a subtree somewhere else (so that its contents are available in both places)."),
  o("-c --no-canonicalize", "Don't canonicalize paths."),
  o("-F --fork", "(Used in conjunction with -a.) Fork off a new incarnation of mount for each device."),
  o(
    "-f --fake",
    'Causes everything to be done except for the actual system call; if it\'s not obvious, this "fakes" mounting the filesystem.',
  ),
  o("-i --internal-only", "Don't call the /sbin/mount.filesystem helper even if it exists."),
  o("-L --label", "Mount the partition that has the specified label.", "value"),
  o("-l --show-labels", "Add the labels in the mount output."),
  o("-M --move", "Move a subtree to some other place."),
  o("-m", "Allow to make a target directory (mountpoint) if it does not exist yet."),
  o("--mkdir", "Allow to make a target directory (mountpoint) if it does not exist yet.", "optional"),
  o("-n --no-mtab", "Mount without writing in /etc/mtab."),
  o("-N --namespace", "Perform the mount operation in the mount namespace specified by ns.", "value"),
  o("-O --test-opts", "Limit the set of filesystems to which the -a option applies.", "value"),
  o("-o --options", "Use the specified mount options.", "value"),
  o(
    "-R --rbind",
    "Remount a subtree and all possible submounts somewhere else (so that its contents are available in both places).",
  ),
  o("-r --read-only", "Mount the filesystem read-only."),
  o(
    "--source",
    "If only one argument for the mount command is given, then the argument might be interpreted as the target (mountpoint) or source (device).",
    "value",
  ),
  o(
    "--target",
    "If only one argument for the mount command is given, then the argument might be interpreted as the target (mountpoint) or source (device).",
    "value",
  ),
  o("-T --fstab", "Specifies an alternative fstab file.", "value"),
  o("-t --types", "The argument following the -t is used to indicate the filesystem type.", "value"),
  o("-U --uuid", "Mount the partition that has the specified uuid.", "value"),
  o("-v --verbose", "Verbose mode."),
  o("-w --rw --read-write", "Mount the filesystem read/write."),
]);
