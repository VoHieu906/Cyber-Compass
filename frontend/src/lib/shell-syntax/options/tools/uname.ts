import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/coreutils/uname.1.en.html (coreutils, read 2026-12-09)
export default tool("man uname", "https://manpages.debian.org/bookworm/coreutils/uname.1.en.html", [
  o("-a --all", "Print all information, in the following order, except omit -p and -i if unknown:"),
  o("-s --kernel-name", "Print the kernel name."),
  o("-n --nodename", "Print the network node hostname."),
  o("-r --kernel-release", "Print the kernel release."),
  o("-v --kernel-version", "Print the kernel version."),
  o("-m --machine", "Print the machine hardware name."),
  o("-p --processor", "Print the processor type (non-portable)."),
  o("-i --hardware-platform", "Print the hardware platform (non-portable)."),
  o("-o --operating-system", "Print the operating system."),
]);
