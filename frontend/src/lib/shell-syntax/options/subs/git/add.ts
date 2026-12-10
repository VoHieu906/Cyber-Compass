import { o } from "../../types";

const ADD = [
  o("-n --dry-run", "Don't actually add the file(s), just show if they exist and/or will be ignored."),
  o("-v --verbose", "Be verbose."),
  o("-f --force", "Allow adding otherwise ignored files."),
  o("--sparse", "Allow updating index entries outside of the sparse-checkout cone."),
  o("-i --interactive", "Add modified contents in the working tree interactively to the index."),
  o("-p --patch", "Interactively choose hunks of patch between the index and the work tree and add them to the index."),
  o("-e --edit", "Open the diff vs. the index in an editor and let the user edit it."),
  o("-u --update", "Update the index just where it already has an entry matching <pathspec>."),
  o(
    "-A --all --no-ignore-removal",
    "Update the index not only where the working tree has a file matching <pathspec> but also where the index already has an entry.",
  ),
  o(
    "--no-all --ignore-removal",
    "Update the index by adding new files that are unknown to the index and files modified in the working tree, but ignore files that have been removed from the working tree.",
  ),
  o("-N --intent-to-add", "Record only the fact that the path will be added later."),
  o("--refresh", "Don't add the file(s), but only refresh their stat() information in the index."),
  o(
    "--ignore-errors",
    "If some files could not be added because of errors indexing them, do not abort the operation, but continue adding the others.",
  ),
  o("--ignore-missing", "This option can only be used together with --dry-run."),
  o("--renormalize", 'Apply the "clean" process freshly to all tracked files to forcibly add them again to the index.'),
  o("--chmod", "Override the executable bit of the added files.", "value"),
  o("--pathspec-from-file", "Pathspec is passed in <file> instead of commandline args.", "value"),
];

export default ADD;
