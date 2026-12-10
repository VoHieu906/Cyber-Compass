import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/gawk/gawk.1.en.html (gawk, read 2026-12-09)
// This is GNU awk. The page writes the long forms with a space (--field-separator fs) and the
// optional ones attached to the short option (-d[file], -o[file], -p[prof-file]) or with "=".

export default tool("man gawk", "https://manpages.debian.org/bookworm/gawk/gawk.1.en.html", [
  o(
    "-f --file",
    "Read the AWK program source from the file program-file, instead of from the first command line argument",
    "value",
  ),
  o("-F --field-separator", "Use fs for the input field separator (the value of the FS predefined variable)", "value"),
  o("-v --assign", "Assign the value val to the variable var, before execution of the program begins", "value"),
  o("-b --characters-as-bytes", "Treat all input data as single-byte characters"),
  o("-c --traditional", "Run in compatibility mode"),
  o(
    "-C --copyright",
    "Print the short version of the GNU copyright information message on the standard output and exit successfully",
  ),
  o("-d --dump-variables", "Print a sorted list of global variables, their types and final values to file", "optional"),
  o("-D --debug", "Enable debugging of AWK programs", "optional"),
  o("-e --source", "Use program-text as AWK program source code", "value"),
  o("-E --exec", "Similar to -f, however, this is option is the last one processed", "value"),
  o(
    "-g --gen-pot",
    "Scan and parse the AWK program, and generate a GNU .pot (Portable Object Template) format file on standard output with entries for all localizable strings in the program",
  ),
  o("-h --help", "Print a relatively short summary of the available options on the standard output"),
  o("-i --include", "Load an awk source library", "value"),
  o("-I --trace", "Print the internal byte code names as they are executed when running the program"),
  o("-l --load", "Load a gawk extension from the shared library lib", "value"),
  o(
    "-L --lint",
    "Provide warnings about constructs that are dubious or non-portable to other AWK implementations",
    "optional",
  ),
  o("-M --bignum", "Force arbitrary precision arithmetic on numbers"),
  o("-n --non-decimal-data", "Recognize octal and hexadecimal values in input data"),
  o("-N --use-lc-numeric", "Force gawk to use the locale's decimal point character when parsing input data"),
  o("-o --pretty-print", "Output a pretty printed version of the program to file", "optional"),
  o("-O --optimize", "Enable gawk's default optimizations upon the internal representation of the program"),
  o("-p --profile", "Start a profiling session, and send the profiling data to prof-file", "optional"),
  o("-P --posix", "This turns on compatibility mode, and disables a number of common extensions"),
  o("-r --re-interval", "Enable the use of interval expressions in regular expression matching"),
  o("-s --no-optimize", "Disable gawk's default optimizations upon the internal representation of the program"),
  o(
    "-S --sandbox",
    "Run gawk in sandbox mode, disabling the system() function, input redirection with getline, output redirection with print and printf, and loading dynamic extensions",
  ),
  o("-t --lint-old", "Provide warnings about constructs that are not portable to the original version of UNIX awk"),
  o("-V --version", "Print version information for this particular copy of gawk on the standard output"),
]);
