import { o, tool } from "../types";

// https://man7.org/linux/man-pages/man1/journalctl.1.html (man-pages page of systemd, read 2026-12-09)
// The page writes value options with "=" (--unit=UNIT, --priority=); a separate word works too.
// "-S, --since=, -U, --until=" share one sentence on the page; both pairs get it.
export default tool("man journalctl", "https://man7.org/linux/man-pages/man1/journalctl.1.html", [
  o("--system", "Show messages from system services and the kernel (with --system)."),
  o("--user", "Show messages from service of current user (with --user)."),
  o("-M --machine", "Show messages from a running, local container.", "value"),
  o("-m --merge", "Show entries interleaved from all available journals, including remote ones."),
  o("-D --directory", "Takes a directory path as argument.", "value"),
  o(
    "-S --since",
    "Start showing entries on or newer than the specified date, or on or older than the specified date, respectively.",
    "value",
  ),
  o(
    "-U --until",
    "Start showing entries on or newer than the specified date, or on or older than the specified date, respectively.",
    "value",
  ),
  o("-c --cursor", "Start showing entries from the location in the journal specified by the passed cursor.", "value"),
  o("-b --boot", "Show messages from a specific boot.", "optional"),
  o(
    "-u --unit",
    "Show messages for the specified systemd unit UNIT (such as a service unit), or for any of the units matched by PATTERN.",
    "value",
  ),
  o("--user-unit", "Show messages for the specified user session unit.", "value"),
  o("-t --identifier", "Show messages for the specified syslog identifier SYSLOG_IDENTIFIER.", "value"),
  o("-T --exclude-identifier", "Exclude messages for the specified syslog identifier SYSLOG_IDENTIFIER.", "value"),
  o("-p --priority", "Filter output by message priorities or priority ranges.", "value"),
  o("--facility", "Filter output by syslog facility.", "value"),
  o(
    "-g --grep",
    "Filter output to entries where the MESSAGE= field matches the specified regular expression.",
    "value",
  ),
  o("-k --dmesg", "Show only kernel messages."),
  o("-o --output", "Controls the formatting of the journal entries that are shown.", "value"),
  o("-n --lines", "Show the most recent journal events and limit the number of events shown.", "value"),
  o("-r --reverse", "Reverse output so that the newest entries are displayed first."),
  o("--utc", "Express time in Coordinated Universal Time (UTC)."),
  o("-x --catalog", "Augment log lines with explanation texts from the message catalog."),
  o("-W --no-hostname", "Do not show the hostname field of log messages."),
  o("-a --all", "Show all fields in full, even if they include unprintable characters or are very long."),
  o(
    "-f --follow",
    "Show only the most recent journal entries, and continuously print new entries as they are appended to the journal, until Ctrl-C is hit (or the tool is otherwise terminated).",
  ),
  o("--no-tail", "Show all stored output lines, even in follow mode."),
  o(
    "-q --quiet",
    'Suppresses all informational messages (i.e. "-- Journal begins at ...", "-- Reboot --"), any warning messages regarding inaccessible system journals when run as a normal user.',
  ),
  o("--no-pager", "Do not pipe output into a pager."),
  o("-e --pager-end", "Immediately jump to the end of the journal inside the implied pager tool."),
  o(
    "--list-boots",
    "Show a tabular list of boot numbers (relative to the current boot), their IDs, and the timestamps of the first and last message pertaining to the boot.",
  ),
  o("--disk-usage", "Shows the current disk usage of all journal files."),
]);
