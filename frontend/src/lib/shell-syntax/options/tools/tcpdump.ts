import { o, tool } from "../types";

// https://www.tcpdump.org/manpages/tcpdump.1.html (read 2026-12-09)
// -c, -i, -r, -w, -s, -F, -B, -C, -G, -W, -Q, -T, -j, -m, -M, -V take a value. Repeated forms (-vv, -tt, -xx) are
// not listed: the page gives them their own rows, the parser reads them as repeated single letters.

export default tool("man tcpdump", "https://www.tcpdump.org/manpages/tcpdump.1.html", [
  o("-A", "Print each packet (minus its link level header) in ASCII."),
  o(
    "-B --buffer-size",
    "Set the operating system capture buffer size to buffer_size, in units of KiB (1024 bytes).",
    "value",
  ),
  o("-c", "Exit after receiving or reading count packets.", "value"),
  o(
    "-C",
    "Before writing a raw packet to a savefile, check whether the file is currently larger than file_size and, if so, close the current savefile and open a new one.",
    "value",
  ),
  o("-d", "Dump the compiled packet-matching code in a human readable form to standard output and stop."),
  o(
    "-D --list-interfaces",
    "Print the list of libpcap devices (regular and pseudo network interfaces, 802.11/Bluetooth/USB monitors, DAG/D-Bus/netfilter/RDMA/SNF devices etc.) available for tcpdump use.",
  ),
  o("-e", "Print the link-level header on each dump line."),
  o("-F", "Use file as input for the filter expression.", "value"),
  o("-G", "If specified, rotates the dump file specified with the -w option every rotate_seconds seconds.", "value"),
  o("-h --help", "Print the tcpdump and libpcap version strings, print a usage message, and exit."),
  o(
    "-i --interface",
    "Listen, report the list of link-layer types, report the list of time stamp types, or report the results of compiling a filter expression on interface.",
    "value",
  ),
  o(
    "-I --monitor-mode",
    'Put the interface in "monitor mode"; this is supported only on IEEE 802.11 Wi-Fi interfaces, and supported only on some operating systems.',
  ),
  o("-j --time-stamp-type", "Set the time stamp type for the capture to tstamp_type.", "value"),
  o("-K --dont-verify-checksums", "Don't attempt to verify IP, TCP, or UDP checksums."),
  o("-l", "Make stdout line buffered."),
  o("-L --list-data-link-types", "List the known data link types for the interface, in the specified mode, and exit."),
  o("-n", "Don't convert addresses (i.e., host addresses, port numbers, etc.) to names."),
  o("-N", "Don't print domain name qualification of host names."),
  o("-p --no-promiscuous-mode", "Don't put the interface into promiscuous mode."),
  o("-Q --direction", "Choose send/receive direction direction for which packets should be captured.", "value"),
  o("-q", "Quick output."),
  o(
    "-r",
    "Read packets from file (which was created with the -w option or by other tools that write pcap or pcapng files).",
    "value",
  ),
  o("-S --absolute-tcp-sequence-numbers", "Print absolute, rather than relative, TCP sequence numbers."),
  o(
    "-s --snapshot-length",
    "Snarf snaplen bytes of data from each packet rather than the default of 262144 bytes.",
    "value",
  ),
  o("-t", "Don't print a timestamp on each dump line."),
  o(
    "-U --packet-buffered",
    "If the -w option is not specified, or if it is specified but the --print flag is also specified, make the printed packet output ``packet-buffered''; i.e., as the description of the contents of each packet is printed, it will be written to the standard output, rather than, when not writing to a terminal, being written only when the output buffer fills.",
  ),
  o("-v", "When parsing and printing, produce (slightly more) verbose output."),
  o("-V", "Read a list of filenames from file.", "value"),
  o("-w", "Write the raw packets to file rather than parsing and printing them out.", "value"),
  o(
    "-W",
    "Used in conjunction with the -C option, this will limit the number of files created to the specified number, and begin overwriting files from the beginning, thus creating a 'rotating' buffer.",
    "value",
  ),
  o(
    "-x",
    "When parsing and printing, in addition to printing the headers of each packet, print the data of each packet (minus its link level header) in hex.",
  ),
  o(
    "-X",
    "When parsing and printing, in addition to printing the headers of each packet, print the data of each packet (minus its link level header) in hex and ASCII.",
  ),
]);
