import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/procps/kill.1.en.html (procps-ng, 2021-05-18, read 2026-12-09).
// This is the procps /bin/kill page; the page notes the shell may have a built-in kill instead.
// A signal given as a number or name (-9, -KILL, -SIGKILL) is described under "-<signal>", not as a listed option.
export default tool(
  "man kill (procps)",
  "https://manpages.debian.org/bookworm/procps/kill.1.en.html",
  [
    o("-s --signal", "Specify the signal to be sent", "value"),
    o(
      "-q --queue",
      "Use sigqueue(3) rather than kill(2) and the value argument is used to specify an integer to be sent with the signal",
      "value",
    ),
    o("-l --list", "List signal names"),
    o("-L --table", "List signal names in a nice table"),
  ],
  {
    // `kill -9 PID` and `kill -KILL PID` give a signal after a dash; the page documents it only as -<signal>.
    looksLikeArgument: "^-([0-9]+|(SIG)?[A-Z][A-Z0-9]*)$",
  },
);
