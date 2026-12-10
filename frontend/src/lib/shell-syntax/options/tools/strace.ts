import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/strace/strace.1.en.html (strace, read 2026-12-09)
// Options end at the traced command (`strace -f ls -la`): `stopAtArg: ["*"]`.
export default tool(
  "man strace",
  "https://manpages.debian.org/bookworm/strace/strace.1.en.html",
  [
    o("-e", "A qualifying expression which modifies which events to trace or how to trace them.", "value"),
    o("-E --env", "Run command with var=val in its list of environment variables.", "value"),
    o("-p --attach", "Attach to the process with the process ID pid and begin tracing.", "value"),
    o("-u --user", "Run command with the user ID, group ID, and supplementary groups of username.", "value"),
    o("-b --detach-on", "If specified syscall is reached, detach from traced process.", "value"),
    o("-D --daemonize", "Run tracer process as a grandchild, not as the parent of the tracee."),
    o(
      "-f --follow-forks",
      "Trace child processes as they are created by currently traced processes as a result of the fork(2), vfork(2) and clone(2) system calls.",
    ),
    o(
      "--output-separately",
      "If the --output=filename option is in effect, each processes trace is written to filename.pid where pid is the numeric process id of each process.",
    ),
    o("-P --trace-path", "Trace only system calls accessing path.", "value"),
    o("-z --successful-only", "Print only syscalls that returned without an error code."),
    o("-Z --failed-only", "Print only syscalls that returned with an error code."),
    o("-a --columns", "Align return values in a specific column (default column 40).", "value"),
    o("-i --instruction-pointer", "Print the instruction pointer at the time of the system call."),
    o("-n --syscall-number", "Print the syscall number."),
    o("-k --stack-traces", "Print the execution stack trace of the traced processes after each system call."),
    o("-o --output", "Write the trace output to the file filename rather than to stderr.", "value"),
    o("-A --output-append-mode", "Open the file provided in the -o option in append mode."),
    o("-q --quiet", "Suppress messages about attaching, detaching, and personality changes."),
    o("-r", "Print a relative timestamp upon entry to each system call."),
    o("--relative-timestamps", "Print a relative timestamp upon entry to each system call.", "optional"),
    o("-s --string-limit", "Specify the maximum string size to print (the default is 32).", "value"),
    o("-t --absolute-timestamps", "Prefix each line of the trace with the wall clock time."),
    o("-T", "Show the time spent in system calls."),
    o("--syscall-times", "Show the time spent in system calls.", "optional"),
    o("-v --no-abbrev", "Print unabbreviated versions of environment, stat, termios, etc. calls."),
    o("-x", "Print all non-ASCII strings in hexadecimal string format."),
    o("-y", "Print paths associated with file descriptor arguments and with the AT_FDCWD constant."),
    o(
      "--decode-fds",
      "Print paths associated with file descriptor arguments and with the AT_FDCWD constant.",
      "optional",
    ),
    o(
      "-c --summary-only",
      "Count time, calls, and errors for each system call and report a summary on program exit, suppressing the regular output.",
    ),
    o("-C --summary", "Like -c but also print regular output while processes are running."),
    o(
      "-S --summary-sort-by",
      "Sort the output of the histogram printed by the -c option by the specified criterion.",
      "value",
    ),
  ],
  { stopAtArg: ["*"] },
);
