import { o, tool } from "../types";

// https://nmap.org/book/man-briefoptions.html and the port-scanning, port-specification and output pages (read 2026-12-09).
// nmap's multi-letter options (-sS, -Pn, -oN) are listed whole; the lookup tries the whole word before it splits letters.
// -oN, -oX, -oG and -iL need a space before the file (the page says so).
export default tool("man nmap", "https://nmap.org/book/man-briefoptions.html", [
  o("-sS", "SYN scan is the default and most popular scan option for good reasons."),
  o("-sT", "TCP connect scan is the default TCP scan type when SYN scan is not an option."),
  o("-sU", "UDP scan is activated with the -sU option."),
  o("-sV", "Probe open ports to determine service/version info."),
  o("-sn", "Ping scan: disable port scan."),
  o("-sC", "Equivalent to --script=default."),
  o("-p", "This option specifies which ports you want to scan and overrides the default (-p- scans ports from 1 through 65535).", "value"),
  o("-F", "Fast mode: scan fewer ports than the default scan."),
  o("-A", "Enable OS detection, version detection, script scanning, and traceroute."),
  o("-O", "Enable OS detection."),
  o("-Pn", "Treat all hosts as online: skip host discovery."),
  o("-n", "Never do DNS resolution."),
  o("-v", "Increase verbosity level (use -vv or more for greater effect)."),
  o("-T", "Set timing template (0 to 5, higher is faster).", "value"),
  o("-oN", "Requests that normal output be directed to the given filename.", "value"),
  o("-oX", "Requests that XML output be directed to the given filename.", "value"),
  o("-oG", "Requests that grepable output be directed to the given filename (a deprecated format).", "value"),
  o("-iL", "Input from list of hosts/networks.", "value"),
  o("--top-ports", "Scans the n highest-ratio ports found in the nmap-services file after excluding all ports specified by --exclude-ports.", "value"),
  o("--open", "Only show open (or possibly open) ports."),
]);
