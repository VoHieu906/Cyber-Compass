import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/tar/tar.1.en.html (GNU tar 1.34, read 2026-12-09)
// The page's "Traditional usage" lets the first argument be a cluster of letters without a dash (tar xzf a.tar.gz).
export default tool(
  "man tar",
  "https://manpages.debian.org/bookworm/tar/tar.1.en.html",
  [
    o("-c --create", "Create a new archive."),
    o("-x --extract --get", "Extract files from an archive."),
    o("-t --list", "List the contents of an archive."),
    o("-r --append", "Append files to the end of an archive."),
    o("-u --update", "Append files which are newer than the corresponding copy in the archive."),
    o("-v --verbose", "Verbosely list files processed."),
    o("-f --file", "Use archive file or device ARCHIVE.", "value"),
    o("-z --gzip --gunzip --ungzip", "Filter the archive through gzip(1)."),
    o("-j --bzip2", "Filter the archive through bzip2(1)."),
    o("-J --xz", "Filter the archive through xz(1)."),
    o("-C --directory", "Change to DIR before performing any operations.", "value"),
    o(
      "-p --preserve-permissions --same-permissions",
      "extract information about file permissions (default for superuser)",
    ),
    o("-k --keep-old-files", "Don't replace existing files when extracting."),
    o("-a --auto-compress", "Use archive suffix to determine the compression program."),
    o("-O --to-stdout", "Extract files to standard output."),
    o("-T --files-from", "Get names to extract or create from FILE.", "value"),
    o("--strip-components", "Strip NUMBER leading components from file names on extraction.", "value"),
    o("--exclude", "Exclude files matching PATTERN, a glob(3)-style wildcard pattern.", "value"),
  ],
  { bare: "same" },
);
