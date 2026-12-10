import { o } from "../../types";

const TAG = [
  o("-a --annotate", "Make an unsigned, annotated tag object"),
  o("-s --sign", "Make a cryptographically signed tag, using the default signing key."),
  o("--no-sign", "Override tag.gpgSign configuration variable that is set to force each and every tag to be signed."),
  o("-u --local-user", "Make a cryptographically signed tag using the given key.", "value"),
  o("-f --force", "Replace an existing tag with the given name (instead of failing)"),
  o("-d --delete", "Delete existing tags with the given names."),
  o("-v --verify", "Verify the cryptographic signature of the given tags."),
  o("-n", "<num> specifies how many lines from the annotation, if any, are printed when using -l.", "value"),
  o("-l --list", "List tags."),
  o("--sort", "Sort based on the key given.", "value"),
  o("--color", "Respect any colors specified in the --format option.", "optional"),
  o("-i --ignore-case", "Sorting and filtering tags are case insensitive."),
  o("--omit-empty", "Do not print a newline after formatted refs where the format expands to the empty string."),
  o("--column", "Display tag listing in columns.", "optional"),
  o("--no-column", "Display tag listing in columns."),
  o("--contains", "Only list tags which contain <commit> (HEAD if not specified).", "value"),
  o("--no-contains", "Only list tags which don't contain <commit> (HEAD if not specified).", "value"),
  o("--merged", "Only list tags whose commits are reachable from <commit> (HEAD if not specified).", "value"),
  o("--no-merged", "Only list tags whose commits are not reachable from <commit> (HEAD if not specified).", "value"),
  o("--points-at", "Only list tags of <object> (HEAD if not specified).", "value"),
  o("-m --message", "Use <msg> (instead of prompting).", "value"),
  o("-F --file", "Take the tag message from <file>.", "value"),
  o("--trailer", "Specify a (<token>, <value>) pair that should be applied as a trailer.", "value"),
  o("-e --edit", "Let further edit the message taken from file with -F and command line with -m."),
  o("--cleanup", "Set how the tag message is cleaned up.", "value"),
  o("--create-reflog", "Create a reflog for the tag."),
  o(
    "--format",
    "A string that interpolates %(fieldname) from a tag ref being shown and the object it points at.",
    "value",
  ),
];

export default TAG;
