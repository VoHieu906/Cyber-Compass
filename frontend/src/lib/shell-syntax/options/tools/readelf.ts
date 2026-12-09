import { o, tool } from "../types";

// https://man7.org/linux/man-pages/man1/readelf.1.html (binutils, read 2026-12-09)
// -C is listed apart from --demangle[=style]: the page gives the optional value only to the long form.
export default tool("man readelf", "https://man7.org/linux/man-pages/man1/readelf.1.html", [
  o(
    "-a --all",
    "Equivalent to specifying --file-header, --program-headers, --sections, --symbols, --relocs, --dynamic, --notes, --got-contents, --version-info, --arch-specific, --unwind, --section-groups and --histogram.",
  ),
  o("-h --file-header", "Displays the information contained in the ELF header at the start of the file."),
  o(
    "-l --program-headers --segments",
    "Displays the information contained in the file's segment headers, if it has any.",
  ),
  o(
    "-S --sections --section-headers",
    "Displays the information contained in the file's section headers, if it has any.",
  ),
  o("-g --section-groups", "Displays the information contained in the file's section groups, if it has any."),
  o("-t --section-details", "Displays the detailed section information."),
  o("-s --symbols --syms", "Displays the entries in symbol table section of the file, if it has one."),
  o("--dyn-syms", "Displays the entries in dynamic symbol table section of the file, if it has one."),
  o("-C", "Decode (demangle) low-level symbol names into user-level names."),
  o("--demangle", "Decode (demangle) low-level symbol names into user-level names.", "optional"),
  o("-e --headers", "Display all the headers in the file."),
  o("-n --notes", "Displays the contents of the NOTE segments and/or sections, if any."),
  o("-r --relocs", "Displays the contents of the file's relocation section, if it has one."),
  o("-u --unwind", "Displays the contents of the file's unwind section, if it has one."),
  o("-d --dynamic", "Displays the contents of the file's dynamic section, if it has one."),
  o("-V --version-info", "Displays the contents of the version sections in the file, if they exist."),
  o("-A --arch-specific", "Displays architecture-specific information in the file, if there is any."),
  o(
    "-D --use-dynamic",
    "When displaying symbols, this option makes readelf use the symbol hash tables in the file's dynamic section, rather than the symbol table sections.",
  ),
  o("-x --hex-dump", "Displays the contents of the indicated section as a hexadecimal bytes.", "value"),
  o("-R --relocated-dump", "Displays the contents of the indicated section as a hexadecimal bytes.", "value"),
  o("-p --string-dump", "Displays the contents of the indicated section as printable strings.", "value"),
  o(
    "-j --display-section",
    "Displays the contents of the indicated section according to its section header type.",
    "value",
  ),
  o(
    "-c --archive-index",
    "Displays the file symbol index information contained in the header part of binary archives.",
  ),
  o(
    "-w --debug-dump",
    "Displays the contents of the DWARF debug sections in the file, if any are present.",
    "optional",
  ),
  o("-I --histogram", "Display a histogram of bucket list lengths when displaying the contents of the symbol tables."),
  o("-W --wide", "Don't break output lines to fit into 80 columns."),
  o("-v --version", "Display the version number of readelf."),
  o("-H --help", "Display the command-line options understood by readelf."),
]);
