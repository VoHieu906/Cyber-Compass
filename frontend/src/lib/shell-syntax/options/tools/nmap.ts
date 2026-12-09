import { o, tool } from "../types";

// https://nmap.org/book/man-briefoptions.html (Nmap 7.99SVN) and the pages in `also` (read 2026-12-09).
// nmap's multi-letter options (-sS, -Pn, -oN) are listed whole; the lookup tries the whole word before it splits letters.
// -oN, -oX, -oG and -iL need a space before the file; the page writes `-oN <filespec>`. -p- is -p with the value "-".
export default tool(
  "man nmap",
  "https://nmap.org/book/man-briefoptions.html",
  [
    o("-sS", "SYN scan is the default and most popular scan option for good reasons."),
    o("-sT", "TCP connect scan is the default TCP scan type when SYN scan is not an option."),
    o("-sU", "UDP scan is activated with the -sU option."),
    o("-sV", "Probe open ports to determine service/version info"),
    o("-sn", "Ping Scan - disable port scan"),
    o("-sC", "equivalent to --script=default"),
    o("-p", "This option specifies which ports you want to scan and overrides the default.", "value"),
    o("-F", "Specifies that you wish to scan fewer ports than the default."),
    o("-A", "Enable OS detection, version detection, script scanning, and traceroute"),
    o("-O", "Enable OS detection"),
    o("-Pn", "Treat all hosts as online -- skip host discovery"),
    o("-n", "Tells Nmap to never do reverse DNS resolution on the active IP addresses it finds."),
    o("-v", "Increase verbosity level (use -vv or more for greater effect)"),
    o("-T", "Set timing template (higher is faster)", "value"),
    o("-oN", "Requests that normal output be directed to the given filename.", "value"),
    o("-oX", "Requests that XML output be directed to the given filename.", "value"),
    o("-oG", "This output format is covered last because it is deprecated.", "value"),
    o("-iL", "Input from list of hosts/networks", "value"),
    o(
      "--top-ports",
      "Scans the <n> highest-ratio ports found in nmap-services file after excluding all ports specified by --exclude-ports.",
      "value",
    ),
    o("--open", "Only show open (or possibly open) ports"),
  ],
  {
    also: [
      "https://nmap.org/book/man-port-scanning-techniques.html",
      "https://nmap.org/book/man-port-specification.html",
      "https://nmap.org/book/man-output.html",
      "https://nmap.org/book/man-target-specification.html",
    ],
  },
);
