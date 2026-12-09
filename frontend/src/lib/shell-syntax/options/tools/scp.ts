import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/openssh-client/scp.1.en.html (OpenSSH scp, read 2026-12-09).
// Options listed on the page's synopsis only (-s is in the synopsis but has no entry in the options list, so it is left out).
export default tool("man scp", "https://manpages.debian.org/bookworm/openssh-client/scp.1.en.html", [
  o("-3", "Copies between two remote hosts are transferred through the local host"),
  o("-4", "Forces scp to use IPv4 addresses only"),
  o("-6", "Forces scp to use IPv6 addresses only"),
  o("-A", "Allows forwarding of ssh-agent(1) to the remote system"),
  o("-B", "Selects batch mode (prevents asking for passwords or passphrases)"),
  o("-C", "Compression enable"),
  o("-c", "Selects the cipher to use for encrypting the data transfer", "value"),
  o("-D", "Connect directly to a local SFTP server program rather than a remote one via ssh(1)", "value"),
  o("-F", "Specifies an alternative per-user configuration file for ssh", "value"),
  o("-i", "Selects the file from which the identity (private key) for public key authentication is read", "value"),
  o(
    "-J",
    "Connect to the target host by first making an scp connection to the jump host described by destination and then establishing a TCP forwarding to the ultimate destination from there",
    "value",
  ),
  o("-l", "Limits the used bandwidth, specified in Kbit/s", "value"),
  o("-O", "Use the legacy SCP protocol for file transfers instead of the SFTP protocol"),
  o("-o", "Can be used to pass options to ssh in the format used in ssh_config(5)", "value"),
  o("-P", "Specifies the port to connect to on the remote host", "value"),
  o("-p", "Preserves modification times, access times, and file mode bits from the source file"),
  o("-q", "Quiet mode: disables the progress meter as well as warning and diagnostic messages from ssh(1)"),
  o("-R", "Copies between two remote hosts are performed by connecting to the origin host and executing scp there"),
  o("-r", "Recursively copy entire directories"),
  o("-S", "Name of program to use for the encrypted connection", "value"),
  o("-T", "Disable strict filename checking"),
  o("-v", "Verbose mode"),
  o("-X", "Specify an option that controls aspects of SFTP protocol behaviour", "value"),
]);
