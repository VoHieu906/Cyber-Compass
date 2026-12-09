import { o, tool } from "../types";

// https://man7.org/linux/man-pages/man1/systemctl.1.html (man-pages page of systemd, read 2026-12-09)
// The page writes value options with "=" (--type=, --state=); a separate word works too.
// Options that only matter for list-units are under that key; the rest are global to the tool.
export default tool(
  "man systemctl",
  "https://man7.org/linux/man-pages/man1/systemctl.1.html",
  [
    o("-t --type", "The argument is a comma-separated list of unit types such as service and socket.", "value"),
    o(
      "-p --property",
      "When showing unit/job/manager properties with the show command, limit display to properties specified in the argument.",
      "value",
    ),
    o(
      "-a --all",
      "When listing units with list-units, also show inactive units and units which are following other units.",
    ),
    o(
      "-l --full",
      "Do not ellipsize unit names, process tree entries, journal output, or truncate unit descriptions in the output of status, list-units, list-jobs, and list-timers.",
    ),
    o("--value", 'When printing properties with show, only print the value, and skip the property name and "=".'),
    o(
      "-q --quiet",
      "Suppress printing of the results of various commands and also the hints about truncated log lines.",
    ),
    o("-v --verbose", "Display unit log output while executing unit operations."),
    o("--no-block", "Do not synchronously wait for the requested operation to finish."),
    o("--wait", "When used with start or restart, synchronously wait for started units to terminate again."),
    o("--user", "Talk to the service manager of the calling user, rather than the service manager of the system."),
    o("--system", "Talk to the service manager of the system."),
    o("--failed", "List units in failed state."),
    o(
      "--now",
      "When used with enable, disable, mask, or reenable, also start/stop/try-restart the units after the specified unit file operations succeed.",
    ),
    o(
      "--runtime",
      "When used with enable, disable, edit, (and related commands), make changes only temporarily, so that they are lost on the next reboot.",
    ),
    o("-f --force", "When used with enable, overwrite any existing conflicting symlinks."),
    o("-s --signal", "When used with kill, choose which signal to send to selected processes.", "value"),
    o(
      "-n --lines",
      "When used with status, controls the number of journal lines to show, counting from the most recent ones.",
      "value",
    ),
    o("-o --output", "When used with status, controls the formatting of the journal entries that are shown.", "value"),
    o("-H --host", "Execute the operation remotely.", "value"),
    o("-M --machine", "Execute operation on a local container.", "value"),
    o("--no-ask-password", "Do not query the user for authentication for privileged operations."),
    o("--no-pager", "Do not pipe output into a pager."),
  ],
  {
    sub: {
      "list-units": [
        o("--state", "The argument is a comma-separated list of unit LOAD, SUB, or ACTIVE states.", "value"),
        o("-r --recursive", "When listing units, also show units of local containers."),
        o(
          "--plain",
          "When used with list-dependencies, list-units or list-machines, the output is printed as a list instead of a tree, and the bullet circles are omitted.",
        ),
      ],
    },
  },
);
