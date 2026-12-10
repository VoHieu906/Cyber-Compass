import { o, tool } from "../types";

// https://man7.org/linux/man-pages/man1/ps.1.html (read 2026-12-09)
// The page: "BSD options, which may be grouped and must not be used with a dash." So `ps aux` is a cluster of BSD
// letters (a, u, x) and `ps -aux` is the Unix a, u, x: the first form is the one explained under `bare`.
export default tool(
  "man ps",
  "https://man7.org/linux/man-pages/man1/ps.1.html",
  [
    o("-e -A", "Select all processes."),
    o("-f", "Do full-format listing."),
    o("-l", "Long format."),
    o("-j", "Jobs format."),
    o("-u", "Select by effective user ID (EUID) or name.", "value"),
    o("-p", "Select by PID. This selects the processes whose process ID numbers appear in pidlist.", "value"),
    o("-C", "Select by command name.", "value"),
    o("-o", "User-defined format.", "value"),
    o("--sort", "Specify sorting order.", "value"),
    o("--forest", "ASCII art process tree."),
  ],
  {
    bare: [
      o(
        "a",
        'Lift the BSD-style "only yourself" restriction, which is imposed upon the set of all processes when some BSD-style (without "-") options are used or when the ps personality setting is BSD-like.',
      ),
      o("u", "Display user-oriented format."),
      o(
        "x",
        'Lift the BSD-style "must have a tty" restriction, which is imposed upon the set of all processes when some BSD-style (without "-") options are used or when the ps personality setting is BSD-like.',
      ),
    ],
  },
);
