import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/procps/top.1.en.html (procps-ng 4.0.2, read 2026-12-09)
// The page: the equals sign may be used with either option form.
export default tool("man top", "https://manpages.debian.org/bookworm/procps/top.1.en.html", [
  o(
    "-b --batch",
    "Starts top in Batch mode, which could be useful for sending output from top to other programs or to a file.",
  ),
  o("-c --cmdline-toggle", "Starts top with the last remembered `c' state reversed."),
  o(
    "-d --delay",
    "Specifies the delay between screen updates, and overrides the corresponding value in one's personal configuration file or the startup default.",
    "value",
  ),
  o(
    "-E --scale-summary-mem",
    "Instructs top to force summary area memory to be scaled to one unit: k (kibibytes), m (mebibytes), g (gibibytes), t (tebibytes), p (pebibytes) or e (exbibytes).",
    "value paraphrased",
  ),
  o(
    "-e --scale-task-mem",
    "Instructs top to force task area memory to be scaled to one unit: k (kibibytes), m (mebibytes), g (gibibytes), t (tebibytes) or p (pebibytes).",
    "value paraphrased",
  ),
  o("-H --threads-show", "Instructs top to display individual threads."),
  o("-h --help", "Display usage help text, then quit."),
  o("-i --idle-toggle", "Starts top with the last remembered `i' state reversed."),
  o(
    "-n --iterations",
    "Specifies the maximum number of iterations, or frames, top should produce before ending.",
    "value",
  ),
  o("-O --list-fields", "This option acts as a form of help for the -o option shown below."),
  o(
    "-o --sort-override",
    "Specifies the name of the field on which tasks will be sorted, independent of what is reflected in the configuration file.",
    "value",
  ),
  o("-p --pid", "Monitor only processes with specified process IDs.", "value"),
  o("-S --accum-time-toggle", "Starts top with the last remembered `S' state reversed."),
  o("-s --secure-mode", "Starts top with secure mode forced, even for root."),
  o("-U --filter-any-user", "Display only processes with a user id or user name matching that given.", "value"),
  o("-u --filter-only-euser", "Display only processes with a user id or user name matching that given.", "value"),
  o("-V --version", "Display version information, then quit."),
  o(
    "-w --width",
    "In Batch mode, when used without an argument top will format output using the COLUMNS= and LINES= environment variables, if set.",
    "optional",
  ),
  o("-1 --single-cpu-toggle", "Starts top with the last remembered Cpu States portion of the summary area reversed."),
]);
