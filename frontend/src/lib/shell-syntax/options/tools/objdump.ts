import { o, tool } from "../types";

// https://man7.org/linux/man-pages/man1/objdump.1.html (binutils, read 2026-12-09)
// -d and -C are listed apart from --disassemble[=symbol] and --demangle[=style]: the page gives the
// optional value only to the long form, and a short option with an optional value would swallow the
// next letters of a combined flag (-dS).
export default tool("man objdump", "https://man7.org/linux/man-pages/man1/objdump.1.html", [
  o(
    "-a --archive-header",
    "If any of the objfile files are archives, display the archive header information (in a format similar to ls -l).",
  ),
  o("-b --target", "Specify that the object-code format for the object files is bfdname.", "value"),
  o("-C", "Decode (demangle) low-level symbol names into user-level names."),
  o("--demangle", "Decode (demangle) low-level symbol names into user-level names.", "optional"),
  o("-g --debugging", "Display debugging information."),
  o("-d", "Display the assembler mnemonics for the machine instructions from the input file."),
  o("--disassemble", "Display the assembler mnemonics for the machine instructions from the input file.", "optional"),
  o(
    "-D --disassemble-all",
    "Like -d, but disassemble the contents of all non-empty non-bss sections, not just those expected to contain instructions.",
  ),
  o("--no-addresses", "When disassembling, don't print addresses on each line or for symbols and relocation offsets."),
  o("--prefix-addresses", "When disassembling, print the complete address on each line."),
  o("-f --file-headers", "Display summary information from the overall header of each of the objfile files."),
  o("-h --section-headers --headers", "Display summary information from the section headers of the object file."),
  o("-j --section", "Display information for section name.", "value"),
  o(
    "-l --line-numbers",
    "Label the display (using debugging information) with the filename and source line numbers corresponding to the object code or relocs shown.",
  ),
  o("-m --architecture", "Specify the architecture to use when disassembling object files.", "value"),
  o("-M --disassembler-options", "Pass target specific information to the disassembler.", "value"),
  o("-p --private-headers", "Print information that is specific to the object file format."),
  o("-r --reloc", "Print the relocation entries of the file."),
  o("-R --dynamic-reloc", "Print the dynamic relocation entries of the file."),
  o(
    "-s --full-contents",
    "Display the full contents of sections, often used in combination with -j to request specific sections.",
  ),
  o("-S --source", "Display source code intermixed with disassembly, if possible."),
  o("--no-show-raw-insn", "When disassembling instructions, do not print the instruction bytes."),
  o("--insn-width", "Display width bytes on a single line when disassembling instructions.", "value"),
  o("--start-address", "Start displaying data at the specified address.", "value"),
  o("--stop-address", "Stop displaying data at the specified address.", "value"),
  o("-t --syms", "Print the symbol table entries of the file."),
  o("-T --dynamic-syms", "Print the dynamic symbol table entries of the file."),
  o("-x --all-headers", "Display all available header information, including the symbol table and relocation entries."),
  o("-w --wide", "Format some lines for output devices that have more than 80 columns."),
  o("-V --version", "Print the version number of objdump and exit."),
  o("-H --help", "Print a summary of the options to objdump and exit."),
]);
