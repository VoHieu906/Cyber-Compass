import { o, tool } from "../types";

// https://man.openbsd.org/ssh (OpenBSD-current, read 2026-12-09)
export default tool(
  "man ssh",
  "https://man.openbsd.org/ssh",
  [
    o("-p", "Port to connect to on the remote host.", "value"),
    o("-i", "Selects a file from which the identity (private key) for public key authentication is read.", "value"),
    o("-l", "Specifies the user to log in as on the remote machine.", "value"),
    o("-o", "Can be used to give options in the format used in the configuration file.", "value"),
    o("-F", "Specifies an alternative per-user configuration file.", "value"),
    o(
      "-J",
      "Connect to the target host by first making an ssh connection to the jump host described by destination and then establishing a TCP forwarding to the ultimate destination from there.",
      "value",
    ),
    o(
      "-L",
      "Specifies that connections to the given TCP port or Unix socket on the local (client) host are to be forwarded to the given host and port, or Unix socket, on the remote side.",
      "value",
    ),
    o(
      "-R",
      "Specifies that connections to the given TCP port or Unix socket on the remote (server) host are to be forwarded to the local side.",
      "value",
    ),
    o("-D", "Specifies a local “dynamic” application-level port forwarding.", "value"),
    o("-N", "Do not execute a remote command."),
    o("-f", "Requests ssh to go to background just before command execution."),
    o("-v", "Verbose mode. Causes ssh to print debugging messages about its progress."),
    o("-q", "Quiet mode. Causes most warning and diagnostic messages to be suppressed."),
    o("-A", "Enables forwarding of connections from an authentication agent such as ssh-agent(1)."),
    o("-X", "Enables X11 forwarding."),
    o(
      "-C",
      "Requests compression of all data (including stdin, stdout, stderr, and data for forwarded X11, TCP and Unix-domain connections).",
    ),
    o("-T", "Disable pseudo-terminal allocation."),
    o("-t", "Force pseudo-terminal allocation."),
    o("-4", "Forces ssh to use IPv4 addresses only."),
    o("-6", "Forces ssh to use IPv6 addresses only."),
  ],
  {
    // Everything after the destination is the remote command (`ssh host ls -la`), not ssh options. OpenSSH also
    // reads options between the destination and the command; we leave those unexplained rather than guess.
    stopAtArg: ["*"],
  },
);
