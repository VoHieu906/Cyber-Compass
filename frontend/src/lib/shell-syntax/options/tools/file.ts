import { o, tool } from "../types";

// https://man7.org/linux/man-pages/man1/file.1.html (file, read 2026-12-09)
export default tool("man file", "https://man7.org/linux/man-pages/man1/file.1.html", [
  o("-b --brief", "Do not prepend filenames to output lines (brief mode)."),
  o(
    "-i --mime",
    "Causes the file command to output mime type strings rather than the more traditional human readable ones.",
  ),
  o("--mime-type", "Like -i, but print only the specified element(s)."),
  o("--mime-encoding", "Like -i, but print only the specified element(s)."),
  o(
    "-L --dereference",
    "This option causes symlinks to be followed, like the option of the same name in ls (on systems that support symbolic links).",
    "paraphrased",
  ),
  o("-h --no-dereference", "This option causes symlinks not to be followed (on systems that support symbolic links)."),
  o(
    "-s --special-files",
    "Normally, file only attempts to read and determine the type of argument files which stat(2) reports are ordinary files.",
  ),
  o("-z --uncompress", "Try to look inside compressed files."),
  o(
    "-Z --uncompress-noreport",
    "Try to look inside compressed files, but report information about the contents only not the compression.",
  ),
  o("-k --keep-going", "Don't stop at the first match, keep going."),
  o(
    "-f --files-from",
    "Read the names of the files to be examined from namefile (one per line) before the argument list.",
    "value",
  ),
  o(
    "-F --separator",
    "Use the specified string as the separator between the filename and the file result returned.",
    "value",
  ),
  o(
    "-e --exclude",
    "Exclude the test named in testname from the list of tests made to determine the file type.",
    "value",
  ),
  o("-m --magic-file", "Specify an alternate list of files and directories containing magic.", "value"),
  o("-N --no-pad", "Don't pad filenames so that they align in the output."),
  o("-n --no-buffer", "Force stdout to be flushed after checking each file."),
  o(
    "-p --preserve-date",
    "On systems that support utime(3) or utimes(2), attempt to preserve the access time of files analyzed, to pretend that file never read them.",
  ),
  o("-r --raw", "Don't translate unprintable characters to \\ooo."),
  o("-0 --print0", "Output a null character ‘\\0’ after the end of the filename."),
  o("-v --version", "Print the version of the program and exit."),
  o("--help", "Print a help message and exit."),
]);
