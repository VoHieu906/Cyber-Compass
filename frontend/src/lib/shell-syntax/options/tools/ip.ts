import { o, tool } from "../types";

// https://man7.org/linux/man-pages/man8/ip.8.html (iputils/iproute2 man page, read 2026-12-09)
// Options of `ip` come before the object (`ip -br addr show`); the page writes them as single-dash words
// (-brief, -details), and gives abbreviations such as -br. The tokenizer keeps `-br` as one word, so both
// spellings are listed whole. Options of the objects (addr, link, route) are not in this file.

export default tool("man ip", "https://man7.org/linux/man-pages/man8/ip.8.html", [
  o("-V -Version", "Print the version of the ip utility and exit."),
  o("-h -human -human-readable", "output statistics with human readable values followed by suffix."),
  o("-b -batch", "Read commands from provided file or standard input and invoke them.", "value"),
  o("-s -stats -statistics", "Output more information."),
  o("-d -details", "Output more detailed information."),
  o(
    "-l -loops",
    "Specify maximum number of loops the 'ip address flush' logic will attempt before giving up.",
    "value",
  ),
  o("-f -family", "Specifies the protocol family to use.", "value"),
  o("-4", "shortcut for -family inet."),
  o("-6", "shortcut for -family inet6."),
  o("-B", "shortcut for -family bridge."),
  o("-M", "shortcut for -family mpls."),
  o("-0", "shortcut for -family link."),
  o("-o -oneline", "output each record on a single line, replacing line feeds with the '\\' character."),
  o("-r -resolve", "use the system's name resolver to print DNS names instead of host addresses."),
  o("-n -netns", "switches ip to the specified network namespace NETNS.", "value"),
  o(
    "-N -Numeric",
    "Print the number of protocol, scope, dsfield, etc directly instead of converting it to human readable name.",
  ),
  o("-a -all", "executes specified command over all objects, it depends if command supports this option."),
  o("-c -color", "Configure color output.", "optional"),
  o("-t -timestamp", "display current time when using monitor option."),
  o("-br -brief", "Print only basic information in a tabular format for better readability."),
  o("-j -json", "Output results in JavaScript Object Notation (JSON)."),
  o("-p -pretty", "The default JSON format is compact and more efficient to parse but hard for most users to read."),
]);
