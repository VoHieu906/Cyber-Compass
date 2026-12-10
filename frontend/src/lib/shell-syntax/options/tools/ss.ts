import { o, tool } from "../types";

// https://man7.org/linux/man-pages/man8/ss.8.html (read 2026-12-09)
// `ss -tulpn` is a cluster of short options; -N, -f, -A, -D, -F take a value.

export default tool("man ss", "https://man7.org/linux/man-pages/man8/ss.8.html", [
  o("-h --help", "Show summary of options."),
  o("-V --version", "Output version information."),
  o("-H --no-header", "Suppress header line."),
  o("-Q --no-queues", "Suppress sending and receiving queue columns."),
  o("-O --oneline", "Print each socket's data on a single line."),
  o("-n --numeric", "Do not try to resolve service names."),
  o("-r --resolve", "Try to resolve numeric address/ports."),
  o("-a --all", "Display both listening and non-listening (for TCP this means established connections) sockets."),
  o("-l --listening", "Display only listening sockets (these are omitted by default)."),
  o("-o --options", "Show timer information."),
  o("-e --extended", "Show detailed socket information."),
  o("-m --memory", "Show socket memory usage."),
  o("-p --processes", "Show processes using sockets."),
  o("-T --threads", "Show threads using sockets."),
  o("-i --info", "Show internal TCP information."),
  o("-s --summary", "Print summary statistics."),
  o("-E --events", "Continually display sockets as they are destroyed"),
  o("-Z --context", "As the -p option but also shows process security context."),
  o("-N --net", "Switch to the specified network namespace name.", "value"),
  o("-4 --ipv4", "Display only IP version 4 sockets (alias for -f inet)."),
  o("-6 --ipv6", "Display only IP version 6 sockets (alias for -f inet6)."),
  o("-0 --packet", "Display PACKET sockets (alias for -f link)."),
  o("-t --tcp", "Display TCP sockets."),
  o("-u --udp", "Display UDP sockets."),
  o("-w --raw", "Display RAW sockets."),
  o("-x --unix", "Display Unix domain sockets (alias for -f unix)."),
  o("-S --sctp", "Display SCTP sockets."),
  o("-f --family", "Display sockets of type FAMILY.", "value"),
  o("-A --query --socket", "List of socket tables to dump, separated by commas.", "value"),
  o("-F --filter", "Read filter information from FILE.", "value"),
]);
